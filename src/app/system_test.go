package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/health"
	"github.com/f1bonacc1/process-compose/src/loader"
	"github.com/f1bonacc1/process-compose/src/pclog"
	"github.com/f1bonacc1/process-compose/src/types"
)

func waitForProcessState(t *testing.T, runner *ProjectRunner, name string, wantStatus string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		state, err := runner.GetProcessState(name)
		if err != nil {
			t.Error(err.Error())
			return
		}
		if state.Status == wantStatus {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	state, _ := runner.GetProcessState(name)
	t.Errorf("process %s: want %s, got %s (after %v)", name, wantStatus, state.Status, timeout)
}

// waitForProcessLaunched waits until the runner has launched the process.
// Unlike waitForProcessState it only consults the running processes registry,
// so it can be used right after Run() is kicked off in a goroutine.
func waitForProcessLaunched(t *testing.T, runner *ProjectRunner, name string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if runner.getRunningProcess(name) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("process %s was not launched within %v", name, timeout)
}

func getFixtures() []string {
	matches, err := filepath.Glob("../../fixtures/process-compose-*.yaml")
	if err != nil {
		panic("no fixtures found")
	}
	return matches
}

func TestSystem_TestFixtures(t *testing.T) {
	fixtures := getFixtures()
	for _, fixture := range fixtures {
		t.Run(fixture, func(t *testing.T) {
			project, err := loader.Load(&loader.LoaderOptions{
				FileNames: []string{fixture},
			})
			if err != nil {
				t.Error(err.Error())
				return
			}
			runner, err := NewProjectRunner(&ProjectOpts{
				project:         project,
				processesToRun:  []string{},
				noDeps:          false,
				mainProcess:     "",
				mainProcessArgs: []string{},
				isTuiOn:         false,
			})
			if err != nil {
				t.Error(err.Error())
				return
			}
			err = runner.Run()
			if err != nil {
				t.Error(err.Error())
				return
			}
		})
	}
}

func TestSystem_TestComposeWithLog(t *testing.T) {
	fixture := filepath.Join("..", "..", "fixtures-code", "process-compose-with-log.yaml")
	t.Run(fixture, func(t *testing.T) {
		project, err := loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		runner, err := NewProjectRunner(&ProjectOpts{
			project:         project,
			processesToRun:  []string{},
			mainProcessArgs: []string{},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		err = runner.Run()
		if err != nil {
			t.Error(err.Error())
			return
		}
		if _, err := os.Stat(runner.project.LogLocation); err != nil {
			t.Errorf("log file %s not found", runner.project.LogLocation)
		}
		if err := os.Remove(runner.project.LogLocation); err != nil {
			t.Errorf("failed to delete the log file %s, %s", runner.project.LogLocation, err.Error())
		}

		proc6log := runner.project.Processes["process6"].LogLocation
		if _, err := os.Stat(proc6log); err != nil {
			t.Errorf("log file %s not found", proc6log)
		}
		if err := os.Remove(proc6log); err != nil {
			t.Errorf("failed to delete the log file %s, %s", proc6log, err.Error())
		}
	})
}

func TestSystem_TestComposeChain(t *testing.T) {
	fixture := filepath.Join("..", "..", "fixtures-code", "process-compose-chain.yaml")
	t.Run(fixture, func(t *testing.T) {
		project, err := loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		runner, err := NewProjectRunner(&ProjectOpts{
			project:         project,
			processesToRun:  []string{},
			mainProcessArgs: []string{},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		names, err := runner.GetDependenciesOrderNames()
		if err != nil {
			t.Errorf("GetDependenciesOrderNames() error = %v", err)
			return
		}
		want := []string{
			"process8",
			"process7",
			"process6",
			"process5",
			"process4",
			"process3",
			"process2",
			"process1",
		}
		if !reflect.DeepEqual(names, want) {
			t.Errorf("Project.GetDependenciesOrderNames() = %v, want %v", names, want)
		}
	})
}

func TestSystem_TestComposeChainExit(t *testing.T) {
	fixture := filepath.Join("..", "..", "fixtures-code", "process-compose-chain-exit.yaml")
	t.Run(fixture, func(t *testing.T) {
		project, err := loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		runner, err := NewProjectRunner(&ProjectOpts{
			project:         project,
			processesToRun:  []string{},
			mainProcessArgs: []string{},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		err = runner.Run()
		if err == nil {
			t.Fatal("Project.Run() returned nil, want error")
		}
		want := "project non-zero exit code: 42"
		if want != err.Error() {
			t.Errorf("Project.Run() = %v, want %v", err, want)
		}
	})
}

func TestSystem_TestSuccessExitCodes(t *testing.T) {
	fixture := filepath.Join("..", "..", "fixtures-code", "process-compose-success-exit-codes.yaml")
	project, err := loader.Load(&loader.LoaderOptions{
		FileNames: []string{fixture},
	})
	if err != nil {
		t.Fatal(err.Error())
	}
	runner, err := NewProjectRunner(&ProjectOpts{
		project:        project,
		processesToRun: []string{},
	})
	if err != nil {
		t.Fatal(err.Error())
	}

	runErr := make(chan error, 1)
	go func() {
		runErr <- runner.Run()
	}()

	// `allowed` exits 130, which is in its success_exit_codes -> treated as a
	// clean success: it completes without restarting.
	waitForProcessState(t, runner, "allowed", types.ProcessStateCompleted, 10*time.Second)
	// `control` exits 130 with no allowlist -> a failure that on_failure restarts
	// (max_restarts=1) before it finally completes.
	waitForProcessState(t, runner, "control", types.ProcessStateCompleted, 10*time.Second)
	if t.Failed() {
		_ = runner.ShutDownProject()
		return
	}

	allowed, err := runner.GetProcessState("allowed")
	if err != nil {
		t.Fatal(err.Error())
	}
	if allowed.ExitCode != 130 {
		t.Errorf("allowed: exit code = %d, want 130", allowed.ExitCode)
	}
	if allowed.Restarts != 0 {
		t.Errorf("allowed: restarts = %d, want 0 (130 is in success_exit_codes)", allowed.Restarts)
	}
	if !allowed.IsReady() {
		t.Errorf("allowed: IsReady() = false, want true (130 is a success exit code)")
	}
	if got := types.DisplayProcessStatus(*allowed); got == "Failed" {
		t.Errorf("allowed: DisplayProcessStatus() = Failed, want a non-failed status")
	}

	control, err := runner.GetProcessState("control")
	if err != nil {
		t.Fatal(err.Error())
	}
	if control.Restarts == 0 {
		t.Errorf("control: restarts = 0, want > 0 (130 not in success_exit_codes => on_failure restart)")
	}
	if control.IsReady() {
		t.Errorf("control: IsReady() = true, want false (130 is a failure without success_exit_codes)")
	}

	// No exit_on_* policy is set, so the project completes cleanly (exit code 0).
	select {
	case e := <-runErr:
		if e != nil {
			t.Errorf("runner.Run() = %v, want nil", e)
		}
	case <-time.After(10 * time.Second):
		_ = runner.ShutDownProject()
		t.Error("runner.Run() did not return after both processes completed")
	}
}

// TestSystem_TestSuccessExitCodesExitOnEnd verifies that an allowlisted exit
// code combined with exit_on_end normalizes the project's own exit code to 0,
// while the same code without the allowlist still propagates as a failure.
func TestSystem_TestSuccessExitCodesExitOnEnd(t *testing.T) {
	fixture := filepath.Join("..", "..", "fixtures-code", "process-compose-success-exit-on-end.yaml")

	loadProject := func(t *testing.T) *types.Project {
		t.Helper()
		project, err := loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture},
		})
		if err != nil {
			t.Fatal(err.Error())
		}
		return project
	}

	t.Run("allowlisted code exits the project cleanly", func(t *testing.T) {
		runner, err := NewProjectRunner(&ProjectOpts{
			project:        loadProject(t),
			processesToRun: []string{},
		})
		if err != nil {
			t.Fatal(err.Error())
		}
		// signal_exit exits 130, which is in success_exit_codes, so exit_on_end
		// must shut the project down with code 0 rather than inheriting 130.
		if err := runner.Run(); err != nil {
			t.Errorf("runner.Run() = %v, want nil", err)
		}
	})

	t.Run("same code without allowlist propagates as failure", func(t *testing.T) {
		project := loadProject(t)
		// Drop the allowlist to prove it is what normalizes the exit code: the
		// raw 130 must now surface as the project's non-zero exit code.
		proc := project.Processes["signal_exit"]
		proc.SuccessExitCodes = nil
		project.Processes["signal_exit"] = proc

		runner, err := NewProjectRunner(&ProjectOpts{
			project:        project,
			processesToRun: []string{},
		})
		if err != nil {
			t.Fatal(err.Error())
		}
		err = runner.Run()
		if err == nil {
			t.Fatal("runner.Run() = nil, want non-zero exit code error")
		}
		if want := "project non-zero exit code: 130"; err.Error() != want {
			t.Errorf("runner.Run() = %q, want %q", err.Error(), want)
		}
	})
}

func TestSystem_TestComposeCircular(t *testing.T) {
	fixture1 := filepath.Join("..", "..", "fixtures-code", "process-compose-circular.yaml")
	fixture2 := filepath.Join("..", "..", "fixtures-code", "process-compose-non-circular.yaml")
	t.Run(fixture1, func(t *testing.T) {
		_, err := loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture1},
		})
		if err == nil {
			t.Error("should fail on circular dependency")
			return
		}

		_, err = loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture2},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
	})
}

