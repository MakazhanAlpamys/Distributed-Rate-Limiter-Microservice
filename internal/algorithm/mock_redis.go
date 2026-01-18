package algorithm

import (
	"context"
	"errors"
	"sync"
	"time"
)

// MockRedisClient is a mock implementation of RedisClient for testing
type MockRedisClient struct {
	mu      sync.RWMutex
	data    map[string]interface{}
	expiry  map[string]time.Time
	scripts map[string]func(keys []string, args ...interface{}) (interface{}, error)
}

// NewMockRedisClient creates a new mock Redis client
func NewMockRedisClient() *MockRedisClient {
	return &MockRedisClient{
		data:    make(map[string]interface{}),
		expiry:  make(map[string]time.Time),
		scripts: make(map[string]func(keys []string, args ...interface{}) (interface{}, error)),
	}
}

// Get retrieves a value from the mock store
func (m *MockRedisClient) Get(ctx context.Context, key string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Check if expired
	if exp, ok := m.expiry[key]; ok && time.Now().After(exp) {
		delete(m.data, key)
		delete(m.expiry, key)
		return "", errors.New("key not found")
	}

	if val, ok := m.data[key]; ok {
		switch v := val.(type) {
		case string:
			return v, nil
		default:
			return "", errors.New("wrong type")
		}
	}
	return "", errors.New("key not found")
}

// Set stores a value in the mock store
func (m *MockRedisClient) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.data[key] = value
	if expiration > 0 {
		m.expiry[key] = time.Now().Add(expiration)
	}
	return nil
}

// Incr increments a counter
func (m *MockRedisClient) Incr(ctx context.Context, key string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var current int64
	if val, ok := m.data[key]; ok {
		switch v := val.(type) {
		case int64:
			current = v
		case int:
			current = int64(v)
		}
	}
	current++
	m.data[key] = current
	return current, nil
}

// Expire sets expiration on a key
func (m *MockRedisClient) Expire(ctx context.Context, key string, expiration time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.expiry[key] = time.Now().Add(expiration)
	return nil
}

// Del deletes keys
func (m *MockRedisClient) Del(ctx context.Context, keys ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, key := range keys {
		delete(m.data, key)
		delete(m.expiry, key)
	}
	return nil
}

// Eval executes a Lua script (simulated)
func (m *MockRedisClient) Eval(ctx context.Context, script string, keys []string, args ...interface{}) (interface{}, error) {
	// For testing, we simulate the behavior based on the script content
	// This is a simplified simulation

	if len(keys) == 0 {
		return nil, errors.New("no keys provided")
	}

	// Simulate token bucket script
	if len(args) >= 4 {
		bucketSize := toFloat64(args[0])
		now := toFloat64(args[2])

		m.mu.Lock()
		defer m.mu.Unlock()

		key := keys[0]

		// Get current state
		var tokens float64 = bucketSize
		if val, ok := m.data[key+":tokens"]; ok {
			tokens = toFloat64(val)
		}

		// Consume token
		allowed := int64(0)
		if tokens >= 1 {
			tokens--
			allowed = 1
		}

		m.data[key+":tokens"] = tokens

		resetAt := int64(now) + 60

		return []interface{}{allowed, int64(tokens), resetAt}, nil
	}

	return nil, errors.New("unsupported script")
}

// TTL returns TTL for a key
func (m *MockRedisClient) TTL(ctx context.Context, key string) (time.Duration, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if exp, ok := m.expiry[key]; ok {
		return time.Until(exp), nil
	}
	return -1, nil
}

// ZAdd adds to sorted set
func (m *MockRedisClient) ZAdd(ctx context.Context, key string, score float64, member string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var set map[string]float64
	if val, ok := m.data[key]; ok {
		set = val.(map[string]float64)
	} else {
		set = make(map[string]float64)
	}
	set[member] = score
	m.data[key] = set
	return nil
}

// ZRemRangeByScore removes members by score range
func (m *MockRedisClient) ZRemRangeByScore(ctx context.Context, key string, min, max string) error {
	// Simplified implementation
	return nil
}

// ZCard returns set cardinality
func (m *MockRedisClient) ZCard(ctx context.Context, key string) (int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if val, ok := m.data[key]; ok {
		set := val.(map[string]float64)
		return int64(len(set)), nil
	}
	return 0, nil
}

// ZCount counts members in score range
func (m *MockRedisClient) ZCount(ctx context.Context, key string, min, max string) (int64, error) {
	return m.ZCard(ctx, key)
}

// Ping checks connectivity
func (m *MockRedisClient) Ping(ctx context.Context) error {
	return nil
}

// Reset clears all data (for testing)
func (m *MockRedisClient) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data = make(map[string]interface{})
	m.expiry = make(map[string]time.Time)
}

func toFloat64(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case int64:
		return float64(val)
	case int:
		return float64(val)
	default:
		return 0
	}
}
