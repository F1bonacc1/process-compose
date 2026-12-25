package app

import (
	"sync"
	"testing"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/types"
)

func newStateCopyRunner(t *testing.T, cmd string) *ProjectRunner {
	t.Helper()
	shell := command.DefaultShellConfig()
	proc := types.ProcessConfig{
		Name: "proc", ReplicaName: "proc", Replicas: 1,
		Executable: shell.ShellCommand, Args: []string{shell.ShellArgument, cmd},
	}
	runner, err := NewProjectRunner(&ProjectOpts{
		project: &types.Project{ShellConfig: shell, Processes: types.Processes{"proc": proc}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return runner
}

func TestGetProcessStateReturnsCopyWhenNotRunning(t *testing.T) {
	runner := newStateCopyRunner(t, "echo done")
	if err := runner.Run(); err != nil {
		t.Fatal(err)
	}

	state, err := runner.GetProcessState("proc")
	if err != nil {
		t.Fatal(err)
	}
	state.Status = "changed by the caller"
	again, err := runner.GetProcessState("proc")
	if err != nil {
		t.Fatal(err)
	}
	if again.Status != types.ProcessStateCompleted {
		t.Errorf("status = %q, want %q", again.Status, types.ProcessStateCompleted)
	}

	// Several clients polling a finished process, for the race detector.
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				if _, err := runner.GetProcessesState(); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
}

// Scaling renames a process while it is running, and the process keeps updating
// the state it was started with.
func TestRenameProcessKeepsStoredState(t *testing.T) {
	runner := newStateCopyRunner(t, "echo done")
	runner.initProcessStates()
	stored := runner.processStates["proc"]

	runner.renameProcess("proc", "proc-0")
	stored.Status = types.ProcessStateCompleted
	stored.ExitCode = 3

	state, err := runner.GetProcessState("proc-0")
	if err != nil {
		t.Fatal(err)
	}
	if state.Name != "proc-0" || state.Status != types.ProcessStateCompleted || state.ExitCode != 3 {
		t.Errorf("got name=%s status=%s exit=%d, want proc-0 Completed 3", state.Name, state.Status, state.ExitCode)
	}
}
