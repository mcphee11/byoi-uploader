package cmd

import (
	"crypto/rand"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mypurecloud/platform-client-sdk-go/v180/platformclientv2"
)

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

func Default[T comparable](val, def T) T {
	var zero T
	if val == zero {
		return def
	}
	return val
}

func CreateConversation(config *platformclientv2.Configuration, agentID, sourceID, queueID, fileName, dirPath string) (conID, communicationID, t string, err error) {
	xmlFile := filepath.Join(dirPath, strings.TrimSuffix(fileName, filepath.Ext(fileName))+".xml")

	// read xml metadata file
	xmlData, err := os.ReadFile(xmlFile)
	if err != nil {
		fmt.Printf("Error reading file: %v\n", err)
		return "", "", "", err
	}

	var xmlMeta AppConfig
	if err = xml.Unmarshal(xmlData, &xmlMeta); err != nil {
		fmt.Printf("Error unmarshaling XML: %v\n", err)
		return "", "", "", err
	}

	// set defaults in case they are not found in the xml
	xmlMeta.Ani = Default(xmlMeta.Ani, "+61400000000")
	xmlMeta.Dnis = Default(xmlMeta.Dnis, "+61900000000")
	xmlMeta.StartTime = Default(xmlMeta.StartTime, "2024-06-15T10:00:00Z")
	xmlMeta.EndTime = Default(xmlMeta.EndTime, "2024-06-15T10:04:45Z")
	xmlMeta.Duration = Default(xmlMeta.Duration, 285)
	xmlMeta.Direction = Default(xmlMeta.Direction, "inbound")

	apiInstance := platformclientv2.NewEventsApiWithConfig(config)
	ani := "tel:" + xmlMeta.Ani
	dnis := "tel:" + xmlMeta.Dnis
	externalID := strings.Split(xmlMeta.StartTime, "T")[0]
	conversationID := generateUUID()
	customerCommunicationID := generateUUID()
	agentCommunicationID := generateUUID()

	now := time.Now().UTC()
	now = now.Add(-24 * time.Hour) // set the base time to 24 hours ago to ensure all events are in the past
	now5 := now.Add(500 * time.Millisecond)
	now10 := now.Add(1 * time.Second)
	now20 := now.Add(2 * time.Second)
	now60 := now.Add((time.Duration(xmlMeta.Duration) - 3) * time.Second)

	// inbound voice call to agent
	var body platformclientv2.Batchconversationeventrequest
	if xmlMeta.Direction != "inbound" {
		body = bodyOutbound(conversationID, externalID, sourceID, queueID, customerCommunicationID, agentID, agentCommunicationID, ani, dnis, xmlMeta, now, now10, now20, now60)
	} else {
		body = bodyInbound(conversationID, externalID, sourceID, queueID, customerCommunicationID, agentID, agentCommunicationID, ani, dnis, xmlMeta, now, now5, now10, now20, now60)
	}

	_, _, err = apiInstance.PostEventsConversations(body)
	if err != nil {
		return "", "", "", err
	} else {
		return conversationID, customerCommunicationID, now.Format(time.RFC3339), nil
	}
}

