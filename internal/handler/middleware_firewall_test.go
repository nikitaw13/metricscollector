package handler

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestMetricsHandler_trustedSubnetMiddleware(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		trustedSubnet  string
		sourceIP       string
		wantStatusCode int
	}{
		{
			name:           "ip inside subnet is accepted",
			trustedSubnet:  "192.168.0.0/24",
			sourceIP:       "192.168.0.1",
			wantStatusCode: http.StatusOK,
		},
		{
			name:           "ip outside subnet is forbidden",
			trustedSubnet:  "10.111.240.0/20",
			sourceIP:       "127.0.0.1",
			wantStatusCode: http.StatusForbidden,
		},
		{
			name:           "missing X-Real-IP header",
			trustedSubnet:  "172.24.230.0/23",
			sourceIP:       "",
			wantStatusCode: http.StatusForbidden,
		},
		{
			name:           "X-Real-IP header is invalid",
			trustedSubnet:  "10.216.96.0/20",
			sourceIP:       "rubbish",
			wantStatusCode: http.StatusForbidden,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, trustedSubnet, err := net.ParseCIDR(tt.trustedSubnet)
			require.NoError(t, err)

			h := NewMetricsHandler("", nil, zap.NewNop(), nil, nil, trustedSubnet)
			handler := h.trustedSubnetMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(""))
			req.Header.Set("X-Real-IP", tt.sourceIP)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)
			assert.Equal(t, tt.wantStatusCode, rec.Code)
		})
	}
}

func TestRouterTrustedSubnet(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		trustedSubnet  *net.IPNet
		sourceIP       string
		wantStatusCode int
	}{
		{
			name:           "nil subnet passes requests without the header",
			trustedSubnet:  nil,
			sourceIP:       "",
			wantStatusCode: http.StatusBadRequest,
		},
		{
			name:           "set subnet rejects requests without the header",
			trustedSubnet:  mustParseCIDR(t, "192.168.0.0/24"),
			sourceIP:       "",
			wantStatusCode: http.StatusForbidden,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := NewMetricsHandler("", nil, zap.NewNop(), nil, nil, tt.trustedSubnet)
			router := h.Router()

			body := strings.NewReader(`[{"id":"","type":"gauge","value":1}]`)
			req := httptest.NewRequest(http.MethodPost, "/updates/", body)
			req.Header.Set("Content-Type", "application/json")
			if tt.sourceIP != "" {
				req.Header.Set("X-Real-IP", tt.sourceIP)
			}
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)
			assert.Equal(t, tt.wantStatusCode, rec.Code)
		})
	}
}

func mustParseCIDR(t *testing.T, cidr string) *net.IPNet {
	t.Helper()
	_, subnet, err := net.ParseCIDR(cidr)
	require.NoError(t, err)
	return subnet
}
