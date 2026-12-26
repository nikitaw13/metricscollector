package agent

import (
	"context"

	"github.com/nikitaw13/metricscollector/internal/model"
)

// Sender sends a batch of collected metrics to the server over the configured transport.
type Sender interface {
	SendBatch(ctx context.Context, metrics []model.Metric)
}
