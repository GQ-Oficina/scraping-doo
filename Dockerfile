FROM golang:1.23-alpine AS builder

WORKDIR /app
RUN apk add --no-cache ca-certificates git

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /scrappy-api ./cmd/api

FROM alpine:3.21

RUN apk add --no-cache \
    ca-certificates \
    tzdata \
    chromium \
    nss \
    freetype \
    harfbuzz \
    ttf-freefont

RUN adduser -D -u 10001 scrappy \
    && mkdir -p /app/log \
    && chown -R scrappy:scrappy /app

WORKDIR /app

ARG PORT=5001

ENV PORT=${PORT} \
    ROD_BROWSER_BIN=/usr/bin/chromium-browser

COPY --from=builder /scrappy-api /usr/local/bin/scrappy-api

USER scrappy

EXPOSE ${PORT}

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD sh -c 'wget -qO- "http://127.0.0.1:${PORT:-5001}/healthz" >/dev/null || exit 1'

ENTRYPOINT ["scrappy-api"]