func bodyInbound(conversationID, externalID, sourceID, queueID, customerCommunicationID, agentID, agentCommunicationID, ani, dnis string, xmlMeta AppConfig, now, now5, now10, now20, now60 time.Time) platformclientv2.Batchconversationeventrequest {
	acdCommunicationID := generateUUID()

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
						"InteractionId": xmlMeta.InteractionID,
						"startTime":     xmlMeta.StartTime,
						"endTime":       xmlMeta.EndTime,
					},
				},
				SourceConfiguration: &platformclientv2.Sourceconfiguration{
					SourceId:      platformclientv2.String(sourceID),
					InteractionId: platformclientv2.String(conversationID),
					TagId:         platformclientv2.String(externalID),
				},
				EventId: platformclientv2.String(generateUUID()),
			},
		},
		RoutingEstablishedEvents: &[]platformclientv2.Routingestablishedevent{
			{
				ConversationId:  platformclientv2.String(conversationID),
				CommunicationId: platformclientv2.String(acdCommunicationID),
				EventDateTime:   &now5,
				QueueId:         platformclientv2.String(queueID),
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
					SourceId:      platformclientv2.String(sourceID),
					InteractionId: platformclientv2.String(conversationID),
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
					InvitedBy: platformclientv2.String(acdCommunicationID),
				},
				SourceConfiguration: &platformclientv2.Sourceconfiguration{
					SourceId:      platformclientv2.String(sourceID),
					InteractionId: platformclientv2.String(conversationID),
					TagId:         platformclientv2.String(externalID),
				},
				EventId: platformclientv2.String(generateUUID()),
			},
		},
		CommunicationAnsweredEvents: &[]platformclientv2.Communicationansweredevent{
			{
				ConversationId:  platformclientv2.String(conversationID),
				CommunicationId: platformclientv2.String(acdCommunicationID),
				EventDateTime:   &now5,
				EventId:         platformclientv2.String(generateUUID()),
			},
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
				CommunicationId: platformclientv2.String(acdCommunicationID),
				EventDateTime:   &now20,
				DisconnectType:  platformclientv2.String("Self"),
				EventId:         platformclientv2.String(generateUUID()),
			},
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
	return body
}

func bodyOutbound(conversationID, externalID, sourceID, queueID, customerCommunicationID, agentID, agentCommunicationID, ani, dnis string, xmlMeta AppConfig, now, now10, now20, now60 time.Time) platformclientv2.Batchconversationeventrequest {
	body := platformclientv2.Batchconversationeventrequest{
		UserEstablishedEvents: &[]platformclientv2.Userestablishedevent{
			{
				ConversationId:  platformclientv2.String(conversationID),
				CommunicationId: platformclientv2.String(agentCommunicationID),
				PhoneNumber:     platformclientv2.String(ani),
				Ani:             platformclientv2.String(ani),
				Dnis:            platformclientv2.String(dnis),
				EventDateTime:   &now,
				UserId:          platformclientv2.String(agentID),
				InitialConfiguration: &platformclientv2.Initialconfiguration{
					AudioState: &platformclientv2.Audiostate{
						CanHear:  platformclientv2.Bool(true),
						CanSpeak: platformclientv2.Bool(true),
					},
					Alerting: platformclientv2.Bool(true),
					Inbound:  platformclientv2.Bool(false),
					//					InvitedBy: platformclientv2.String(customerCommunicationID),
				},
				SourceConfiguration: &platformclientv2.Sourceconfiguration{
					SourceId:      platformclientv2.String(sourceID),
					InteractionId: platformclientv2.String(conversationID),
					TagId:         platformclientv2.String(externalID),
				},
				QueueId: platformclientv2.String(queueID),
				EventId: platformclientv2.String(generateUUID()),
			},
		},
		ExternalEstablishedEvents: &[]platformclientv2.Externalestablishedevent{
			{
				ConversationId:  platformclientv2.String(conversationID),
				CommunicationId: platformclientv2.String(customerCommunicationID),
				EventDateTime:   &now10,
				Ani:             platformclientv2.String(ani),
				Dnis:            platformclientv2.String(dnis),
				InitialConfiguration: &platformclientv2.Initialconfiguration{
					AudioState: &platformclientv2.Audiostate{
						CanHear:  platformclientv2.Bool(true),
						CanSpeak: platformclientv2.Bool(true),
					},
					Alerting:  platformclientv2.Bool(true),
					Inbound:   platformclientv2.Bool(false),
					InvitedBy: platformclientv2.String(agentCommunicationID),
					AdditionalInfo: &map[string]string{
						"InteractionId": xmlMeta.InteractionID,
						"startTime":     xmlMeta.StartTime,
						"endTime":       xmlMeta.EndTime,
					},
				},
				SourceConfiguration: &platformclientv2.Sourceconfiguration{
					SourceId:      platformclientv2.String(sourceID),
					InteractionId: platformclientv2.String(conversationID),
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
	return body
}
