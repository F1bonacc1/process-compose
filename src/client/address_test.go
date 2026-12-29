package client

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"

	"github.com/f1bonacc1/process-compose/src/api"
	"github.com/gorilla/websocket"
)

func TestNewTcpClient_Address(t *testing.T) {
	var dialed string
	dial := func(_ context.Context, _, addr string) (net.Conn, error) {
		dialed = addr
		return nil, errors.New("dial stopped by the test")
	}
	origDialer := websocket.DefaultDialer
	websocket.DefaultDialer = &websocket.Dialer{NetDialContext: dial}
	t.Cleanup(func() { websocket.DefaultDialer = origDialer })

	tests := []struct {
		name, host, want string
	}{
		{"ipv4", "127.0.0.1", "127.0.0.1:8080"},
		{"hostname", "localhost", "localhost:8080"},
		{"ipv6", "::1", "[::1]:8080"},
		{"bracketed ipv6", "[::1]", "[::1]:8080"},
		{"zone id", "fe80::1%eth0", "[fe80::1%eth0]:8080"},
		{"bracketed escaped zone id", "[fe80::1%25eth0]", "[fe80::1%eth0]:8080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewTcpClient(tt.host, 8080, 100)
			c.client.Transport = &http.Transport{DialContext: dial}

			dialed = ""
			_, err := c.GetProjectName()
			if dialed != tt.want {
				t.Errorf("http client dialed %q, want %q (%v)", dialed, tt.want, err)
			}

			dialed = ""
			_, err = c.logger.ReadProcessLogs("proc", 0, false, func(api.LogMessage) {})
			if dialed != tt.want {
				t.Errorf("log client dialed %q, want %q (%v)", dialed, tt.want, err)
			}
		})
	}
}
