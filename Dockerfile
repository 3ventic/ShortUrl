FROM golang:1.27-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY main.go ./
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o shorturl .

FROM alpine:latest

WORKDIR /app

COPY --from=builder /app/shorturl .
COPY LICENSE .

ENV DATA_PATH="/data/"

EXPOSE 8000

CMD ["./shorturl"]