package app

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/health"
	"github.com/f1bonacc1/process-compose/src/types"
)

// newReadyLineProcess builds a Process that only has what handleOutput needs
// to match ready_log_line. With withProbe, a readiness prober is attached but
// never started, so the test controls Health.
func newReadyLineProcess(t *testing.T, withProbe bool, health0 string) *Process {
	t.Helper()
	p := &Process{
		procConf: &types.ProcessConfig{
			Name:         "db",
			ReplicaName:  "db",
			ReadyLogLine: "joined cluster",
		},
		procState: &types.ProcessState{Health: health0},
	}
	p.procLogReadyCtx, p.readyLogCancelFn = context.WithCancelCause(context.Background())
	if withProbe {
		prober, err := health.New("db_ready_probe",
			health.Probe{Exec: &health.ExecProbe{Command: "true"}},
			nil, *command.DefaultShellConfig(), func(bool, bool, string, any) {})
		if err != nil {
			t.Fatal(err)
		}
		p.readyProber = prober
	}
	return p
}

func feedLines(p *Process, lines ...string) {
	done := make(chan struct{})
	pipe := io.NopCloser(strings.NewReader(strings.Join(lines, "\n") + "\n"))
	p.handleOutput(pipe, "stdout", func(string) {}, done)
	<-done
}

func assertLogReady(t *testing.T, p *Process) {
	t.Helper()
	if p.procLogReadyCtx.Err() == nil {
		t.Fatal("process_log_ready dependents were not released by the ready log line")
	}
	if cause := context.Cause(p.procLogReadyCtx); !errors.Is(cause, context.Canceled) {
		t.Fatalf("log ready cause = %v, want context.Canceled", cause)
	}
}

// With a readiness probe, the log line must release process_log_ready even
// when the probe has already reported NotReady (#531).
func TestReadyLogLine_WithProbe_ReleasesLogReadyAfterNotReady(t *testing.T) {
	p := newReadyLineProcess(t, true, types.ProcessHealthNotReady)

	feedLines(p, "starting", "FDBD joined cluster.", "serving")

	assertLogReady(t, p)
	if p.procState.Health != types.ProcessHealthNotReady {
		t.Errorf("Health = %q, want %q: the readiness probe owns health", p.procState.Health, types.ProcessHealthNotReady)
	}
}

// With a readiness probe, the log line must not mark the process healthy
// before the probe has passed, or process_healthy dependents start too early.
func TestReadyLogLine_WithProbe_DoesNotSetHealth(t *testing.T) {
	p := newReadyLineProcess(t, true, types.ProcessHealthUnknown)

	feedLines(p, "FDBD joined cluster.")

	assertLogReady(t, p)
	if p.procState.Health != types.ProcessHealthUnknown {
		t.Errorf("Health = %q, want %q: the readiness probe owns health", p.procState.Health, types.ProcessHealthUnknown)
	}
	if p.procState.ProcessReadyTime != nil {
		t.Error("ProcessReadyTime was set by the log line, want it left to the readiness probe")
	}
}

// Without a readiness probe, the log line keeps marking the process ready.
func TestReadyLogLine_WithoutProbe_SetsReady(t *testing.T) {
	p := newReadyLineProcess(t, false, types.ProcessHealthUnknown)

	feedLines(p, "starting", "FDBD joined cluster.")

	assertLogReady(t, p)
	if p.procState.Health != types.ProcessHealthReady {
		t.Errorf("Health = %q, want %q", p.procState.Health, types.ProcessHealthReady)
	}
	if p.procState.ProcessReadyTime == nil {
		t.Error("ProcessReadyTime was not set")
	}
}
