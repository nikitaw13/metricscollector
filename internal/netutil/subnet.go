// Package netutil provides small shared network helpers.
package netutil

import "net"

// IPInSubnet reports whether ipStr parses as a valid IP address
// that falls within the given subnet.
func IPInSubnet(subnet *net.IPNet, ipStr string) bool {
	ip := net.ParseIP(ipStr)
	return ip != nil && subnet.Contains(ip)
}
