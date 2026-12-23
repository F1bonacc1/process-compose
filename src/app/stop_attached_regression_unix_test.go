//go:build !windows

package app

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/types"
)

const stopAttachedHelperEnv = "PC_TEST_STOP_ATTACHED_HELPER"

// TestStopAttachedProcessKeepsServerRunning covers the processes that run with
// process-compose's own stdin and stdout, and so in its process group: elevated
// ones without the TUI, and the PROCESS of `process-compose run`. Stopping one
// used to signal process-compose as well, which then shut the project down.
//
// Each case runs in a helper, this test binary in a process group of its own, so
// that a signal sent to the whole group can't reach `go test`.
func TestStopAttachedProcessKeepsServerRunning(t *testing.T) {
	for _, kind := range []string{"elevated", "main"} {
		for _, trap := range []string{"", "trap '' TERM; "} {
			name := kind
			if trap != "" {
				name += " killed on timeout"
			}
			t.Run(name, func(t *testing.T) {
				helper := exec.Command(os.Args[0], "-test.run=^TestStopAttachedProcessHelper$")
				helper.Env = append(os.Environ(),
					stopAttachedHelperEnv+"="+kind,
					"STOP_TRAP="+trap,
					"STOP_DIR="+t.TempDir(),
				)
				helper.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
				out, err := helper.CombinedOutput()
				if err != nil || !strings.Contains(string(out), "server survived") {
					t.Errorf("stopping the process affected the server: %v\n%s", err, out)
				}
			})
		}
	}
}

// TestStopAttachedProcessHelper is not a test of its own, see
// TestStopAttachedProcessKeepsServerRunning.
func TestStopAttachedProcessHelper(t *testing.T) {
	kind := os.Getenv(stopAttachedHelperEnv)
	if kind == "" {
		t.Skip("helper of TestStopAttachedProcessKeepsServerRunning")
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM)

	// Stands in for sudo: runs its arguments as they are.
	elevate := filepath.Join(os.Getenv("STOP_DIR"), "elevate")
	if err := os.WriteFile(elevate, []byte("#!/bin/sh\nexec \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	const name = "attached"
	shell := command.DefaultShellConfig()
	shell.ElevatedShellCmd = elevate
	proc := types.ProcessConfig{
		Name:        name,
		ReplicaName: name,
		IsElevated:  kind == "elevated",
		// A loop, so that the shell stays the process that is stopped.
		Entrypoint: []string{"bash", "-c", os.Getenv("STOP_TRAP") + "while :; do sleep 0.1; done"},
		ShutDownParams: types.ShutDownParams{
			Signal:          int(syscall.SIGTERM),
			ShutDownTimeout: 1,
		},
	}
	if proc.IsElevated {
		proc.Entrypoint = append([]string{elevate}, proc.Entrypoint...)
	}
	proc.Executable, proc.Args = proc.Entrypoint[0], proc.Entrypoint[1:]

	opts := &ProjectOpts{project: &types.Project{
		ShellConfig: shell,
		Processes:   types.Processes{name: proc},
	}}
	if kind == "main" {
		opts.mainProcess = name
	}
	runner, err := NewProjectRunner(opts)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = runner.Run() }()
	waitForProcessState(t, runner, name, types.ProcessStateRunning, 10*time.Second)
	// Let the shell install its trap.
	time.Sleep(300 * time.Millisecond)

	attached := runner.getRunningProcess(name)
	if err := runner.StopProcess(name); err != nil {
		t.Fatal(err)
	}
	attached.waitForCompletion()
	select {
	case got := <-signals:
		t.Fatalf("server received %v", got)
	case <-time.After(300 * time.Millisecond):
		fmt.Println("server survived")
	}
}
