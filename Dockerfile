# Build stage
FROM golang:1.24-alpine AS builder

WORKDIR /build

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o server ./cmd/server

# Runtime stage
FROM alpine:3.18

RUN apk --no-cache add ca-certificates

WORKDIR /app

# Copy the binary from builder
COPY --from=builder /build/server .

# Expose port
EXPOSE 8080 9090

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

# Environment variables
ENV PORT=8080 \
    REDIS_ADDR=redis:6379 \
    JWT_SECRET=change-me \
    JWT_ISSUER=janus-bridge \
    MAINFRAME_HOST=legacy.internal \
    MAINFRAME_PORT=20000

# Run the server
CMD ["./server", \
     "-port", "8080", \
     "-redis", "redis:6379", \
     "-db-host", "postgres", \
     "-db-port", "5432", \
     "-db-user", "postgres", \
     "-db-password", "postgres", \
     "-db-name", "janus_bridge", \
     "-jwt-secret", "asdfghjkl", \
     "-jwt-issuer", "janus-bridge", \
     "-mainframe-host", "legacy.internal", \
     "-mainframe-port", "20000"]