func TestSystem_TestComposeScale(t *testing.T) {
	fixture := filepath.Join("..", "..", "fixtures-code", "process-compose-scale.yaml")
	t.Run(fixture, func(t *testing.T) {
		project, err := loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		runner, err := NewProjectRunner(&ProjectOpts{
			project:         project,
			processesToRun:  []string{},
			mainProcessArgs: []string{},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		go func() {
			err := runner.Run()
			if err != nil {
				t.Error(err.Error())
			}
		}()
		time.Sleep(200 * time.Millisecond)
		states, err := runner.GetProcessesState()
		if err != nil {
			t.Error(err.Error())
			return
		}
		want := 4
		if len(states.States) != want {
			t.Errorf("len(states.States) = %d, want %d", len(states.States), want)
		}

		//scale to 10
		err = runner.ScaleProcess("process1-0", 10)
		if err != nil {
			t.Error(err.Error())
			return
		}
		states, err = runner.GetProcessesState()
		if err != nil {
			t.Error(err.Error())
			return
		}
		want = 12
		if len(states.States) != want {
			t.Errorf("len(states.States) = %d, want %d", len(states.States), want)
		}

		//check scale to 0 - should fail
		err = runner.ScaleProcess("process1-00", 0)
		if err == nil {
			t.Error("should fail on scale 0")
			return
		}

		//scale to 1 and new name with -00
		err = runner.ScaleProcess("process1-00", 1)
		if err != nil {
			t.Error(err.Error())
			return
		}
		states, err = runner.GetProcessesState()
		if err != nil {
			t.Error(err.Error())
			return
		}
		want = 3
		if len(states.States) != want {
			t.Errorf("len(states.States) = %d, want %d", len(states.States), want)
		}

		//scale to 5 process2
		err = runner.ScaleProcess("process2", 5)
		if err != nil {
			t.Error(err.Error())
			return
		}
		states, err = runner.GetProcessesState()
		if err != nil {
			t.Error(err.Error())
			return
		}
		want = 7
		if len(states.States) != want {
			t.Errorf("len(states.States) = %d, want %d", len(states.States), want)
		}

		//check no change
		err = runner.ScaleProcess("process2-0", 5)
		if err != nil {
			t.Error(err.Error())
			return
		}
		statesNum := 0
		err = runner.getProcessesStateData(func(_ *types.ProcessState) {
			statesNum++
		})
		if err != nil {
			t.Error(err.Error())
			return
		}

		want = 7
		if statesNum != want {
			t.Errorf("len(states.States) = %d, want %d", statesNum, want)
		}

		//wrong process name
		err = runner.ScaleProcess("process2-00", 5)
		if err == nil {
			t.Error("should fail on wrong process name")
			return
		}
	})
}

func TestSystem_TestTransitiveDependency(t *testing.T) {
	fixture1 := filepath.Join("..", "..", "fixtures-code", "process-compose-transitive-dep.yaml")
	t.Run(fixture1, func(t *testing.T) {
		project, err := loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture1},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		runner, err := NewProjectRunner(&ProjectOpts{
			project:         project,
			processesToRun:  []string{},
			mainProcessArgs: []string{},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		err = runner.Run()
		if err != nil {
			t.Error(err.Error())
			return
		}

		states, err := runner.GetProcessesState()
		if err != nil {
			t.Error(err.Error())
			return
		}
		for _, state := range states.States {
			if state.ExitCode != 1 {
				t.Errorf("process %s exit code is not 1", state.Name)
			}
		}
	})
}

func TestSystem_TestProcListToRun(t *testing.T) {
	fixture1 := filepath.Join("..", "..", "fixtures-code", "process-compose-transitive-dep.yaml")
	t.Run("Single Proc", func(t *testing.T) {
		project, err := loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture1},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		numProc := len(project.Processes)
		runner, err := NewProjectRunner(&ProjectOpts{
			project:         project,
			processesToRun:  []string{"procA"},
			mainProcessArgs: []string{},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		if len(runner.project.Processes) != numProc {
			t.Errorf("should have %d processes", numProc)
		}
		for name, proc := range runner.project.Processes {
			if name == "procA" {
				if proc.Disabled {
					t.Errorf("process %s is disabled", name)
				}
			} else {
				if !proc.Disabled {
					t.Errorf("process %s is not disabled", name)
				}
			}
		}

	})
	t.Run("Single Proc with deps", func(t *testing.T) {
		project, err := loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture1},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		numProc := len(project.Processes)
		runner, err := NewProjectRunner(&ProjectOpts{
			project:         project,
			processesToRun:  []string{"procC"},
			mainProcessArgs: []string{},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		if len(runner.project.Processes) != numProc {
			t.Errorf("should have %d processes", numProc)
		}
		for name, proc := range runner.project.Processes {
			if proc.Disabled {
				t.Errorf("process %s is disabled", name)
			}
		}
	})
	t.Run("Single Proc no deps", func(t *testing.T) {
		project, err := loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture1},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		numProc := len(project.Processes)
		runner, err := NewProjectRunner(&ProjectOpts{
			project:         project,
			processesToRun:  []string{"procC"},
			mainProcessArgs: []string{},
			noDeps:          true,
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		if len(runner.project.Processes) != numProc {
			t.Errorf("should have %d processes", numProc)
		}
		for name, proc := range runner.project.Processes {
			if name == "procC" {
				if proc.Disabled {
					t.Errorf("process %s is disabled", name)
				}
			} else {
				if !proc.Disabled {
					t.Errorf("process %s is not disabled", name)
				}
			}
		}
	})
}

// TestSystem_TestUpdateKeepsProjectAlive makes sure that updating the only
// running process doesn't shut the project down: the update stops it before
// starting it again, and that momentary gap must not be read as "all processes
// are done".
func TestSystem_TestUpdateKeepsProjectAlive(t *testing.T) {
	fixture := filepath.Join("..", "..", "fixtures-code", "process-compose-namespace-profiles.yaml")
	load := func() *types.Project {
		project, err := loader.Load(&loader.LoaderOptions{FileNames: []string{fixture}})
		if err != nil {
			t.Fatal(err.Error())
		}
		return project
	}
	runner, err := NewProjectRunner(&ProjectOpts{
		project:         load(),
		processesToRun:  []string{"customer-api"},
		mainProcessArgs: []string{},
	})
	if err != nil {
		t.Fatal(err.Error())
	}
	runErr := make(chan error, 1)
	go func() {
		runErr <- runner.Run()
	}()
	waitForProcessLaunched(t, runner, "customer-api", 10*time.Second)

	// Change the only running process so the update has to restart it.
	updated := load()
	proc := updated.Processes["customer-api"]
	proc.Command = "sleep 31"
	updated.Processes["customer-api"] = proc
	if _, err := runner.UpdateProject(updated); err != nil {
		t.Fatal(err.Error())
	}

	select {
	case err := <-runErr:
		t.Fatalf("the project completed during the update: %v", err)
	case <-time.After(time.Second):
	}
	waitForProcessLaunched(t, runner, "customer-api", 10*time.Second)

	_ = runner.ShutDownProject()
	if err := <-runErr; err != nil {
		t.Errorf("runner.Run() = %v, want nil", err)
	}
}

// TestSystem_TestProcListToRunSurvivesReload makes sure a config reload doesn't
// resurrect - and start - the processes left out of an `up <process>...`
// selection. A reload loads the project from disk without the selection, so it
// has to be re-applied on update, the same way the admission policies are.
func TestSystem_TestProcListToRunSurvivesReload(t *testing.T) {
	assertOnlySelectedEnabled := func(t *testing.T, runner *ProjectRunner, selected string) {
		t.Helper()
		for name, proc := range runner.project.Processes {
			if proc.Disabled == (name == selected) {
				t.Errorf("process %s: disabled = %v after reload, want %v", name, proc.Disabled, name != selected)
			}
		}
		for _, name := range []string{"admin-api", "admin-ui", "shared-db"} {
			state, err := runner.GetProcessState(name)
			if err != nil {
				t.Fatal(err.Error())
			}
			if state.IsRunning {
				t.Errorf("process %s was started by the reload", name)
			}
		}
	}

	t.Run("Selection is kept", func(t *testing.T) {
		runner, err := NewProjectRunner(&ProjectOpts{
			project:         loadFixtureWithNamespaces(t, "process-compose-namespace-profiles.yaml"),
			processesToRun:  []string{"customer-api"},
			mainProcessArgs: []string{},
		})
		if err != nil {
			t.Fatal(err.Error())
		}
		runErr := make(chan error, 1)
		go func() {
			runErr <- runner.Run()
		}()
		defer func() {
			_ = runner.ShutDownProject()
			if err := <-runErr; err != nil {
				t.Errorf("runner.Run() = %v, want nil", err)
			}
		}()
		waitForProcessLaunched(t, runner, "customer-api", 10*time.Second)

		// A reload loads the project from disk - nothing is disabled there.
		reloaded := loadFixtureWithNamespaces(t, "process-compose-namespace-profiles.yaml")
		status, err := runner.UpdateProject(reloaded)
		if err != nil {
			t.Fatal(err.Error())
		}
		if len(status) != 0 {
			t.Errorf("reload changed %v, want no changes", status)
		}
		assertOnlySelectedEnabled(t, runner, "customer-api")
	})

	t.Run("Selection is kept with no deps", func(t *testing.T) {
		runner, err := NewProjectRunner(&ProjectOpts{
			project:         loadFixtureWithNamespaces(t, "process-compose-namespace-profiles.yaml"),
			processesToRun:  []string{"customer-api"},
			mainProcessArgs: []string{},
			noDeps:          true,
		})
		if err != nil {
			t.Fatal(err.Error())
		}
		runErr := make(chan error, 1)
		go func() {
			runErr <- runner.Run()
		}()
		defer func() {
			_ = runner.ShutDownProject()
			if err := <-runErr; err != nil {
				t.Errorf("runner.Run() = %v, want nil", err)
			}
		}()
		waitForProcessLaunched(t, runner, "customer-api", 10*time.Second)

		reloaded := loadFixtureWithNamespaces(t, "process-compose-namespace-profiles.yaml")
		status, err := runner.UpdateProject(reloaded)
		if err != nil {
			t.Fatal(err.Error())
		}
		if len(status) != 0 {
			t.Errorf("reload changed %v, want no changes", status)
		}
		assertOnlySelectedEnabled(t, runner, "customer-api")
	})

	t.Run("Selected process removed from the config", func(t *testing.T) {
		runner, err := NewProjectRunner(&ProjectOpts{
			project:         loadFixtureWithNamespaces(t, "process-compose-namespace-profiles.yaml"),
			processesToRun:  []string{"customer-api"},
			mainProcessArgs: []string{},
		})
		if err != nil {
			t.Fatal(err.Error())
		}
		runErr := make(chan error, 1)
		go func() {
			runErr <- runner.Run()
		}()
		defer func() {
			_ = runner.ShutDownProject()
		}()
		waitForProcessLaunched(t, runner, "customer-api", 10*time.Second)

		// The only selected process is gone - the reload must drop it instead
		// of failing, and must not start the rest of the project.
		reloaded := loadFixtureWithNamespaces(t, "process-compose-namespace-profiles.yaml")
		delete(reloaded.Processes, "customer-api")
		status, err := runner.UpdateProject(reloaded)
		if err != nil {
			t.Fatal(err.Error())
		}
		if status["customer-api"] != types.ProcessUpdateRemoved {
			t.Errorf("customer-api: status = %q, want %q", status["customer-api"], types.ProcessUpdateRemoved)
		}
		for name, proc := range runner.project.Processes {
			if !proc.Disabled {
				t.Errorf("process %s should stay disabled after its selection was removed", name)
			}
		}
		// Nothing is left to run - the project has to complete on its own and
		// not hang waiting for a process that will never start.
		select {
		case err := <-runErr:
			if err != nil {
				t.Errorf("runner.Run() = %v, want nil", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("project did not complete after its last running process was removed")
		}
	})
}

func TestSystem_TestProcListShutsDownInOrder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping on Windows: fixture uses bash and POSIX shell redirection")
	}
	fixture1 := filepath.Join("..", "..", "fixtures-code", "process-compose-shutdown-inorder.yaml")
	t.Run("Single Proc with deps", func(t *testing.T) {
		// The fixture's shutdown.command appends to this file. Using a fresh
		// path per run avoids cross-test contamination; t.Setenv restores the
		// previous value on cleanup.
		shutdownLog := filepath.Join(t.TempDir(), "shutdown_order.log")
		t.Setenv("PC_TEST_SHUTDOWN_LOG", shutdownLog)

		project, err := loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture1},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		numProc := len(project.Processes)
		runner, err := NewProjectRunner(&ProjectOpts{
			project:           project,
			processesToRun:    []string{},
			mainProcessArgs:   []string{},
			isOrderedShutdown: project.IsOrderedShutdown,
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		if len(runner.project.Processes) != numProc {
			t.Errorf("should have %d processes", numProc)
		}
		for name, proc := range runner.project.Processes {
			if proc.Disabled {
				t.Errorf("process %s is disabled", name)
			}
		}
		go func() {
			err := runner.Run()
			if err != nil {
				t.Error(err.Error())
			}
		}()
		// Wait for all processes to reach Running before triggering shutdown;
		// shutdown.command relies only on shutDown() being invoked in order, not
		// on signal-delivery races, but we still need the runner to have started
		// all processes before ShutDownProject is meaningful.
		for _, name := range []string{"procA", "procB", "procC", "procD"} {
			waitForProcessState(t, runner, name, types.ProcessStateRunning, 5*time.Second)
		}
		states, err := runner.GetProcessesState()
		if err != nil {
			t.Error(err.Error())
			return
		}
		want := 4
		if len(states.States) != want {
			t.Errorf("len(states.States) = %d, want %d", len(states.States), want)
		}

		err = runner.ShutDownProject()
		if err != nil {
			t.Error(err.Error())
			return
		}
		runningProcesses := 0
		err = runner.getProcessesStateData(func(state *types.ProcessState) {
			if state.IsRunning {
				runningProcesses++
			}
		})
		if err != nil {
			t.Error(err.Error())
			return
		}
		want = 0
		if runningProcesses != want {
			t.Errorf("runningProcesses = %d, want %d", runningProcesses, want)
		}
		// Read the shutdown-order file written by each process's
		// shutdown.command. C and D shut down in parallel, so either order
		// between them is acceptable.
		wantOrder1 := []string{"B: exit", "D: exit", "C: exit", "A: exit"}
		wantOrder2 := []string{"B: exit", "C: exit", "D: exit", "A: exit"}

		// Poll briefly: shutdown.command writes happen during ShutDownProject
		// and should be on disk by now, but tolerate small fs lag on slow CI.
		var order []string
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			data, readErr := os.ReadFile(shutdownLog)
			if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
				t.Error(readErr.Error())
				return
			}
			order = order[:0]
			for line := range strings.SplitSeq(strings.TrimRight(string(data), "\n"), "\n") {
				if line != "" {
					order = append(order, line)
				}
			}
			if slices.Equal(order, wantOrder1) || slices.Equal(order, wantOrder2) {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if !slices.Equal(order, wantOrder1) && !slices.Equal(order, wantOrder2) {
			t.Errorf("content = %v, want %v or %v", order, wantOrder1, wantOrder2)
			return
		}
	})
}

func TestSystem_TestProcShutDownNoRestart(t *testing.T) {
	restarting := "Restarting"
	notRestarting := "NotRestarting"
	shell := command.DefaultShellConfig()
	project := &types.Project{
		Processes: map[string]types.ProcessConfig{
			restarting: {
				Name:        restarting,
				ReplicaName: restarting,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, getSleepCommand(2.0)},
				RestartPolicy: types.RestartPolicyConfig{
					Restart: types.RestartPolicyAlways,
				},
			},
			notRestarting: {
				Name:        notRestarting,
				ReplicaName: notRestarting,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, getSleepCommand(2.0)},
				RestartPolicy: types.RestartPolicyConfig{
					Restart: types.RestartPolicyNo,
				},
			},
		},
		ShellConfig: shell,
	}
	runner, err := NewProjectRunner(&ProjectOpts{
		project: project,
	})
	if err != nil {
		t.Error(err.Error())
		return
	}
	go func() {
		err := runner.Run()
		if err != nil {
			t.Error(err.Error())
		}
	}()
	time.Sleep(100 * time.Millisecond)
	state, err := runner.GetProcessState(restarting)
	if err != nil {
		t.Error(err.Error())
		return
	}
	if state.Status != types.ProcessStateRunning {
		t.Errorf("process %s is not running", restarting)
		return
	}
	err = runner.StopProcess(restarting)
	if err != nil {
		t.Error(err.Error())
		return
	}

	waitForProcessState(t, runner, restarting, types.ProcessStateCompleted, 5*time.Second)
	if t.Failed() {
		return
	}
	state, err = runner.GetProcessState(notRestarting)
	if err != nil {
		t.Error(err.Error())
		return
	}
	if state.Status != types.ProcessStateRunning {
		t.Errorf("process %s is not running", notRestarting)
		return
	}
	err = runner.StopProcess(notRestarting)
	if err != nil {
		t.Error(err.Error())
		return
	}

	waitForProcessState(t, runner, notRestarting, types.ProcessStateCompleted, 5*time.Second)
}
func TestSystem_TestReadyLine(t *testing.T) {
	proc1 := "proc1"
	proc2 := "proc2"
	shell := command.DefaultShellConfig()
	project := &types.Project{
		Processes: map[string]types.ProcessConfig{
			proc1: {
				Name:         proc1,
				ReplicaName:  proc1,
				Executable:   shell.ShellCommand,
				Args:         []string{shell.ShellArgument, getSleepCommand(0.3) + " && echo ready"},
				ReadyLogLine: "ready",
			},
			proc2: {
				Name:        proc2,
				ReplicaName: proc2,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, getSleepCommand(2.0)},
				DependsOn: map[string]types.ProcessDependency{
					proc1: {
						Condition: types.ProcessConditionLogReady,
					},
				},
			},
		},
		ShellConfig: shell,
	}
	runner, err := NewProjectRunner(&ProjectOpts{
		project: project,
	})
	if err != nil {
		t.Error(err.Error())
		return
	}
	go func() {
		err = runner.Run()
		if err != nil {
			t.Error(err.Error())
		}
	}()
	time.Sleep(100 * time.Millisecond)
	proc := runner.getRunningProcess(proc2)
	if proc == nil {
		t.Fatalf("process %s is nil", proc2)
	}
	state := proc.getStatusName()

	if state != types.ProcessStatePending {
		t.Errorf("process %s is %s want %s", proc2, state, types.ProcessStatePending)
		return
	}
	// Wait for proc2 to become running (it waits for proc1 ready log line)
	for range 50 {
		proc = runner.getRunningProcess(proc2)
		if proc != nil && proc.getStatusName() == types.ProcessStateRunning {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if proc == nil {
		t.Fatalf("process %s is nil", proc2)
	}
	state = proc.getStatusName()
	if state != types.ProcessStateRunning {
		t.Errorf("process %s is %s want %s", proc2, state, types.ProcessStateRunning)
		return
	}
}

func TestSystem_TestReadyLineWithSkipped(t *testing.T) {
	proc1 := "proc1"
	proc2 := "proc2"
	shell := command.DefaultShellConfig()
	project := &types.Project{
		Processes: map[string]types.ProcessConfig{
			proc1: {
				Name:         proc1,
				ReplicaName:  proc1,
				Executable:   shell.ShellCommand,
				Args:         []string{shell.ShellArgument, "echo I will fail && exit 1"},
				ReadyLogLine: "ready",
			},
			proc2: {
				Name:        proc2,
				ReplicaName: proc2,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, getSleepCommand(2.0)},
				DependsOn: map[string]types.ProcessDependency{
					proc1: {
						Condition: types.ProcessConditionLogReady,
					},
				},
				RestartPolicy: types.RestartPolicyConfig{
					ExitOnSkipped: true,
				},
			},
		},
		ShellConfig: shell,
	}
	runner, err := NewProjectRunner(&ProjectOpts{
		project: project,
	})
	if err != nil {
		t.Error(err.Error())
		return
	}

	err = runner.Run()
	if err == nil {
		t.Error(fmt.Errorf("should fail"))
	}
	var exitErr *ExitError
	if errors.As(err, &exitErr) {
		if exitErr.Code != 1 {
			t.Error(fmt.Errorf("should fail with exit code 1"))
		}
	}

}

// TestSystem_ReadyLineWithReadinessProbe covers a server that prints a boot
// line long before its readiness probe can pass, because the probe only
// succeeds once a sibling init process has run (#531). The init process waits
// for the boot line, and the app waits for both the probe and the init.
func TestSystem_ReadyLineWithReadinessProbe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping on Windows: readiness probe uses POSIX test")
	}
	marker := filepath.Join(t.TempDir(), "initialized")
	shell := command.DefaultShellConfig()
	project := &types.Project{
		ShellConfig: shell,
		Processes: map[string]types.ProcessConfig{
			"db": {
				Name:        "db",
				ReplicaName: "db",
				Executable:  shell.ShellCommand,
				// The probe fails at least once before the boot line appears.
				Args:         []string{shell.ShellArgument, getSleepCommand(1.5) + " && echo booted && " + getSleepCommand(10)},
				ReadyLogLine: "booted",
				ReadinessProbe: &health.Probe{
					Exec:             &health.ExecProbe{Command: "test -f " + marker},
					PeriodSeconds:    1,
					FailureThreshold: 10,
				},
			},
			"init": {
				Name:        "init",
				ReplicaName: "init",
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, "touch " + marker},
				DependsOn: map[string]types.ProcessDependency{
					"db": {Condition: types.ProcessConditionLogReady},
				},
			},
			"app": {
				Name:        "app",
				ReplicaName: "app",
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, getSleepCommand(10)},
				DependsOn: map[string]types.ProcessDependency{
					"db":   {Condition: types.ProcessConditionHealthy},
					"init": {Condition: types.ProcessConditionCompletedSuccessfully},
				},
			},
		},
	}
	runner, err := NewProjectRunner(&ProjectOpts{project: project})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = runner.Run()
	}()
	t.Cleanup(func() {
		_ = runner.ShutDownProject()
	})

	waitForProcessState(t, runner, "init", types.ProcessStateCompleted, 5*time.Second)
	waitForProcessState(t, runner, "app", types.ProcessStateRunning, 5*time.Second)
}

