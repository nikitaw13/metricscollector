package grpcserver

import (
	"context"
	"net"

	"github.com/nikitaw13/metricscollector/internal/netutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// TrustedSubnetInterceptor rejects requests whose X-Real-IP metadata value
// is missing, invalid, or falls outside the trustedSubnet.
func TrustedSubnetInterceptor(
	ctx context.Context,
	req any,
	_ *grpc.UnaryServerInfo,
	trustedSubnet *net.IPNet,
	handler grpc.UnaryHandler,
) (any, error) {
	var sourceIP string
	md, ok := metadata.FromIncomingContext(ctx)
	if ok {
		values := md.Get("X-Real-IP")
		if len(values) > 0 {
			sourceIP = values[0]
		}
	}
	if !netutil.IPInSubnet(trustedSubnet, sourceIP) {
		return nil, status.Error(codes.PermissionDenied, "access is forbidden")
	}

	return handler(ctx, req)
}

// NewTrustedSubnetInterceptor returns a grpc.UnaryServerInterceptor that
// rejects requests whose X-Real-IP metadata falls outside trustedSubnet.
func NewTrustedSubnetInterceptor(trustedSubnet *net.IPNet) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, grpcHandler grpc.UnaryHandler) (any, error) {
		return TrustedSubnetInterceptor(ctx, req, info, trustedSubnet, grpcHandler)
	}
}
