package algorithm

import (
	"context"
	"testing"
	"time"

	"github.com/example/rate-limiter/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// MockFixedWindowClient provides simulation for fixed window
type MockFixedWindowClient struct {
	*MockRedisClient
	requestCount int
	limit        int
}

func NewMockFixedWindowClient(limit int) *MockFixedWindowClient {
	return &MockFixedWindowClient{
		MockRedisClient: NewMockRedisClient(),
		limit:           limit,
	}
}

func (m *MockFixedWindowClient) Eval(ctx context.Context, script string, keys []string, args ...interface{}) (interface{}, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(args) >= 3 {
		limit := int(toFloat64(args[0]))
		window := int64(toFloat64(args[1]))
		now := int64(toFloat64(args[2]))

		windowStart := (now / window) * window
		windowEnd := windowStart + window

		allowed := int64(0)
		if m.requestCount < limit {
			m.requestCount++
			allowed = 1
		}

		remaining := int64(limit - m.requestCount)
		if remaining < 0 {
			remaining = 0
		}

		return []interface{}{allowed, remaining, windowEnd, int64(m.requestCount)}, nil
	}

	return nil, nil
}

func (m *MockFixedWindowClient) Reset() {
	m.MockRedisClient.Reset()
	m.requestCount = 0
}

func TestFixedWindow_Allow(t *testing.T) {
	tests := []struct {
		name        string
		limit       int
		requests    int
		wantAllowed int
		wantDenied  int
	}{
		{
			name:        "all requests allowed within limit",
			limit:       10,
			requests:    5,
			wantAllowed: 5,
			wantDenied:  0,
		},
		{
			name:        "requests denied when limit reached",
			limit:       5,
			requests:    10,
			wantAllowed: 5,
			wantDenied:  5,
		},
		{
			name:        "single request allowed",
			limit:       100,
			requests:    1,
			wantAllowed: 1,
			wantDenied:  0,
		},
		{
			name:        "exactly at limit",
			limit:       5,
			requests:    5,
			wantAllowed: 5,
			wantDenied:  0,
		},
		{
			name:        "all denied with zero limit",
			limit:       0,
			requests:    5,
			wantAllowed: 0,
			wantDenied:  5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewMockFixedWindowClient(tt.limit)
			fw := NewFixedWindow(client)

			ctx := context.Background()
			key := "test-key"

			config := &models.RateLimitConfig{
				Limit:  tt.limit,
				Window: time.Minute,
			}

			allowed := 0
			denied := 0

			for i := 0; i < tt.requests; i++ {
				resp, err := fw.Allow(ctx, key, config)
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

func TestFixedWindow_Name(t *testing.T) {
	client := NewMockRedisClient()
	fw := NewFixedWindow(client)

	assert.Equal(t, models.AlgorithmFixedWindow, fw.Name())
}

func TestFixedWindow_Reset(t *testing.T) {
	client := NewMockFixedWindowClient(5)
	fw := NewFixedWindow(client)

	ctx := context.Background()
	key := "test-reset-key"

	config := &models.RateLimitConfig{
		Limit:  5,
		Window: time.Minute,
	}

	// Exhaust the limit
	for i := 0; i < 5; i++ {
		_, err := fw.Allow(ctx, key, config)
		require.NoError(t, err)
	}

	// Verify limit reached
	resp, err := fw.Allow(ctx, key, config)
	require.NoError(t, err)
	assert.False(t, resp.Allowed)

	// Reset
	err = fw.Reset(ctx, key)
	require.NoError(t, err)

	// Reset the mock counter
	client.Reset()

	// Verify can make requests again
	resp, err = fw.Allow(ctx, key, config)
	require.NoError(t, err)
	assert.True(t, resp.Allowed)
}

func TestFixedWindow_Response(t *testing.T) {
	client := NewMockFixedWindowClient(10)
	fw := NewFixedWindow(client)

	ctx := context.Background()
	key := "test-response-key"

	config := &models.RateLimitConfig{
		Limit:  10,
		Window: time.Minute,
	}

	resp, err := fw.Allow(ctx, key, config)
	require.NoError(t, err)

	assert.True(t, resp.Allowed)
	assert.Equal(t, key, resp.Key)
	assert.Equal(t, models.AlgorithmFixedWindow, resp.Algorithm)
	assert.Equal(t, 10, resp.Limit)
	assert.GreaterOrEqual(t, resp.Remaining, 0)
	assert.Greater(t, resp.ResetAt, int64(0))
}

func TestFixedWindow_RetryAfter(t *testing.T) {
	client := NewMockFixedWindowClient(1)
	fw := NewFixedWindow(client)

	ctx := context.Background()
	key := "test-retry-key"

	config := &models.RateLimitConfig{
		Limit:  1,
		Window: time.Minute,
	}

	// First request should be allowed
	resp, err := fw.Allow(ctx, key, config)
	require.NoError(t, err)
	assert.True(t, resp.Allowed)

	// Second request should be denied with retry after
	resp, err = fw.Allow(ctx, key, config)
	require.NoError(t, err)
	assert.False(t, resp.Allowed)
	assert.Greater(t, resp.RetryAfter, 0)
}

func TestFactory(t *testing.T) {
	client := NewMockRedisClient()

	tests := []struct {
		algorithm string
		wantName  string
	}{
		{models.AlgorithmTokenBucket, models.AlgorithmTokenBucket},
		{models.AlgorithmSlidingWindow, models.AlgorithmSlidingWindow},
		{models.AlgorithmFixedWindow, models.AlgorithmFixedWindow},
		{"unknown", models.AlgorithmTokenBucket}, // defaults to token bucket
		{"", models.AlgorithmTokenBucket},        // empty defaults to token bucket
	}

	for _, tt := range tests {
		t.Run(tt.algorithm, func(t *testing.T) {
			limiter := Factory(client, tt.algorithm)
			assert.Equal(t, tt.wantName, limiter.Name())
		})
	}
}