// TestSystem_TestReadyLineProjectReadiness makes sure that a running process
// with a `ready_log_line` keeps the project not ready until the line is printed.
func TestSystem_TestReadyLineProjectReadiness(t *testing.T) {
	proc1 := "proc1"
	shell := command.DefaultShellConfig()
	project := &types.Project{
		Processes: map[string]types.ProcessConfig{
			proc1: {
				Name:         proc1,
				ReplicaName:  proc1,
				Executable:   shell.ShellCommand,
				Args:         []string{shell.ShellArgument, getSleepCommand(1.0) + " && echo ready && " + getSleepCommand(2.0)},
				ReadyLogLine: "ready",
			},
		},
		ShellConfig: shell,
	}
	runner, err := NewProjectRunner(&ProjectOpts{
		project: project,
	})
	if err != nil {
		t.Fatal(err.Error())
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = runner.Run()
	}()
	defer func() {
		_ = runner.ShutDownProject()
		<-done
	}()

	// Asserting "not ready" before the line is due would fail whenever the
	// test happens to be slower than the process.
	var healthWhenReady string
	if !waitFor(10*time.Second, func() bool {
		states, err := runner.GetProcessesState()
		if err != nil {
			t.Fatal(err.Error())
		}
		healthWhenReady = states.States[0].Health
		return states.IsReady()
	}) {
		t.Fatal("project did not become ready")
	}
	if healthWhenReady != types.ProcessHealthReady {
		t.Fatalf("project is ready before the ready log line was printed (health: %q)", healthWhenReady)
	}
}

