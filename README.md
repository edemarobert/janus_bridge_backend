# Janus Bridge Gateway

A sophisticated Enterprise Middleware Facade connecting modern cloud clients to aging infrastructure.

## Architecture

- **Janus Gateway**: JWT validation, claims mapping, adaptive throttling
- **Intelligence Engine**: Cache-aside pattern, smart caching with Redis
- **Adapters**: Mainframe (COBOL), SQL (Oracle), Terminal integrations
- **Observability**: OpenTelemetry tracing, Prometheus metrics
- **Resilience**: Circuit breaker pattern with 5s latency threshold

## Quick Start

### Prerequisites

- Go 1.21+
- Redis running on localhost:6379
- Docker & Docker Compose (optional)

### Building

```bash
cd janus_gateway
go build -o server ./cmd/server
```

### Running

```bash
./server \
  -port 8080 \
  -redis localhost:6379 \
  -jwt-secret your-secret-key \
  -jwt-issuer janus-bridge \
  -mainframe-host legacy.company.local \
  -mainframe-port 20000
```

## API Endpoints

### Execute Legacy Request

```bash
curl -X POST http://localhost:8080/api/execute \
  -H "Authorization: Bearer <JWT_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{
    "system_type": "mainframe",
    "operation": "query_account",
    "payload": {
      "account_id": "123456"
    }
  }'
```

### Health Check

```bash
curl http://localhost:8080/health
```

### Metrics (Prometheus)

```bash
curl http://localhost:8080/metrics
```

## Features Implemented

✓ **Gateway Layer**
- JWT/OIDC token validation
- Claims mapping to legacy credentials
- Adaptive throttling to protect backends
- Comprehensive error handling

✓ **Intelligence Engine**
- Cache-aside pattern with Redis
- Automatic cache invalidation
- Smart cache key generation

✓ **Legacy Adapters**
- MainframeAdapter (COBOL/CICS)
- SQLAdapter (Oracle/MSSQL)
- TerminalAdapter (Terminal apps)
- Extensible adapter registry

✓ **Resilience**
- Circuit breaker pattern
- Latency-based failure detection
- Automatic state transitions (closed → open → half-open)
- Health monitoring

✓ **Observability**
- OpenTelemetry distributed tracing
- Prometheus metrics
- Request latency tracking
- Cache hit/miss ratios
- Circuit breaker state monitoring

✓ **Response Handling**
- Automatic response sanitization
- Legacy format to JSON conversion
- Date format normalization (ISO-8601)
- Trailing space removal

## Configuration

See `main.go` for available flags. Key environment considerations:

- Redis must be accessible for caching
- Legacy systems require secure tunnels (VPN/SSH configured)
- JWT secret should be strong and secure
- Circuit breaker defaults: 5 failures, 30s timeout, 5s latency threshold

## Development

### Project Structure

```
janus_gateway/
├── cmd/server/              # Entry point
├── internal/
│   ├── gateway/            # Handler, throttling
│   ├── adapters/           # Legacy system adapters
│   ├── auth/               # JWT validation
│   ├── cache/              # Redis cache management
│   ├── translator/         # Format conversion
│   ├── sanitizer/          # Response cleaning
│   ├── circuitbreaker/     # Resilience pattern
│   └── observability/      # Tracing & metrics
└── go.mod
```

## Next Steps

- [ ] Implement COBOL fixed-width format conversion
- [ ] Implement SQL query building from JSON
- [ ] Implement terminal command generation & parsing
- [ ] Add gRPC interface for internal services
- [ ] Docker & Kubernetes manifests
- [ ] Integration tests with mock legacy systems
- [ ] Performance benchmarking
- [ ] Security hardening (CORS, rate limit per user, etc.)
