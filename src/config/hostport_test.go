package config

import "testing"

func TestJoinHostPort(t *testing.T) {
	tests := []struct {
		name, host, want, wantURL string
	}{
		{"empty", "", ":8080", ":8080"},
		{"ipv4", "127.0.0.1", "127.0.0.1:8080", "127.0.0.1:8080"},
		{"hostname", "localhost", "localhost:8080", "localhost:8080"},
		{"ipv6", "::1", "[::1]:8080", "[::1]:8080"},
		{"bracketed ipv6", "[::1]", "[::1]:8080", "[::1]:8080"},
		{"zone id", "fe80::1%eth0", "[fe80::1%eth0]:8080", "[fe80::1%25eth0]:8080"},
		{"bracketed zone id", "[fe80::1%eth0]", "[fe80::1%eth0]:8080", "[fe80::1%25eth0]:8080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := JoinHostPort(tt.host, 8080); got != tt.want {
				t.Errorf("JoinHostPort(%q) = %q, want %q", tt.host, got, tt.want)
			}
			if got := JoinURLHostPort(tt.host, 8080); got != tt.wantURL {
				t.Errorf("JoinURLHostPort(%q) = %q, want %q", tt.host, got, tt.wantURL)
			}
		})
	}

	// The escaped form worked as a client address before, so it must be kept.
	const escaped = "[fe80::1%25eth0]"
	if got, want := JoinURLHostPort(escaped, 8080), escaped+":8080"; got != want {
		t.Errorf("JoinURLHostPort(%q) = %q, want %q", escaped, got, want)
	}
}