func TestUpdateProject(t *testing.T) {
	proc1 := "process1"
	proc2 := "process2"
	proc3 := "process3"
	shell := command.DefaultShellConfig()
	p, err := NewProjectRunner(&ProjectOpts{
		project: &types.Project{
			ShellConfig: shell,
			Processes: map[string]types.ProcessConfig{
				proc1: {
					Name:        proc1,
					ReplicaName: proc1,
					Executable:  shell.ShellCommand,
					Args:        []string{shell.ShellArgument, "echo process1"},
					Environment: []string{
						"VAR1=value1",
						"VAR2=value2",
					},
				},
				proc2: {
					Name:        proc2,
					ReplicaName: proc2,
					Executable:  shell.ShellCommand,
					Args:        []string{shell.ShellArgument, "echo process2"},
					Environment: []string{
						"VAR3=value3",
						"VAR4=value4",
					},
				},
			},
		},
	})
	if err != nil {
		t.Error(err.Error())
		return
	}
	go func() {
		err := p.Run()
		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}
	}()
	time.Sleep(100 * time.Millisecond)

	// Test when no changes are made
	project := &types.Project{
		ShellConfig: shell,
		Processes: map[string]types.ProcessConfig{
			proc1: {
				Name:        proc1,
				ReplicaName: proc1,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, "echo process1"},
				Environment: []string{
					"VAR1=value1",
					"VAR2=value2",
				},
			},
			proc2: {
				Name:        proc2,
				ReplicaName: proc2,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, "echo process2"},
				Environment: []string{
					"VAR3=value3",
					"VAR4=value4",
				},
			},
		},
	}
	status, err := p.UpdateProject(project)
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
	if len(status) != 0 {
		t.Errorf("Unexpected status: %v", status)
	}

	// Test when a process is updated
	project = &types.Project{
		ShellConfig: shell,
		Processes: map[string]types.ProcessConfig{
			proc1: {
				Name:        proc1,
				ReplicaName: proc1,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, "echo updated"},
				Environment: []string{
					"VAR1=value1",
					"VAR2=value2",
				},
			},
			proc2: {
				Name:        proc2,
				ReplicaName: proc2,
				Command:     "echo process2 updated",
				Environment: []string{
					"VAR3=value3",
					"VAR4=value4",
				},
			},
		},
	}
	status, err = p.UpdateProject(project)
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
	proc, ok := p.project.Processes[proc1]
	if !ok {
		t.Errorf("Process 'process1' not found in updated project")
	}
	if proc.Args[1] != "echo updated" {
		t.Errorf("Process 'process1' command is %s want 'echo updated'", proc.Args[1])
	}
	updatedStatus := status[proc1]
	if updatedStatus != types.ProcessUpdateUpdated {
		t.Errorf("Process 'process1' status is %s want %s", updatedStatus, types.ProcessUpdateUpdated)
	}

	proc, ok = p.project.Processes[proc2]
	if !ok {
		t.Errorf("Process 'process2' not found in updated project")
	}
	if proc.Args[1] != "echo process2 updated" {
		t.Errorf("Process 'process2' command is %s want 'echo process2 updated'", proc.Args[1])
	}
	updatedStatus = status[proc2]
	if updatedStatus != types.ProcessUpdateUpdated {
		t.Errorf("Process 'process2' status is %s want %s", updatedStatus, types.ProcessUpdateUpdated)
	}
	time.Sleep(100 * time.Millisecond)

	// Test when a process is deleted
	project = &types.Project{
		Processes: map[string]types.ProcessConfig{
			proc2: {
				Name:        proc2,
				ReplicaName: proc2,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, "echo process2"},
				Environment: []string{
					"VAR3=value3",
					"VAR4=value4",
				},
			},
		},
	}
	status, err = p.UpdateProject(project)
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
	if _, ok = p.project.Processes[proc1]; ok {
		t.Errorf("Process 'process1' still exists in updated project")
	}
	updatedStatus = status[proc1]
	if updatedStatus != types.ProcessUpdateRemoved {
		t.Errorf("Process 'process1' status is %s want %s", updatedStatus, types.ProcessUpdateRemoved)
	}
	time.Sleep(100 * time.Millisecond)

	// Test when a new process is added
	project = &types.Project{
		Processes: map[string]types.ProcessConfig{
			"process3": {
				Name:        proc3,
				ReplicaName: proc3,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, "echo process3"},
				Environment: []string{
					"VAR5=value5",
					"VAR6=value6",
				},
			},
		},
	}
	status, err = p.UpdateProject(project)
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
	if _, ok = p.project.Processes[proc3]; !ok {
		t.Errorf("Process 'process3' not found in updated project")
	}
	updatedStatus = status[proc3]
	if updatedStatus != types.ProcessUpdateAdded {
		t.Errorf("Process 'process1' status is %s want %s", updatedStatus, types.ProcessUpdateAdded)
	}
}

