package handler

import (
	"net/http"

	"github.com/nikitaw13/metricscollector/internal/netutil"
)

// trustedSubnetMiddleware rejects requests whose X-Real-IP header is missing,
// invalid, or outside the trusted subnet.
func (h *MetricsHandler) trustedSubnetMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !netutil.IPInSubnet(h.trustedSubnet, r.Header.Get("X-Real-IP")) {
			h.logger.Debug("client IP is missing, invalid, or outside the trusted subnet")
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
