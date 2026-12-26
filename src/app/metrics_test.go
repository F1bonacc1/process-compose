//go:build !windows

package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/health"
	"github.com/f1bonacc1/process-compose/src/metrics"
	"github.com/f1bonacc1/process-compose/src/pclog"
	"github.com/f1bonacc1/process-compose/src/types"
)

func newMeteredProcess(isDaemon bool, cmd, metricsCmd string, extraOpts ...ProcOpts) *Process {
	shell := command.DefaultShellConfig()
	opts := []ProcOpts{
		withProcConf(&types.ProcessConfig{
			Name:        "metered",
			ReplicaName: "metered",
			IsDaemon:    isDaemon,
			Executable:  shell.ShellCommand,
			Args:        []string{shell.ShellArgument, cmd},
			MetricsProbe: &metrics.UsageProbe{
				Exec:          &health.ExecProbe{Command: metricsCmd},
				PeriodSeconds: 1,
			},
		}),
		withLogger(pclog.NewNilLogger()),
		withProcState(&types.ProcessState{}),
		withProcLog(pclog.NewLogBuffer(100)),
		withShellConfig(*shell),
	}
	return NewProcess(append(opts, extraOpts...)...)
}

func runMetered(t *testing.T, p *Process) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.run()
	}()
	t.Cleanup(func() {
		p.prepareForShutDown()
		_ = p.shutDownNoRestart()
		p.notifyDaemonStopped()
		<-done
	})
}

func waitForMem(t *testing.T, p *Process, want func(mem int64) bool) *types.ProcessState {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if state := p.getState(); state.IsRunning && want(state.Mem) {
			return state
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out, last state: %+v", p.getState())
	return nil
}

const testMetricsMem = int64(1) << 40

func TestMetricsProbe_AddsToProcessUsage(t *testing.T) {
	p := newMeteredProcess(false, getSleepCommand(120), `echo '{"mem": 1099511627776, "cpu": 250}'`)
	runMetered(t, p)

	state := waitForMem(t, p, func(mem int64) bool { return mem >= testMetricsMem })
	if state.Mem == testMetricsMem {
		t.Error("the memory of the process itself is missing")
	}
	if state.CPU < 250 {
		t.Errorf("cpu = %v, want at least 250", state.CPU)
	}
}

func TestMetricsProbe_OmittedFieldKeepsProcessUsage(t *testing.T) {
	p := newMeteredProcess(false, getSleepCommand(120), `echo '{"mem": 1099511627776}'`)
	runMetered(t, p)

	state := waitForMem(t, p, func(mem int64) bool { return mem >= testMetricsMem })
	if state.CPU < 0 || state.CPU >= 250 {
		t.Errorf("cpu = %v, want the usage of the process", state.CPU)
	}
}

func TestMetricsProbe_FailureKeepsProcessUsage(t *testing.T) {
	p := newMeteredProcess(false, getSleepCommand(120), `exit 1`)
	runMetered(t, p)

	time.Sleep(500 * time.Millisecond)
	waitForMem(t, p, func(mem int64) bool { return mem > 0 && mem < testMetricsMem })
}

// A daemon has no process tree to measure, so its usage is exactly what the
// probe reports, and goes on being reported after the launcher exited.
func TestMetricsProbe_Daemon(t *testing.T) {
	p := newMeteredProcess(true, "true", `echo '{"mem": 1099511627776, "cpu": 2.5}'`)
	runMetered(t, p)

	state := waitForMem(t, p, func(mem int64) bool { return mem == testMetricsMem })
	if state.CPU != 2.5 {
		t.Errorf("cpu = %v, want 2.5", state.CPU)
	}
	if state.Status != types.ProcessStateLaunched {
		time.Sleep(1500 * time.Millisecond)
		state = waitForMem(t, p, func(mem int64) bool { return mem == testMetricsMem })
		if state.Status != types.ProcessStateLaunched {
			t.Errorf("status = %s, want %s", state.Status, types.ProcessStateLaunched)
		}
	}
}

// The metrics command gets the environment of the process, and not just the one
// that Process Compose was started with. A daemon has no PID to pass.
func TestMetricsProbe_InheritsProcessEnvironment(t *testing.T) {
	out := filepath.Join(t.TempDir(), "env")
	p := newMeteredProcess(true, "true",
		`echo "$PC_PROC_NAME $PC_REPLICA_NUM $FROM_DOTENV $FROM_GLOBAL $FROM_PROCESS pid=$PC_PROC_PID" > "$OUT"; echo '{"mem": 1099511627776}'`,
		withDotEnv(map[string]string{"FROM_DOTENV": "dotenv"}),
		withGlobalEnv([]string{"FROM_GLOBAL=global"}),
		func(p *Process) {
			p.procConf.ReplicaNum = 3
			p.procConf.Environment = types.Environment{"FROM_PROCESS=process", "OUT=" + out}
		},
	)
	runMetered(t, p)

	waitForMem(t, p, func(mem int64) bool { return mem == testMetricsMem })
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("the metrics command did not get the environment of the process: %v", err)
	}
	if want := "metered 3 dotenv global process pid=\n"; string(got) != want {
		t.Errorf("environment of the metrics command = %q, want %q", got, want)
	}
}

// The command reports the PID as the memory, which is therefore the exact value
// expected from a probe that replaces the usage.
func TestMetricsProbe_ReplaceGetsPid(t *testing.T) {
	p := newMeteredProcess(false, getSleepCommand(120), `echo "{\"mem\": $PC_PROC_PID}"`,
		func(p *Process) { p.procConf.MetricsProbe.Mode = metrics.ModeReplace },
	)
	runMetered(t, p)

	waitForMem(t, p, func(mem int64) bool {
		pid := p.command.Pid()
		return pid > 0 && mem == int64(pid)
	})
}