func assertProcessStatus(t *testing.T, proc *Process, procName string, wantStatus string) {
	t.Helper()
	if proc == nil {
		t.Fatalf("process %s is nil, expected status %s", procName, wantStatus)
	}
	status := proc.getStatusName()
	if status != wantStatus {
		t.Fatalf("process %s status want %s got %s", procName, wantStatus, status)
	}
}

func TestSystem_TestProcShutDownWithConfiguredTimeOut(t *testing.T) {
	ignoresSigTerm := "IgnoresSIGTERM"
	shell := command.DefaultShellConfig()
	timeout := 3

	project := &types.Project{
		Processes: map[string]types.ProcessConfig{
			ignoresSigTerm: {
				Name:        ignoresSigTerm,
				ReplicaName: ignoresSigTerm,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, ""},
				ShutDownParams: types.ShutDownParams{
					ShutDownTimeout: timeout,
					Signal:          int(syscall.SIGTERM),
				},
			},
		},
		ShellConfig: shell,
	}
	t.Run("with timeout sigterm fail", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Skipping SIGTERM ignore test on Windows")
		}
		procConf := project.Processes[ignoresSigTerm]
		procConf.Args[1] = "trap '' SIGTERM && sleep 60"
		project.Processes[ignoresSigTerm] = procConf
		runner, err := NewProjectRunner(&ProjectOpts{project: project})
		if err != nil {
			t.Fatalf("%s", err)
		}
		go func() {
			err := runner.Run()
			if err != nil {
				t.Errorf("%s", err)
			}
		}()

		var proc *Process
		for range 10 {
			time.Sleep(100 * time.Millisecond)
			proc = runner.getRunningProcess(ignoresSigTerm)
			if proc != nil {
				break
			}
		}
		assertProcessStatus(t, proc, ignoresSigTerm, types.ProcessStateRunning)

		// If the test fails, cleanup after ourselves
		defer func(command command.Commander) {
			_ = command.Stop(int(syscall.SIGKILL), true)
		}(proc.command)

		stopDone := make(chan struct{})
		go func() {
			defer close(stopDone)
			err := runner.StopProcess(ignoresSigTerm)
			if err != nil {
				t.Errorf("%s", err)
			}
		}()

		for i := 0; i < timeout-1; i++ {
			time.Sleep(time.Second)
			assertProcessStatus(t, proc, ignoresSigTerm, types.ProcessStateTerminating)
		}

		time.Sleep(2 * time.Second)
		assertProcessStatus(t, proc, ignoresSigTerm, types.ProcessStateCompleted)
		<-stopDone
	})

	t.Run("with timeout sigterm success", func(t *testing.T) {
		procConf := project.Processes[ignoresSigTerm]
		if runtime.GOOS == "windows" {
			procConf.Args[1] = "ping 127.0.0.1 -n 60"
		} else {
			procConf.Args[1] = "sleep 60"
		}
		project.Processes[ignoresSigTerm] = procConf
		runner, err := NewProjectRunner(&ProjectOpts{project: project})
		if err != nil {
			t.Fatalf("%s", err)
		}
		go func() {
			err1 := runner.Run()
			if err1 != nil {
				t.Errorf("%s", err1)
			}
		}()
		var proc *Process
		for range 10 {
			time.Sleep(100 * time.Millisecond)
			proc = runner.getRunningProcess(ignoresSigTerm)
			if proc != nil {
				break
			}
		}
		assertProcessStatus(t, proc, ignoresSigTerm, types.ProcessStateRunning)
		err = runner.StopProcess(ignoresSigTerm)
		if err != nil {
			t.Errorf("%s", err)
		}
		time.Sleep(200 * time.Millisecond)
		assertProcessStatus(t, proc, ignoresSigTerm, types.ProcessStateCompleted)
	})

}

