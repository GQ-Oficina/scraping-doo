FROM golang:1.23-alpine AS builder

WORKDIR /app
RUN apk add --no-cache ca-certificates git

COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal

RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o /scrappy-api ./cmd/api

FROM alpine:3.21
RUN apk add --no-cache \
    ca-certificates \
    chromium \
    nss \
    freetype \
    harfbuzz \
    ttf-freefont
WORKDIR /app

ENV ROD_BROWSER_BIN=/usr/bin/chromium-browser

COPY --from=builder /scrappy-api /usr/local/bin/scrappy-api

EXPOSE 8080
ENTRYPOINT ["scrappy-api"]
