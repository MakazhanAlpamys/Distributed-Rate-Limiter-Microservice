package algorithm

import (
	"context"
	"fmt"
	"time"

	"github.com/example/rate-limiter/pkg/models"
)

// FixedWindow implements the fixed window rate limiting algorithm
// Divides time into fixed windows and counts requests per window
type FixedWindow struct {
	client RedisClient
}

// NewFixedWindow creates a new fixed window rate limiter
func NewFixedWindow(client RedisClient) *FixedWindow {
	return &FixedWindow{client: client}
}

// Name returns the algorithm name
func (fw *FixedWindow) Name() string {
	return models.AlgorithmFixedWindow
}

// fixedWindowScript is a Lua script for atomic fixed window operations
const fixedWindowScript = `
local key = KEYS[1]
local limit = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local now = tonumber(ARGV[3])

-- Calculate current window
local window_start = math.floor(now / window) * window
local window_end = window_start + window
local window_key = key .. ':' .. tostring(window_start)

-- Get current count
local count = tonumber(redis.call('GET', window_key) or '0')

local allowed = 0
if count < limit then
    count = redis.call('INCR', window_key)
    -- Set TTL only on first increment
    if count == 1 then
        redis.call('EXPIRE', window_key, window + 1)
    end
    allowed = 1
end

-- Calculate remaining
local remaining = limit - count
if remaining < 0 then
    remaining = 0
end

return {allowed, remaining, math.floor(window_end), count}
`

// Allow checks if a request is allowed using the fixed window algorithm
func (fw *FixedWindow) Allow(ctx context.Context, key string, config *models.RateLimitConfig) (*models.RateLimitResponse, error) {
	windowKey := fmt.Sprintf("ratelimit:fw:%s", key)
	now := time.Now().Unix()
	windowSeconds := int64(config.Window.Seconds())

	result, err := fw.client.Eval(ctx, fixedWindowScript, []string{windowKey},
		config.Limit, windowSeconds, now)
	if err != nil {
		return nil, fmt.Errorf("fixed window eval error: %w", err)
	}

	values, ok := result.([]interface{})
	if !ok || len(values) < 4 {
		return nil, fmt.Errorf("invalid response from fixed window script")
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
		Algorithm: fw.Name(),
	}

	if !allowed {
		// Retry after the window resets
		response.RetryAfter = int(resetAt - now)
		if response.RetryAfter < 1 {
			response.RetryAfter = 1
		}
	}

	return response, nil
}

// fixedWindowStatusScript gets current state without modifying
const fixedWindowStatusScript = `
local key = KEYS[1]
local window = tonumber(ARGV[1])
local now = tonumber(ARGV[2])

-- Calculate current window
local window_start = math.floor(now / window) * window
local window_end = window_start + window
local window_key = key .. ':' .. tostring(window_start)

-- Get current count
local count = tonumber(redis.call('GET', window_key) or '0')

return {count, window_start, window_end}
`

// Status returns the current rate limit status
func (fw *FixedWindow) Status(ctx context.Context, key string, config *models.RateLimitConfig) (*models.RateLimitStatus, error) {
	windowKey := fmt.Sprintf("ratelimit:fw:%s", key)
	now := time.Now().Unix()
	windowSeconds := int64(config.Window.Seconds())

	result, err := fw.client.Eval(ctx, fixedWindowStatusScript, []string{windowKey},
		windowSeconds, now)
	if err != nil {
		// Key doesn't exist, return fresh state
		windowStart := (now / windowSeconds) * windowSeconds
		return &models.RateLimitStatus{
			Key:         key,
			Algorithm:   fw.Name(),
			Limit:       config.Limit,
			Remaining:   config.Limit,
			Used:        0,
			ResetAt:     windowStart + windowSeconds,
			WindowStart: windowStart,
			WindowEnd:   windowStart + windowSeconds,
		}, nil
	}

	values, ok := result.([]interface{})
	if !ok || len(values) < 3 {
		return nil, fmt.Errorf("invalid response from status script")
	}

	count := int(toInt64(values[0]))
	windowStart := toInt64(values[1])
	windowEnd := toInt64(values[2])

	remaining := config.Limit - count
	if remaining < 0 {
		remaining = 0
	}

	return &models.RateLimitStatus{
		Key:         key,
		Algorithm:   fw.Name(),
		Limit:       config.Limit,
		Remaining:   remaining,
		Used:        count,
		ResetAt:     windowEnd,
		WindowStart: windowStart,
		WindowEnd:   windowEnd,
	}, nil
}

// Reset clears the rate limit for a key
func (fw *FixedWindow) Reset(ctx context.Context, key string) error {
	windowKey := fmt.Sprintf("ratelimit:fw:%s", key)
	// For fixed window, we need to delete the current window key
	now := time.Now().Unix()
	windowSeconds := int64(60) // Default window
	windowStart := (now / windowSeconds) * windowSeconds
	currentWindowKey := fmt.Sprintf("%s:%d", windowKey, windowStart)
	return fw.client.Del(ctx, windowKey, currentWindowKey)
}
