# Distributed Rate Limiter Microservice

A production-ready distributed rate limiter microservice written in Go, featuring multiple rate limiting algorithms, Redis-backed distributed state, and both HTTP REST and gRPC APIs.

## Features

- **Multiple Rate Limiting Algorithms**
  - **Token Bucket**: Smooth rate limiting with burst capacity
  - **Sliding Window**: Precise request counting with rolling windows
  - **Fixed Window**: Simple time-based windowing

- **Distributed Architecture**
  - Redis-backed state management for horizontal scaling
  - Atomic operations using Lua scripts
  - Thread-safe concurrent access

- **Dual API Support**
  - HTTP REST API with JSON
  - gRPC for high-performance inter-service communication

- **Production Ready**
  - Prometheus metrics integration
  - Health check endpoints
  - Graceful shutdown
  - Structured logging with Zap
  - Docker & Docker Compose support

## Quick Start

### Prerequisites

- Go 1.21+
- Docker & Docker Compose
- Redis (or use the provided Docker setup)

### Running with Docker Compose

```bash
# Clone the repository
cd rate-limiter

# Start all services (rate-limiter, Redis, Prometheus, Grafana)
docker-compose up -d

# View logs
docker-compose logs -f rate-limiter
```

### Running Locally

```bash
# Start Redis
docker run -d --name redis -p 6379:6379 redis:7-alpine

# Build and run
go build -o rate-limiter ./cmd/server
./rate-limiter

# Or run directly
go run ./cmd/server
```

## Configuration

Configuration is via environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `HTTP_PORT` | `8080` | HTTP server port |
| `GRPC_PORT` | `9090` | gRPC server port |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `REDIS_PASSWORD` | `` | Redis password |
| `REDIS_DB` | `0` | Redis database number |
| `DEFAULT_LIMIT` | `100` | Default request limit |
| `DEFAULT_WINDOW` | `1m` | Default time window |
| `DEFAULT_BURST` | `10` | Default burst size (token bucket) |
| `DEFAULT_REFILL` | `10.0` | Default refill rate (tokens/sec) |
| `ALGORITHM` | `token_bucket` | Default algorithm |
| `LOG_LEVEL` | `info` | Log level (debug, info, warn, error) |
| `METRICS_ENABLED` | `true` | Enable Prometheus metrics |
| `METRICS_PORT` | `2112` | Prometheus metrics port |
| `SHUTDOWN_TIMEOUT` | `30s` | Graceful shutdown timeout |

## API Reference

### HTTP REST API

#### Check Rate Limit

Check if a request is allowed for a given key.

```http
POST /api/v1/check
Content-Type: application/json

{
  "key": "user:123",
  "user_id": "123",
  "ip": "192.168.1.1",
  "limit": 100,
  "window": "1m",
  "burst": 10,
  "algorithm": "token_bucket"
}
```

**Response (200 OK / 429 Too Many Requests):**

```json
{
  "allowed": true,
  "remaining": 99,
  "limit": 100,
  "reset_at": 1705592400,
  "retry_after": 0,
  "key": "user:123",
  "algorithm": "token_bucket"
}
```

**Response Headers:**
- `X-RateLimit-Limit`: Total request limit
- `X-RateLimit-Remaining`: Remaining requests
- `X-RateLimit-Reset`: Unix timestamp when limit resets
- `Retry-After`: Seconds until retry (if rate limited)

#### Get Status

Get current rate limit status for a key.

```http
GET /api/v1/status/:key?algorithm=token_bucket
```

**Response:**

```json
{
  "key": "user:123",
  "algorithm": "token_bucket",
  "limit": 100,
  "remaining": 95,
  "used": 5,
  "reset_at": 1705592400
}
```

#### Reset Rate Limit

Reset the rate limit counter for a key.

```http
POST /api/v1/reset/:key?algorithm=token_bucket
```

**Response:**

```json
{
  "message": "rate limit reset successfully",
  "key": "user:123"
}
```

#### List Algorithms

Get available rate limiting algorithms.

```http
GET /api/v1/algorithms
```

**Response:**

```json
{
  "algorithms": ["token_bucket", "sliding_window", "fixed_window"]
}
```

#### Health Check

```http
GET /health
```

```http
GET /ready
```

### gRPC API

The gRPC service is available on port 9090 by default.

```protobuf
service RateLimiterService {
  rpc Check(CheckRequest) returns (CheckResponse);
  rpc GetStatus(GetStatusRequest) returns (GetStatusResponse);
  rpc Reset(ResetRequest) returns (ResetResponse);
  rpc ListAlgorithms(ListAlgorithmsRequest) returns (ListAlgorithmsResponse);
}
```

See [api/proto/ratelimiter/v1/ratelimiter.proto](api/proto/ratelimiter/v1/ratelimiter.proto) for the complete protobuf definition.

## Rate Limiting Algorithms

### Token Bucket

The token bucket algorithm allows bursty traffic while maintaining a long-term average rate.

