//go:build !windows

package command

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const stopHelperEnv = "PC_TEST_STOP_HELPER"

// TestStopAttachedProcess makes sure that stopping a process that shares the
// process group of process-compose signals that process and its descendants, and
// neither process-compose itself nor anything else in the group, such as the
// script that started it.
//
// The part of process-compose is played by a helper: this test binary, started
// in a process group of its own, so that a signal sent to the whole group can't
// reach `go test`.
func TestStopAttachedProcess(t *testing.T) {
	tests := []struct {
		name       string
		script     string
		signal     syscall.Signal
		parentOnly bool
		// wantDescendant is whether the grandchild outlives the stop.
		wantDescendant bool
	}{
		{name: "SIGTERM", script: "sleep 60 & echo $!; wait", signal: syscall.SIGTERM},
		{name: "SIGKILL", script: "sleep 60 & echo $!; wait", signal: syscall.SIGKILL},
		{
			name:   "nested descendant",
			script: "bash -c 'sleep 60 & echo $!; wait' & wait",
			signal: syscall.SIGTERM,
		},
		{
			name:           "parent only",
			script:         "sleep 60 & echo $!; wait",
			signal:         syscall.SIGTERM,
			parentOnly:     true,
			wantDescendant: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			helper := exec.Command(os.Args[0], "-test.run=^TestStopAttachedHelper$")
			helper.Env = append(os.Environ(),
				stopHelperEnv+"=1",
				"STOP_SCRIPT="+tt.script,
				"STOP_SIGNAL="+strconv.Itoa(int(tt.signal)),
				"STOP_PARENT_ONLY="+strconv.FormatBool(tt.parentOnly),
			)
			helper.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			stdout, err := helper.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := helper.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = syscall.Kill(-helper.Process.Pid, syscall.SIGKILL) })

			// The grandchild inherits stdout, so the pipe may stay open: read
			// only the two lines the test needs.
			scanner := bufio.NewScanner(stdout)
			if !scanner.Scan() {
				t.Fatalf("no descendant pid from the helper: %v", helper.Wait())
			}
			descendant, err := strconv.Atoi(strings.TrimSpace(scanner.Text()))
			if err != nil {
				t.Fatalf("bad descendant pid: %v", err)
			}
			report := ""
			if scanner.Scan() {
				report = scanner.Text()
			}
			if report != "server survived" {
				t.Errorf("helper report = %q, want %q", report, "server survived")
			}
			if tt.wantDescendant {
				if !processAlive(descendant) {
					t.Errorf("descendant %d was signaled, want only the process itself", descendant)
				}
				return
			}
			deadline := time.Now().Add(5 * time.Second)
			for processAlive(descendant) {
				if time.Now().After(deadline) {
					t.Fatalf("descendant %d is still running", descendant)
				}
				time.Sleep(20 * time.Millisecond)
			}
		})
	}
}

// processAlive reports whether pid is running. A zombie doesn't count: an
// orphan stays one until init reaps it, which a container may never do.
func processAlive(pid int) bool {
	if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return false
	}
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && !strings.HasPrefix(strings.TrimSpace(string(out)), "Z")
}

// TestStopAttachedHelper is not a test of its own, see TestStopAttachedProcess.
func TestStopAttachedHelper(t *testing.T) {
	if os.Getenv(stopHelperEnv) == "" {
		t.Skip("helper of TestStopAttachedProcess")
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM)
	sig, _ := strconv.Atoi(os.Getenv("STOP_SIGNAL"))

	cmd := BuildCommand("bash", []string{"-c", os.Getenv("STOP_SCRIPT")})
	cmd.AttachIo()
	if err := cmd.Start(); err != nil {
		fmt.Println("start failed:", err)
		os.Exit(1)
	}
	// Give the script time to start its descendants.
	time.Sleep(500 * time.Millisecond)
	if err := cmd.Stop(sig, os.Getenv("STOP_PARENT_ONLY") == "true"); err != nil {
		fmt.Println("stop failed:", err)
		os.Exit(1)
	}
	_ = cmd.Wait()
	select {
	case got := <-signals:
		fmt.Println("server received", got)
	case <-time.After(300 * time.Millisecond):
		fmt.Println("server survived")
	}
	os.Exit(0)
}
