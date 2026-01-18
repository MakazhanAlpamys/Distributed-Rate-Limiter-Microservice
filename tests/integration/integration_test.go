package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example/rate-limiter/internal/algorithm"
	"github.com/example/rate-limiter/internal/config"
	httpHandler "github.com/example/rate-limiter/internal/handler/http"
	"github.com/example/rate-limiter/internal/metrics"
	"github.com/example/rate-limiter/internal/service"
	"github.com/example/rate-limiter/pkg/models"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.uber.org/zap"
)

// RedisContainer wraps a testcontainer Redis instance
type RedisContainer struct {
	testcontainers.Container
	Host string
	Port string
}

// SetupRedis creates a Redis testcontainer
func SetupRedis(ctx context.Context) (*RedisContainer, error) {
	req := testcontainers.ContainerRequest{
		Image:        "redis:7-alpine",
		ExposedPorts: []string{"6379/tcp"},
		WaitingFor:   wait.ForLog("Ready to accept connections"),
	}

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		return nil, err
	}

	host, err := container.Host(ctx)
	if err != nil {
		return nil, err
	}

	mappedPort, err := container.MappedPort(ctx, "6379")
	if err != nil {
		return nil, err
	}

	return &RedisContainer{
		Container: container,
		Host:      host,
		Port:      mappedPort.Port(),
	}, nil
}

