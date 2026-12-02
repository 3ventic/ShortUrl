# ShortUrl
For easy use with [ShareX](https://getsharex.com/)

## Installation

### Docker

Available on docker hub as [3ventic/sharex-short-url](https://hub.docker.com/r/3ventic/sharex-short-url). See [docker-compose.example.yml](docker-compose.example.yml) for an example setup.

### System

- Clone repo
- `go build -o shorturl`
- `env SECRET="super secret passphrase" DATA_PATH=/path/to/data BASE_URL=https://link.example.com PORT=8000 ./shorturl`

## ShareX example

Edit & import (in whatever order) to ShareX custom uploaders after installing.

```
{
  "Name": "LABEL FOR MENUS",
  "RequestType": "GET",
  "RequestURL": "https://link.example.com/new",
  "FileFormName": "",
  "Arguments": {
    "secret": "super secret passphrase from env",
    "target": "$input$"
  },
  "Headers": {},
  "ResponseType": "Text",
  "RegexList": [],
  "URL": "$json:short$",
  "ThumbnailURL": "",
  "DeletionURL": ""
}
```

## Fish shell

See [shorten.fish](shorten.fish).
