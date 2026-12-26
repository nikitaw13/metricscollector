package agent

import (
	"context"
	"testing"

	"github.com/nikitaw13/metricscollector/internal/model"
	pb "github.com/nikitaw13/metricscollector/internal/proto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// mockMetricsClient is a hand-written pb.MetricsClient capturing the last request.
type mockMetricsClient struct {
	calls    int
	lastReq  *pb.UpdateMetricsRequest
	lastMD   metadata.MD
	resp     *pb.UpdateMetricsResponse
	respErr  error
	removeMD bool // when true, no outgoing metadata is registered on the ctx
}

func (m *mockMetricsClient) UpdateMetrics(
	ctx context.Context,
	in *pb.UpdateMetricsRequest,
	opts ...grpc.CallOption,
) (*pb.UpdateMetricsResponse, error) {
	m.calls++
	m.lastReq = in
	md, ok := metadata.FromOutgoingContext(ctx)
	if ok {
		m.lastMD = md
	}
	if m.respErr != nil {
		return nil, m.respErr
	}
	if m.removeMD {
		return &pb.UpdateMetricsResponse{}, nil
	}
	return m.resp, nil
}

func TestNewSenderGRPC(t *testing.T) {
	t.Parallel()
	client := &mockMetricsClient{}
	logger := zap.NewNop()

	sender := NewSenderGRPC(client, "127.0.0.1:50051", logger)

	assert.Equal(t, client, sender.client)
	assert.Equal(t, "127.0.0.1:50051", sender.grpcAddress)
	assert.Equal(t, logger, sender.logger)
}

func TestSenderGRPC_SendBatch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		metrics     []model.Metric
		respErr     error
		wantCalls   int
		wantMetrics []*pb.Metric
	}{
		{
			name:        "empty batch skips the rpc",
			metrics:     nil,
			wantCalls:   0,
			wantMetrics: nil,
		},
		{
			name: "batch is converted and sent",
			metrics: []model.Metric{
				{ID: "g1", Type: model.Gauge, Value: new(1.5)},
				{ID: "c1", Type: model.Counter, Delta: int64Ptr(3)},
			},
			wantCalls: 1,
			wantMetrics: []*pb.Metric{
				pb.Metric_builder{Id: "g1", Type: pb.Metric_GAUGE, Value: 1.5}.Build(),
				pb.Metric_builder{Id: "c1", Type: pb.Metric_COUNTER, Delta: 3}.Build(),
			},
		},
		{
			name: "fully filtered batch skips the rpc",
			metrics: []model.Metric{
				{ID: "g1", Type: model.Gauge, Value: nil},
			},
			wantCalls:   0,
			wantMetrics: nil,
		},
		{
			name: "unknown metric type is discarded",
			metrics: []model.Metric{
				{ID: "g1", Type: model.Gauge, Value: new(1.5)},
				{ID: "x1", Type: "rubbish"},
			},
			wantCalls: 1,
			wantMetrics: []*pb.Metric{
				pb.Metric_builder{Id: "g1", Type: pb.Metric_GAUGE, Value: 1.5}.Build(),
			},
		},
		{
			name: "server error does not panic",
			metrics: []model.Metric{
				{ID: "g1", Type: model.Gauge, Value: new(1.5)},
			},
			respErr:     status.Error(codes.PermissionDenied, "access is forbidden"),
			wantCalls:   1,
			wantMetrics: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mockClient := &mockMetricsClient{
				resp:    pb.UpdateMetricsResponse_builder{}.Build(),
				respErr: tt.respErr,
			}
			sender := NewSenderGRPC(mockClient, "127.0.0.1:50051", zap.NewNop())

			sender.SendBatch(t.Context(), tt.metrics)

			assert.Equal(t, tt.wantCalls, mockClient.calls)
			if tt.wantCalls > 0 {
				require.NotNil(t, mockClient.lastReq)
				if tt.wantMetrics != nil {
					require.Len(t, mockClient.lastReq.GetMetrics(), len(tt.wantMetrics))
					for i, want := range tt.wantMetrics {
						got := mockClient.lastReq.GetMetrics()[i]
						assert.Equal(t, want.GetId(), got.GetId())
						assert.Equal(t, want.GetType(), got.GetType())
						assert.Equal(t, want.GetValue(), got.GetValue())
						assert.Equal(t, want.GetDelta(), got.GetDelta())
					}
				}
			}
		})
	}
}

func TestSenderGRPC_SendBatch_Metadata(t *testing.T) {
	t.Parallel()
	mockClient := &mockMetricsClient{
		resp: pb.UpdateMetricsResponse_builder{}.Build(),
	}
	sender := NewSenderGRPC(mockClient, "127.0.0.1:50051", zap.NewNop())

	sender.SendBatch(t.Context(), []model.Metric{
		{ID: "g1", Type: model.Gauge, Value: new(1.5)},
	})

	require.Equal(t, 1, mockClient.calls)
	// X-Real-IP must be present and hold a valid IP.
	values := mockClient.lastMD.Get("X-Real-IP")
	require.NotEmpty(t, values)
	assert.True(t, assertIP(t, values[0]))
}
