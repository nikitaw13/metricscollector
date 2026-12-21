package grpcserver

import (
	"context"

	"github.com/nikitaw13/metricscollector/internal/model"
	pb "github.com/nikitaw13/metricscollector/internal/proto"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Server implements the pb.MetricsServer interface.
type Server struct {
	service Service
	pb.UnimplementedMetricsServer
	logger *zap.Logger
}

// NewServer creates a gRPC metrics server backed by the given service.
func NewServer(service Service, logger *zap.Logger) *Server {
	return &Server{
		service: service,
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
	return &pb.UpdateMetricsResponse{}, nil
}
