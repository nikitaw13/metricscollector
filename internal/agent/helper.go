package agent

import (
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

const (
	trustedIP   = "X-Real-IP"
	grpcTimeout = 3 * time.Second
)

// getLocalIP resolves the local outgoing IP via a UDP dial: no packet is sent, the kernel only resolves the route.
// A scheme-less address is prefixed with http:// so url.Parse accepts host:port input.
func getLocalIP(address string) (net.IP, error) {
	var localIP net.IP

	if !strings.Contains(address, "://") {
		address = "http://" + address
	}

	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}

	var (
		port         = u.Port()
		fallbackPort = "8888"
	)

	if port == "" {
		// Any valid port works: the UDP dial sends no packets, the kernel only resolves the route.
		port = fallbackPort
	}

	conn, err := net.Dial("udp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	if local, ok := conn.LocalAddr().(*net.UDPAddr); ok {
		localIP = local.IP
	} else {
		return nil, fmt.Errorf("unexpected local address type: %s", local)
	}

	return localIP, nil
}
