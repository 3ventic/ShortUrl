# ShortUrl
For easy use with [ShareX](https://getsharex.com/)

## Installation

### Docker

- Create config.js using the sample
- Mount /data folder when running `3ventic/sharex-short-url:latest` for data persistence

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
