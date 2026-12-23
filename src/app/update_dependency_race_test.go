package app

import (
	"testing"
	"time"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/health"
	"github.com/f1bonacc1/process-compose/src/types"
)

func raceProcs(shell *command.ShellConfig, initialDelay, gen int) (types.ProcessConfig, types.ProcessConfig) {
	a := types.ProcessConfig{
		Name:        "dep-a",
		ReplicaName: "dep-a",
		Executable:  shell.ShellCommand,
		Args:        []string{shell.ShellArgument, getSleepCommand(float64(100 + gen))},
		ReadinessProbe: &health.Probe{
			Exec:             &health.ExecProbe{Command: "true"},
			FailureThreshold: 3,
			PeriodSeconds:    1,
			InitialDelay:     initialDelay,
		},
	}
	b := types.ProcessConfig{
		Name:        "dep-b",
		ReplicaName: "dep-b",
		Executable:  shell.ShellCommand,
		Args:        []string{shell.ShellArgument, getSleepCommand(float64(200 + gen))},
		DependsOn: map[string]types.ProcessDependency{
			"dep-a": {Condition: types.ProcessConditionHealthy},
		},
	}
	return a, b
}

func newRaceRunner(t *testing.T, shell *command.ShellConfig, a, b types.ProcessConfig) *ProjectRunner {
	t.Helper()
	runner, err := NewProjectRunner(&ProjectOpts{
		project: &types.Project{
			ShellConfig: shell,
			Processes:   map[string]types.ProcessConfig{a.Name: a, b.Name: b},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = runner.Run() }()
	t.Cleanup(func() {
		for _, n := range []string{"dep-a", "dep-b"} {
			if runner.getRunningProcess(n) != nil {
				_ = runner.StopProcess(n)
			}
		}
	})
	return runner
}

// TestUpdateDependentBeforeDependencyKeepsDependentRunning checks that a dependent
// re-added while its dependency is replaced waits for the new dependency instance
// instead of being skipped because the old one was terminated.
func TestUpdateDependentBeforeDependencyKeepsDependentRunning(t *testing.T) {
	shell := command.DefaultShellConfig()
	a, b := raceProcs(shell, 2, 0)
	runner := newRaceRunner(t, shell, a, b)
	waitForProcessLaunched(t, runner, "dep-a", 2*time.Second)

	// Dependent first, while the old dependency is still not ready.
	a1, b1 := raceProcs(shell, 1, 1)
	if err := runner.UpdateProcess(&b1); err != nil {
		t.Fatalf("update dep-b: %v", err)
	}
	if err := runner.UpdateProcess(&a1); err != nil {
		t.Fatalf("update dep-a: %v", err)
	}
	waitForProcessState(t, runner, "dep-a", types.ProcessStateRunning, 3*time.Second)
	waitForProcessState(t, runner, "dep-b", types.ProcessStateRunning, 5*time.Second)
}

// TestUpdateProjectBothChangedDependentNotSkipped covers the random map order of UpdateProject.
func TestUpdateProjectBothChangedDependentNotSkipped(t *testing.T) {
	shell := command.DefaultShellConfig()
	a, b := raceProcs(shell, 0, 0)
	runner := newRaceRunner(t, shell, a, b)
	waitForProcessLaunched(t, runner, "dep-a", 2*time.Second)
	waitForProcessLaunched(t, runner, "dep-b", 5*time.Second)

	for gen := 1; gen <= 6; gen++ {
		a, b = raceProcs(shell, 0, gen)
		if _, err := runner.UpdateProject(&types.Project{
			ShellConfig: shell,
			Processes:   map[string]types.ProcessConfig{a.Name: a, b.Name: b},
		}); err != nil {
			t.Fatalf("gen %d: %v", gen, err)
		}
		waitForProcessState(t, runner, "dep-b", types.ProcessStateRunning, 5*time.Second)
		if t.Failed() {
			return
		}
	}
}

func TestUpdateKeepsDependentWaitingForReplacedDependency(t *testing.T) {
	t.Parallel()
	shell := command.DefaultShellConfig()
	proc := func(name, script string) types.ProcessConfig {
		return types.ProcessConfig{
			Name:        name,
			ReplicaName: name,
			Executable:  shell.ShellCommand,
			Args:        []string{shell.ShellArgument, script},
		}
	}
	logReady := func(script string) types.ProcessConfig {
		config := proc("dependency", script)
		config.ReadyLogLine = "ready"
		return config
	}
	healthyAfter := func(seconds int, script string) types.ProcessConfig {
		config := proc("dependency", script)
		config.ReadinessProbe = &health.Probe{
			Exec:             &health.ExecProbe{Command: "true"},
			FailureThreshold: 3,
			PeriodSeconds:    1,
			InitialDelay:     seconds,
		}
		return config
	}
	startedAfterGate := func(script string) types.ProcessConfig {
		config := proc("dependency", script)
		config.DependsOn = types.DependsOnConfig{"gate": {Condition: types.ProcessConditionLogReady}}
		return config
	}
	gate := proc("gate", getSleepCommand(3)+" && echo ready && "+getSleepCommand(100))
	gate.ReadyLogLine = "ready"
	readyTime := func(state *types.ProcessState) *time.Time { return state.ProcessReadyTime }
	endTime := func(state *types.ProcessState) *time.Time { return state.ProcessEndTime }

	tests := []struct {
		name         string
		condition    types.ProcessCondition
		dependency   types.ProcessConfig
		replacement  types.ProcessConfig
		releasedBy   string
		releasedTime func(*types.ProcessState) *time.Time
	}{
		{
			name:         "started",
			condition:    types.ProcessConditionStarted,
			dependency:   startedAfterGate(getSleepCommand(100)),
			replacement:  startedAfterGate(getSleepCommand(200)),
			releasedBy:   "gate",
			releasedTime: readyTime,
		},
		{
			name:         "healthy",
			condition:    types.ProcessConditionHealthy,
			dependency:   healthyAfter(100, getSleepCommand(100)),
			replacement:  healthyAfter(1, getSleepCommand(200)),
			releasedBy:   "dependency",
			releasedTime: readyTime,
		},
		{
			name:         "log ready",
			condition:    types.ProcessConditionLogReady,
			dependency:   logReady(getSleepCommand(100)),
			replacement:  logReady(getSleepCommand(1) + " && echo ready && " + getSleepCommand(200)),
			releasedBy:   "dependency",
			releasedTime: readyTime,
		},
		{
			name:         "completed",
			condition:    types.ProcessConditionCompleted,
			dependency:   proc("dependency", getSleepCommand(100)),
			replacement:  proc("dependency", getSleepCommand(1)),
			releasedBy:   "dependency",
			releasedTime: endTime,
		},
		{
			name:         "completed successfully",
			condition:    types.ProcessConditionCompletedSuccessfully,
			dependency:   proc("dependency", getSleepCommand(100)),
			replacement:  proc("dependency", getSleepCommand(1)),
			releasedBy:   "dependency",
			releasedTime: endTime,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dependent := func(script string) types.ProcessConfig {
				config := proc("dependent", script)
				config.DependsOn = types.DependsOnConfig{"dependency": {Condition: tc.condition}}
				return config
			}
			runner := runProject(t, gate, tc.dependency, dependent(getSleepCommand(100)))

			updatedDependent := dependent(getSleepCommand(200))
			if err := runner.UpdateProcess(&updatedDependent); err != nil {
				t.Fatalf("update dependent: %v", err)
			}
			expectWaitingOnDependency(t, runner, "dependent", 200*time.Millisecond)
			if err := runner.UpdateProcess(&tc.replacement); err != nil {
				t.Fatalf("update dependency: %v", err)
			}

			started := waitForStartTime(t, runner, "dependent", 15*time.Second)
			state, err := runner.GetProcessState(tc.releasedBy)
			if err != nil {
				t.Fatal(err)
			}
			released := tc.releasedTime(state)
			if released == nil || started.Before(*released) {
				t.Errorf("dependent started at %v, want it to wait until %v", started, released)
			}
		})
	}
}

func TestUpdateToDisabledDependencySkipsWaitingDependent(t *testing.T) {
	dependency, dependent := raceProcs(command.DefaultShellConfig(), 100, 0)
	runner := runProject(t, dependency, dependent)

	expectWaitingOnDependency(t, runner, dependent.Name, 200*time.Millisecond)
	disabled, _ := raceProcs(command.DefaultShellConfig(), 100, 1)
	disabled.Disabled = true
	if err := runner.UpdateProcess(&disabled); err != nil {
		t.Fatalf("UpdateProcess() error = %v", err)
	}

	waitForProcessState(t, runner, dependent.Name, types.ProcessStateSkipped, 5*time.Second)
}

func runProject(t *testing.T, configs ...types.ProcessConfig) *ProjectRunner {
	t.Helper()
	processes := make(map[string]types.ProcessConfig, len(configs))
	for _, config := range configs {
		processes[config.ReplicaName] = config
	}
	runner, err := NewProjectRunner(&ProjectOpts{
		project: &types.Project{ShellConfig: command.DefaultShellConfig(), Processes: processes},
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = runner.Run() }()
	t.Cleanup(func() { _ = runner.ShutDownProject() })
	for _, config := range configs {
		waitForProcessLaunched(t, runner, config.ReplicaName, 5*time.Second)
	}
	return runner
}

func waitForStartTime(t *testing.T, runner *ProjectRunner, name string, timeout time.Duration) time.Time {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if state, err := runner.GetProcessState(name); err == nil && state.ProcessStartTime != nil {
			return *state.ProcessStartTime
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("process %s did not start within %v", name, timeout)
	return time.Time{}
}
