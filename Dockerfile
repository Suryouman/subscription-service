# ---- build stage ----
FROM golang:1.22-alpine AS builder

WORKDIR /build

# Cache dependencies separately from the source for faster rebuilds.
COPY go.mod go.sum ./
RUN go mod download

# Build a static binary (the OpenAPI spec is embedded via go:embed).
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
    -o /out/subscriptions ./cmd/subscriptions

# ---- runtime stage ----
FROM alpine:3.20

RUN apk add --no-cache ca-certificates \
    && adduser -D -u 10001 appuser

WORKDIR /app
COPY --from=builder /out/subscriptions ./subscriptions

USER appuser
EXPOSE 8080

ENTRYPOINT ["/app/subscriptions"]
