package algorithm

import (
	"context"
	"time"

	"github.com/example/rate-limiter/pkg/models"
)

// RateLimiter defines the interface for rate limiting algorithms
type RateLimiter interface {
	// Allow checks if a request is allowed and consumes a token if so
	Allow(ctx context.Context, key string, config *models.RateLimitConfig) (*models.RateLimitResponse, error)

	// Status returns the current rate limit status without consuming a token
	Status(ctx context.Context, key string, config *models.RateLimitConfig) (*models.RateLimitStatus, error)

	// Reset resets the rate limit for a key
	Reset(ctx context.Context, key string) error

	// Name returns the algorithm name
	Name() string
}

// Result contains the result of a rate limit check
type Result struct {
	Allowed   bool
	Remaining int
	ResetAt   time.Time
	Limit     int
}

// RedisClient defines the interface for Redis operations used by rate limiters
type RedisClient interface {
	// Get retrieves a value from Redis
	Get(ctx context.Context, key string) (string, error)

	// Set stores a value in Redis with expiration
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error

	// Incr increments a counter in Redis
	Incr(ctx context.Context, key string) (int64, error)

	// Expire sets expiration on a key
	Expire(ctx context.Context, key string, expiration time.Duration) error

	// Del deletes a key
	Del(ctx context.Context, keys ...string) error

	// Eval executes a Lua script
	Eval(ctx context.Context, script string, keys []string, args ...interface{}) (interface{}, error)

	// TTL returns time-to-live for a key
	TTL(ctx context.Context, key string) (time.Duration, error)

	// ZAdd adds to a sorted set
	ZAdd(ctx context.Context, key string, score float64, member string) error

	// ZRemRangeByScore removes members by score range
	ZRemRangeByScore(ctx context.Context, key string, min, max string) error

	// ZCard returns the cardinality of a sorted set
	ZCard(ctx context.Context, key string) (int64, error)

	// ZCount counts members in score range
	ZCount(ctx context.Context, key string, min, max string) (int64, error)

	// Ping checks Redis connectivity
	Ping(ctx context.Context) error
}

// Factory creates rate limiters based on algorithm name
func Factory(client RedisClient, algorithmName string) RateLimiter {
	switch algorithmName {
	case models.AlgorithmTokenBucket:
		return NewTokenBucket(client)
	case models.AlgorithmSlidingWindow:
		return NewSlidingWindow(client)
	case models.AlgorithmFixedWindow:
		return NewFixedWindow(client)
	default:
		return NewTokenBucket(client)
	}
}
