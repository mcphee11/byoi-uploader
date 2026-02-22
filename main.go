package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/smallstep/pkcs7"

	"github.com/mypurecloud/platform-client-sdk-go/v180/platformclientv2"
)

type Metadata struct {
	ConversationId  string `json:"conversationId"`
	CommunicationId string `json:"communicationId"`
	Recording       string `json:"recording"`
	MediaType       string `json:"mediaType"`
	RecordingType   string `json:"recordingType"`
	AudioChannels   int    `json:"audioChannels"`
	StartTime       string `json:"startTime"`
}

func main() {
	region := os.Getenv("REGION")
	if region == "" {
		panic("REGION not set")
	}
	clientID := os.Getenv("CLIENTID")
	if clientID == "" {
		panic("CLIENTID not set")
	}
	secret := os.Getenv("SECRET")
	if secret == "" {
		panic("SECRET not set")
	}

	config := platformclientv2.GetDefaultConfiguration()
	config.BasePath = "https://api." + region
	err := config.AuthorizeClientCredentials(clientID, secret)
	if err != nil {
		fmt.Println("logging in error: %v", err)
	}
	fmt.Println("Logged In to Genesys Cloud")

	// Only need to get the key once, can be reused for multiple encryptions until it expires
	keyID, pubKeyPEM, err := getKey(config)
	if err != nil {
		fmt.Printf("Error getting key: %v\n", err)
		return
	}

	conversationID, communicationID, fileName, startTimeString, err := createConversation(config)
	if err != nil {
		fmt.Printf("Error creating conversation: %v\n", err)
	} else {
		fmt.Println("Conversation created successfully")
	}

	encryptedRecordingBytes, err := encryptFile(keyID, pubKeyPEM, "recording.opus") // TODO: replace with actual recording file path
	if err != nil {
		fmt.Printf("Error encrypting file: %v\n", err)
	} else {
		fmt.Printf("File encrypted successfully, output fileName: %s \n", "recording.opus.bin")
	}

	metaDataBytes, metaDataErr := createMetaDataFile(conversationID, communicationID, fileName, "VOICE", "audio/opus", 2, startTimeString)
	if metaDataErr != nil {
		fmt.Printf("Error creating metadata file: %v\n", metaDataErr)
	} else {
		fmt.Println("Metadata file created successfully")
	}

	url, headers, err := getUploadUrl(config)
	if err != nil {
		fmt.Printf("Error getting upload URL: %v\n", err)
	} else {
		fmt.Println("Upload URL recieved")
	}

	err = createZipAndUpload(url, headers, encryptedRecordingBytes, metaDataBytes)
	if err != nil {
		fmt.Printf("Error creating zip and uploading: %v\n", err)
	} else {
		fmt.Println("Zip file created and uploaded successfully")
	}
}

func encryptFile(keyID, pubKeyPEM, inputFile string) (encryptedRecordingBytes []byte, err error) {
	cleanKeyId := strings.ReplaceAll(keyID, "-", "")
	serialHex := "00" + cleanKeyId
	serialNum := new(big.Int)
	serialNum.SetString(serialHex, 16)

	block, _ := pem.Decode([]byte(pubKeyPEM))
	if block == nil {
		return nil, fmt.Errorf("failed to parse PEM block")
	}

	genesysPubKey, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		genesysPubKey, err = x509.ParsePKCS1PublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("failed to parse public key: %v", err)
		}
	}

	dummyPriv, _ := rsa.GenerateKey(rand.Reader, 2048)

	template := &x509.Certificate{
		SerialNumber:          serialNum,
		Subject:               pkix.Name{CommonName: "Genesys Recording"},
		NotBefore:             time.Now().Add(-1 * time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		BasicConstraintsValid: true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &dummyPriv.PublicKey, dummyPriv)
	if err != nil {
		return nil, fmt.Errorf("failed to create dummy cert: %v", err)
	}

	cert, _ := x509.ParseCertificate(certDER)

	cert.PublicKey = genesysPubKey

	content, err := os.ReadFile(inputFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %v", err)
	}

	pkcs7.ContentEncryptionAlgorithm = pkcs7.EncryptionAlgorithmAES256CBC

	encryptedData, err := pkcs7.Encrypt(content, []*x509.Certificate{cert})

	if err != nil {
		return nil, fmt.Errorf("Error writing encrypted bytes: %v", err)
	} else {
		fmt.Println("Encrypted bytes written successfully")
		return encryptedData, nil
	}
}

