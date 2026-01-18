package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics holds all Prometheus metrics for the rate limiter
type Metrics struct {
	// Request metrics
	requestsTotal   *prometheus.CounterVec
	requestsAllowed *prometheus.CounterVec
	requestsDenied  *prometheus.CounterVec

	// Latency metrics
	requestDuration *prometheus.HistogramVec

	// Error metrics
	errorsTotal *prometheus.CounterVec

	// Current state metrics
	currentTokens *prometheus.GaugeVec
}

// NewMetrics creates and registers all metrics
func NewMetrics(namespace string) *Metrics {
	if namespace == "" {
		namespace = "rate_limiter"
	}

	m := &Metrics{
		requestsTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "requests_total",
				Help:      "Total number of rate limit requests",
			},
			[]string{"algorithm"},
		),
		requestsAllowed: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "requests_allowed_total",
				Help:      "Total number of allowed requests",
			},
			[]string{"algorithm"},
		),
		requestsDenied: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "requests_denied_total",
				Help:      "Total number of denied requests",
			},
			[]string{"algorithm"},
		),
		requestDuration: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: namespace,
				Name:      "request_duration_seconds",
				Help:      "Duration of rate limit check in seconds",
				Buckets:   prometheus.DefBuckets,
			},
			[]string{"algorithm"},
		),
		errorsTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "errors_total",
				Help:      "Total number of errors",
			},
			[]string{"algorithm"},
		),
		currentTokens: promauto.NewGaugeVec(
			prometheus.GaugeOpts{
				Namespace: namespace,
				Name:      "current_tokens",
				Help:      "Current number of available tokens (for token bucket)",
			},
			[]string{"key"},
		),
	}

	return m
}

// RecordCheck records a rate limit check
func (m *Metrics) RecordCheck(algorithm string, allowed bool) {
	m.requestsTotal.WithLabelValues(algorithm).Inc()
	if allowed {
		m.requestsAllowed.WithLabelValues(algorithm).Inc()
	} else {
		m.requestsDenied.WithLabelValues(algorithm).Inc()
	}
}

// RecordLatency records the latency of a rate limit check
func (m *Metrics) RecordLatency(algorithm string, duration time.Duration) {
	m.requestDuration.WithLabelValues(algorithm).Observe(duration.Seconds())
}

// RecordError records an error
func (m *Metrics) RecordError(algorithm string) {
	m.errorsTotal.WithLabelValues(algorithm).Inc()
}

// SetCurrentTokens sets the current token count for a key
func (m *Metrics) SetCurrentTokens(key string, tokens float64) {
	m.currentTokens.WithLabelValues(key).Set(tokens)
}
