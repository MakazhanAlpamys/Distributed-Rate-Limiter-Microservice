package grpc

import (
	"context"

	pb "github.com/example/rate-limiter/api/proto/ratelimiter/v1"
	"github.com/example/rate-limiter/internal/service"
	"github.com/example/rate-limiter/pkg/models"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Handler implements the gRPC RateLimiterServiceServer interface
type Handler struct {
	pb.UnimplementedRateLimiterServiceServer
	service *service.RateLimiterService
	logger  *zap.Logger
}

// NewHandler creates a new gRPC handler
func NewHandler(svc *service.RateLimiterService, logger *zap.Logger) *Handler {
	return &Handler{
		service: svc,
		logger:  logger,
	}
}

// Check implements the Check RPC
func (h *Handler) Check(ctx context.Context, req *pb.CheckRequest) (*pb.CheckResponse, error) {
	if req.Key == "" {
		return nil, status.Error(codes.InvalidArgument, "key is required")
	}

	rateLimitReq := &models.RateLimitRequest{
		Key:       req.Key,
		UserID:    req.UserId,
		IP:        req.Ip,
		Limit:     int(req.Limit),
		Window:    req.Window,
		Burst:     int(req.Burst),
		Algorithm: req.Algorithm,
	}

	response, err := h.service.Check(ctx, rateLimitReq)
	if err != nil {
		h.logger.Error("gRPC check failed", zap.Error(err))
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &pb.CheckResponse{
		Allowed:    response.Allowed,
		Remaining:  int32(response.Remaining),
		Limit:      int32(response.Limit),
		ResetAt:    response.ResetAt,
		RetryAfter: int32(response.RetryAfter),
		Key:        response.Key,
		Algorithm:  response.Algorithm,
	}, nil
}

// GetStatus implements the GetStatus RPC
func (h *Handler) GetStatus(ctx context.Context, req *pb.GetStatusRequest) (*pb.GetStatusResponse, error) {
	if req.Key == "" {
		return nil, status.Error(codes.InvalidArgument, "key is required")
	}

	statusResp, err := h.service.Status(ctx, req.Key, req.Algorithm)
	if err != nil {
		h.logger.Error("gRPC get status failed", zap.Error(err))
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &pb.GetStatusResponse{
		Key:          statusResp.Key,
		Algorithm:    statusResp.Algorithm,
		Limit:        int32(statusResp.Limit),
		Remaining:    int32(statusResp.Remaining),
		Used:         int32(statusResp.Used),
		ResetAt:      statusResp.ResetAt,
		WindowStart:  statusResp.WindowStart,
		WindowEnd:    statusResp.WindowEnd,
		TokensPerSec: statusResp.TokensPerSec,
		BucketSize:   int32(statusResp.BucketSize),
	}, nil
}

// Reset implements the Reset RPC
func (h *Handler) Reset(ctx context.Context, req *pb.ResetRequest) (*pb.ResetResponse, error) {
	if req.Key == "" {
		return nil, status.Error(codes.InvalidArgument, "key is required")
	}

	err := h.service.Reset(ctx, req.Key, req.Algorithm)
	if err != nil {
		h.logger.Error("gRPC reset failed", zap.Error(err))
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &pb.ResetResponse{
		Success: true,
		Message: "rate limit reset successfully",
		Key:     req.Key,
	}, nil
}

// ListAlgorithms implements the ListAlgorithms RPC
func (h *Handler) ListAlgorithms(ctx context.Context, req *pb.ListAlgorithmsRequest) (*pb.ListAlgorithmsResponse, error) {
	return &pb.ListAlgorithmsResponse{
		Algorithms: h.service.GetAlgorithms(),
	}, nil
}