func createConversation(config *platformclientv2.Configuration) (conID, communicationID, fileName, t string, err error) {
	apiInstance := platformclientv2.NewEventsApiWithConfig(config)
	ani := "tel:+61400000000"
	dnis := "tel:+61280000000"
	externalID := generateUUID()
	agentID := "2c406cbf-0769-4612-94eb-b1c0f8e30861"
	conversationID := generateUUID()
	customerCommunicationID := generateUUID()
	agentCommunicationID := generateUUID()

	now := time.Now().UTC()
	now = now.Add(-1 * time.Hour) // set the base time to 1 minute ago to ensure all events are in the past
	now10 := now.Add(10 * time.Second)
	now20 := now.Add(20 * time.Second)
	now60 := now.Add(60 * time.Second)

	// inbound voice call to agent
	body := platformclientv2.Batchconversationeventrequest{
		ExternalEstablishedEvents: &[]platformclientv2.Externalestablishedevent{
			{
				ConversationId:  platformclientv2.String(conversationID),
				CommunicationId: platformclientv2.String(customerCommunicationID),
				EventDateTime:   &now,
				Ani:             platformclientv2.String(ani),
				Dnis:            platformclientv2.String(dnis),
				InitialConfiguration: &platformclientv2.Initialconfiguration{
					AudioState: &platformclientv2.Audiostate{
						CanHear:  platformclientv2.Bool(true),
						CanSpeak: platformclientv2.Bool(true),
					},
					Alerting: platformclientv2.Bool(true),
					Inbound:  platformclientv2.Bool(true),
					AdditionalInfo: &map[string]string{
						"key": "value",
					},
				},
				SourceConfiguration: &platformclientv2.Sourceconfiguration{
					SourceId:      platformclientv2.String("584f0007-6522-4603-a583-b9189f713488"),
					InteractionId: platformclientv2.String(externalID),
					TagId:         platformclientv2.String(externalID),
				},
				EventId: platformclientv2.String(generateUUID()),
			},
		},
		UserEstablishedEvents: &[]platformclientv2.Userestablishedevent{
			{
				ConversationId:  platformclientv2.String(conversationID),
				CommunicationId: platformclientv2.String(agentCommunicationID),
				PhoneNumber:     platformclientv2.String(ani),
				Ani:             platformclientv2.String(ani),
				Dnis:            platformclientv2.String(dnis),
				EventDateTime:   &now10,
				UserId:          platformclientv2.String(agentID),
				InitialConfiguration: &platformclientv2.Initialconfiguration{
					AudioState: &platformclientv2.Audiostate{
						CanHear:  platformclientv2.Bool(true),
						CanSpeak: platformclientv2.Bool(true),
					},
					Alerting:  platformclientv2.Bool(true),
					Inbound:   platformclientv2.Bool(true),
					InvitedBy: platformclientv2.String(customerCommunicationID),
				},
				SourceConfiguration: &platformclientv2.Sourceconfiguration{
					SourceId:      platformclientv2.String("584f0007-6522-4603-a583-b9189f713488"),
					InteractionId: platformclientv2.String(externalID),
					TagId:         platformclientv2.String(externalID),
				},
				EventId: platformclientv2.String(generateUUID()),
			},
		},
		CommunicationAnsweredEvents: &[]platformclientv2.Communicationansweredevent{
			{
				ConversationId:  platformclientv2.String(conversationID),
				CommunicationId: platformclientv2.String(agentCommunicationID),
				EventDateTime:   &now20,
				EventId:         platformclientv2.String(generateUUID()),
			},
			{
				ConversationId:  platformclientv2.String(conversationID),
				CommunicationId: platformclientv2.String(customerCommunicationID),
				EventDateTime:   &now20,
				EventId:         platformclientv2.String(generateUUID()),
			},
		},
		CommunicationEndedEvents: &[]platformclientv2.Communicationendedevent{
			{
				ConversationId:  platformclientv2.String(conversationID),
				CommunicationId: platformclientv2.String(customerCommunicationID),
				EventDateTime:   &now60,
				DisconnectType:  platformclientv2.String("Self"),
				EventId:         platformclientv2.String(generateUUID()),
			},
			{
				ConversationId:  platformclientv2.String(conversationID),
				CommunicationId: platformclientv2.String(agentCommunicationID),
				EventDateTime:   &now60,
				DisconnectType:  platformclientv2.String("Peer"),
				EventId:         platformclientv2.String(generateUUID()),
			},
		},
	}

	data, response, err := apiInstance.PostEventsConversations(body)
	if err != nil {
		return "", "", "", "", err
	} else {
		fmt.Printf("Response:\n  Success: %v\n  Status code: %v\n  Correlation ID: %v\n  Body: %v\n", response.IsSuccess, response.StatusCode, response.CorrelationID, data.String())
		return conversationID, customerCommunicationID, "recording.opus.bin", now.Format(time.RFC3339), nil
	}
}

