package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/types"
)

// A shutdown that lands before Run launches the processes, as a SIGTERM early
// in `process-compose up` does, must keep them from launching. ShutDownProject
// stops only the processes it finds running, so any launched after it would
// outlive process-compose. The test shuts the project down, calls Run, and
// checks that no process wrote its marker line, that no process is left
// Pending, and that a later StartProcess reports the refusal.
func TestShutDownBeforeLaunchKeepsProcessesFromRunning(t *testing.T) {
	shell := command.DefaultShellConfig()
	marker := filepath.Join(t.TempDir(), "started")
	processes := map[string]types.ProcessConfig{}
	for i := range 4 {
		name := fmt.Sprintf("p%d", i)
		processes[name] = types.ProcessConfig{
			Name:        name,
			ReplicaName: name,
			Executable:  shell.ShellCommand,
			Args:        []string{shell.ShellArgument, fmt.Sprintf("echo x >> %s && ", marker) + getSleepCommand(5)},
		}
	}
	runner, err := NewProjectRunner(&ProjectOpts{
		project: &types.Project{ShellConfig: shell, Processes: processes},
	})
	if err != nil {
		t.Fatal(err)
	}

	_ = runner.ShutDownProject()
	done := make(chan struct{})
	go func() {
		_ = runner.Run()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run() did not return after the project was shut down")
	}

	// A launched process writes its line as it starts.
	time.Sleep(launchSettleTime)
	if n := countLines(t, marker); n != 0 {
		t.Errorf("%d processes launched after the shutdown, want 0", n)
	}

	// A refused process must end in a final state, or it reads as Pending for
	// as long as process-compose stays up (--keep-tui).
	for name := range processes {
		assertRefusedProcessIsNotPending(t, runner, name)
	}

	// A start requested after the shutdown must fail, so the API does not
	// answer 200 for a process that was never started.
	const refused = "p0"
	if err := runner.StartProcess(refused); !errors.Is(err, errProjectShuttingDown) {
		t.Errorf("StartProcess() after the shutdown error = %v, want %v", err, errProjectShuttingDown)
	}
	assertRefusedProcessIsNotPending(t, runner, refused)
	time.Sleep(launchSettleTime)
	if n := countLines(t, marker); n != 0 {
		t.Errorf("%d processes launched by StartProcess after the shutdown, want 0", n)
	}
}

// A shutdown that lands during the backoff of a manual restart must keep the
// replacement from launching. The old incarnation has already left
// runningProcesses by then, so ShutDownProject finds nothing to stop. The test
// holds the gap open with a restart backoff, shuts the project down once the
// process is deregistered, and checks that the restart reports the refusal and
// that the command ran only once.
func TestShutDownDuringRestartBackoffKeepsProcessFromRelaunching(t *testing.T) {
	shell := command.DefaultShellConfig()
	const (
		proc = "a"
		// restartBackoffSeconds is the gap between the teardown and the
		// relaunch, which is where the shutdown has to land.
		restartBackoffSeconds = 2
	)
	marker := filepath.Join(t.TempDir(), "a-started")
	runner, err := NewProjectRunner(&ProjectOpts{
		project: &types.Project{
			ShellConfig: shell,
			Processes: map[string]types.ProcessConfig{
				proc: {
					Name:        proc,
					ReplicaName: proc,
					Executable:  shell.ShellCommand,
					// Append on every start, so a relaunch is countable.
					Args:          []string{shell.ShellArgument, fmt.Sprintf("echo x >> %s && ", marker) + getSleepCommand(120.0)},
					RestartPolicy: types.RestartPolicyConfig{BackoffSeconds: restartBackoffSeconds},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	go func() { _ = runner.Run() }()
	// Stops the replacement if the shutdown under test let one launch.
	t.Cleanup(func() { _ = runner.ShutDownProject() })

	waitForProcessState(t, runner, proc, types.ProcessStateRunning, 30*time.Second)
	if t.Failed() {
		return
	}
	if !waitForLines(marker, 1, 10*time.Second) {
		t.Fatalf("a started %d times before the restart, want exactly 1", countLines(t, marker))
	}

	restarted := make(chan error, 1)
	go func() { restarted <- runner.RestartProcess(proc) }()

	// The restart is in its backoff once the old incarnation is gone.
	if !waitForProcessDeregistered(runner, proc, 30*time.Second) {
		t.Fatal("the restarted process never left the running set")
	}
	_ = runner.ShutDownProject()

	select {
	case err := <-restarted:
		if !errors.Is(err, errProjectShuttingDown) {
			t.Errorf("RestartProcess() error = %v, want %v", err, errProjectShuttingDown)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the restart never returned")
	}

	// A launched replacement writes its line as it starts.
	time.Sleep(launchSettleTime)
	if n := countLines(t, marker); n != 1 {
		t.Errorf("a ran %d times, want exactly 1 - the restart relaunched it after the shutdown", n)
	}
	if p := runner.getRunningProcess(proc); p != nil {
		t.Errorf("a is registered as running after the shutdown")
	}
	assertRefusedProcessIsNotPending(t, runner, proc)
}

// launchSettleTime is how long a test waits for a wrongly launched process to
// write its marker line before counting the lines.
const launchSettleTime = 500 * time.Millisecond

// assertRefusedProcessIsNotPending fails the test if the process that the
// runner refused to launch still reads as Pending or as running.
func assertRefusedProcessIsNotPending(t *testing.T, runner *ProjectRunner, name string) {
	t.Helper()
	state, err := runner.GetProcessState(name)
	if err != nil {
		t.Errorf("GetProcessState(%s) error = %v", name, err)
		return
	}
	if state.Status == types.ProcessStatePending {
		t.Errorf("refused process %s is still %s", name, state.Status)
	}
	if state.IsRunning {
		t.Errorf("refused process %s reports IsRunning, status %s", name, state.Status)
	}
}