- Tokens are added to a bucket at a constant rate (`refill_rate`)
- Each request consumes one token
- Requests are denied when the bucket is empty
- Bucket has a maximum capacity (`burst`)

**Best for:** APIs that need to handle traffic bursts while maintaining overall rate limits.

### Sliding Window

The sliding window algorithm counts requests in a rolling time window.

- Maintains timestamps of recent requests
- Counts requests within the window
- More accurate than fixed window but uses more memory

**Best for:** Precise rate limiting where burst handling is less important.

### Fixed Window

The fixed window algorithm divides time into fixed intervals.

- Simple counter per time window
- Counter resets when window expires
- Efficient but can allow double the rate at window boundaries

**Best for:** Simple use cases where occasional bursts at window boundaries are acceptable.

## Algorithm Comparison

| Feature | Token Bucket | Sliding Window | Fixed Window |
|---------|--------------|----------------|--------------|
| Burst Handling | Excellent | Poor | Moderate |
| Memory Usage | Low | High | Low |
| Precision | Good | Excellent | Moderate |
| Complexity | Medium | High | Low |
| Edge Case Handling | Good | Excellent | Poor |

## Examples

### HTTP Client Example

```bash
cd examples/http_client
go run main.go
```

### gRPC Client Example

```bash
cd examples/grpc_client
go run main.go
```

### cURL Examples

```bash
# Check rate limit
curl -X POST http://localhost:8080/api/v1/check \
  -H "Content-Type: application/json" \
  -d '{"key": "user:123", "limit": 10}'

# Get status
curl http://localhost:8080/api/v1/status/user:123

# Reset
curl -X POST http://localhost:8080/api/v1/reset/user:123

# Health check
curl http://localhost:8080/health
```

## Testing

### Unit Tests

```bash
go test ./internal/... -v
```

### Integration Tests

Integration tests use testcontainers to spin up Redis:

```bash
go test ./tests/integration/... -v
```

### Run All Tests

```bash
go test ./... -v
```

### Test Coverage

```bash
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out
```

## Benchmarks

Run benchmarks to compare algorithm performance:

```bash
go test ./benchmarks/... -bench=. -benchmem
```

Sample output:
```
BenchmarkTokenBucket-8          500000      2345 ns/op     256 B/op     5 allocs/op
BenchmarkSlidingWindow-8        300000      4123 ns/op     512 B/op     8 allocs/op
BenchmarkFixedWindow-8          600000      1987 ns/op     192 B/op     4 allocs/op
```

## Monitoring

### Prometheus Metrics

Metrics are exposed at `http://localhost:2112/metrics`:

- `rate_limiter_requests_total{algorithm}` - Total requests
- `rate_limiter_requests_allowed_total{algorithm}` - Allowed requests
- `rate_limiter_requests_denied_total{algorithm}` - Denied requests
- `rate_limiter_request_duration_seconds{algorithm}` - Request latency histogram
- `rate_limiter_errors_total{algorithm}` - Error count

### Grafana Dashboard

Access Grafana at `http://localhost:3000` (admin/admin) and add Prometheus as a data source pointing to `http://prometheus:9090`.

## Project Structure

```
rate-limiter/
├── api/
│   └── proto/                  # Protocol buffer definitions
├── benchmarks/                 # Performance benchmarks
├── cmd/
│   └── server/                 # Application entry point
├── examples/
│   ├── http_client/           # HTTP client example
│   └── grpc_client/           # gRPC client example
├── internal/
│   ├── algorithm/             # Rate limiting algorithms
│   ├── config/                # Configuration
│   ├── handler/
│   │   ├── grpc/             # gRPC handlers
│   │   └── http/             # HTTP handlers
│   ├── metrics/               # Prometheus metrics
│   ├── repository/            # Redis repository
│   └── service/               # Business logic
├── pkg/
│   └── models/                # Shared models
├── tests/
│   └── integration/           # Integration tests
├── Dockerfile
├── docker-compose.yml
├── prometheus.yml
├── go.mod
└── README.md
```

## Production Deployment

### Kubernetes

For Kubernetes deployment, consider:

1. Use a Redis cluster or Redis Sentinel for high availability
2. Deploy multiple rate limiter replicas behind a load balancer
3. Configure appropriate resource limits
4. Set up horizontal pod autoscaling based on request rate
5. Use network policies to restrict Redis access

### Best Practices

1. **Key Design**: Use meaningful, hierarchical keys (e.g., `user:{id}`, `ip:{address}`, `api:{endpoint}:{user}`)

2. **Rate Limit Strategy**: 
   - Use per-user limits for authenticated users
   - Use per-IP limits for unauthenticated traffic
   - Consider different limits for different API tiers

3. **Monitoring**: Set up alerts for high denial rates and latency spikes

4. **Graceful Degradation**: Have fallback behavior when Redis is unavailable

## License

MIT License

## Contributing

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request
