package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/mcphee11/byoi-uploader/cmd"
	"github.com/smallstep/pkcs7"

	"github.com/mypurecloud/platform-client-sdk-go/v195/platformclientv2"
)

func main() {
	fmt.Println(`
	8888888      888888                 8   8   8                   
	8  8  8 eeee 8    8 e   e eeee eeee 8   8   8 eeeee eeeee  eeee 
	8  8  8 8  8 8eeee8 8   8 8    8    8   8   8 8   8 8   8  8    
	8  8  8 8    8      8eee8 8eee 8eee 8   8   8 8eee8 8eee8e 8eee 
	8  8  8 8    8      8   8 8    8    8   8   8 8   8 8    8 8   
	8  8  8 8ee8 8      8   8 8eee 8eee 8eee8eee8 8   8 8    8 8eee 
																																 `)

	clearDB := flag.String("clearDB", "", "Clears out the state database and exits")
	version := flag.Bool("version", false, "Version of byoi-uploader CLI")

	flag.Parse()

	if *version {
		currentVersion := cmd.GetVersion()
		laterVersion, newerVersion, err := cmd.CheckForNewerVersion(currentVersion)
		if err != nil {
			fmt.Println(currentVersion + " (update check failed)\n")
		} else {
			if laterVersion {
				fmt.Printf("%s - Newer version: %s. Update with: go install github.com/mcphee11/byoi-uploader@latest\n", currentVersion, newerVersion)
			} else {
				fmt.Println(currentVersion + " (up to date)")
			}
		}
		os.Exit(0)
	}

	level := os.Getenv("logLevel")
	logLevel := slog.LevelInfo
	if level == "Debug" {
		logLevel = slog.LevelDebug
	}

	// setup logging with 5 MB file rotation limit
	rotator, err := cmd.NewRotator("logging.log", 5)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to start logger: %v\n", err)
		os.Exit(1)
	}
	defer rotator.Close()

	handler := slog.NewTextHandler(rotator, &slog.HandlerOptions{Level: logLevel})
	logger := slog.New(handler)
	slog.SetDefault(logger)

	// Handle graceful shutdown on interrupt signals
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Open / Create the bbolt State Database to allow for resuming uploads if the process is interrupted
	stateDB, err := cmd.InitDB("byoi_uploader_state.db")
	if err != nil {
		slog.Error("Failed_to_init_state_db", "error", err)
		fmt.Println("Failed to initialize state database:", err)
		os.Exit(1)
	}
	defer stateDB.Close()

	slog.Info("Application_started")
	fmt.Println("Application started")

	if *clearDB == "true" {
		slog.Warn("byoiDBClearing")
		fmt.Println("Clearing the byoiUploader DB")
		cmd.DeleteDatabaseContents(stateDB)
		slog.Warn("byoiDBCleared")
		fmt.Println("byoiUploader DB cleared")
		os.Exit(0)
	}

	config, agentID, sourceID, queueID, dirPath, programID, language := cmd.GenesysLogin()
	slog.Info("Logged_In_to_Genesys_Cloud")
	fmt.Println("Logged In to Genesys Cloud")
	if programID == "" {
		slog.Warn("No_programId_provided")
		fmt.Println("No programId provided, so interactions will not be transcribed")
	} else {
		slog.Info("programId_provided", "programId", programID, "language", language)
		fmt.Println("programId provided, so interactions will be transcribed")
	}

	// Only need to get the key once, can be reused for multiple encryptions until it expires
	keyID, pubKeyPEM, err := getKey(config)
	if err != nil {
		slog.Error("Error_getting_key: ", "error", err)
		fmt.Println("Error getting key")
		return
	}

	// Only need to generate a dummy certificate once, can be reused for multiple encryptions until it expires
	cert, err := generateDummyCertificate(keyID, pubKeyPEM)
	if err != nil {
		slog.Error("Error_generating_dummy_certificate: ", "error", err)
		fmt.Println("Error generating dummy certificate")
		return
	}

	// create shared http.Client to reduce load
	httpClient := &http.Client{
		Timeout: 90 * time.Second,
	}

	fmt.Print("Running... ")

	// Walk through the directory and process each .opus file
	err = filepath.WalkDir(dirPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			slog.Error("Error_accessing_path", "path", path, "error", err)
			return nil // Returning nil keeps the walk going; return err to stop completely
		}

		select {
		case <-ctx.Done():
			fmt.Println("\nStop signal received. Gracefully exiting...")
			slog.Warn("Stop_signal_received")
			return filepath.SkipAll // Stops walking remaining files
		default:
		}

		// Skip subdirectories
		if d.IsDir() {
			if path != dirPath {
				return filepath.SkipDir // Skips scanning inside subdirectories
			}
			return nil
		}

		fileName := d.Name()

		if strings.HasSuffix(strings.ToLower(fileName), ".opus") {
			if cmd.IsFileProcessed(stateDB, fileName) {
				slog.Debug("Skipping_already_processed_file", "fileName", fileName)
				fmt.Print(",")
				return nil
			}

			conversationID, err := steps(config, fileName, dirPath, agentID, sourceID, queueID, programID, language, cert, httpClient)
			if err != nil {
				slog.Error("Error_processing_file", "fileName", fileName, "conversationID", conversationID, "error", err)
				fmt.Printf("\nerror on conversationID: %s\n", conversationID)
			} else {
				if err := cmd.MarkFileProcessed(stateDB, fileName, conversationID); err != nil {
					slog.Error("Error_saving_checkpoint", "fileName", fileName, "error", err)
				}
				fmt.Print(".")
				slog.Info("success", "conversationId", conversationID)
			}
		}

		return nil
	})

	if err != nil {
		slog.Error("failed_during_directory_walk", "error", err)
		fmt.Println("Error walking directory:", err)
		os.Exit(1)
	}

	fmt.Println("\nCongratulations your upload has finished !!!")
}