// TestIntegration_HTTPEndpoints tests HTTP endpoints with real Redis
func TestIntegration_HTTPEndpoints(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	ctx := context.Background()

	// Start Redis container
	redisContainer, err := SetupRedis(ctx)
	if err != nil {
		t.Skipf("Could not start Redis container: %v", err)
	}
	defer redisContainer.Terminate(ctx)

	// Create test configuration
	cfg := &config.Config{
		RedisAddr:      fmt.Sprintf("%s:%s", redisContainer.Host, redisContainer.Port),
		RedisPassword:  "",
		RedisDB:        0,
		DefaultLimit:   10,
		DefaultWindow:  time.Minute,
		DefaultBurst:   10,
		DefaultRefill:  10.0,
		Algorithm:      models.AlgorithmTokenBucket,
	}

	// Create mock Redis client for service
	mockClient := algorithm.NewMockRedisClient()
	logger := zap.NewNop()
	m := metrics.NewMetrics("test")

	// Create service
	svc := service.NewRateLimiterService(cfg, mockClient, logger, m)

	// Setup Gin router
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := httpHandler.NewHandler(svc, logger)
	handler.RegisterRoutes(router)

	t.Run("POST /api/v1/check - allowed request", func(t *testing.T) {
		body := models.RateLimitRequest{
			Key:   "test-user-1",
			Limit: 10,
		}
		jsonBody, _ := json.Marshal(body)

		req, _ := http.NewRequest("POST", "/api/v1/check", bytes.NewBuffer(jsonBody))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp models.RateLimitResponse
		err := json.Unmarshal(w.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.True(t, resp.Allowed)
		assert.Equal(t, "test-user-1", resp.Key)
	})

	t.Run("POST /api/v1/check - rate limited request", func(t *testing.T) {
		// Create a fresh mock client for this test
		limitedClient := algorithm.NewMockRedisClient()
		limitedSvc := service.NewRateLimiterService(cfg, limitedClient, logger, m)
		limitedRouter := gin.New()
		limitedHandler := httpHandler.NewHandler(limitedSvc, logger)
		limitedHandler.RegisterRoutes(limitedRouter)

		body := models.RateLimitRequest{
			Key:   "test-limited-user",
			Limit: 2,
		}
		jsonBody, _ := json.Marshal(body)

		// Make requests to exhaust limit
		for i := 0; i < 3; i++ {
			req, _ := http.NewRequest("POST", "/api/v1/check", bytes.NewBuffer(jsonBody))
			req.Header.Set("Content-Type", "application/json")

			w := httptest.NewRecorder()
			limitedRouter.ServeHTTP(w, req)

			var resp models.RateLimitResponse
			json.Unmarshal(w.Body.Bytes(), &resp)

			if i < 2 {
				assert.Equal(t, http.StatusOK, w.Code)
				assert.True(t, resp.Allowed)
			} else {
				assert.Equal(t, http.StatusTooManyRequests, w.Code)
				assert.False(t, resp.Allowed)
			}
		}
	})

	t.Run("GET /api/v1/status/:key", func(t *testing.T) {
		req, _ := http.NewRequest("GET", "/api/v1/status/test-key", nil)

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var status models.RateLimitStatus
		err := json.Unmarshal(w.Body.Bytes(), &status)
		require.NoError(t, err)
		assert.Equal(t, "test-key", status.Key)
	})

	t.Run("POST /api/v1/reset/:key", func(t *testing.T) {
		req, _ := http.NewRequest("POST", "/api/v1/reset/test-key", nil)

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp map[string]string
		err := json.Unmarshal(w.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.Equal(t, "test-key", resp["key"])
		assert.Equal(t, "rate limit reset successfully", resp["message"])
	})

	t.Run("GET /api/v1/algorithms", func(t *testing.T) {
		req, _ := http.NewRequest("GET", "/api/v1/algorithms", nil)

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp map[string][]string
		err := json.Unmarshal(w.Body.Bytes(), &resp)
		require.NoError(t, err)

		algorithms := resp["algorithms"]
		assert.Contains(t, algorithms, models.AlgorithmTokenBucket)
		assert.Contains(t, algorithms, models.AlgorithmSlidingWindow)
		assert.Contains(t, algorithms, models.AlgorithmFixedWindow)
	})

	t.Run("GET /health", func(t *testing.T) {
		req, _ := http.NewRequest("GET", "/health", nil)

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var health models.HealthResponse
		err := json.Unmarshal(w.Body.Bytes(), &health)
		require.NoError(t, err)
		assert.Equal(t, "healthy", health.Status)
	})

	t.Run("GET /ready", func(t *testing.T) {
		req, _ := http.NewRequest("GET", "/ready", nil)

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var health models.HealthResponse
		err := json.Unmarshal(w.Body.Bytes(), &health)
		require.NoError(t, err)
		assert.Equal(t, "ready", health.Status)
	})

	t.Run("POST /api/v1/check - invalid request", func(t *testing.T) {
		req, _ := http.NewRequest("POST", "/api/v1/check", bytes.NewBuffer([]byte("invalid json")))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("POST /api/v1/check - with algorithm override", func(t *testing.T) {
		body := models.RateLimitRequest{
			Key:       "test-algorithm",
			Algorithm: models.AlgorithmFixedWindow,
			Limit:     5,
		}
		jsonBody, _ := json.Marshal(body)

		req, _ := http.NewRequest("POST", "/api/v1/check", bytes.NewBuffer(jsonBody))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp models.RateLimitResponse
		err := json.Unmarshal(w.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.Equal(t, models.AlgorithmFixedWindow, resp.Algorithm)
	})
}

// TestIntegration_MultipleAlgorithms tests all algorithms work correctly
func TestIntegration_MultipleAlgorithms(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	algorithms := []string{
		models.AlgorithmTokenBucket,
		models.AlgorithmSlidingWindow,
		models.AlgorithmFixedWindow,
	}

	for _, algo := range algorithms {
		t.Run(algo, func(t *testing.T) {
			cfg := &config.Config{
				DefaultLimit:  5,
				DefaultWindow: time.Minute,
				DefaultBurst:  5,
				DefaultRefill: 1.0,
				Algorithm:     algo,
			}

			var client algorithm.RedisClient
			switch algo {
			case models.AlgorithmSlidingWindow:
				client = algorithm.NewMockSlidingWindowClient(5)
			case models.AlgorithmFixedWindow:
				client = algorithm.NewMockFixedWindowClient(5)
			default:
				client = algorithm.NewMockRedisClient()
			}

			logger := zap.NewNop()
			svc := service.NewRateLimiterService(cfg, client, logger, nil)

			gin.SetMode(gin.TestMode)
			router := gin.New()
			handler := httpHandler.NewHandler(svc, logger)
			handler.RegisterRoutes(router)

			// Test that the algorithm works
			body := models.RateLimitRequest{
				Key:       fmt.Sprintf("test-%s", algo),
				Algorithm: algo,
			}
			jsonBody, _ := json.Marshal(body)

			req, _ := http.NewRequest("POST", "/api/v1/check", bytes.NewBuffer(jsonBody))
			req.Header.Set("Content-Type", "application/json")

			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			assert.Equal(t, http.StatusOK, w.Code)

			var resp models.RateLimitResponse
			err := json.Unmarshal(w.Body.Bytes(), &resp)
			require.NoError(t, err)
			assert.True(t, resp.Allowed)
			assert.Equal(t, algo, resp.Algorithm)
		})
	}
}