func TestSystem_TestRestartingProcessShutDown(t *testing.T) {
	proc1 := "proc1"
	shell := command.DefaultShellConfig()
	p, err := NewProjectRunner(&ProjectOpts{
		project: &types.Project{
			ShellConfig: shell,
			Processes: map[string]types.ProcessConfig{
				proc1: {
					Name:        proc1,
					ReplicaName: proc1,
					Executable:  shell.ShellCommand,
					Args:        []string{shell.ShellArgument, getSleepCommand(0.2)},
					RestartPolicy: types.RestartPolicyConfig{
						Restart:        types.RestartPolicyAlways,
						BackoffSeconds: 1,
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err.Error())
	}
	go func() {
		err := p.Run()
		if err != nil {
			t.Errorf("Failed to run project: %v", err)
		}
	}()
	var proc *Process
	for range 50 {
		proc = p.getRunningProcess(proc1)
		if proc != nil && proc.getStatusName() == types.ProcessStateRestarting {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	assertProcessStatus(t, proc, proc1, types.ProcessStateRestarting)
	err = p.StopProcess(proc1)
	if err != nil {
		t.Fatalf("Failed to stop process: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	assertProcessStatus(t, proc, proc1, types.ProcessStateCompleted)
}

// Test for Issue #280
func TestSystem_WaitForStartShutDown(t *testing.T) {
	proc1 := "proc1"
	proc2 := "proc2"
	proc3 := "proc3"
	proc4 := "proc4"
	shell := command.DefaultShellConfig()
	project := &types.Project{
		Processes: map[string]types.ProcessConfig{
			proc1: {
				Name:        proc1,
				ReplicaName: proc1,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, "echo " + proc1},
				DependsOn: map[string]types.ProcessDependency{
					proc3: {
						Condition: types.ProcessConditionStarted,
					},
				},
			},
			proc2: {
				Name:        proc2,
				ReplicaName: proc2,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, "echo " + proc2},
				DependsOn: map[string]types.ProcessDependency{
					proc3: {
						Condition: types.ProcessConditionStarted,
					},
				},
			},
			proc3: {
				Name:        proc3,
				ReplicaName: proc3,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, "echo " + proc3},
				DependsOn: map[string]types.ProcessDependency{
					proc4: {
						Condition: types.ProcessConditionCompleted,
					},
				},
			},
			proc4: {
				Name:        proc4,
				ReplicaName: proc4,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, getSleepCommand(5.0) + " && echo " + proc4},
			},
		},
		ShellConfig: shell,
	}
	p, err := NewProjectRunner(&ProjectOpts{
		project: project,
	})
	if err != nil {
		t.Fatal(err.Error())
	}
	go func() {
		err := p.Run()
		if err != nil {
			t.Errorf("Failed to run project: %v", err)
		}
	}()
	time.Sleep(300 * time.Millisecond)
	err = p.ShutDownProject()
	if err != nil {
		t.Fatalf("Failed to stop project: %v", err)
	}
}

func TestSystem_TestEnvCmds(t *testing.T) {
	proc1 := "proc1"
	shell := command.DefaultShellConfig()
	echoCmd := "echo $LIVE $LONG and $PROSPER"
	if runtime.GOOS == "windows" {
		echoCmd = "echo %LIVE% %LONG% and %PROSPER%"
	}
	project := &types.Project{
		EnvCommands: map[string]string{
			"LIVE":    "echo live",
			"LONG":    "echo long",
			"PROSPER": "echo prosper",
		},
		Processes: map[string]types.ProcessConfig{
			proc1: {
				Name:        proc1,
				ReplicaName: proc1,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, echoCmd},
			},
		},
		ShellConfig: shell,
	}
	runner, err := NewProjectRunner(&ProjectOpts{
		project: project,
	})
	if err != nil {
		t.Error(err.Error())
		return
	}
	err = runner.Run()
	if err != nil {
		t.Error(err.Error())
	}
	log, err := runner.GetProcessLog(proc1, 0, 1)
	if err != nil {
		t.Error(err.Error())
		return
	}
	if len(log) != 1 {
		t.Fatalf("Expected 1 log message, got %d", len(log))
	}
	if strings.TrimRight(log[0], "\r\n ") != "live long and prosper" {
		t.Errorf("Expected log message to be 'live long and prosper', got '%s'", log[0])
	}
}

func TestSystem_TestLogTruncate(t *testing.T) {
	proc1 := "proc1"
	shell := command.DefaultShellConfig()
	project := &types.Project{
		Processes: map[string]types.ProcessConfig{
			proc1: {
				Name:        proc1,
				ReplicaName: proc1,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, "echo Live long and prosper"},
				RestartPolicy: types.RestartPolicyConfig{
					Restart:        types.RestartPolicyAlways,
					BackoffSeconds: 1,
				},
			},
		},
		ShellConfig: shell,
	}
	runner, err := NewProjectRunner(&ProjectOpts{
		project:      project,
		truncateLogs: false, //test with off
	})
	if err != nil {
		t.Error(err.Error())
		return
	}
	go func() {
		err := runner.Run()
		if err != nil {
			t.Errorf("Failed to run project: %v", err)
		}
	}()
	time.Sleep(1100 * time.Millisecond)
	err = runner.ShutDownProject()
	if err != nil {
		t.Error(err.Error())
	}
	log, err := runner.GetProcessLog(proc1, 0, 2)
	if err != nil {
		t.Error(err.Error())
		return
	}
	if len(log) != 2 {
		t.Fatalf("Expected 2 log message, got %d", len(log))
	}
	runner, err = NewProjectRunner(&ProjectOpts{
		project:      project,
		truncateLogs: true, //test with on
	})
	if err != nil {
		t.Error(err.Error())
		return
	}
	go func() {
		err := runner.Run()
		if err != nil {
			t.Errorf("Failed to run project: %v", err)
		}
	}()
	time.Sleep(1100 * time.Millisecond)
	err = runner.ShutDownProject()
	if err != nil {
		t.Error(err.Error())
	}
	log, err = runner.GetProcessLog(proc1, 0, 2)
	if err != nil {
		t.Error(err.Error())
		return
	}
	if len(log) != 1 {
		t.Fatalf("Expected 1 log message, got %d", len(log))
	}
}

func TestSystem_ConcurrentRestartRaceCondition(t *testing.T) {
	testProcess := "TestProcess"
	shell := command.DefaultShellConfig()

	project := &types.Project{
		Processes: map[string]types.ProcessConfig{
			testProcess: {
				Name:        testProcess,
				ReplicaName: testProcess,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, getSleepCommand(2.0)},
				RestartPolicy: types.RestartPolicyConfig{
					Restart: types.RestartPolicyNo,
				},
			},
		},
		ShellConfig: shell,
	}

	runner, err := NewProjectRunner(&ProjectOpts{
		project:         project,
		processesToRun:  []string{},
		noDeps:          false,
		mainProcess:     "",
		mainProcessArgs: []string{},
		isTuiOn:         false,
	})
	if err != nil {
		t.Error(err.Error())
		return
	}

	// Start the runner
	go func() {
		err1 := runner.Run()
		if err1 != nil {
			t.Errorf("Runner failed: %s", err1)
		}
	}()

	// Wait for the initial process to be running
	for attempts := range 100 {
		isRunning := false
		err := runner.getProcessStateData(testProcess, func(state *types.ProcessState) {
			isRunning = state.Status == types.ProcessStateRunning
		})
		if isRunning && err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
		if attempts == 99 {
			t.Fatal("Process failed to start within timeout")
		}
	}

	// Test concurrent restarts with synchronization barrier
	const numConcurrentRestarts = 20
	results := make(chan error, numConcurrentRestarts)
	startBarrier := make(chan struct{})

	// Launch multiple concurrent restart operations
	for range numConcurrentRestarts {
		go func() {
			<-startBarrier // Wait for all goroutines to be ready
			err := runner.RestartProcess(testProcess)
			results <- err
		}()
	}

	// Signal all goroutines to start simultaneously (maximizes race condition chance)
	close(startBarrier)

	// Collect all results
	var restartErrors []error
	for range numConcurrentRestarts {
		err := <-results
		if err != nil {
			restartErrors = append(restartErrors, err)
		}
	}

	// All restarts should succeed regardless of race condition
	if len(restartErrors) > 0 {
		t.Errorf("Expected all restarts to succeed, but got %d errors: %v", len(restartErrors), restartErrors)
		return
	}

	// The key test: verify coalescing worked - no restart should be in progress
	runner.restartMutex.Lock()
	hasWaiters := len(runner.restartCalls) > 0
	runner.restartMutex.Unlock()

	if hasWaiters {
		t.Error("No restart waiters should remain after all requests completed")
		return
	}

	// The last restart may still be transitioning (Terminating → Launching →
	// Running). Wait briefly for the post-restart state to stabilize instead of
	// racing it — on slower runners (e.g. macOS) the underlying `sleep 2` of an
	// earlier launch can complete before we sample the state.
	waitForProcessState(t, runner, testProcess, types.ProcessStateRunning, 5*time.Second)

	// Verify exactly one process is running after all concurrent restarts
	state, err := runner.GetProcessState(testProcess)
	if err != nil {
		t.Error(err.Error())
		return
	}
	if state.Status != types.ProcessStateRunning {
		t.Errorf("Process should be running after restarts, got status: %s", state.Status)
		return
	}

	// Clean shutdown
	err = runner.StopProcess(testProcess)
	if err != nil {
		t.Error(err.Error())
		return
	}
}

func TestSystem_StartProcessResetsStaleTerminatingState(t *testing.T) {
	testProcess := "stale_terminating"
	shell := command.DefaultShellConfig()

	project := &types.Project{
		Processes: map[string]types.ProcessConfig{
			testProcess: {
				Name:        testProcess,
				ReplicaName: testProcess,
				Executable:  shell.ShellCommand,
				Args:        []string{shell.ShellArgument, getSleepCommand(1.0)},
				RestartPolicy: types.RestartPolicyConfig{
					Restart: types.RestartPolicyNo,
				},
			},
		},
		ShellConfig: shell,
	}

	runner, err := NewProjectRunner(&ProjectOpts{
		project:         project,
		processesToRun:  []string{},
		noDeps:          false,
		mainProcess:     "",
		mainProcessArgs: []string{},
		isTuiOn:         false,
	})
	if err != nil {
		t.Error(err.Error())
		return
	}

	// Simulate stale state from a prior broken termination.
	runner.statesMutex.Lock()
	runner.processStates[testProcess].Status = types.ProcessStateTerminating
	runner.processStates[testProcess].IsRunning = false
	runner.statesMutex.Unlock()
	runner.runProcMutex.Lock()
	runner.runningProcesses = make(map[string]*Process)
	runner.runProcMutex.Unlock()
	runner.doneProcMutex.Lock()
	runner.doneProcesses = make(map[string]*Process)
	runner.doneProcMutex.Unlock()
	runner.logger = pclog.NewNilLogger()

	if err := runner.StartProcess(testProcess); err != nil {
		t.Fatalf("failed to start process: %v", err)
	}

	var lastStatus string
	for attempts := range 200 {
		state, stateErr := runner.GetProcessState(testProcess)
		if stateErr != nil {
			t.Fatalf("failed to get process state: %v", stateErr)
		}
		lastStatus = state.Status
		if state.Status == types.ProcessStateRunning || state.Status == types.ProcessStateCompleted {
			break
		}
		time.Sleep(10 * time.Millisecond)
		if attempts == 199 {
			t.Fatalf("process failed to leave stale Terminating state, last status=%s", state.Status)
		}
	}

	if lastStatus == types.ProcessStateTerminating {
		t.Fatalf("expected process to recover from stale Terminating state, got %s", lastStatus)
	}

	// Cleanup if still running.
	if runner.getRunningProcess(testProcess) != nil {
		if err := runner.StopProcess(testProcess); err != nil {
			t.Fatalf("failed to stop process: %v", err)
		}
	}
}

func TestSystem_TestTerminatingWithOrphanedChildHoldingPipe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires Unix process semantics")
	}
	// Reproduce the zombie/stale-Terminating scenario:
	// A parent process spawns a child that inherits stdout and keeps it open.
	// When we stop the parent, the stdout pipe never gets an EOF because the
	// child still holds it. Without a timeout in waitForStdOutErr, the
	// process would hang in Terminating forever and never reach Completed.

	testProcess := "orphan_pipe"
	shell := command.DefaultShellConfig()
	shutdownTimeout := 3

	project := &types.Project{
		Processes: map[string]types.ProcessConfig{
			testProcess: {
				Name:        testProcess,
				ReplicaName: testProcess,
				Executable:  shell.ShellCommand,
				// Parent spawns a child in a new session (setsid) so it won't
				// receive the SIGTERM sent to the parent's process group.
				// The child writes to stdout (holding the pipe open) and sleeps.
				// When the parent is killed, the child survives and keeps the
				// pipe open, blocking waitForStdOutErr until the timeout fires.
				Args: []string{shell.ShellArgument, "setsid bash -c 'while true; do echo holding_pipe; sleep 1; done' & sleep 60"},
				RestartPolicy: types.RestartPolicyConfig{
					Restart: types.RestartPolicyNo,
				},
				ShutDownParams: types.ShutDownParams{
					ShutDownTimeout: shutdownTimeout,
					Signal:          int(syscall.SIGTERM),
				},
			},
		},
		ShellConfig: shell,
	}

	runner, err := NewProjectRunner(&ProjectOpts{project: project})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = runner.Run()
	}()

	// Wait for the process to be running (poll via mutex-protected method to avoid race).
	var proc *Process
	for range 50 {
		time.Sleep(100 * time.Millisecond)
		proc = runner.getRunningProcess(testProcess)
		if proc != nil {
			break
		}
	}
	if proc == nil {
		t.Fatal("process never started")
	}

	// Stop the parent — it will enter Terminating, but the child keeps stdout open.
	stopDone := make(chan struct{})
	go func() {
		defer close(stopDone)
		_ = runner.StopProcess(testProcess)
	}()

	// The process must reach Completed within the shutdown timeout + margin,
	// NOT stay stuck in Terminating.
	waitForProcessState(t, runner, testProcess, types.ProcessStateCompleted,
		time.Duration(shutdownTimeout+5)*time.Second)

	<-stopDone
}

