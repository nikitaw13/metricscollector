package grpcserver

import (
	"context"
	"net"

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
	if len(sourceIP) == 0 {
		return nil, status.Error(codes.PermissionDenied, "missing 'X-Real-IP' in metadata")
	}

	parsedIP := net.ParseIP(sourceIP)
	if parsedIP == nil {
		return nil, status.Error(codes.PermissionDenied, "invalid 'X-Real-IP' metadata value")
	}
	if !trustedSubnet.Contains(parsedIP) {
		return nil, status.Error(codes.PermissionDenied, "access is forbidden")
	}

	return handler(ctx, req)
}
