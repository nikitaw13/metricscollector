package handler

import (
	"net"
	"net/http"
)

// trustedSubnetMiddleware rejects requests from IP addresses outside the trusted subnet (X-Real-IP header).
func (h *MetricsHandler) trustedSubnetMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clientIP := net.ParseIP(r.Header.Get("X-Real-IP"))
		if clientIP == nil {
			h.logger.Debug("failed to parse X-Real-IP header")
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		if !h.trustedSubnet.Contains(clientIP) {
			h.logger.Debug("client IP is outside the trusted subnet")
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
