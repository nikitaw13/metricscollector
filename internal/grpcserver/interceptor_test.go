package grpcserver

import (
	"context"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestTrustedSubnetInterceptor(t *testing.T) {
	t.Parallel()
	_, trustedSubnet, err := net.ParseCIDR("192.168.1.0/24")
	require.NoError(t, err)

	tests := []struct {
		name       string
		clientIP   string
		code       codes.Code
		handlerHit bool
	}{
		{
			name:       "ip inside the subnet",
			clientIP:   "192.168.1.10",
			code:       codes.OK,
			handlerHit: true,
		},
		{
			name:       "ip outside the subnet",
			clientIP:   "10.0.0.1",
			code:       codes.PermissionDenied,
			handlerHit: false,
		},
		{
			name:       "missing ip",
			clientIP:   "",
			code:       codes.PermissionDenied,
			handlerHit: false,
		},
		{
			name:       "invalid ip",
			clientIP:   "rubbish",
			code:       codes.PermissionDenied,
			handlerHit: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			if tt.clientIP != "" {
				ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("X-Real-IP", tt.clientIP))
			}

			handlerHit := false
			handler := func(ctx context.Context, req any) (any, error) {
				handlerHit = true
				return "ok", nil
			}

			resp, err := TrustedSubnetInterceptor(ctx, nil, &grpc.UnaryServerInfo{}, trustedSubnet, handler)

			assert.Equal(t, tt.code, status.Code(err))
			assert.Equal(t, tt.handlerHit, handlerHit)
			if tt.code == codes.OK {
				assert.Equal(t, "ok", resp)
			}
		})
	}
}
