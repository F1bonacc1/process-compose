//go:build !windows

package util

import (
	"bytes"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/creack/pty"
)

// endMarker is written after the code under test, so the reader knows where
// that output ends without relying on how each OS reports a closed PTY.
const endMarker = "<end-of-output>"

// captureTerminalStdout runs fn with os.Stdout pointed at the slave end of a
// fresh PTY, so stdout is a real terminal, and returns what fn wrote to it.
func captureTerminalStdout(t *testing.T, fn func()) string {
	t.Helper()
	ptmx, tty, err := pty.Open()
	if err != nil {
		t.Fatalf("Failed to open pty: %v", err)
	}
	t.Cleanup(func() {
		_ = tty.Close()
		_ = ptmx.Close()
	})

	oldStdout := os.Stdout
	os.Stdout = tty
	defer func() { os.Stdout = oldStdout }()
	fn()

	if _, err := tty.WriteString(endMarker); err != nil {
		t.Fatalf("Failed to write end marker: %v", err)
	}

	type result struct {
		out []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		var out []byte
		buf := make([]byte, 256)
		for !bytes.HasSuffix(out, []byte(endMarker)) {
			n, err := ptmx.Read(buf)
			out = append(out, buf[:n]...)
			if err != nil {
				done <- result{out, err}
				return
			}
		}
		done <- result{bytes.TrimSuffix(out, []byte(endMarker)), nil}
	}()

	select {
	case res := <-done:
		if res.err != nil {
			t.Fatalf("Failed to read from pty: %v (read so far %q)", res.err, res.out)
		}
		return string(res.out)
	case <-time.After(5 * time.Second):
		t.Fatal("Timed out reading from pty")
		return ""
	}
}

func TestSetTerminalTitle(t *testing.T) {
	output := captureTerminalStdout(t, func() { SetTerminalTitle("test-title") })

	expected := "\033]0;process-compose: test-title\007"
	if output != expected {
		t.Errorf("SetTerminalTitle() = %q, want %q", output, expected)
	}
}

func TestSetProjectNameAsTerminalTitle(t *testing.T) {
	tests := []struct {
		name           string
		mockName       string
		mockErr        error
		expectedOutput string
	}{
		{
			name:           "Success",
			mockName:       "my-project",
			mockErr:        nil,
			expectedOutput: "\033]0;process-compose: my-project\007",
		},
		{
			name:           "Error",
			mockName:       "",
			mockErr:        errors.New("some error"),
			expectedOutput: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockProjectNamer{
				name: tt.mockName,
				err:  tt.mockErr,
			}
			output := captureTerminalStdout(t, func() { SetProjectNameAsTerminalTitle(mock) })

			if output != tt.expectedOutput {
				t.Errorf("SetProjectNameAsTerminalTitle() output = %q, want %q", output, tt.expectedOutput)
			}
		})
	}
}