func steps(config *platformclientv2.Configuration, fileName, dirPath, agentID, sourceID, queueID, programID, language string, cert *x509.Certificate, httpClient *http.Client) (conversationID string, err error) {
	conversationID, communicationID, startTimeString, err := cmd.CreateConversation(config, agentID, sourceID, queueID, fileName, dirPath)
	if err != nil {
		slog.Error("Error_creating_conversation: ", "error", err)
		return conversationID, err
	} else {
		slog.Debug("Conversation_created_successfully", "conversationId", conversationID)
	}

	encryptedRecordingBytes, err := encryptFile(cert, filepath.Join(dirPath, fileName))
	if err != nil {
		slog.Error("Error_encrypting_file: ", "error", err)
		return conversationID, err
	} else {
		slog.Debug("File_encrypted_successfully", "conversationId", conversationID)
	}

	metaDataBytes, metaDataErr := createMetaDataFile(conversationID, communicationID, fileName+".bin", "VOICE", "audio/opus", 2, startTimeString, programID, language)
	if metaDataErr != nil {
		slog.Error("Error_creating_metadata_file: ", "error", metaDataErr)
		return conversationID, err
	} else {
		slog.Debug("Metadata_file_created_successfully", "conversationId", conversationID)
	}

	url, headers, err := getUploadURL(config, fileName)
	if err != nil {
		slog.Error("Error_getting_upload_URL: ", "error", err)
		return conversationID, err
	} else {
		slog.Debug("Upload_URL_recieved", "conversationId", conversationID)
	}

	err = createZipAndUpload(httpClient, url, headers, encryptedRecordingBytes, metaDataBytes, fileName)
	if err != nil {
		slog.Error("Error_creating_zip_and_uploading: ", "error", err)
		return conversationID, err
	} else {
		slog.Debug("Zip_file_created_and_uploaded_successfully", "conversationId", conversationID)
	}
	return conversationID, err
}

