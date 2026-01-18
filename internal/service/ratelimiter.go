package service

import (
	"context"
	"fmt"
	"time"

	"github.com/example/rate-limiter/internal/algorithm"
	"github.com/example/rate-limiter/internal/config"
	"github.com/example/rate-limiter/internal/metrics"
	"github.com/example/rate-limiter/pkg/models"
	"go.uber.org/zap"
)

// RateLimiterService handles rate limiting business logic
type RateLimiterService struct {
	config     *config.Config
	algorithms map[string]algorithm.RateLimiter
	logger     *zap.Logger
	metrics    *metrics.Metrics
}

// NewRateLimiterService creates a new rate limiter service
func NewRateLimiterService(
	cfg *config.Config,
	redisClient algorithm.RedisClient,
	logger *zap.Logger,
	m *metrics.Metrics,
) *RateLimiterService {
	algorithms := map[string]algorithm.RateLimiter{
		models.AlgorithmTokenBucket:   algorithm.NewTokenBucket(redisClient),
		models.AlgorithmSlidingWindow: algorithm.NewSlidingWindow(redisClient),
		models.AlgorithmFixedWindow:   algorithm.NewFixedWindow(redisClient),
	}

	return &RateLimiterService{
		config:     cfg,
		algorithms: algorithms,
		logger:     logger,
		metrics:    m,
	}
}

// Check checks if a request is allowed
func (s *RateLimiterService) Check(ctx context.Context, req *models.RateLimitRequest) (*models.RateLimitResponse, error) {
	start := time.Now()

	// Determine the algorithm to use
	algo := req.Algorithm
	if algo == "" {
		algo = s.config.Algorithm
	}

	rateLimiter, ok := s.algorithms[algo]
	if !ok {
		return nil, fmt.Errorf("unknown algorithm: %s", algo)
	}

	// Build rate limit config from request
	cfg := s.buildConfig(req)

	// Build the key
	key := s.buildKey(req)

	// Check rate limit
	response, err := rateLimiter.Allow(ctx, key, cfg)
	if err != nil {
		s.logger.Error("rate limit check failed",
			zap.String("key", key),
			zap.String("algorithm", algo),
			zap.Error(err),
		)
		if s.metrics != nil {
			s.metrics.RecordError(algo)
		}
		return nil, fmt.Errorf("rate limit check failed: %w", err)
	}

	// Record metrics
	if s.metrics != nil {
		s.metrics.RecordCheck(algo, response.Allowed)
		s.metrics.RecordLatency(algo, time.Since(start))
	}

	s.logger.Debug("rate limit check completed",
		zap.String("key", key),
		zap.String("algorithm", algo),
		zap.Bool("allowed", response.Allowed),
		zap.Int("remaining", response.Remaining),
	)

	return response, nil
}

// Status returns the current rate limit status for a key
func (s *RateLimiterService) Status(ctx context.Context, key string, algo string) (*models.RateLimitStatus, error) {
	if algo == "" {
		algo = s.config.Algorithm
	}

	rateLimiter, ok := s.algorithms[algo]
	if !ok {
		return nil, fmt.Errorf("unknown algorithm: %s", algo)
	}

	cfg := &models.RateLimitConfig{
		Limit:      s.config.DefaultLimit,
		Window:     s.config.DefaultWindow,
		Burst:      s.config.DefaultBurst,
		RefillRate: s.config.DefaultRefill,
		Algorithm:  algo,
	}

	status, err := rateLimiter.Status(ctx, key, cfg)
	if err != nil {
		s.logger.Error("failed to get rate limit status",
			zap.String("key", key),
			zap.String("algorithm", algo),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to get status: %w", err)
	}

	return status, nil
}

// Reset resets the rate limit for a key
func (s *RateLimiterService) Reset(ctx context.Context, key string, algo string) error {
	if algo == "" {
		algo = s.config.Algorithm
	}

	rateLimiter, ok := s.algorithms[algo]
	if !ok {
		return fmt.Errorf("unknown algorithm: %s", algo)
	}

	if err := rateLimiter.Reset(ctx, key); err != nil {
		s.logger.Error("failed to reset rate limit",
			zap.String("key", key),
			zap.String("algorithm", algo),
			zap.Error(err),
		)
		return fmt.Errorf("failed to reset: %w", err)
	}

	s.logger.Info("rate limit reset",
		zap.String("key", key),
		zap.String("algorithm", algo),
	)

	return nil
}

// buildKey constructs the rate limit key from the request
func (s *RateLimiterService) buildKey(req *models.RateLimitRequest) string {
	if req.Key != "" {
		return req.Key
	}

	// Prefer user ID over IP
	if req.UserID != "" {
		return fmt.Sprintf("user:%s", req.UserID)
	}

	if req.IP != "" {
		return fmt.Sprintf("ip:%s", req.IP)
	}

	return "default"
}

// buildConfig constructs rate limit config from request with defaults
func (s *RateLimiterService) buildConfig(req *models.RateLimitRequest) *models.RateLimitConfig {
	cfg := &models.RateLimitConfig{
		Limit:      s.config.DefaultLimit,
		Window:     s.config.DefaultWindow,
		Burst:      s.config.DefaultBurst,
		RefillRate: s.config.DefaultRefill,
		Algorithm:  s.config.Algorithm,
	}

	if req.Limit > 0 {
		cfg.Limit = req.Limit
	}

	if req.Window != "" {
		if duration, err := time.ParseDuration(req.Window); err == nil {
			cfg.Window = duration
		}
	}

	if req.Burst > 0 {
		cfg.Burst = req.Burst
	}

	if req.Algorithm != "" {
		cfg.Algorithm = req.Algorithm
	}

	return cfg
}

// GetAlgorithms returns available algorithms
func (s *RateLimiterService) GetAlgorithms() []string {
	return []string{
		models.AlgorithmTokenBucket,
		models.AlgorithmSlidingWindow,
		models.AlgorithmFixedWindow,
	}
}
