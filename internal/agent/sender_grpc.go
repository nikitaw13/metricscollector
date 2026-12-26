package agent

import (
	"context"

	"github.com/nikitaw13/metricscollector/internal/model"
	pb "github.com/nikitaw13/metricscollector/internal/proto"
	"go.uber.org/zap"
	"google.golang.org/grpc/metadata"
)

// SenderGRPC sends collected metrics as a gRPC UpdateMetrics batch.
type SenderGRPC struct {
	client      pb.MetricsClient
	grpcAddress string
	logger      *zap.Logger
}

// NewSenderGRPC creates a SenderGRPC with the given client and server address.
func NewSenderGRPC(client pb.MetricsClient, grpcAddress string, logger *zap.Logger) *SenderGRPC {
	return &SenderGRPC{
		client:      client,
		grpcAddress: grpcAddress,
		logger:      logger,
	}
}

// SendBatch converts the metric batch to pb.Metric values and sends them in a single UpdateMetrics RPC.
func (s *SenderGRPC) SendBatch(ctx context.Context, metrics []model.Metric) {
	if len(metrics) == 0 {
		return
	}
	pbMetrics := make([]*pb.Metric, 0, len(metrics))

	for _, metric := range metrics {
		pbMetric := &pb.Metric{}
		pbMetric.SetId(metric.ID)

		switch metric.Type {
		case model.Gauge:
			pbMetric.SetType(pb.Metric_GAUGE)
			if metric.Value == nil {
				s.logger.Warn("the metric value is null", zap.String("metric_id", metric.ID))
				continue
			}
			pbMetric.SetValue(*metric.Value)
		case model.Counter:
			pbMetric.SetType(pb.Metric_COUNTER)
			if metric.Delta == nil {
				s.logger.Warn("the metric delta is null", zap.String("metric_id", metric.ID))
				continue
			}
			pbMetric.SetDelta(*metric.Delta)
		default:
			s.logger.Warn("wrong metric type",
				zap.String("metric_id", metric.ID),
				zap.String("metric_type", metric.Type),
			)
			continue
		}
		pbMetrics = append(pbMetrics, pbMetric)
	}

	if len(pbMetrics) == 0 {
		return
	}

	req := pb.UpdateMetricsRequest_builder{
		Metrics: pbMetrics,
	}.Build()
	timeoutCtx, cancel := context.WithTimeout(ctx, grpcTimeout)
	defer cancel()

	localIP, err := getLocalIP(s.grpcAddress)
	if err != nil {
		s.logger.Error("failed to get local ip", zap.Error(err))
		return
	}

	md := metadata.New(map[string]string{trustedIP: localIP.String()})
	ctxOutgoing := metadata.NewOutgoingContext(timeoutCtx, md)

	_, err = s.client.UpdateMetrics(ctxOutgoing, req)
	if err != nil {
		s.logger.Warn("update metrics failed", zap.Error(err))
	}
}
