package cmd

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/f1bonacc1/process-compose/src/api"
	"github.com/gorilla/websocket"
)

func TestGetLogClient_Address(t *testing.T) {
	origUDS, origAddr, origPort := *pcFlags.IsUnixSocket, *pcFlags.Address, *pcFlags.PortNum
	origDialer := websocket.DefaultDialer
	t.Cleanup(func() {
		*pcFlags.IsUnixSocket, *pcFlags.Address, *pcFlags.PortNum = origUDS, origAddr, origPort
		websocket.DefaultDialer = origDialer
	})

	var dialed string
	websocket.DefaultDialer = &websocket.Dialer{
		NetDialContext: func(_ context.Context, _, addr string) (net.Conn, error) {
			dialed = addr
			return nil, errors.New("dial stopped by the test")
		},
	}
	*pcFlags.IsUnixSocket, *pcFlags.PortNum = false, 8080

	tests := []struct {
		name, host, want string
	}{
		{"ipv4", "127.0.0.1", "127.0.0.1:8080"},
		{"hostname", "localhost", "localhost:8080"},
		{"ipv6", "::1", "[::1]:8080"},
		{"bracketed ipv6", "[::1]", "[::1]:8080"},
		{"zone id", "fe80::1%eth0", "[fe80::1%eth0]:8080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dialed = ""
			*pcFlags.Address = tt.host
			_, err := getLogClient().ReadProcessLogs("proc", 0, false, func(api.LogMessage) {})
			if dialed != tt.want {
				t.Errorf("dialed %q, want %q (%v)", dialed, tt.want, err)
			}
		})
	}
}