func TestReadinessProbeRestart(t *testing.T) {
	proc := &types.ProcessConfig{
		Name:        "test",
		ReplicaName: "test",
		Command:     getSleepCommand(10.0),
		RestartPolicy: types.RestartPolicyConfig{
			Restart:        types.RestartPolicyOnFailure,
			MaxRestarts:    2,
			BackoffSeconds: 1,
		},
		ReadinessProbe: &health.Probe{
			Exec: &health.ExecProbe{
				Command: "cat /unexisting",
			},
			FailureThreshold: 1,
			PeriodSeconds:    1,
			InitialDelay:     1,
		},
	}
	proc.AssignProcessExecutableAndArgs(command.DefaultShellConfig(), "")

	p := NewProcess(
		withProcConf(proc),
		withLogger(pclog.NewNilLogger()),
		withProcState(&types.ProcessState{}),
		withProcLog(pclog.NewLogBuffer(100)),
	)

	go func() {
		_ = p.run()
	}()

	time.Sleep(4 * time.Second)
	restarts := 0
	p.getStateData(func(state *types.ProcessState) {
		restarts = state.Restarts
	})
	if restarts != 2 {
		t.Errorf("Expected 2 restart, got %d", restarts)
		return
	}
	_ = p.shutDown()
	p.waitForCompletion()
}

