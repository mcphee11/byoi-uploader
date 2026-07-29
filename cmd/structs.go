// Package cmd is used for functions
package cmd

type Metadata struct {
	ConversationID  string `json:"conversationId"`
	CommunicationID string `json:"communicationId"`
	Recording       string `json:"recording"`
	MediaType       string `json:"mediaType"`
	RecordingType   string `json:"recordingType"`
	AudioChannels   int    `json:"audioChannels"`
	StartTime       string `json:"startTime"`
}

type AppConfig struct {
	InteractionID string `xml:"interactionId"`
	StartTime     string `xml:"startTime"`
	EndTime       string `xml:"endTime"`
	Duration      int    `xml:"duration"`
	Ani           string `xml:"ani"`
	Dnis          string `xml:"dnis"`
	Type          string `xml:"type"`
	Direction     string `xml:"direction"`
}
