// Package cmd is used for functions
package cmd

type Metadata struct {
	ConversationID  string   `json:"conversationId"`
	CommunicationID string   `json:"communicationId"`
	Recording       string   `json:"recording"`
	MediaType       string   `json:"mediaType"`
	RecordingType   string   `json:"recordingType"`
	AudioChannels   int      `json:"audioChannels"`
	StartTime       string   `json:"startTime"`
	Events          []Events `json:"events,omitempty"`
}

type Events struct {
	Timestamp string `json:"timestamp"`
	Dialect   string `json:"dialect"`
	ProgramID string `json:"programId"`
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
