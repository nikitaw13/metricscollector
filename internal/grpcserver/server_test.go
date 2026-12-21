package grpcserver

import (
	"context"
	"testing"

	"github.com/nikitaw13/metricscollector/internal/mocks"
	"github.com/nikitaw13/metricscollector/internal/model"
	pb "github.com/nikitaw13/metricscollector/internal/proto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestNewServer(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	service := mocks.NewMockService(ctrl)
	logger := zap.NewNop()

	srv := NewServer(service, logger)

	assert.NotNil(t, srv)
	assert.Equal(t, service, srv.service)
	assert.Equal(t, logger, srv.logger)
}

func TestServer_UpdateMetrics(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		metrics   []*pb.Metric
		setupMock func(m *mocks.MockService)
		wantCode  codes.Code
	}{
		{
			name: "valid batch is stored",
			metrics: []*pb.Metric{
				gaugeMetric("g1", 1.5),
				counterMetric("c1", 3),
			},
			setupMock: func(m *mocks.MockService) {
				m.EXPECT().UpdateMetricsBatch(
					gomock.Any(),
					[]model.Metric{
						{ID: "g1", Type: model.Gauge, Value: new(1.5)},
						{ID: "c1", Type: model.Counter, Delta: new(int64(3))},
					},
				).Return(nil)
			},
			wantCode: codes.OK,
		},
		{
			name:     "service failure returns internal error",
			metrics:  []*pb.Metric{gaugeMetric("g1", 1.5)},
			wantCode: codes.Internal,
			setupMock: func(m *mocks.MockService) {
				m.EXPECT().UpdateMetricsBatch(gomock.Any(), gomock.Any()).Return(assert.AnError)
			},
		},
		{
			name:      "invalid metric type is rejected",
			metrics:   []*pb.Metric{invalidTypeMetric("x1")},
			wantCode:  codes.InvalidArgument,
			setupMock: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			mockSvc := mocks.NewMockService(ctrl)

			if tt.setupMock == nil {
				mockSvc.EXPECT().UpdateMetricsBatch(gomock.Any(), gomock.Any()).Times(0)
			} else {
				tt.setupMock(mockSvc)
			}

			srv := NewServer(mockSvc, zap.NewNop())

			req := pb.UpdateMetricsRequest_builder{Metrics: tt.metrics}.Build()
			resp, err := srv.UpdateMetrics(context.Background(), req)

			assert.Equal(t, tt.wantCode, status.Code(err))
			if tt.wantCode == codes.OK {
				require.NotNil(t, resp)
			}
		})
	}
}

// gaugeMetric builds a pb gauge metric with the given id and value.
func gaugeMetric(id string, value float64) *pb.Metric {
	return pb.Metric_builder{
		Id:    id,
		Type:  pb.Metric_GAUGE,
		Value: value,
	}.Build()
}

// counterMetric builds a pb counter metric with the given id and delta.
func counterMetric(id string, delta int64) *pb.Metric {
	return pb.Metric_builder{
		Id:    id,
		Type:  pb.Metric_COUNTER,
		Delta: delta,
	}.Build()
}

// invalidTypeMetric builds a pb metric with an out-of-range type value.
func invalidTypeMetric(id string) *pb.Metric {
	return pb.Metric_builder{
		Id:   id,
		Type: pb.Metric_MType(99),
	}.Build()
}
