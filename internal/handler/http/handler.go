package http

import (
	"fmt"
	"net/http"

	"github.com/example/rate-limiter/internal/service"
	"github.com/example/rate-limiter/pkg/models"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Handler handles HTTP requests for rate limiting
type Handler struct {
	service *service.RateLimiterService
	logger  *zap.Logger
}

// NewHandler creates a new HTTP handler
func NewHandler(svc *service.RateLimiterService, logger *zap.Logger) *Handler {
	return &Handler{
		service: svc,
		logger:  logger,
	}
}

// RegisterRoutes registers all HTTP routes
func (h *Handler) RegisterRoutes(r *gin.Engine) {
	api := r.Group("/api/v1")
	{
		api.POST("/check", h.Check)
		api.GET("/status/:key", h.Status)
		api.POST("/reset/:key", h.Reset)
		api.GET("/algorithms", h.ListAlgorithms)
	}

	// Health check endpoints
	r.GET("/health", h.HealthCheck)
	r.GET("/ready", h.ReadyCheck)
}

// Check handles rate limit check requests
// @Summary Check if request is allowed
// @Description Check if a request is allowed based on rate limiting rules
// @Tags ratelimit
// @Accept json
// @Produce json
// @Param request body models.RateLimitRequest true "Rate limit check request"
// @Success 200 {object} models.RateLimitResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 429 {object} models.RateLimitResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/check [post]
func (h *Handler) Check(c *gin.Context) {
	var req models.RateLimitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "invalid_request",
			Code:    "INVALID_REQUEST",
			Message: err.Error(),
		})
		return
	}

	// Extract IP from request if not provided
	if req.IP == "" {
		req.IP = c.ClientIP()
	}

	response, err := h.service.Check(c.Request.Context(), &req)
	if err != nil {
		h.logger.Error("check failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "internal_error",
			Code:    "INTERNAL_ERROR",
			Message: err.Error(),
		})
		return
	}

	// Set rate limit headers
	c.Header("X-RateLimit-Limit", intToString(response.Limit))
	c.Header("X-RateLimit-Remaining", intToString(response.Remaining))
	c.Header("X-RateLimit-Reset", int64ToString(response.ResetAt))

	if !response.Allowed {
		c.Header("Retry-After", intToString(response.RetryAfter))
		c.JSON(http.StatusTooManyRequests, response)
		return
	}

	c.JSON(http.StatusOK, response)
}

// Status returns the current rate limit status for a key
// @Summary Get rate limit status
// @Description Get the current rate limit status for a specific key
// @Tags ratelimit
// @Produce json
// @Param key path string true "Rate limit key"
// @Param algorithm query string false "Algorithm to use" Enums(token_bucket, sliding_window, fixed_window)
// @Success 200 {object} models.RateLimitStatus
// @Failure 400 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/status/{key} [get]
func (h *Handler) Status(c *gin.Context) {
	key := c.Param("key")
	if key == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "missing_key",
			Code:    "MISSING_KEY",
			Message: "key parameter is required",
		})
		return
	}

	algo := c.Query("algorithm")

	status, err := h.service.Status(c.Request.Context(), key, algo)
	if err != nil {
		h.logger.Error("status check failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "internal_error",
			Code:    "INTERNAL_ERROR",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, status)
}

// Reset resets the rate limit for a key
// @Summary Reset rate limit
// @Description Reset the rate limit counter for a specific key
// @Tags ratelimit
// @Produce json
// @Param key path string true "Rate limit key"
// @Param algorithm query string false "Algorithm to use" Enums(token_bucket, sliding_window, fixed_window)
// @Success 200 {object} map[string]string
// @Failure 400 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/reset/{key} [post]
func (h *Handler) Reset(c *gin.Context) {
	key := c.Param("key")
	if key == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:   "missing_key",
			Code:    "MISSING_KEY",
			Message: "key parameter is required",
		})
		return
	}

	algo := c.Query("algorithm")

	if err := h.service.Reset(c.Request.Context(), key, algo); err != nil {
		h.logger.Error("reset failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:   "internal_error",
			Code:    "INTERNAL_ERROR",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "rate limit reset successfully",
		"key":     key,
	})
}

// ListAlgorithms returns available rate limiting algorithms
// @Summary List available algorithms
// @Description Get a list of available rate limiting algorithms
// @Tags ratelimit
// @Produce json
// @Success 200 {object} map[string][]string
// @Router /api/v1/algorithms [get]
func (h *Handler) ListAlgorithms(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"algorithms": h.service.GetAlgorithms(),
	})
}

// HealthCheck returns the service health status
// @Summary Health check
// @Description Returns the health status of the service
// @Tags health
// @Produce json
// @Success 200 {object} models.HealthResponse
// @Router /health [get]
func (h *Handler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, models.HealthResponse{
		Status:  "healthy",
		Version: "1.0.0",
		Checks: map[string]string{
			"service": "ok",
		},
	})
}

// ReadyCheck returns the service readiness status
// @Summary Readiness check
// @Description Returns the readiness status of the service
// @Tags health
// @Produce json
// @Success 200 {object} models.HealthResponse
// @Failure 503 {object} models.HealthResponse
// @Router /ready [get]
func (h *Handler) ReadyCheck(c *gin.Context) {
	c.JSON(http.StatusOK, models.HealthResponse{
		Status:  "ready",
		Version: "1.0.0",
		Checks: map[string]string{
			"service": "ready",
		},
	})
}

// Helper functions
func intToString(n int) string {
	return fmt.Sprintf("%d", n)
}

func int64ToString(n int64) string {
	return fmt.Sprintf("%d", n)
}
