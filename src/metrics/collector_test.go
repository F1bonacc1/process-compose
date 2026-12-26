//go:build !windows

package metrics

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/health"
)

func TestParseUsage(t *testing.T) {
	mem := func(v int64) *int64 { return &v }
	cpu := func(v float64) *float64 { return &v }
	tests := []struct {
		name    string
		output  string
		want    Usage
		wantErr bool
	}{
		{name: "both", output: `{"mem": 1048576, "cpu": 12.5}` + "\n", want: Usage{Mem: mem(1048576), CPU: cpu(12.5)}},
		{name: "zero is a value", output: `{"mem": 0, "cpu": 0}`, want: Usage{Mem: mem(0), CPU: cpu(0)}},
		{name: "only mem", output: `{"mem": 1}`, want: Usage{Mem: mem(1)}},
		{name: "only cpu", output: `{"cpu": 1}`, want: Usage{CPU: cpu(1)}},
		{name: "unknown fields are ignored", output: `{"cpu": 1, "gpu": 2}`, want: Usage{CPU: cpu(1)}},
		{name: "neither", output: `{}`, wantErr: true},
		{name: "empty", output: ``, wantErr: true},
		{name: "not JSON", output: `12MiB`, wantErr: true},
		{name: "negative mem", output: `{"mem": -1}`, wantErr: true},
		{name: "negative cpu", output: `{"cpu": -0.1}`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseUsage([]byte(tt.output))
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseUsage() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !equal(got.Mem, tt.want.Mem) || !equal(got.CPU, tt.want.CPU) {
				t.Errorf("parseUsage() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func equal[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func newTestCollector(t *testing.T, cmd string) *Collector {
	t.Helper()
	c, err := NewCollector("test", UsageProbe{
		Exec:           &health.ExecProbe{Command: cmd, WorkingDir: t.TempDir()},
		PeriodSeconds:  1,
		TimeoutSeconds: 1,
	}, os.Environ(), *command.DefaultShellConfig())
	if err != nil {
		t.Fatalf("NewCollector() error = %v", err)
	}
	t.Cleanup(c.Stop)
	return c
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

func TestNewCollectorRequiresCommand(t *testing.T) {
	for _, probe := range []UsageProbe{{}, {Exec: &health.ExecProbe{}}} {
		if _, err := NewCollector("test", probe, nil, *command.DefaultShellConfig()); err == nil {
			t.Errorf("NewCollector(%+v) expected an error", probe)
		}
	}
}

func TestCollectorIgnoresStderr(t *testing.T) {
	c := newTestCollector(t, `echo warning >&2; echo '{"mem": 42}'`)
	c.Start()
	eventually(t, "a result", func() bool { return c.Latest().Mem != nil })
	if got := *c.Latest().Mem; got != 42 {
		t.Errorf("mem = %d, want 42", got)
	}
}

func TestCollectorDropsResultOnFailure(t *testing.T) {
	// Succeeds on the first run only.
	c := newTestCollector(t, `[ -e seen ] && exit 1; touch seen; echo '{"mem": 42}'`)
	c.Start()
	eventually(t, "the first result", func() bool { return c.Latest().Mem != nil })
	eventually(t, "the stale result to go away", func() bool { return c.Latest().Mem == nil })
}

func TestCollectorStopAndRestart(t *testing.T) {
	c := newTestCollector(t, `echo '{"mem": 42}'`)
	c.Start()
	eventually(t, "a result", func() bool { return c.Latest().Mem != nil })
	c.Stop()
	if c.Latest().Mem != nil {
		t.Error("the result must not survive Stop")
	}
	c.Start()
	eventually(t, "a result after a restart", func() bool { return c.Latest().Mem != nil })
}

// The sleep is a child of the shell that holds its stdout open. Killing only the
// shell would leave the sleep running until it ends on its own.
func TestCollectorTimeoutKillsProcessTree(t *testing.T) {
	c := newTestCollector(t, `(sleep 3; touch survived) & wait; echo '{"mem": 42}'`)
	c.Start()
	time.Sleep(4 * time.Second)
	c.Stop()
	if _, err := os.Stat(filepath.Join(c.probe.Exec.WorkingDir, "survived")); !os.IsNotExist(err) {
		t.Errorf("a child of the timed out command was not killed (stat error = %v)", err)
	}
}

func TestCollectorApply(t *testing.T) {
	mem, cpu := int64(100), 5.0
	both, none := Usage{Mem: &mem, CPU: &cpu}, Usage{}
	tests := []struct {
		name     string
		mode     Mode
		reported Usage
		ownMem   int64
		ownCPU   float64
		wantMem  int64
		wantCPU  float64
	}{
		{"add", ModeAdd, both, 10, 1, 110, 6},
		{"add to unknown", ModeAdd, both, -1, -1, 100, 5},
		{"add only mem", ModeAdd, Usage{Mem: &mem}, 10, 1, 110, 1},
		{"add nothing", ModeAdd, none, 10, 1, 10, 1},
		{"add nothing to unknown", ModeAdd, none, -1, -1, -1, -1},
		{"replace", ModeReplace, both, 10, 1, 100, 5},
		{"replace a larger value", ModeReplace, both, 1000, 50, 100, 5},
		{"replace only cpu", ModeReplace, Usage{CPU: &cpu}, 10, 1, 10, 5},
		{"replace nothing", ModeReplace, none, 10, 1, 10, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Collector{probe: UsageProbe{Mode: tt.mode}, latest: tt.reported}
			gotMem, gotCPU := c.Apply(tt.ownMem, tt.ownCPU)
			if gotMem != tt.wantMem || gotCPU != tt.wantCPU {
				t.Errorf("Apply(%d, %v) = %d, %v, want %d, %v", tt.ownMem, tt.ownCPU, gotMem, gotCPU, tt.wantMem, tt.wantCPU)
			}
		})
	}
}
