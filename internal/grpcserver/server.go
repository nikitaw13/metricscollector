package grpcserver

import (
	"context"
	"strings"

	"github.com/nikitaw13/metricscollector/internal/model"
	pb "github.com/nikitaw13/metricscollector/internal/proto"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"time"
)

// Server implements the pb.MetricsServer interface.
type Server struct {
	service Service
	auditor Auditor
	pb.UnimplementedMetricsServer
	logger *zap.Logger
}

// NewServer creates a gRPC metrics server backed by the given service and auditor.
func NewServer(service Service, auditor Auditor, logger *zap.Logger) *Server {
	return &Server{
		service: service,
		auditor: auditor,
		logger:  logger,
	}
}

// UpdateMetrics converts a batch of pb metrics to the domain model
// and stores them via the service layer.
func (s *Server) UpdateMetrics(
	ctx context.Context,
	req *pb.UpdateMetricsRequest,
) (*pb.UpdateMetricsResponse, error) {
	var modelMetrics []model.Metric
	var metric model.Metric

	for _, pbMetric := range req.GetMetrics() {
		switch pbMetric.GetType() {
		case pb.Metric_GAUGE:
			metric.ID = pbMetric.GetId()
			metric.Type = model.Gauge
			val := pbMetric.GetValue()
			metric.Value = &val
		case pb.Metric_COUNTER:
			metric.ID = pbMetric.GetId()
			metric.Type = model.Counter
			delta := pbMetric.GetDelta()
			metric.Delta = &delta
		default:
			s.logger.Debug("wrong metric type", zap.String("type", pbMetric.GetType().String()))
			return nil, status.Errorf(codes.InvalidArgument, "wrong metric type: %s", pbMetric.GetType())
		}
		err := metric.ValidateForUpdate()
		if err != nil {
			s.logger.Debug("wrong metric values", zap.Error(err))
			return nil, status.Errorf(codes.InvalidArgument, "wrong metric values")
		}
		modelMetrics = append(modelMetrics, metric)
		metric = model.Metric{}
	}

	err := s.service.UpdateMetricsBatch(ctx, modelMetrics)
	if err != nil {
		s.logger.Error("error while updating metrics", zap.Error(err))
		return nil, status.Errorf(codes.Internal, "internal error while updating metrics")
	}

	host := clientIPFromMetadata(ctx)
	if err := s.auditor.Notify(time.Now().Unix(), modelMetrics, host); err != nil {
		s.logger.Error("failed to notify the auditor", zap.Error(err))
	}

	return &pb.UpdateMetricsResponse{}, nil
}

// clientIPFromMetadata returns the client IP from the X-Real-IP metadata,
// or an empty string when the metadata is absent.
func clientIPFromMetadata(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	values := md.Get("X-Real-IP")
	if len(values) == 0 {
		return ""
	}
	return strings.TrimSpace(values[0])
}
