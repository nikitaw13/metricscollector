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
			wantStatusCode: http.StatusInternalServerError,
		},
		{
			name:           "X-Real-IP header is invalid",
			trustedSubnet:  "10.216.96.0/20",
			sourceIP:       "rubbish",
			wantStatusCode: http.StatusInternalServerError,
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
