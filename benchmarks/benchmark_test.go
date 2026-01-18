package benchmarks

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/example/rate-limiter/internal/algorithm"
	"github.com/example/rate-limiter/pkg/models"
)

// BenchmarkTokenBucket benchmarks the token bucket algorithm
func BenchmarkTokenBucket(b *testing.B) {
	client := algorithm.NewMockRedisClient()
	tb := algorithm.NewTokenBucket(client)
	ctx := context.Background()

	config := &models.RateLimitConfig{
		Limit:      1000000, // High limit to avoid rate limiting during benchmark
		Burst:      1000000,
		RefillRate: 1000000,
		Window:     time.Minute,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		key := fmt.Sprintf("bench-key-%d", i%100)
		_, _ = tb.Allow(ctx, key, config)
	}
}

// BenchmarkSlidingWindow benchmarks the sliding window algorithm
func BenchmarkSlidingWindow(b *testing.B) {
	client := algorithm.NewMockSlidingWindowClient(1000000)
	sw := algorithm.NewSlidingWindow(client)
	ctx := context.Background()

	config := &models.RateLimitConfig{
		Limit:  1000000,
		Window: time.Minute,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		key := fmt.Sprintf("bench-key-%d", i%100)
		_, _ = sw.Allow(ctx, key, config)
	}
}

// BenchmarkFixedWindow benchmarks the fixed window algorithm
func BenchmarkFixedWindow(b *testing.B) {
	client := algorithm.NewMockFixedWindowClient(1000000)
	fw := algorithm.NewFixedWindow(client)
	ctx := context.Background()

	config := &models.RateLimitConfig{
		Limit:  1000000,
		Window: time.Minute,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		key := fmt.Sprintf("bench-key-%d", i%100)
		_, _ = fw.Allow(ctx, key, config)
	}
}

// BenchmarkTokenBucket_SingleKey benchmarks with a single key
func BenchmarkTokenBucket_SingleKey(b *testing.B) {
	client := algorithm.NewMockRedisClient()
	tb := algorithm.NewTokenBucket(client)
	ctx := context.Background()

	config := &models.RateLimitConfig{
		Limit:      1000000,
		Burst:      1000000,
		RefillRate: 1000000,
		Window:     time.Minute,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = tb.Allow(ctx, "single-key", config)
	}
}

// BenchmarkTokenBucket_Parallel benchmarks parallel access
func BenchmarkTokenBucket_Parallel(b *testing.B) {
	client := algorithm.NewMockRedisClient()
	tb := algorithm.NewTokenBucket(client)
	ctx := context.Background()

	config := &models.RateLimitConfig{
		Limit:      1000000,
		Burst:      1000000,
		RefillRate: 1000000,
		Window:     time.Minute,
	}

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			key := fmt.Sprintf("parallel-key-%d", i%100)
			_, _ = tb.Allow(ctx, key, config)
			i++
		}
	})
}

// BenchmarkSlidingWindow_Parallel benchmarks parallel access
func BenchmarkSlidingWindow_Parallel(b *testing.B) {
	client := algorithm.NewMockSlidingWindowClient(1000000)
	sw := algorithm.NewSlidingWindow(client)
	ctx := context.Background()

	config := &models.RateLimitConfig{
		Limit:  1000000,
		Window: time.Minute,
	}

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			key := fmt.Sprintf("parallel-key-%d", i%100)
			_, _ = sw.Allow(ctx, key, config)
			i++
		}
	})
}

// BenchmarkFixedWindow_Parallel benchmarks parallel access
func BenchmarkFixedWindow_Parallel(b *testing.B) {
	client := algorithm.NewMockFixedWindowClient(1000000)
	fw := algorithm.NewFixedWindow(client)
	ctx := context.Background()

	config := &models.RateLimitConfig{
		Limit:  1000000,
		Window: time.Minute,
	}

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			key := fmt.Sprintf("parallel-key-%d", i%100)
			_, _ = fw.Allow(ctx, key, config)
			i++
		}
	})
}

// BenchmarkComparison runs a comparison benchmark of all algorithms
func BenchmarkComparison(b *testing.B) {
	algorithms := []struct {
		name   string
		create func() algorithm.RateLimiter
	}{
		{"TokenBucket", func() algorithm.RateLimiter {
			return algorithm.NewTokenBucket(algorithm.NewMockRedisClient())
		}},
		{"SlidingWindow", func() algorithm.RateLimiter {
			return algorithm.NewSlidingWindow(algorithm.NewMockSlidingWindowClient(1000000))
		}},
		{"FixedWindow", func() algorithm.RateLimiter {
			return algorithm.NewFixedWindow(algorithm.NewMockFixedWindowClient(1000000))
		}},
	}

	ctx := context.Background()
	config := &models.RateLimitConfig{
		Limit:      1000000,
		Burst:      1000000,
		RefillRate: 1000000,
		Window:     time.Minute,
	}

	for _, algo := range algorithms {
		b.Run(algo.name, func(b *testing.B) {
			limiter := algo.create()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = limiter.Allow(ctx, "bench-key", config)
			}
		})
	}
}

// BenchmarkMemory measures memory allocations
func BenchmarkMemory(b *testing.B) {
	algorithms := []struct {
		name   string
		create func() algorithm.RateLimiter
	}{
		{"TokenBucket", func() algorithm.RateLimiter {
			return algorithm.NewTokenBucket(algorithm.NewMockRedisClient())
		}},
		{"SlidingWindow", func() algorithm.RateLimiter {
			return algorithm.NewSlidingWindow(algorithm.NewMockSlidingWindowClient(1000000))
		}},
		{"FixedWindow", func() algorithm.RateLimiter {
			return algorithm.NewFixedWindow(algorithm.NewMockFixedWindowClient(1000000))
		}},
	}

	ctx := context.Background()
	config := &models.RateLimitConfig{
		Limit:      1000000,
		Burst:      1000000,
		RefillRate: 1000000,
		Window:     time.Minute,
	}

	for _, algo := range algorithms {
		b.Run(algo.name, func(b *testing.B) {
			limiter := algo.create()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = limiter.Allow(ctx, "bench-key", config)
			}
		})
	}
}
