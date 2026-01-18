package models

import "time"

// RateLimitRequest represents a rate limit check request
type RateLimitRequest struct {
	Key       string `json:"key" binding:"required"`
	UserID    string `json:"user_id,omitempty"`
	IP        string `json:"ip,omitempty"`
	Limit     int    `json:"limit,omitempty"`
	Window    string `json:"window,omitempty"`
	Burst     int    `json:"burst,omitempty"`
	Algorithm string `json:"algorithm,omitempty"` // token_bucket, sliding_window, fixed_window
}

// RateLimitResponse represents the response for a rate limit check
type RateLimitResponse struct {
	Allowed    bool   `json:"allowed"`
	Remaining  int    `json:"remaining"`
	Limit      int    `json:"limit"`
	ResetAt    int64  `json:"reset_at"`
	RetryAfter int    `json:"retry_after,omitempty"` // seconds until request might be allowed
	Key        string `json:"key"`
	Algorithm  string `json:"algorithm"`
}

// RateLimitStatus represents the current state of a rate limiter
type RateLimitStatus struct {
	Key           string    `json:"key"`
	Algorithm     string    `json:"algorithm"`
	Limit         int       `json:"limit"`
	Remaining     int       `json:"remaining"`
	Used          int       `json:"used"`
	ResetAt       int64     `json:"reset_at"`
	WindowStart   int64     `json:"window_start,omitempty"`
	WindowEnd     int64     `json:"window_end,omitempty"`
	TokensPerSec  float64   `json:"tokens_per_sec,omitempty"`
	BucketSize    int       `json:"bucket_size,omitempty"`
	LastRefill    time.Time `json:"last_refill,omitempty"`
}

// HealthResponse represents the health check response
type HealthResponse struct {
	Status  string            `json:"status"`
	Version string            `json:"version"`
	Checks  map[string]string `json:"checks"`
}

// ErrorResponse represents an error response
type ErrorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Algorithm type constants
const (
	AlgorithmTokenBucket   = "token_bucket"
	AlgorithmSlidingWindow = "sliding_window"
	AlgorithmFixedWindow   = "fixed_window"
)

// RateLimitConfig holds configuration for rate limiting
type RateLimitConfig struct {
	Limit     int           `json:"limit"`
	Window    time.Duration `json:"window"`
	Burst     int           `json:"burst"`      // For token bucket
	RefillRate float64      `json:"refill_rate"` // Tokens per second for token bucket
	Algorithm string        `json:"algorithm"`
}

// NewDefaultConfig creates a default rate limit configuration
func NewDefaultConfig() *RateLimitConfig {
	return &RateLimitConfig{
		Limit:      100,
		Window:     time.Minute,
		Burst:      10,
		RefillRate: 10.0,
		Algorithm:  AlgorithmTokenBucket,
	}
}
