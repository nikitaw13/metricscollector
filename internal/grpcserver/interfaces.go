package grpcserver

import (
	"context"

	"github.com/nikitaw13/metricscollector/internal/model"
)

// Service is the storage contract used by the gRPC metrics server.
type Service interface {
	UpdateMetricsBatch(ctx context.Context, metrics []model.Metric) error
}

// Auditor notifies observers about accepted metric updates.
type Auditor interface {
	Notify(timestamp int64, metrics []model.Metric, ipAddress string) error
}
