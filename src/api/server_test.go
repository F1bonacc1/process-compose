package api

import (
	"net"
	"strings"
	"testing"

	"github.com/f1bonacc1/process-compose/src/docs"
)

// linkLocalHost returns an IPv6 link-local address of this machine with its
// zone id, or an empty string if it has none.
func linkLocalHost() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if ok && ipNet.IP.To4() == nil && ipNet.IP.IsLinkLocalUnicast() {
				return ipNet.IP.String() + "%" + iface.Name
			}
		}
	}
	return ""
}

func TestStartHttpServerWithTCP_Address(t *testing.T) {
	origHost := docs.SwaggerInfo.Host
	t.Cleanup(func() { docs.SwaggerInfo.Host = origHost })

	zoned := linkLocalHost()
	tests := []struct {
		name, host, want, wantSwagger string
	}{
		{"ipv4", "127.0.0.1", "127.0.0.1:0", "127.0.0.1:0"},
		{"hostname", "localhost", "localhost:0", "localhost:0"},
		{"ipv6", "::1", "[::1]:0", "[::1]:0"},
		{"bracketed ipv6", "[::1]", "[::1]:0", "[::1]:0"},
		{"zone id", zoned, "[" + zoned + "]:0", "[" + strings.Replace(zoned, "%", "%25", 1) + "]:0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.host == "" {
				t.Skip("no IPv6 link-local address on this machine")
			}
			// The server exits the process when it can't listen, so make
			// sure that the machine supports the address first.
			l, err := net.Listen("tcp", tt.want)
			if err != nil {
				t.Skipf("can't listen on %s: %v", tt.want, err)
			}
			_ = l.Close()

			server, err := StartHttpServerWithTCP(false, tt.host, 0, nil)
			if err != nil {
				t.Fatalf("failed to start the server: %v", err)
			}
			defer server.Close()
			if server.Addr != tt.want {
				t.Errorf("server address = %q, want %q", server.Addr, tt.want)
			}
			if got := docs.SwaggerInfo.Host; got != tt.wantSwagger {
				t.Errorf("swagger host = %q, want %q", got, tt.wantSwagger)
			}
		})
	}
}
