# ── Build stage ───────────────────────────────────────────────
FROM docker.io/golang:1.24-alpine AS builder

ARG VERSION=dev

RUN apk add --no-cache git

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w -X main.Version=${VERSION}" \
    -o /app/kustainer-ui ./cmd/server

# ── Runtime stage ─────────────────────────────────────────────
FROM docker.io/alpine:3.20

RUN apk add --no-cache ca-certificates curl su-exec

# Non-root user — the entrypoint drops to this user after fixing permissions.
RUN addgroup -g 1000 -S kustainer && adduser -u 1000 -S kustainer -G kustainer

WORKDIR /app

# Single binary — web assets are embedded via go:embed
COPY --from=builder /app/kustainer-ui .
COPY entrypoint.sh .

# State directory — mount a volume here for persistence
RUN mkdir -p /data/state && chown kustainer:kustainer /data/state
VOLUME /data/state

ENV PORT=3000
ENV KUSTO_URL=http://kustainer:8080
ENV STATE_DIR=/data/state

EXPOSE 3000

HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=3 \
    CMD curl -sf http://localhost:3000/api/health || exit 1

ENTRYPOINT ["./entrypoint.sh"]
