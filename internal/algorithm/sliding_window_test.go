package algorithm

import (
	"context"
	"testing"
	"time"

	"github.com/example/rate-limiter/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// MockSlidingWindowClient provides better simulation for sliding window
type MockSlidingWindowClient struct {
	*MockRedisClient
	requestCount int
	limit        int
}

func NewMockSlidingWindowClient(limit int) *MockSlidingWindowClient {
	return &MockSlidingWindowClient{
		MockRedisClient: NewMockRedisClient(),
		limit:           limit,
	}
}

func (m *MockSlidingWindowClient) Eval(ctx context.Context, script string, keys []string, args ...interface{}) (interface{}, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(args) >= 2 {
		limit := int(toFloat64(args[0]))
		now := toFloat64(args[2])

		allowed := int64(0)
		if m.requestCount < limit {
			m.requestCount++
			allowed = 1
		}

		remaining := int64(limit - m.requestCount)
		if remaining < 0 {
			remaining = 0
		}

		resetAt := int64(now) + 60

		return []interface{}{allowed, remaining, resetAt}, nil
	}

	return nil, nil
}

func (m *MockSlidingWindowClient) Reset() {
	m.MockRedisClient.Reset()
	m.requestCount = 0
}

func TestSlidingWindow_Allow(t *testing.T) {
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewMockSlidingWindowClient(tt.limit)
			sw := NewSlidingWindow(client)

			ctx := context.Background()
			key := "test-key"

			config := &models.RateLimitConfig{
				Limit:  tt.limit,
				Window: time.Minute,
			}

			allowed := 0
			denied := 0

			for i := 0; i < tt.requests; i++ {
				resp, err := sw.Allow(ctx, key, config)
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

func TestSlidingWindow_Name(t *testing.T) {
	client := NewMockRedisClient()
	sw := NewSlidingWindow(client)

	assert.Equal(t, models.AlgorithmSlidingWindow, sw.Name())
}

func TestSlidingWindow_Reset(t *testing.T) {
	client := NewMockSlidingWindowClient(5)
	sw := NewSlidingWindow(client)

	ctx := context.Background()
	key := "test-reset-key"

	config := &models.RateLimitConfig{
		Limit:  5,
		Window: time.Minute,
	}

	// Exhaust the limit
	for i := 0; i < 5; i++ {
		_, err := sw.Allow(ctx, key, config)
		require.NoError(t, err)
	}

	// Verify limit reached
	resp, err := sw.Allow(ctx, key, config)
	require.NoError(t, err)
	assert.False(t, resp.Allowed)

	// Reset
	err = sw.Reset(ctx, key)
	require.NoError(t, err)

	// Reset the mock counter
	client.Reset()

	// Verify can make requests again
	resp, err = sw.Allow(ctx, key, config)
	require.NoError(t, err)
	assert.True(t, resp.Allowed)
}

func TestSlidingWindow_Response(t *testing.T) {
	client := NewMockSlidingWindowClient(10)
	sw := NewSlidingWindow(client)

	ctx := context.Background()
	key := "test-response-key"

	config := &models.RateLimitConfig{
		Limit:  10,
		Window: time.Minute,
	}

	resp, err := sw.Allow(ctx, key, config)
	require.NoError(t, err)

	assert.True(t, resp.Allowed)
	assert.Equal(t, key, resp.Key)
	assert.Equal(t, models.AlgorithmSlidingWindow, resp.Algorithm)
	assert.Equal(t, 10, resp.Limit)
	assert.GreaterOrEqual(t, resp.Remaining, 0)
	assert.Greater(t, resp.ResetAt, int64(0))
}
