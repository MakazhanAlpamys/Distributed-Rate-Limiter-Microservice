.PHONY: all build run test test-unit test-integration benchmark lint clean docker docker-up docker-down proto help

# Variables
BINARY_NAME=rate-limiter
DOCKER_IMAGE=rate-limiter:latest
GO=go
GOFLAGS=-v

# Default target
all: build

# Build the application
build:
	$(GO) build $(GOFLAGS) -o bin/$(BINARY_NAME) ./cmd/server

# Run the application
run:
	$(GO) run ./cmd/server

# Run all tests
test:
	$(GO) test ./... -v

# Run unit tests only
test-unit:
	$(GO) test ./internal/... -v

# Run integration tests
test-integration:
	$(GO) test ./tests/integration/... -v

# Run tests with coverage
test-coverage:
	$(GO) test ./... -coverprofile=coverage.out
	$(GO) tool cover -html=coverage.out -o coverage.html

# Run benchmarks
benchmark:
	$(GO) test ./benchmarks/... -bench=. -benchmem

# Lint the code
lint:
	golangci-lint run

# Clean build artifacts
clean:
	rm -rf bin/
	rm -f coverage.out coverage.html

# Build Docker image
docker:
	docker build -t $(DOCKER_IMAGE) .

# Start all services with Docker Compose
docker-up:
	docker-compose up -d

# Stop all services
docker-down:
	docker-compose down

# View logs
docker-logs:
	docker-compose logs -f rate-limiter

# Generate protobuf code (requires protoc)
proto:
	protoc --go_out=. --go-grpc_out=. api/proto/ratelimiter/v1/ratelimiter.proto

# Download dependencies
deps:
	$(GO) mod download
	$(GO) mod tidy

# Format code
fmt:
	$(GO) fmt ./...

# Vet code
vet:
	$(GO) vet ./...

# Help
help:
	@echo "Available targets:"
	@echo "  build           - Build the application"
	@echo "  run             - Run the application locally"
	@echo "  test            - Run all tests"
	@echo "  test-unit       - Run unit tests only"
	@echo "  test-integration- Run integration tests"
	@echo "  test-coverage   - Run tests with coverage report"
	@echo "  benchmark       - Run benchmarks"
	@echo "  lint            - Lint the code"
	@echo "  clean           - Clean build artifacts"
	@echo "  docker          - Build Docker image"
	@echo "  docker-up       - Start services with Docker Compose"
	@echo "  docker-down     - Stop Docker Compose services"
	@echo "  docker-logs     - View Docker logs"
	@echo "  proto           - Generate protobuf code"
	@echo "  deps            - Download dependencies"
	@echo "  fmt             - Format code"
	@echo "  vet             - Vet code"
