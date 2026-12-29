package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/types"
)

// Tests for namespaces.<name>.max_concurrent_startups, issue #534.

const limitedNamespace = "svc"

// limitedProc returns a process of limitedNamespace that runs script.
func limitedProc(name, script, readyLogLine string) types.ProcessConfig {
	shell := command.DefaultShellConfig()
	return types.ProcessConfig{
		Name:         name,
		ReplicaName:  name,
		Executable:   shell.ShellCommand,
		Args:         []string{shell.ShellArgument, script},
		ReadyLogLine: readyLogLine,
		Namespace:    types.Namespaces{limitedNamespace},
	}
}

// afterStarted makes proc wait until dep has started, so that dep is the
// first process to take a startup slot.
func afterStarted(proc types.ProcessConfig, dep string) types.ProcessConfig {
	proc.DependsOn = types.DependsOnConfig{dep: {Condition: types.ProcessConditionStarted}}
	return proc
}

// readyAfter is a script that prints "ready" after secs and keeps running.
func readyAfter(secs float64) string {
	if secs == 0 {
		return "echo ready && " + getSleepCommand(30)
	}
	return getSleepCommand(secs) + " && echo ready && " + getSleepCommand(30)
}

// runLimitedProject runs procs with cfg applied to limitedNamespace, and shuts
// the project down when the test ends.
func runLimitedProject(t *testing.T, cfg types.NamespaceConfig, procs ...types.ProcessConfig) *ProjectRunner {
	t.Helper()
	project := &types.Project{
		Processes:   types.Processes{},
		ShellConfig: command.DefaultShellConfig(),
		Namespaces:  types.NamespacesConfig{limitedNamespace: cfg},
	}
	for _, proc := range procs {
		project.Processes[proc.ReplicaName] = proc
	}
	runner, err := NewProjectRunner(&ProjectOpts{project: project})
	if err != nil {
		t.Fatalf("NewProjectRunner() error = %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- runner.Run() }()
	t.Cleanup(func() {
		_ = runner.ShutDownProject()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("runner.Run() = %v, want nil", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("project did not shut down")
		}
	})
	return runner
}

func processState(t *testing.T, runner *ProjectRunner, name string) *types.ProcessState {
	t.Helper()
	state, err := runner.GetProcessState(name)
	if err != nil {
		t.Fatalf("GetProcessState(%s) error = %v", name, err)
	}
	return state
}

// waitForStart waits until name has started and returns its start time.
func waitForStart(t *testing.T, runner *ProjectRunner, name string, timeout time.Duration) time.Time {
	t.Helper()
	var start *time.Time
	if !waitFor(timeout, func() bool {
		start = processState(t, runner, name).ProcessStartTime
		return start != nil
	}) {
		t.Fatalf("process %s did not start within %v (status %s)", name, timeout, processState(t, runner, name).Status)
	}
	return *start
}

// maxOverlap returns the largest number of [start, ready) intervals that
// overlap at any instant.
func maxOverlap(intervals [][2]time.Time) int {
	type event struct {
		at    time.Time
		delta int
	}
	var events []event
	for _, iv := range intervals {
		events = append(events, event{iv[0], 1}, event{iv[1], -1})
	}
	slices.SortFunc(events, func(a, b event) int {
		if c := a.at.Compare(b.at); c != 0 {
			return c
		}
		return a.delta - b.delta // a release at the same instant comes first
	})
	current, peak := 0, 0
	for _, e := range events {
		current += e.delta
		peak = max(peak, current)
	}
	return peak
}

func TestStartupLimit_CapsConcurrentStartups(t *testing.T) {
	const limit, procs = 2, 5
	var configs []types.ProcessConfig
	var names []string
	for i := range procs {
		name := fmt.Sprintf("svc-%d", i)
		names = append(names, name)
		configs = append(configs, limitedProc(name, readyAfter(0.4), "ready"))
	}
	// A process of another namespace is not held back by the limit.
	other := limitedProc("other", readyAfter(0.4), "ready")
	other.Namespace = types.Namespaces{"other"}
	configs = append(configs, other)
	runner := runLimitedProject(t, types.NamespaceConfig{MaxConcurrentStartups: limit}, configs...)

	var intervals [][2]time.Time
	for _, name := range names {
		waitForProcessHealth(t, runner, name, types.ProcessHealthReady, 10*time.Second)
		state := processState(t, runner, name)
		intervals = append(intervals, [2]time.Time{*state.ProcessStartTime, *state.ProcessReadyTime})
	}
	if got := maxOverlap(intervals); got > limit {
		t.Errorf("%d processes were starting at the same time, want at most %d", got, limit)
	}
	if got := processState(t, runner, "other").Status; got == types.ProcessStateQueued {
		t.Errorf("process of an unlimited namespace is %s", got)
	}
}

func TestStartupLimit_QueuedUntilReady(t *testing.T) {
	runner := runLimitedProject(t,
		types.NamespaceConfig{MaxConcurrentStartups: 1},
		limitedProc("first", readyAfter(1), "ready"),
		afterStarted(limitedProc("second", readyAfter(0), "ready"), "first"),
	)
	firstStart := waitForStart(t, runner, "first", 5*time.Second)
	waitForProcessState(t, runner, "second", types.ProcessStateQueued, 5*time.Second)

	secondStart := waitForStart(t, runner, "second", 5*time.Second)
	firstReady := processState(t, runner, "first").ProcessReadyTime
	if firstReady == nil || secondStart.Before(*firstReady) {
		t.Errorf("second started at %v, before first was ready (%v); first started at %v",
			secondStart, firstReady, firstStart)
	}
}

func TestStartupLimit_TimeoutFreesSlot(t *testing.T) {
	const timeout = 500 * time.Millisecond
	runner := runLimitedProject(t,
		types.NamespaceConfig{MaxConcurrentStartups: 1, StartupTimeout: timeout.String()},
		limitedProc("stuck", getSleepCommand(30), "never printed"),
		afterStarted(limitedProc("next", readyAfter(0), "ready"), "stuck"),
	)
	stuckStart := waitForStart(t, runner, "stuck", 5*time.Second)
	nextStart := waitForStart(t, runner, "next", 5*time.Second)
	if waited := nextStart.Sub(stuckStart); waited < timeout-100*time.Millisecond {
		t.Errorf("next started %v after stuck, want it to wait for the %v startup timeout", waited, timeout)
	}
	// The timeout frees the slot, it does not stop the process.
	if got := processState(t, runner, "stuck").Status; got != types.ProcessStateRunning {
		t.Errorf("stuck is %s after its startup timeout, want %s", got, types.ProcessStateRunning)
	}
}

func TestStartupLimit_ExitFreesSlot(t *testing.T) {
	crashing := limitedProc("crashing", "exit 1", "never printed")
	runner := runLimitedProject(t,
		types.NamespaceConfig{MaxConcurrentStartups: 1, StartupTimeout: "30s"},
		crashing,
		afterStarted(limitedProc("next", readyAfter(0), "ready"), "crashing"),
	)
	// Well within the 30s startup timeout.
	waitForStart(t, runner, "next", 5*time.Second)
}

func TestStartupLimit_DelayWithoutReadinessSignal(t *testing.T) {
	const delay = 500 * time.Millisecond
	runner := runLimitedProject(t,
		types.NamespaceConfig{MaxConcurrentStartups: 1, StartupDelay: delay.String()},
		limitedProc("first", getSleepCommand(30), ""),
		afterStarted(limitedProc("second", getSleepCommand(30), ""), "first"),
	)
	firstStart := waitForStart(t, runner, "first", 5*time.Second)
	secondStart := waitForStart(t, runner, "second", 5*time.Second)
	if waited := secondStart.Sub(firstStart); waited < delay-100*time.Millisecond {
		t.Errorf("second started %v after first, want it to wait for the %v startup delay", waited, delay)
	}
}

// A process takes a slot only once its dependencies are met. With a limit of
// one, a dependent that took the slot first would wait forever for a
// dependency that can never get it.
func TestStartupLimit_DependencyInSameNamespace(t *testing.T) {
	dependent := limitedProc("dependent", readyAfter(0), "ready")
	dependent.DependsOn = types.DependsOnConfig{"dependency": {Condition: types.ProcessConditionLogReady}}
	runner := runLimitedProject(t,
		types.NamespaceConfig{MaxConcurrentStartups: 1, StartupTimeout: "30s"},
		limitedProc("dependency", readyAfter(0.3), "ready"),
		dependent,
	)
	waitForStart(t, runner, "dependent", 5*time.Second)
}

func TestStartupLimit_DependencyReplacedWhileQueued(t *testing.T) {
	dependency := limitedProc("dependency", readyAfter(0.5), "ready")
	dependency.Namespace = types.Namespaces{"other"}
	dependent := limitedProc("dependent", readyAfter(0), "ready")
	dependent.DependsOn = types.DependsOnConfig{"dependency": {Condition: types.ProcessConditionLogReady}}
	unrelated := limitedProc("unrelated", readyAfter(0), "ready")
	unrelated.Disabled = true
	runner := runLimitedProject(t,
		types.NamespaceConfig{MaxConcurrentStartups: 1, StartupTimeout: "30s"},
		limitedProc("holder", getSleepCommand(30), "never printed"),
		dependency,
		dependent,
		unrelated,
	)
	waitForProcessState(t, runner, "dependent", types.ProcessStateQueued, 5*time.Second)

	replacement := limitedProc("dependency", readyAfter(3), "ready")
	replacement.Namespace = dependency.Namespace
	if err := runner.UpdateProcess(&replacement); err != nil {
		t.Fatalf("UpdateProcess() error = %v", err)
	}
	if err := runner.StopProcess("holder"); err != nil {
		t.Fatalf("StopProcess() error = %v", err)
	}
	if err := runner.StartProcess("unrelated"); err != nil {
		t.Fatalf("StartProcess() error = %v", err)
	}

	waitForProcessHealth(t, runner, "dependency", types.ProcessHealthReady, 10*time.Second)
	dependencyReady := *processState(t, runner, "dependency").ProcessReadyTime
	if start := waitForStart(t, runner, "unrelated", 5*time.Second); !start.Before(dependencyReady) {
		t.Errorf("unrelated started at %v, want it to get the slot before dependency was ready (%v)", start, dependencyReady)
	}
	if start := waitForStart(t, runner, "dependent", 5*time.Second); start.Before(dependencyReady) {
		t.Errorf("dependent started at %v, want it to wait until dependency was ready (%v)", start, dependencyReady)
	}
}

func TestStartupLimit_StopWhileQueued(t *testing.T) {
	runner := runLimitedProject(t,
		types.NamespaceConfig{MaxConcurrentStartups: 1},
		limitedProc("holder", readyAfter(1), "ready"),
		afterStarted(limitedProc("stopped", readyAfter(0), "ready"), "holder"),
		afterStarted(limitedProc("next", readyAfter(0), "ready"), "holder"),
	)
	waitForProcessState(t, runner, "stopped", types.ProcessStateQueued, 5*time.Second)
	waitForProcessState(t, runner, "next", types.ProcessStateQueued, 5*time.Second)
	if err := runner.StopProcess("stopped"); err != nil {
		t.Fatalf("StopProcess() error = %v", err)
	}
	if !waitForProcessDeregistered(runner, "stopped", 5*time.Second) {
		t.Fatal("stopped process is still registered as running")
	}
	waitForStart(t, runner, "next", 5*time.Second)
	if start := processState(t, runner, "stopped").ProcessStartTime; start != nil {
		t.Errorf("stopped process started at %v, want it never started", start)
	}
}

func TestStartupLimit_ShutDownWhileQueued(t *testing.T) {
	project := &types.Project{
		Processes: types.Processes{
			"holder": limitedProc("holder", getSleepCommand(30), "never printed"),
			"queued": afterStarted(limitedProc("queued", readyAfter(0), "ready"), "holder"),
		},
		ShellConfig: command.DefaultShellConfig(),
		Namespaces:  types.NamespacesConfig{limitedNamespace: {MaxConcurrentStartups: 1}},
	}
	runner, err := NewProjectRunner(&ProjectOpts{project: project})
	if err != nil {
		t.Fatalf("NewProjectRunner() error = %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- runner.Run() }()
	waitForProcessState(t, runner, "queued", types.ProcessStateQueued, 5*time.Second)

	if err := runner.ShutDownProject(); err != nil {
		t.Fatalf("ShutDownProject() error = %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("runner.Run() = %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("project with a queued process did not shut down")
	}
}
