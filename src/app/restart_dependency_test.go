package app

import (
	"testing"
	"time"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/types"
)

func slowDependencyWithDependent() (dependency, dependent types.ProcessConfig) {
	shell := command.DefaultShellConfig()
	dependency = types.ProcessConfig{
		Name:         "dependency",
		ReplicaName:  "dependency",
		Executable:   shell.ShellCommand,
		Args:         []string{shell.ShellArgument, getSleepCommand(3) + " && echo ready && " + getSleepCommand(100)},
		ReadyLogLine: "ready",
	}
	dependent = types.ProcessConfig{
		Name:        "dependent",
		ReplicaName: "dependent",
		Executable:  shell.ShellCommand,
		Args:        []string{shell.ShellArgument, getSleepCommand(100)},
		DependsOn: types.DependsOnConfig{
			"dependency": {Condition: types.ProcessConditionLogReady},
		},
	}
	return dependency, dependent
}

func TestRestartKeepsDependentWaitingForRestartedDependency(t *testing.T) {
	const restartedNamespace = "restarted"
	tests := []struct {
		name    string
		restart func(runner *ProjectRunner, dependency string) error
	}{
		{
			name: "process restart",
			restart: func(runner *ProjectRunner, dependency string) error {
				return runner.RestartProcess(dependency)
			},
		},
		{
			name: "namespace restart",
			restart: func(runner *ProjectRunner, _ string) error {
				return runner.RestartNamespace(restartedNamespace)
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dependency, dependent := slowDependencyWithDependent()
			dependency.Namespace = []string{restartedNamespace}
			runner := runProject(t, dependency, dependent)
			waitForStartTime(t, runner, dependency.Name, 5*time.Second)
			expectWaitingOnDependency(t, runner, dependent.Name, 200*time.Millisecond)

			if err := tc.restart(runner, dependency.Name); err != nil {
				t.Fatalf("restart error = %v", err)
			}

			started := waitForStartTime(t, runner, dependent.Name, 15*time.Second)
			state, err := runner.GetProcessState(dependency.Name)
			if err != nil {
				t.Fatal(err)
			}
			if state.ProcessReadyTime == nil || started.Before(*state.ProcessReadyTime) {
				t.Errorf("dependent started at %v, want it to wait until %v", started, state.ProcessReadyTime)
			}
		})
	}
}

func TestStopDuringDependencyRestartSkipsWaitingDependent(t *testing.T) {
	dependency, dependent := slowDependencyWithDependent()
	dependency.RestartPolicy.BackoffSeconds = 2
	runner := runProject(t, dependency, dependent)
	waitForStartTime(t, runner, dependency.Name, 5*time.Second)
	expectWaitingOnDependency(t, runner, dependent.Name, 200*time.Millisecond)

	restarted := make(chan error, 1)
	go func() { restarted <- runner.RestartProcess(dependency.Name) }()
	if !waitForProcessDeregistered(runner, dependency.Name, 5*time.Second) {
		t.Fatal("dependency was not shut down by the restart")
	}
	if err := runner.StopProcess(dependency.Name); err != nil {
		t.Fatalf("StopProcess() error = %v", err)
	}
	if err := <-restarted; err != nil {
		t.Fatalf("RestartProcess() error = %v", err)
	}

	waitForProcessState(t, runner, dependent.Name, types.ProcessStateSkipped, 5*time.Second)
}

func processAfterSuccessOf(name, script string, dependencies ...string) types.ProcessConfig {
	shell := command.DefaultShellConfig()
	config := types.ProcessConfig{
		Name:        name,
		ReplicaName: name,
		Executable:  shell.ShellCommand,
		Args:        []string{shell.ShellArgument, script},
		DependsOn:   types.DependsOnConfig{},
	}
	for _, dependency := range dependencies {
		config.DependsOn[dependency] = types.ProcessDependency{Condition: types.ProcessConditionCompletedSuccessfully}
	}
	return config
}

