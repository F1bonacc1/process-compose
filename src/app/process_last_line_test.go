package app

import (
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/f1bonacc1/process-compose/src/types"
)

// readOutput runs handleOutput on r and returns the lines it passed on.
func readOutput(p *Process, r io.Reader) []string {
	var got []string
	done := make(chan struct{})
	p.handleOutput(io.NopCloser(r), "stdout", func(line string) { got = append(got, line) }, done)
	<-done
	return got
}

func TestHandleOutput_LastLine(t *testing.T) {
	// Reading a PTY whose process has exited fails with EIO on Linux.
	ptyClosed := &os.PathError{Op: "read", Path: "/dev/ptmx", Err: errors.New("input/output error")}

	tests := []struct {
		name   string
		output string
		want   []string
	}{
		{"no output", "", nil},
		{"ends with a newline", "one\ntwo\n", []string{"one", "two"}},
		{"ends without a newline", "one\ntwo", []string{"one", "two"}},
		{"single line without a newline", "one", []string{"one"}},
		{"ends with an empty line", "one\n\n", []string{"one", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Process{procConf: &types.ProcessConfig{Name: "api"}}
			if got := readOutput(p, strings.NewReader(tt.output)); !slices.Equal(got, tt.want) {
				t.Errorf("pipe: got %q, want %q", got, tt.want)
			}
			pty := io.MultiReader(strings.NewReader(tt.output), iotest.ErrReader(ptyClosed))
			if got := readOutput(p, pty); !slices.Equal(got, tt.want) {
				t.Errorf("pty: got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadyLogLine_LastLineWithoutNewline(t *testing.T) {
	p := newReadyLineProcess(t, false, types.ProcessHealthUnknown)

	readOutput(p, strings.NewReader("starting\nFDBD joined cluster."))

	assertLogReady(t, p)
}

// A password prompt has no newline. If the process ends there, the password
// was never accepted.
func TestHandleOutput_PasswordPromptIsNotAccepted(t *testing.T) {
	p := &Process{procConf: &types.ProcessConfig{Name: "api", IsElevated: true}}

	readOutput(p, strings.NewReader("Password:"))

	if p.passProvided {
		t.Error("an unanswered password prompt was taken as an accepted password")
	}
}
