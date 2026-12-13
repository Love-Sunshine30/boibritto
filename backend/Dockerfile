# syntax=docker/dockerfile:1

# Stage 1: build
FROM golang:1.26-alpine AS builder
WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .
# Migrations are embedded in the binary (go:embed), so nothing else is needed at runtime.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/boibritto-api ./cmd/api

# Stage 2: run
FROM alpine:3.20
# ca-certificates: TLS to Firebase/FCM. tzdata: correct timestamps.
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S app && adduser -S -G app app

WORKDIR /app
COPY --from=builder /out/boibritto-api .
COPY web/admin ./web/admin

USER app
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${PORT:-8080}/healthz" >/dev/null || exit 1

ENTRYPOINT ["./boibritto-api"]