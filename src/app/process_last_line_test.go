package app

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/f1bonacc1/process-compose/src/command"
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

// The text after the last newline is passed on once the output closes, which is
// too late to report the process as ready.
func TestReadyLogLine_LastLineWithoutNewline(t *testing.T) {
	p := newReadyLineProcess(t, false, types.ProcessHealthUnknown)

	got := readOutput(p, strings.NewReader("starting\nFDBD joined cluster."))

	if want := []string{"starting", "FDBD joined cluster."}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if p.procLogReadyCtx.Err() != nil {
		t.Error("an unterminated ready line released process_log_ready dependents")
	}
	if p.procState.Health != types.ProcessHealthUnknown {
		t.Errorf("Health = %q, want %q", p.procState.Health, types.ProcessHealthUnknown)
	}
}

// Stopping a process closes its output, so an unterminated ready line arrives
// after the stop has reset Health. It must not make the stopped process ready.
func TestReadyLogLine_StoppedWithoutNewline(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping on Windows: the process uses a POSIX trap")
	}
	printed := filepath.Join(t.TempDir(), "printed")
	shell := command.DefaultShellConfig()
	runner, err := NewProjectRunner(&ProjectOpts{project: &types.Project{
		ShellConfig: shell,
		Processes: map[string]types.ProcessConfig{
			"db": {
				Name:        "db",
				ReplicaName: "db",
				Executable:  shell.ShellCommand,
				Args: []string{shell.ShellArgument,
					"trap 'exit 0' TERM; printf 'joined cluster'; touch " + printed + "; while :; do sleep 0.1; done"},
				ReadyLogLine: "joined cluster",
			},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = runner.Run()
	}()
	t.Cleanup(func() {
		_ = runner.ShutDownProject()
		<-done
	})

	if !waitFor(5*time.Second, func() bool {
		_, err := os.Stat(printed)
		return err == nil
	}) {
		t.Fatal("db did not print its ready line")
	}
	if err := runner.StopProcess("db"); err != nil {
		t.Fatal(err)
	}
	<-done

	// handleOutput checks for the ready line before it passes the line on. The
	// shell may also log that its sleep was terminated.
	if !waitFor(5*time.Second, func() bool {
		lines, err := runner.GetProcessLog("db", 0, 0)
		return err == nil && slices.Contains(lines, "joined cluster")
	}) {
		t.Fatal("the unterminated line did not reach the process log")
	}
	state, err := runner.GetProcessState("db")
	if err != nil {
		t.Fatal(err)
	}
	if state.Status != types.ProcessStateCompleted || state.ExitCode != 0 {
		t.Errorf("Status = %q, ExitCode = %d, want %q and 0", state.Status, state.ExitCode, types.ProcessStateCompleted)
	}
	if state.Health != types.ProcessHealthUnknown || state.IsReady() {
		t.Errorf("Health = %q, IsReady = %t, want %q and false", state.Health, state.IsReady(), types.ProcessHealthUnknown)
	}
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
