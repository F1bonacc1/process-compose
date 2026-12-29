package mcp

import (
	"context"
	"testing"

	"github.com/f1bonacc1/process-compose/src/types"
)

func TestStartSSE_Address(t *testing.T) {
	tests := []struct {
		name, host, want string
	}{
		{"ipv4", "127.0.0.1", "127.0.0.1:0"},
		{"hostname", "localhost", "localhost:0"},
		{"ipv6", "::1", "[::1]:0"},
		{"bracketed ipv6", "[::1]", "[::1]:0"},
		{"zone id", "fe80::1%eth0", "[fe80::1%eth0]:0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			s := &Server{
				config: &types.MCPServerConfig{Host: tt.host},
				ctx:    ctx,
				cancel: cancel,
			}
			if err := s.startSSE(); err != nil {
				t.Fatalf("failed to start the server: %v", err)
			}
			defer func() { _ = s.Stop() }()
			if s.httpServer.Addr != tt.want {
				t.Errorf("server address = %q, want %q", s.httpServer.Addr, tt.want)
			}
		})
	}
}
