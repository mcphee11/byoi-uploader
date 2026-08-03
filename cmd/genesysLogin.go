package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/mypurecloud/platform-client-sdk-go/v180/platformclientv2"
)

func GenesysLogin() (config *platformclientv2.Configuration, agentID, sourceID, queueID, dirPath, programID, language string) {
	region := os.Getenv("region")
	if region == "" {
		panic("REGION not set")
	}
	clientID := os.Getenv("clientId")
	if clientID == "" {
		panic("clientId not set")
	}
	secret := os.Getenv("secret")
	if secret == "" {
		panic("secret not set")
	}

	agentIDr := os.Getenv("agentId")
	if agentIDr == "" {
		panic("agentId not set")
	}

	sourceIDr := os.Getenv("sourceId")
	if sourceIDr == "" {
		panic("sourceId not set")
	}

	queueIDr := os.Getenv("queueId")
	if queueIDr == "" {
		panic("queueId not set")
	}

	dirPathr := os.Getenv("dirPath")
	if dirPathr == "" {
		panic("dirPath not set")
	}

	// optional topicId for publishing messages to a Genesys Cloud topic
	programIDr := os.Getenv("programId")
	languager := ""
	if programIDr != "" {
		languager = os.Getenv("language")
		if languager == "" {
			panic("language not set")
		}
	}

	configr := platformclientv2.GetDefaultConfiguration()
	configr.BasePath = "https://api." + region
	configr.RetryConfiguration = &platformclientv2.RetryConfiguration{
		RetryWaitMin: 5 * time.Second,
		RetryWaitMax: 60 * time.Second,
		RetryMax:     5,
	}
	configr.AutomaticTokenRefresh = true
	err := configr.AuthorizeClientCredentials(clientID, secret)
	if err != nil {
		fmt.Printf("logging in error: %v", err)
		panic("failed login")
	}

	return configr, agentIDr, sourceIDr, queueIDr, dirPathr, programIDr, languager
}
