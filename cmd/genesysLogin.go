package cmd

import (
	"fmt"
	"os"

	"github.com/mypurecloud/platform-client-sdk-go/v180/platformclientv2"
)

func GenesysLogin() (config *platformclientv2.Configuration, agentID, sourceID, dirPath string) {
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

	dirPathr := os.Getenv("dirPath")
	if dirPathr == "" {
		panic("dirPath not set")
	}

	configr := platformclientv2.GetDefaultConfiguration()
	configr.BasePath = "https://api." + region
	err := configr.AuthorizeClientCredentials(clientID, secret)
	if err != nil {
		fmt.Printf("logging in error: %v", err)
		panic("failed login")
	}

	return configr, agentIDr, sourceIDr, dirPathr
}