func generateDummyCertificate(keyID, pubKeyPEM string) (*x509.Certificate, error) {
	cleanKeyID := strings.ReplaceAll(keyID, "-", "")
	serialHex := "00" + cleanKeyID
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

	// Added a longer validity period for the dummy certificate to ensure it doesn't expire during uploads over months or years.
	template := &x509.Certificate{
		SerialNumber:          serialNum,
		Subject:               pkix.Name{CommonName: "Genesys Recording"},
		NotBefore:             time.Now().AddDate(-10, 0, 0),
		NotAfter:              time.Now().AddDate(100, 0, 0),
		BasicConstraintsValid: true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &dummyPriv.PublicKey, dummyPriv)
	if err != nil {
		return nil, fmt.Errorf("failed to create dummy cert: %v", err)
	}

	cert, _ := x509.ParseCertificate(certDER)

	cert.PublicKey = genesysPubKey
	return cert, nil
}

func encryptFile(cert *x509.Certificate, inputFile string) (encryptedRecordingBytes []byte, err error) {
	content, err := os.ReadFile(inputFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %v", err)
	}

	pkcs7.ContentEncryptionAlgorithm = pkcs7.EncryptionAlgorithmAES256CBC

	encryptedData, err := pkcs7.Encrypt(content, []*x509.Certificate{cert})

	if err != nil {
		return nil, fmt.Errorf("error writing encrypted bytes: %v", err)
	} else {
		return encryptedData, nil
	}
}

func getUploadURL(config *platformclientv2.Configuration, fileName string) (url string, headers *map[string]string, err error) {
	apiInstance := platformclientv2.NewUploadsApiWithConfig(config)

	body := platformclientv2.Uploadurlrequest{
		FileName:             platformclientv2.String(fileName),
		ServerSideEncryption: platformclientv2.String("AES256"),
	}

	data, _, err := apiInstance.PostUploadsRecordings(body)
	if err != nil {
		return "", nil, fmt.Errorf("error calling PostUploadsRecordings: %v", err)
	} else {
		return *data.Url, data.Headers, nil
	}
}

func getKey(config *platformclientv2.Configuration) (key, pem string, err error) {
	apiInstance := platformclientv2.NewRecordingApiWithConfig(config)
	data, _, err := apiInstance.GetRecordingRecordingkeys(1, 1)
	if err != nil {
		return "", "", fmt.Errorf("error calling GetRecordingRecordingkeys: %v", err)
	}

	keyID := ""
	pubKeyPEM := ""
	for _, key := range *data.Entities {
		keyID = *key.Id
		pubKeyPEM = fmt.Sprintf("-----BEGIN PUBLIC KEY-----\n%s\n-----END PUBLIC KEY-----", *key.KeydataSummary)
	}
	if keyID == "" || pubKeyPEM == "" {
		return "", "", fmt.Errorf("no keys found in response")
	}
	return keyID, pubKeyPEM, nil
}

func createMetaDataFile(conversationID, communicationID, recording, mediaType, recordingType string, audioChannels int, startTime, programID, language string) (metaDataBytes []byte, err error) {
	var data cmd.Metadata

	if programID != "" {
		data = cmd.Metadata{
			ConversationID:  conversationID,
			CommunicationID: communicationID,
			Recording:       recording,
			MediaType:       mediaType,
			RecordingType:   recordingType,
			AudioChannels:   audioChannels,
			StartTime:       startTime,
			Events: []cmd.Events{
				{
					Timestamp: "PT0S",
					Dialect:   language,
					ProgramID: programID,
				},
			},
		}

	} else {
		data = cmd.Metadata{
			ConversationID:  conversationID,
			CommunicationID: communicationID,
			Recording:       recording,
			MediaType:       mediaType,
			RecordingType:   recordingType,
			AudioChannels:   audioChannels,
			StartTime:       startTime,
		}
	}
	fileBytes, err := json.MarshalIndent(data, "", "    ")
	if err != nil {
		return nil, fmt.Errorf("error encoding JSON: %v", err)
	}
	return fileBytes, nil
}

func createZipAndUpload(httpClient *http.Client, url string, headers *map[string]string, encryptedRecordingBytes, metaDataBytes []byte, fileName string) error {
	var buf bytes.Buffer

	zipWriter := zip.NewWriter(&buf)

	recordingFile, err := zipWriter.Create(fileName + ".bin")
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

	resp, err := httpClient.Do(req)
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
