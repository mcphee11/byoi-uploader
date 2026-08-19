package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/mypurecloud/platform-client-sdk-go/v195/platformclientv2"
)

func GenesysLogin() (config *platformclientv2.Configuration, agentID, sourceID, queueID, dirPath, programID, language string) {
	region := os.Getenv("region")
	if region == "" {
		fmt.Println("REGION not set")
		os.Exit(1)
	}
	clientID := os.Getenv("clientId")
	if clientID == "" {
		fmt.Println("clientId not set")
		os.Exit(1)
	}
	secret := os.Getenv("secret")
	if secret == "" {
		fmt.Println("secret not set")
		os.Exit(1)
	}

	agentIDr := os.Getenv("agentId")
	if agentIDr == "" {
		fmt.Println("agentId not set")
		os.Exit(1)
	}

	sourceIDr := os.Getenv("sourceId")
	if sourceIDr == "" {
		fmt.Println("sourceId not set")
		os.Exit(1)
	}

	queueIDr := os.Getenv("queueId")
	if queueIDr == "" {
		fmt.Println("queueId not set")
		os.Exit(1)
	}

	dirPathr := os.Getenv("dirPath")
	if dirPathr == "" {
		fmt.Println("dirPath not set")
		os.Exit(1)
	}

	// optional topicId for publishing messages to a Genesys Cloud topic
	programIDr := os.Getenv("programId")
	languager := ""
	if programIDr != "" {
		languager = os.Getenv("language")
		if languager == "" {
			fmt.Println("language not set")
			os.Exit(1)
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
