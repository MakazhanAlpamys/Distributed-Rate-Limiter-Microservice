package algorithm

import (
	"context"
	"fmt"
	"time"

	"github.com/example/rate-limiter/pkg/models"
)

// SlidingWindow implements the sliding window log rate limiting algorithm
// Uses a sorted set to track request timestamps within the window
type SlidingWindow struct {
	client RedisClient
}

// NewSlidingWindow creates a new sliding window rate limiter
func NewSlidingWindow(client RedisClient) *SlidingWindow {
	return &SlidingWindow{client: client}
}

// Name returns the algorithm name
func (sw *SlidingWindow) Name() string {
	return models.AlgorithmSlidingWindow
}

// slidingWindowScript is a Lua script for atomic sliding window operations
const slidingWindowScript = `
local key = KEYS[1]
local limit = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local member = ARGV[4]
local ttl = tonumber(ARGV[5])

-- Calculate window boundaries
local window_start = now - window

-- Remove expired entries
redis.call('ZREMRANGEBYSCORE', key, '-inf', window_start)

-- Count current requests in window
local count = redis.call('ZCARD', key)

local allowed = 0
if count < limit then
    -- Add new request with current timestamp as score
    redis.call('ZADD', key, now, member)
    allowed = 1
    count = count + 1
end

-- Set TTL on the key
redis.call('EXPIRE', key, ttl)

-- Calculate remaining
local remaining = limit - count
if remaining < 0 then
    remaining = 0
end

-- Calculate reset time (end of current window)
local reset_at = now + window

return {allowed, remaining, math.floor(reset_at)}
`

// Allow checks if a request is allowed using the sliding window algorithm
func (sw *SlidingWindow) Allow(ctx context.Context, key string, config *models.RateLimitConfig) (*models.RateLimitResponse, error) {
	windowKey := fmt.Sprintf("ratelimit:sw:%s", key)
	now := float64(time.Now().UnixNano()) / 1e9
	windowSeconds := config.Window.Seconds()

	// Unique member ID using nanosecond timestamp
	member := fmt.Sprintf("%d", time.Now().UnixNano())

	ttl := int64(windowSeconds * 2)
	if ttl < 60 {
		ttl = 60
	}

	result, err := sw.client.Eval(ctx, slidingWindowScript, []string{windowKey},
		config.Limit, windowSeconds, now, member, ttl)
	if err != nil {
		return nil, fmt.Errorf("sliding window eval error: %w", err)
	}

	values, ok := result.([]interface{})
	if !ok || len(values) < 3 {
		return nil, fmt.Errorf("invalid response from sliding window script")
	}

	allowed := toInt64(values[0]) == 1
	remaining := int(toInt64(values[1]))
	resetAt := toInt64(values[2])

	response := &models.RateLimitResponse{
		Allowed:   allowed,
		Remaining: remaining,
		Limit:     config.Limit,
		ResetAt:   resetAt,
		Key:       key,
		Algorithm: sw.Name(),
	}

	if !allowed {
		// Calculate retry after - when the oldest request expires
		response.RetryAfter = 1 // Minimum retry
	}

	return response, nil
}

// statusScript gets the current count without modifying state
const slidingWindowStatusScript = `
local key = KEYS[1]
local window = tonumber(ARGV[1])
local now = tonumber(ARGV[2])

-- Calculate window boundaries
local window_start = now - window

-- Remove expired entries (cleanup)
redis.call('ZREMRANGEBYSCORE', key, '-inf', window_start)

-- Count current requests in window
local count = redis.call('ZCARD', key)

-- Get the oldest entry timestamp if exists
local oldest = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
local window_start_ts = 0
if #oldest > 1 then
    window_start_ts = tonumber(oldest[2])
end

return {count, math.floor(window_start_ts)}
`

// Status returns the current rate limit status
func (sw *SlidingWindow) Status(ctx context.Context, key string, config *models.RateLimitConfig) (*models.RateLimitStatus, error) {
	windowKey := fmt.Sprintf("ratelimit:sw:%s", key)
	now := float64(time.Now().UnixNano()) / 1e9
	windowSeconds := config.Window.Seconds()

	result, err := sw.client.Eval(ctx, slidingWindowStatusScript, []string{windowKey},
		windowSeconds, now)
	if err != nil {
		// Key doesn't exist, return fresh state
		return &models.RateLimitStatus{
			Key:       key,
			Algorithm: sw.Name(),
			Limit:     config.Limit,
			Remaining: config.Limit,
			Used:      0,
			ResetAt:   time.Now().Add(config.Window).Unix(),
		}, nil
	}

	values, ok := result.([]interface{})
	if !ok || len(values) < 2 {
		return nil, fmt.Errorf("invalid response from status script")
	}

	count := int(toInt64(values[0]))
	windowStart := toInt64(values[1])

	remaining := config.Limit - count
	if remaining < 0 {
		remaining = 0
	}

	return &models.RateLimitStatus{
		Key:         key,
		Algorithm:   sw.Name(),
		Limit:       config.Limit,
		Remaining:   remaining,
		Used:        count,
		ResetAt:     time.Now().Add(config.Window).Unix(),
		WindowStart: windowStart,
		WindowEnd:   windowStart + int64(windowSeconds),
	}, nil
}

// Reset clears the rate limit for a key
func (sw *SlidingWindow) Reset(ctx context.Context, key string) error {
	windowKey := fmt.Sprintf("ratelimit:sw:%s", key)
	return sw.client.Del(ctx, windowKey)
}
