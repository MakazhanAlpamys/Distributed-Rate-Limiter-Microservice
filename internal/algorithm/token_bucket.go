package algorithm

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/example/rate-limiter/pkg/models"
)

// TokenBucket implements the token bucket rate limiting algorithm
// Tokens are added at a constant rate and consumed per request
type TokenBucket struct {
	client RedisClient
}

// NewTokenBucket creates a new token bucket rate limiter
func NewTokenBucket(client RedisClient) *TokenBucket {
	return &TokenBucket{client: client}
}

// Name returns the algorithm name
func (tb *TokenBucket) Name() string {
	return models.AlgorithmTokenBucket
}

// tokenBucketScript is a Lua script for atomic token bucket operations
// This ensures thread-safety in a distributed environment
const tokenBucketScript = `
local key = KEYS[1]
local bucket_size = tonumber(ARGV[1])
local refill_rate = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local ttl = tonumber(ARGV[4])

-- Get current bucket state
local bucket = redis.call('HMGET', key, 'tokens', 'last_refill')
local tokens = tonumber(bucket[1])
local last_refill = tonumber(bucket[2])

-- Initialize if not exists
if tokens == nil then
    tokens = bucket_size
    last_refill = now
end

-- Calculate tokens to add based on time elapsed
local elapsed = now - last_refill
local tokens_to_add = elapsed * refill_rate
tokens = math.min(bucket_size, tokens + tokens_to_add)

-- Try to consume a token
local allowed = 0
if tokens >= 1 then
    tokens = tokens - 1
    allowed = 1
end

-- Update bucket state
redis.call('HMSET', key, 'tokens', tokens, 'last_refill', now)
redis.call('EXPIRE', key, ttl)

-- Calculate reset time (when bucket will be full)
local reset_time = now
if tokens < bucket_size then
    local tokens_needed = bucket_size - tokens
    reset_time = now + (tokens_needed / refill_rate)
end

return {allowed, math.floor(tokens), math.floor(reset_time)}
`

// Allow checks if a request is allowed using the token bucket algorithm
func (tb *TokenBucket) Allow(ctx context.Context, key string, config *models.RateLimitConfig) (*models.RateLimitResponse, error) {
	bucketKey := fmt.Sprintf("ratelimit:tb:%s", key)
	now := float64(time.Now().UnixNano()) / 1e9 // Current time in seconds with precision

	bucketSize := config.Burst
	if bucketSize <= 0 {
		bucketSize = config.Limit
	}
	refillRate := config.RefillRate
	if refillRate <= 0 {
		refillRate = float64(config.Limit) / config.Window.Seconds()
	}

	ttl := int64(config.Window.Seconds() * 2) // TTL twice the window for safety
	if ttl < 60 {
		ttl = 60
	}

	result, err := tb.client.Eval(ctx, tokenBucketScript, []string{bucketKey},
		bucketSize, refillRate, now, ttl)
	if err != nil {
		return nil, fmt.Errorf("token bucket eval error: %w", err)
	}

	values, ok := result.([]interface{})
	if !ok || len(values) < 3 {
		return nil, fmt.Errorf("invalid response from token bucket script")
	}

	allowed := toInt64(values[0]) == 1
	remaining := int(toInt64(values[1]))
	resetAt := toInt64(values[2])

	response := &models.RateLimitResponse{
		Allowed:   allowed,
		Remaining: remaining,
		Limit:     bucketSize,
		ResetAt:   resetAt,
		Key:       key,
		Algorithm: tb.Name(),
	}

	if !allowed {
		// Calculate retry after based on refill rate
		response.RetryAfter = int(1.0 / refillRate)
		if response.RetryAfter < 1 {
			response.RetryAfter = 1
		}
	}

	return response, nil
}

// Status returns the current rate limit status
func (tb *TokenBucket) Status(ctx context.Context, key string, config *models.RateLimitConfig) (*models.RateLimitStatus, error) {
	bucketKey := fmt.Sprintf("ratelimit:tb:%s", key)

	// Get current bucket state without consuming
	tokensStr, err := tb.client.Get(ctx, bucketKey+":tokens")
	if err != nil {
		// Key doesn't exist, return full bucket
		bucketSize := config.Burst
		if bucketSize <= 0 {
			bucketSize = config.Limit
		}
		return &models.RateLimitStatus{
			Key:          key,
			Algorithm:    tb.Name(),
			Limit:        bucketSize,
			Remaining:    bucketSize,
			Used:         0,
			BucketSize:   bucketSize,
			TokensPerSec: config.RefillRate,
		}, nil
	}

	tokens, _ := strconv.Atoi(tokensStr)
	bucketSize := config.Burst
	if bucketSize <= 0 {
		bucketSize = config.Limit
	}

	return &models.RateLimitStatus{
		Key:          key,
		Algorithm:    tb.Name(),
		Limit:        bucketSize,
		Remaining:    tokens,
		Used:         bucketSize - tokens,
		BucketSize:   bucketSize,
		TokensPerSec: config.RefillRate,
	}, nil
}

// Reset clears the rate limit for a key
func (tb *TokenBucket) Reset(ctx context.Context, key string) error {
	bucketKey := fmt.Sprintf("ratelimit:tb:%s", key)
	return tb.client.Del(ctx, bucketKey)
}

// toInt64 safely converts an interface to int64
func toInt64(v interface{}) int64 {
	switch val := v.(type) {
	case int64:
		return val
	case int:
		return int64(val)
	case float64:
		return int64(val)
	case string:
		i, _ := strconv.ParseInt(val, 10, 64)
		return i
	default:
		return 0
	}
}
