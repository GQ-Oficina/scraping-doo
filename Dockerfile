FROM golang:1.23-alpine AS builder

WORKDIR /app
RUN apk add --no-cache ca-certificates git

COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal

RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o /scrappy-api ./cmd/api

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
WORKDIR /app

COPY --from=builder /scrappy-api /usr/local/bin/scrappy-api

EXPOSE 8080
ENTRYPOINT ["scrappy-api"]
