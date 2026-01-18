package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds all application configuration
type Config struct {
	// Server settings
	HTTPPort string
	GRPCPort string

	// Redis settings
	RedisAddr     string
	RedisPassword string
	RedisDB       int

	// Rate limiting defaults
	DefaultLimit   int
	DefaultWindow  time.Duration
	DefaultBurst   int
	DefaultRefill  float64
	Algorithm      string // "token_bucket", "sliding_window", "fixed_window"

	// Logging
	LogLevel string

	// Metrics
	MetricsEnabled bool
	MetricsPort    string

	// Graceful shutdown timeout
	ShutdownTimeout time.Duration

	// Development mode (uses in-memory storage instead of Redis)
	DevMode bool
}

// Load reads configuration from environment variables with defaults
func Load() *Config {
	return &Config{
		HTTPPort:        getEnv("HTTP_PORT", "8080"),
		GRPCPort:        getEnv("GRPC_PORT", "9090"),
		RedisAddr:       getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:   getEnv("REDIS_PASSWORD", ""),
		RedisDB:         getEnvAsInt("REDIS_DB", 0),
		DefaultLimit:    getEnvAsInt("DEFAULT_LIMIT", 100),
		DefaultWindow:   getEnvAsDuration("DEFAULT_WINDOW", time.Minute),
		DefaultBurst:    getEnvAsInt("DEFAULT_BURST", 10),
		DefaultRefill:   getEnvAsFloat("DEFAULT_REFILL", 10.0),
		Algorithm:       getEnv("ALGORITHM", "token_bucket"),
		LogLevel:        getEnv("LOG_LEVEL", "info"),
		MetricsEnabled:  getEnvAsBool("METRICS_ENABLED", true),
		MetricsPort:     getEnv("METRICS_PORT", "2112"),
		ShutdownTimeout: getEnvAsDuration("SHUTDOWN_TIMEOUT", 30*time.Second),
		DevMode:         getEnvAsBool("DEV_MODE", false),
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func getEnvAsInt(key string, defaultValue int) int {
	if value, exists := os.LookupEnv(key); exists {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

func getEnvAsFloat(key string, defaultValue float64) float64 {
	if value, exists := os.LookupEnv(key); exists {
		if floatValue, err := strconv.ParseFloat(value, 64); err == nil {
			return floatValue
		}
	}
	return defaultValue
}

func getEnvAsBool(key string, defaultValue bool) bool {
	if value, exists := os.LookupEnv(key); exists {
		if boolValue, err := strconv.ParseBool(value); err == nil {
			return boolValue
		}
	}
	return defaultValue
}

func getEnvAsDuration(key string, defaultValue time.Duration) time.Duration {
	if value, exists := os.LookupEnv(key); exists {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultValue
}
