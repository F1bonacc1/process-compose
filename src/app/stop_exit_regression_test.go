package app

import (
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/types"
)

// Regression test for https://github.com/F1bonacc1/process-compose/issues/589
//
// A process can exit on the stop signal before the shutdown timeout starts
// waiting for it. The wait must still see that exit, instead of running out the
// timeout and then failing to SIGKILL the already-reaped PID.
func TestStopExitBeforeShutdownWait(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on Unix signals")
	}
	const name = "worker"
	shell := command.DefaultShellConfig()

	runner, err := NewProjectRunner(&ProjectOpts{
		project: &types.Project{
			ShellConfig: shell,
			Processes: map[string]types.ProcessConfig{
				name: {
					Name:        name,
					ReplicaName: name,
					Executable:  shell.ShellCommand,
					Args:        []string{shell.ShellArgument, getSleepCommand(60.0)},
					ShutDownParams: types.ShutDownParams{
						Signal:          int(syscall.SIGTERM),
						ShutDownTimeout: 1,
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = runner.Run() }()
	t.Cleanup(func() { _ = runner.ShutDownProject() })

	waitForProcessState(t, runner, name, types.ProcessStateRunning, 10*time.Second)
	proc := runner.getRunningProcess(name)
	if proc == nil {
		t.Fatalf("process %s is not running", name)
	}

	// Replay the losing interleaving: the stop signal is sent and the process
	// exits and is reaped before the shutdown wait is set up.
	run, running := proc.runToStop()
	if !running {
		t.Fatalf("process %s has no run to stop", name)
	}
	proc.setState(types.ProcessStateTerminating)
	if err := run.cmd.Stop(int(syscall.SIGTERM), false); err != nil {
		t.Fatalf("send SIGTERM: %v", err)
	}
	select {
	case <-proc.procDoneChan:
	case <-time.After(10 * time.Second):
		t.Fatalf("process %s did not exit on SIGTERM", name)
	}

	start := time.Now()
	if err := proc.forceKillOnTimeout(run); err != nil {
		t.Errorf("forceKillOnTimeout after exit: %v", err)
	}
	if elapsed := time.Since(start); elapsed >= time.Second {
		t.Errorf("forceKillOnTimeout waited %v for a process that had already exited", elapsed)
	}
}

// A stop that does not prevent a restart (a fatal readiness failure calls
// internalStop) must stop only the run it signalled. Once that run exits, the
// shutdown timeout must not go on to SIGKILL the next run the restart policy
// starts.
func TestStopTimeoutSparesRestartedRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on Unix signals")
	}
	const name = "worker"
	const shutdownTimeout = 2 // must outlast the 1s minimum restart backoff
	shell := command.DefaultShellConfig()

	runner, err := NewProjectRunner(&ProjectOpts{
		project: &types.Project{
			ShellConfig: shell,
			Processes: map[string]types.ProcessConfig{
				name: {
					Name:          name,
					ReplicaName:   name,
					Executable:    shell.ShellCommand,
					Args:          []string{shell.ShellArgument, getSleepCommand(60.0)},
					RestartPolicy: types.RestartPolicyConfig{Restart: types.RestartPolicyAlways, BackoffSeconds: 1},
					ShutDownParams: types.ShutDownParams{
						Signal:          int(syscall.SIGTERM),
						ShutDownTimeout: shutdownTimeout,
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = runner.Run() }()
	t.Cleanup(func() { _ = runner.ShutDownProject() })

	waitForProcessState(t, runner, name, types.ProcessStateRunning, 10*time.Second)
	proc := runner.getRunningProcess(name)
	if proc == nil {
		t.Fatalf("process %s is not running", name)
	}
	firstPid := proc.getState().Pid

	start := time.Now()
	if err := proc.internalStop(); err != nil {
		t.Errorf("internalStop: %v", err)
	}
	if elapsed := time.Since(start); elapsed >= shutdownTimeout*time.Second {
		t.Errorf("internalStop waited %v although the signalled run exited on SIGTERM", elapsed)
	}

	// Wait for the restart policy to bring up the next run.
	var nextPid int
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		st := proc.getState()
		if st.Restarts == 1 && st.Status == types.ProcessStateRunning && st.Pid != firstPid {
			nextPid = st.Pid
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if nextPid == 0 {
		t.Fatalf("process %s was not restarted", name)
	}

	// Outlast the shutdown timeout armed by the first stop.
	time.Sleep(time.Until(start.Add(shutdownTimeout*time.Second + 500*time.Millisecond)))
	st := proc.getState()
	if st.Restarts != 1 || st.Pid != nextPid {
		t.Errorf("restarted run was killed: restarts=%d pid=%d, want restarts=1 pid=%d", st.Restarts, st.Pid, nextPid)
	}
	if alive, err := os.FindProcess(nextPid); err != nil {
		t.Errorf("restarted run pid %d is gone: %v", nextPid, err)
	} else if err := alive.Signal(syscall.Signal(0)); err != nil {
		t.Errorf("restarted run pid %d is gone: %v", nextPid, err)
	}
}

type stopRecorder struct {
	command.Commander
	signal int
}

func (c *stopRecorder) Stop(sig int, _ bool) error {
	c.signal = sig
	return syscall.ESRCH
}

// A shutdown command can fail after the process it was stopping has exited.
func TestConfiguredStopFailure(t *testing.T) {
	proc := &Process{
		procConf:    &types.ProcessConfig{ReplicaName: "worker"},
		shellConfig: *command.DefaultShellConfig(),
	}
	params := types.ShutDownParams{ShutDownCommand: "exit 1"}
	for _, tt := range []struct {
		name       string
		exited     bool
		wantSignal int
	}{
		{"already reaped", true, 0},
		{"exits during fallback", false, int(syscall.SIGKILL)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			exited := make(chan struct{})
			if tt.exited {
				close(exited)
			}
			cmd := &stopRecorder{}
			if err := proc.doConfiguredStop(cmdRun{cmd: cmd, exited: exited}, params); err != nil {
				t.Errorf("doConfiguredStop: %v", err)
			}
			if cmd.signal != tt.wantSignal {
				t.Errorf("signal = %d, want %d", cmd.signal, tt.wantSignal)
			}
		})
	}
}