func getSleepCommand(seconds float64) string {
	if runtime.GOOS == "windows" {
		// ping -n is integer only, so we round up.
		secs := int(seconds + 0.9)
		if secs == 0 {
			secs = 1
		}
		return fmt.Sprintf("ping 127.0.0.1 -n %d >nul", secs+1)
	}
	return fmt.Sprintf("sleep %f", seconds)
}

func TestSystem_TestEnvFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping on Windows: fixture uses bash-specific variable expansion ($$MY_NAME)")
	}
	fixture := filepath.Join("..", "..", "fixtures-code", "process-compose-env-file.yaml")
	t.Run(fixture, func(t *testing.T) {
		project, err := loader.Load(&loader.LoaderOptions{
			FileNames: []string{fixture},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}

		runner, err := NewProjectRunner(&ProjectOpts{
			project:         project,
			processesToRun:  []string{},
			mainProcessArgs: []string{},
		})
		if err != nil {
			t.Error(err.Error())
			return
		}

		err = runner.Run()
		if err != nil {
			t.Error(err.Error())
			return
		}
		log, err := runner.GetProcessLog("test_env_file", 0, 1)
		if err != nil {
			t.Error(err.Error())
			return
		}

		found := false
		for _, line := range log {
			if strings.Contains(line, "My name is Inigo_Montoya") {
				found = true
				break
			}
		}

		if !found {
			t.Errorf("Expected output to contain 'My name is Inigo_Montoya' in the logs")
		}
	})
}

// TestUpdateProjectAfterJSONRoundTrip reproduces what `project update` does: the
// project reaches the server as JSON, which turns an int var (every process gets
// PC_REPLICA_NUM) into a float64, and drops empty maps and slices. None of that
// is a configuration change, so no process may be restarted.
func TestUpdateProjectAfterJSONRoundTrip(t *testing.T) {
	shell := command.DefaultShellConfig()
	proc1 := "process1"
	proc2 := "process2"
	newProcess := func(name string) types.ProcessConfig {
		return types.ProcessConfig{
			Name:        name,
			ReplicaName: name,
			Executable:  shell.ShellCommand,
			Args:        []string{shell.ShellArgument, getSleepCommand(30)},
			Vars:        types.Vars{"PC_REPLICA_NUM": 0, "port": 3000},
			Environment: types.Environment{"VAR1=value1"},
			DependsOn:   types.DependsOnConfig{},
		}
	}
	project := &types.Project{
		ShellConfig: shell,
		Processes: map[string]types.ProcessConfig{
			proc1: newProcess(proc1),
			proc2: newProcess(proc2),
		},
	}
	p, err := NewProjectRunner(&ProjectOpts{project: project})
	if err != nil {
		t.Fatal(err.Error())
	}
	go func() {
		_ = p.Run()
	}()
	waitForProcessState(t, p, proc1, types.ProcessStateRunning, 5*time.Second)
	waitForProcessState(t, p, proc2, types.ProcessStateRunning, 5*time.Second)
	defer func() {
		_ = p.ShutDownProject()
	}()

	data, err := json.Marshal(project)
	if err != nil {
		t.Fatalf("failed to marshal the project: %v", err)
	}
	updated := &types.Project{}
	if err := json.Unmarshal(data, updated); err != nil {
		t.Fatalf("failed to unmarshal the project: %v", err)
	}

	status, err := p.UpdateProject(updated)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(status) != 0 {
		t.Errorf("UpdateProject() restarted %d processes after a JSON round trip: %v", len(status), status)
	}
}