func TestRestartSkipsDependentWhoseDependencySucceededOnlyInAnEarlierRun(t *testing.T) {
	runner := runProject(t,
		processAfterSuccessOf("keep-alive", getSleepCommand(100)),
		processAfterSuccessOf("root", getSleepCommand(1)),
		processAfterSuccessOf("dependency", "exit 0", "root"),
		processAfterSuccessOf("dependent", "exit 0", "dependency"),
	)
	waitForProcessState(t, runner, "dependent", types.ProcessStateCompleted, 10*time.Second)

	failingRoot := processAfterSuccessOf("root", getSleepCommand(1)+" && exit 1")
	if err := runner.UpdateProcess(&failingRoot); err != nil {
		t.Fatalf("UpdateProcess() error = %v", err)
	}
	if err := runner.RestartProcesses([]string{"dependency", "dependent"}); err != nil {
		t.Fatalf("RestartProcesses() error = %v", err)
	}

	waitForProcessState(t, runner, "dependency", types.ProcessStateSkipped, 10*time.Second)
	waitForProcessState(t, runner, "dependent", types.ProcessStateSkipped, 5*time.Second)
}

func TestDependentStartedAfterLatestDependencyRunNeverStarted(t *testing.T) {
	skipDependency := func(t *testing.T, runner *ProjectRunner) {
		t.Helper()
		failingRoot := processAfterSuccessOf("root", "exit 1")
		if err := runner.UpdateProcess(&failingRoot); err != nil {
			t.Fatalf("UpdateProcess() error = %v", err)
		}
		if err := runner.StartProcess("dependency"); err != nil {
			t.Fatalf("StartProcess() error = %v", err)
		}
		waitForProcessState(t, runner, "dependency", types.ProcessStateSkipped, 5*time.Second)
	}
	stopWaitingDependency := func(t *testing.T, runner *ProjectRunner) {
		t.Helper()
		slowRoot := processAfterSuccessOf("root", getSleepCommand(100))
		if err := runner.UpdateProcess(&slowRoot); err != nil {
			t.Fatalf("UpdateProcess() error = %v", err)
		}
		if err := runner.StartProcess("dependency"); err != nil {
			t.Fatalf("StartProcess() error = %v", err)
		}
		expectWaitingOnDependency(t, runner, "dependency", 200*time.Millisecond)
		if err := runner.StopProcess("dependency"); err != nil {
			t.Fatalf("StopProcess() error = %v", err)
		}
	}
	tests := []struct {
		name          string
		earlierRun    string
		endLatestRun  func(t *testing.T, runner *ProjectRunner)
		condition     types.ProcessCondition
		wantDependent string
	}{
		{
			name:          "skipped after a failed run",
			earlierRun:    "exit 1",
			endLatestRun:  skipDependency,
			condition:     types.ProcessConditionCompletedSuccessfully,
			wantDependent: types.ProcessStateSkipped,
		},
		{
			name:          "skipped after a successful run",
			earlierRun:    "exit 0",
			endLatestRun:  skipDependency,
			condition:     types.ProcessConditionCompletedSuccessfully,
			wantDependent: types.ProcessStateSkipped,
		},
		{
			name:          "stopped while waiting after a failed run",
			earlierRun:    "exit 1",
			endLatestRun:  stopWaitingDependency,
			condition:     types.ProcessConditionCompletedSuccessfully,
			wantDependent: types.ProcessStateSkipped,
		},
		{
			name:          "skipped with a process_started dependent",
			earlierRun:    "exit 0",
			endLatestRun:  skipDependency,
			condition:     types.ProcessConditionStarted,
			wantDependent: types.ProcessStateRunning,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dependent := processAfterSuccessOf("dependent", getSleepCommand(100))
			dependent.Disabled = true
			dependent.DependsOn["dependency"] = types.ProcessDependency{Condition: tc.condition}
			runner := runProject(t,
				processAfterSuccessOf("keep-alive", getSleepCommand(100)),
				processAfterSuccessOf("root", getSleepCommand(1)),
				processAfterSuccessOf("dependency", tc.earlierRun, "root"),
				dependent,
			)
			waitForStartTime(t, runner, "dependency", 5*time.Second)
			if !waitForProcessDeregistered(runner, "dependency", 5*time.Second) {
				t.Fatal("dependency did not finish its earlier run")
			}

			tc.endLatestRun(t, runner)
			if !waitForProcessDeregistered(runner, "dependency", 5*time.Second) {
				t.Fatal("dependency did not finish its latest run")
			}
			if err := runner.StartProcess(dependent.Name); err != nil {
				t.Fatalf("StartProcess() error = %v", err)
			}

			waitForProcessState(t, runner, dependent.Name, tc.wantDependent, 5*time.Second)
		})
	}
}