func getUploadUrl(config *platformclientv2.Configuration) (url string, headers *map[string]string, err error) {
	apiInstance := platformclientv2.NewUploadsApiWithConfig(config)

	body := platformclientv2.Uploadurlrequest{
		FileName:             platformclientv2.String("recording.opus"),
		ServerSideEncryption: platformclientv2.String("AES256"),
	}

	data, _, err := apiInstance.PostUploadsRecordings(body)
	if err != nil {
		return "", nil, fmt.Errorf("Error calling PostUploadsRecordings: %v\n", err)
	} else {
		return *data.Url, *&data.Headers, nil
	}
}

func getKey(config *platformclientv2.Configuration) (key, pem string, err error) {
	data, response, err := platformclientv2.NewRecordingApi().GetRecordingRecordingkeys(1, 1)
	if err != nil {
		fmt.Printf("Error calling GetRecordingRecordingkeys: %v\n", err)
	} else {
		fmt.Printf("GetKey Response:\n  Success: %v\n  Status code: %v\n  Correlation ID: %v\n", response.IsSuccess, response.StatusCode, response.CorrelationID)
	}

	keyID := ""
	pubKeyPEM := ""
	for _, key := range *data.Entities {
		fmt.Printf("KeyID: %s\n", *key.Id)
		keyID = *key.Id
		pubKeyPEM = fmt.Sprintf("-----BEGIN PUBLIC KEY-----\n%s\n-----END PUBLIC KEY-----", *key.KeydataSummary)
	}
	if keyID == "" || pubKeyPEM == "" {
		return "", "", fmt.Errorf("no keys found in response")
	}
	return keyID, pubKeyPEM, nil
}

func createMetaDataFile(conversationID, communicationID, recording, mediaType, recordingType string, audioChannels int, startTime string) (metaDataBytes []byte, err error) {
	data := Metadata{
		ConversationId:  conversationID,
		CommunicationId: communicationID,
		Recording:       recording,
		MediaType:       mediaType,
		RecordingType:   recordingType,
		AudioChannels:   audioChannels,
		StartTime:       startTime,
	}
	fileBytes, err := json.MarshalIndent(data, "", "    ")
	if err != nil {
		return nil, fmt.Errorf("Error encoding JSON:", err)
	}
	return fileBytes, nil
}

func createZipAndUpload(url string, headers *map[string]string, encryptedRecordingBytes, metaDataBytes []byte) error {
	var buf bytes.Buffer

	zipWriter := zip.NewWriter(&buf)

	recordingFile, err := zipWriter.Create("recording.opus.bin")
	if err != nil {
		return fmt.Errorf("failed to create recording file in zip: %w", err)
	}
	if _, err := recordingFile.Write(encryptedRecordingBytes); err != nil {
		return fmt.Errorf("failed to write recording bytes to zip: %w", err)
	}

	metadataFile, err := zipWriter.Create("metadata.json")
	if err != nil {
		return fmt.Errorf("failed to create metadata file in zip: %w", err)
	}
	if _, err := metadataFile.Write(metaDataBytes); err != nil {
		return fmt.Errorf("failed to write metadata bytes to zip: %w", err)
	}

	if err := zipWriter.Close(); err != nil {
		return fmt.Errorf("failed to close zip writer: %w", err)
	}

	req, err := http.NewRequest(http.MethodPut, url, &buf)
	if err != nil {
		return fmt.Errorf("failed to create http request: %w", err)
	}

	req.Header.Set("Content-Type", "application/zip")

	for key, value := range *headers {
		req.Header.Set(key, value)
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to execute upload request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("upload failed with status %d: %s", resp.StatusCode, string(bodyBytes))
	}
	return nil
}

func generateUUID() string {
	uuid := make([]byte, 16)
	_, err := rand.Read(uuid)
	if err != nil {
		panic(err)
	}
	// Set version to 4 (0100xxxx)
	uuid[6] = (uuid[6] & 0x0f) | 0x40
	// Set variant to 1 (10xxxxxx)
	uuid[8] = (uuid[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}
