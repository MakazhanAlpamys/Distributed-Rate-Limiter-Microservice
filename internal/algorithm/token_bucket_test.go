package algorithm

import (
	"context"
	"testing"
	"time"

	"github.com/example/rate-limiter/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenBucket_Allow(t *testing.T) {
	tests := []struct {
		name         string
		config       *models.RateLimitConfig
		requests     int
		wantAllowed  int
		wantDenied   int
	}{
		{
			name: "all requests allowed within bucket size",
			config: &models.RateLimitConfig{
				Limit:      10,
				Burst:      10,
				RefillRate: 1.0,
				Window:     time.Minute,
			},
			requests:    5,
			wantAllowed: 5,
			wantDenied:  0,
		},
		{
			name: "requests denied when bucket empty",
			config: &models.RateLimitConfig{
				Limit:      5,
				Burst:      5,
				RefillRate: 0.1,
				Window:     time.Minute,
			},
			requests:    10,
			wantAllowed: 5,
			wantDenied:  5,
		},
		{
			name: "single request allowed",
			config: &models.RateLimitConfig{
				Limit:      100,
				Burst:      100,
				RefillRate: 10.0,
				Window:     time.Minute,
			},
			requests:    1,
			wantAllowed: 1,
			wantDenied:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewMockRedisClient()
			tb := NewTokenBucket(client)

			ctx := context.Background()
			key := "test-key"

			allowed := 0
			denied := 0

			for i := 0; i < tt.requests; i++ {
				resp, err := tb.Allow(ctx, key, tt.config)
				require.NoError(t, err)

				if resp.Allowed {
					allowed++
				} else {
					denied++
				}
			}

			assert.Equal(t, tt.wantAllowed, allowed, "allowed count mismatch")
			assert.Equal(t, tt.wantDenied, denied, "denied count mismatch")
		})
	}
}

func TestTokenBucket_Name(t *testing.T) {
	client := NewMockRedisClient()
	tb := NewTokenBucket(client)

	assert.Equal(t, models.AlgorithmTokenBucket, tb.Name())
}

func TestTokenBucket_Reset(t *testing.T) {
	client := NewMockRedisClient()
	tb := NewTokenBucket(client)

	ctx := context.Background()
	key := "test-reset-key"

	config := &models.RateLimitConfig{
		Limit:      5,
		Burst:      5,
		RefillRate: 0.1,
		Window:     time.Minute,
	}

	// Exhaust the bucket
	for i := 0; i < 5; i++ {
		_, err := tb.Allow(ctx, key, config)
		require.NoError(t, err)
	}

	// Verify bucket is empty
	resp, err := tb.Allow(ctx, key, config)
	require.NoError(t, err)
	assert.False(t, resp.Allowed)

	// Reset the bucket
	err = tb.Reset(ctx, key)
	require.NoError(t, err)

	// Verify bucket is refilled after reset
	resp, err = tb.Allow(ctx, key, config)
	require.NoError(t, err)
	assert.True(t, resp.Allowed)
}

func TestTokenBucket_Response(t *testing.T) {
	client := NewMockRedisClient()
	tb := NewTokenBucket(client)

	ctx := context.Background()
	key := "test-response-key"

	config := &models.RateLimitConfig{
		Limit:      10,
		Burst:      10,
		RefillRate: 1.0,
		Window:     time.Minute,
	}

	resp, err := tb.Allow(ctx, key, config)
	require.NoError(t, err)

	assert.True(t, resp.Allowed)
	assert.Equal(t, key, resp.Key)
	assert.Equal(t, models.AlgorithmTokenBucket, resp.Algorithm)
	assert.Equal(t, 10, resp.Limit)
	assert.GreaterOrEqual(t, resp.Remaining, 0)
	assert.Greater(t, resp.ResetAt, int64(0))
}

func TestTokenBucket_Concurrent(t *testing.T) {
	client := NewMockRedisClient()
	tb := NewTokenBucket(client)

	ctx := context.Background()
	key := "test-concurrent-key"

	config := &models.RateLimitConfig{
		Limit:      100,
		Burst:      100,
		RefillRate: 10.0,
		Window:     time.Minute,
	}

	// Run concurrent requests
	results := make(chan bool, 50)
	for i := 0; i < 50; i++ {
		go func() {
			resp, err := tb.Allow(ctx, key, config)
			if err != nil {
				results <- false
				return
			}
			results <- resp.Allowed
		}()
	}

	// Collect results
	allowed := 0
	for i := 0; i < 50; i++ {
		if <-results {
			allowed++
		}
	}

	// All 50 should be allowed with bucket size 100
	assert.Equal(t, 50, allowed)
}
