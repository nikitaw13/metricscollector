package agent

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
)

// int64Ptr is a test helper returning a pointer to v.
func int64Ptr(v int64) *int64 { return &v }

// assertIP reports whether s parses as a valid IP address.
func assertIP(t *testing.T, s string) bool {
	t.Helper()
	ip := net.ParseIP(s)
	assert.NotNil(t, ip)
	return ip != nil
}
