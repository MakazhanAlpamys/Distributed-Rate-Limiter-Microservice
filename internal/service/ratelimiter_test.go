package service

import (
	"context"
	"testing"
	"time"

	"github.com/example/rate-limiter/internal/algorithm"
	"github.com/example/rate-limiter/internal/config"
	"github.com/example/rate-limiter/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestRateLimiterService_Check(t *testing.T) {
	tests := []struct {
		name        string
		request     *models.RateLimitRequest
		algorithm   string
		wantAllowed bool
		wantErr     bool
	}{
		{
			name: "allowed request with key",
			request: &models.RateLimitRequest{
				Key:   "test-key",
				Limit: 10,
			},
			algorithm:   models.AlgorithmTokenBucket,
			wantAllowed: true,
			wantErr:     false,
		},
		{
			name: "allowed request with user ID",
			request: &models.RateLimitRequest{
				Key:    "user:123",
				UserID: "123",
				Limit:  10,
			},
			algorithm:   models.AlgorithmTokenBucket,
			wantAllowed: true,
			wantErr:     false,
		},
		{
			name: "allowed request with IP",
			request: &models.RateLimitRequest{
				Key:   "ip:192.168.1.1",
				IP:    "192.168.1.1",
				Limit: 10,
			},
			algorithm:   models.AlgorithmTokenBucket,
			wantAllowed: true,
			wantErr:     false,
		},
		{
			name: "request with custom window",
			request: &models.RateLimitRequest{
				Key:    "test-window",
				Limit:  5,
				Window: "30s",
			},
			algorithm:   models.AlgorithmTokenBucket,
			wantAllowed: true,
			wantErr:     false,
		},
		{
			name: "request with algorithm override",
			request: &models.RateLimitRequest{
				Key:       "test-algo",
				Algorithm: models.AlgorithmFixedWindow,
				Limit:     10,
			},
			algorithm:   models.AlgorithmFixedWindow,
			wantAllowed: true,
			wantErr:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{
				DefaultLimit:  100,
				DefaultWindow: time.Minute,
				DefaultBurst:  10,
				DefaultRefill: 10.0,
				Algorithm:     models.AlgorithmTokenBucket,
			}

			client := algorithm.NewMockRedisClient()
			logger := zap.NewNop()

			svc := NewRateLimiterService(cfg, client, logger, nil)

			ctx := context.Background()
			resp, err := svc.Check(ctx, tt.request)

			if tt.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantAllowed, resp.Allowed)
			assert.NotEmpty(t, resp.Key)
		})
	}
}

func TestRateLimiterService_Status(t *testing.T) {
	cfg := &config.Config{
		DefaultLimit:  100,
		DefaultWindow: time.Minute,
		DefaultBurst:  10,
		DefaultRefill: 10.0,
		Algorithm:     models.AlgorithmTokenBucket,
	}

	client := algorithm.NewMockRedisClient()
	logger := zap.NewNop()

	svc := NewRateLimiterService(cfg, client, logger, nil)

	ctx := context.Background()

	t.Run("get status with default algorithm", func(t *testing.T) {
		status, err := svc.Status(ctx, "test-key", "")
		require.NoError(t, err)
		assert.Equal(t, "test-key", status.Key)
		assert.Equal(t, models.AlgorithmTokenBucket, status.Algorithm)
	})

	t.Run("get status with specific algorithm", func(t *testing.T) {
		status, err := svc.Status(ctx, "test-key", models.AlgorithmFixedWindow)
		require.NoError(t, err)
		assert.Equal(t, models.AlgorithmFixedWindow, status.Algorithm)
	})

	t.Run("get status with unknown algorithm", func(t *testing.T) {
		_, err := svc.Status(ctx, "test-key", "unknown")
		require.Error(t, err)
	})
}

func TestRateLimiterService_Reset(t *testing.T) {
	cfg := &config.Config{
		DefaultLimit:  100,
		DefaultWindow: time.Minute,
		DefaultBurst:  10,
		DefaultRefill: 10.0,
		Algorithm:     models.AlgorithmTokenBucket,
	}

	client := algorithm.NewMockRedisClient()
	logger := zap.NewNop()

	svc := NewRateLimiterService(cfg, client, logger, nil)

	ctx := context.Background()

	t.Run("reset with default algorithm", func(t *testing.T) {
		err := svc.Reset(ctx, "test-key", "")
		require.NoError(t, err)
	})

	t.Run("reset with specific algorithm", func(t *testing.T) {
		err := svc.Reset(ctx, "test-key", models.AlgorithmSlidingWindow)
		require.NoError(t, err)
	})

	t.Run("reset with unknown algorithm", func(t *testing.T) {
		err := svc.Reset(ctx, "test-key", "unknown")
		require.Error(t, err)
	})
}

func TestRateLimiterService_GetAlgorithms(t *testing.T) {
	cfg := &config.Config{
		Algorithm: models.AlgorithmTokenBucket,
	}

	client := algorithm.NewMockRedisClient()
	logger := zap.NewNop()

	svc := NewRateLimiterService(cfg, client, logger, nil)

	algorithms := svc.GetAlgorithms()

	assert.Len(t, algorithms, 3)
	assert.Contains(t, algorithms, models.AlgorithmTokenBucket)
	assert.Contains(t, algorithms, models.AlgorithmSlidingWindow)
	assert.Contains(t, algorithms, models.AlgorithmFixedWindow)
}

func TestRateLimiterService_BuildKey(t *testing.T) {
	cfg := &config.Config{
		Algorithm: models.AlgorithmTokenBucket,
	}

	client := algorithm.NewMockRedisClient()
	logger := zap.NewNop()

	svc := NewRateLimiterService(cfg, client, logger, nil)

	tests := []struct {
		name     string
		request  *models.RateLimitRequest
		expected string
	}{
		{
			name:     "explicit key",
			request:  &models.RateLimitRequest{Key: "explicit-key"},
			expected: "explicit-key",
		},
		{
			name:     "user ID without key",
			request:  &models.RateLimitRequest{UserID: "user123"},
			expected: "user:user123",
		},
		{
			name:     "IP without key or user ID",
			request:  &models.RateLimitRequest{IP: "192.168.1.1"},
			expected: "ip:192.168.1.1",
		},
		{
			name:     "empty request",
			request:  &models.RateLimitRequest{},
			expected: "default",
		},
		{
			name:     "key takes precedence",
			request:  &models.RateLimitRequest{Key: "my-key", UserID: "user123", IP: "192.168.1.1"},
			expected: "my-key",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := svc.buildKey(tt.request)
			assert.Equal(t, tt.expected, key)
		})
	}
}

func TestRateLimiterService_RateLimiting(t *testing.T) {
	cfg := &config.Config{
		DefaultLimit:  5,
		DefaultWindow: time.Minute,
		DefaultBurst:  5,
		DefaultRefill: 0.1, // Slow refill for testing
		Algorithm:     models.AlgorithmTokenBucket,
	}

	client := algorithm.NewMockRedisClient()
	logger := zap.NewNop()

	svc := NewRateLimiterService(cfg, client, logger, nil)

	ctx := context.Background()

	// Make requests until rate limited
	allowed := 0
	denied := 0

	for i := 0; i < 10; i++ {
		resp, err := svc.Check(ctx, &models.RateLimitRequest{
			Key:   "rate-limit-test",
			Limit: 5,
		})
		require.NoError(t, err)

		if resp.Allowed {
			allowed++
		} else {
			denied++
		}
	}

	assert.Equal(t, 5, allowed, "should allow 5 requests")
	assert.Equal(t, 5, denied, "should deny 5 requests")
}
