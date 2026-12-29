package config

import (
	"net"
	"strconv"
	"strings"
)

// JoinHostPort returns a host:port address for dialing or listening. IPv6
// hosts are bracketed; a host that already has brackets is accepted as well.
func JoinHostPort(host string, port int) string {
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// JoinURLHostPort is like JoinHostPort, for use inside a URL, where the "%"
// before an IPv6 zone id must be written as "%25". A bracketed host may already
// be in that form.
func JoinURLHostPort(host string, port int) string {
	address := JoinHostPort(host, port)
	if !strings.HasPrefix(address, "[") ||
		(strings.HasPrefix(host, "[") && strings.Contains(host, "%25")) {
		return address
	}
	return strings.Replace(address, "%", "%25", 1)
}
