# byoi-uploader

To run this example you need to have [BYOI](https://developer.genesys.cloud/platform/integrations/byoi-integration-guide/) enabled in your Genesys Cloud ORG. The repo also assume that you have experience and a understanding of both Genesys Cloud APIs and GO.

## Step 1
You will need to create a `client credentials` OAuth in your Genesys Cloud ORG. This will need to include the permissions:

```
conversation:conversation:inject
conversation:communication:view
recording:encryptionKey:view
recording:recording:upload
```
If Topics are also required as part of the upload you will also need:
```
speechAndTextAnalytics:program:view
routing:transcriptionSettings:view
speechAndTextAnalytics:settings:view
routing:queue:view
```

Once created copy the `clientId` and `secret` and store them securely as you will need them later on.

## Step 2
You will need to create a `sourceId` to do this make a POST request to `/api/v2/presence/sources`. You can use the API Explorer to do this, I suggest using a name and description like the below:

```
name: BYOI
description: used for byoi uploads
type: user
```

To run the uploader you will need to pass in the following environment variables:

```
clientId=oauth_clientid
secret=oauth_secret
region=mypurecloud.com.au 
sourceId=userId_of_source 
agentId=userId_of_agent
dirPath=folder_location
```
##NOTE:
Optionally you can also add `logLevel=Debug` which will then set the logging.log file output to debug level the default level is `Info`. 

Also the logging by default is set to go into a file called `logging.log` in the dir where the GO program is ran. This is also configured so that if the logging.log file gets to 5Mb a `.1` gets added to the file name then for the next file `.2` etc this will allow for long running durations with LOTS of files without creating a log file that is to large.

Each time a conversation is uploaded a `.` will append to the terminal to show a "loading" style to ensure the users knows its not hung, Important Errors will also be shown in the terminal print out as well as a confirmation when all the files in the dir have been processed.

