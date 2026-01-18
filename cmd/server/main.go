package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/example/rate-limiter/internal/algorithm"
	"github.com/example/rate-limiter/internal/config"
	grpcHandler "github.com/example/rate-limiter/internal/handler/grpc"
	httpHandler "github.com/example/rate-limiter/internal/handler/http"
	"github.com/example/rate-limiter/internal/metrics"
	"github.com/example/rate-limiter/internal/repository"
	"github.com/example/rate-limiter/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	pb "github.com/example/rate-limiter/api/proto/ratelimiter/v1"
)

func main() {
	// Load configuration
	cfg := config.Load()

	// Initialize logger
	logger := initLogger(cfg.LogLevel)
	defer logger.Sync()

	logger.Info("Starting rate limiter service",
		zap.String("http_port", cfg.HTTPPort),
		zap.String("grpc_port", cfg.GRPCPort),
		zap.String("algorithm", cfg.Algorithm),
		zap.Bool("dev_mode", cfg.DevMode),
	)

	// Initialize Redis client (or mock for dev mode)
	var redisClient algorithm.RedisClient
	var redisRepo *repository.RedisRepository

	if cfg.DevMode {
		logger.Warn("Running in DEVELOPMENT MODE with in-memory storage - not suitable for production!")
		redisClient = algorithm.NewMockRedisClient()
	} else {
		var err error
		redisRepo, err = repository.NewRedisRepository(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
		if err != nil {
			logger.Fatal("Failed to connect to Redis. Set DEV_MODE=true to run without Redis.", zap.Error(err))
		}
		defer redisRepo.Close()
		redisClient = redisRepo
		logger.Info("Connected to Redis", zap.String("addr", cfg.RedisAddr))
	}

	// Initialize metrics
	var m *metrics.Metrics
	if cfg.MetricsEnabled {
		m = metrics.NewMetrics("rate_limiter")
		logger.Info("Prometheus metrics enabled", zap.String("port", cfg.MetricsPort))
	}

	// Initialize service
	svc := service.NewRateLimiterService(cfg, redisClient, logger, m)

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start HTTP server
	httpServer := startHTTPServer(cfg, svc, logger)

	// Start gRPC server
	grpcServer, grpcListener := startGRPCServer(cfg, svc, logger)

	// Start metrics server if enabled
	var metricsServer *http.Server
	if cfg.MetricsEnabled {
		metricsServer = startMetricsServer(cfg, logger)
	}

	// Wait for shutdown signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	<-sigCh
	logger.Info("Shutdown signal received, initiating graceful shutdown...")

	// Create shutdown context with timeout
	shutdownCtx, shutdownCancel := context.WithTimeout(ctx, cfg.ShutdownTimeout)
	defer shutdownCancel()

	// Shutdown HTTP server
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown error", zap.Error(err))
	} else {
		logger.Info("HTTP server stopped")
	}

	// Shutdown gRPC server
	grpcServer.GracefulStop()
	grpcListener.Close()
	logger.Info("gRPC server stopped")

	// Shutdown metrics server
	if metricsServer != nil {
		if err := metricsServer.Shutdown(shutdownCtx); err != nil {
			logger.Error("Metrics server shutdown error", zap.Error(err))
		} else {
			logger.Info("Metrics server stopped")
		}
	}

	logger.Info("Service shutdown complete")
}

func initLogger(level string) *zap.Logger {
	var zapLevel zapcore.Level
	switch level {
	case "debug":
		zapLevel = zapcore.DebugLevel
	case "info":
		zapLevel = zapcore.InfoLevel
	case "warn":
		zapLevel = zapcore.WarnLevel
	case "error":
		zapLevel = zapcore.ErrorLevel
	default:
		zapLevel = zapcore.InfoLevel
	}

	config := zap.Config{
		Level:            zap.NewAtomicLevelAt(zapLevel),
		Development:      false,
		Encoding:         "json",
		EncoderConfig:    zap.NewProductionEncoderConfig(),
		OutputPaths:      []string{"stdout"},
		ErrorOutputPaths: []string{"stderr"},
	}

	logger, err := config.Build()
	if err != nil {
		panic(fmt.Sprintf("Failed to initialize logger: %v", err))
	}

	return logger
}

func startHTTPServer(cfg *config.Config, svc *service.RateLimiterService, logger *zap.Logger) *http.Server {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())

	// Add request logging middleware
	router.Use(func(c *gin.Context) {
		start := time.Now()
		c.Next()
		logger.Debug("HTTP request",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("duration", time.Since(start)),
		)
	})

	// Register routes
	handler := httpHandler.NewHandler(svc, logger)
	handler.RegisterRoutes(router)

	server := &http.Server{
		Addr:         ":" + cfg.HTTPPort,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Info("Starting HTTP server", zap.String("addr", server.Addr))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("HTTP server failed", zap.Error(err))
		}
	}()

	return server
}

func startGRPCServer(cfg *config.Config, svc *service.RateLimiterService, logger *zap.Logger) (*grpc.Server, net.Listener) {
	listener, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		logger.Fatal("Failed to listen for gRPC", zap.Error(err))
	}

	server := grpc.NewServer()

	// Register rate limiter service
	handler := grpcHandler.NewHandler(svc, logger)
	pb.RegisterRateLimiterServiceServer(server, handler)

	// Register health service
	healthServer := health.NewServer()
	grpc_health_v1.RegisterHealthServer(server, healthServer)
	healthServer.SetServingStatus("ratelimiter.v1.RateLimiterService", grpc_health_v1.HealthCheckResponse_SERVING)

	// Register reflection for debugging
	reflection.Register(server)

	go func() {
		logger.Info("Starting gRPC server", zap.String("addr", listener.Addr().String()))
		if err := server.Serve(listener); err != nil {
			logger.Fatal("gRPC server failed", zap.Error(err))
		}
	}()

	return server, listener
}

func startMetricsServer(cfg *config.Config, logger *zap.Logger) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())

	server := &http.Server{
		Addr:    ":" + cfg.MetricsPort,
		Handler: mux,
	}

	go func() {
		logger.Info("Starting metrics server", zap.String("addr", server.Addr))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("Metrics server failed", zap.Error(err))
		}
	}()

	return server
}
