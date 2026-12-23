//go:build !windows

package command

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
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
		{name: "SIGTERM", script: "sleep 60 & : > $READY; wait", signal: syscall.SIGTERM},
		{name: "SIGKILL", script: "sleep 60 & : > $READY; wait", signal: syscall.SIGKILL},
		{
			name:   "nested descendant",
			script: "bash -c 'sleep 60 & : > $READY; wait' & wait",
			signal: syscall.SIGTERM,
		},
		{
			name:           "parent only",
			script:         "sleep 60 & : > $READY; wait",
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
				"READY="+filepath.Join(t.TempDir(), "ready"),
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

			reader := bufio.NewReader(stdout)
			report, err := reader.ReadString('\n')
			if err != nil || report != "server survived\n" {
				t.Errorf("helper report = %q (%v), want %q", report, err, "server survived\n")
			}
			// The descendant inherited stdout, and the helper and its script are
			// gone by now. So the pipe reaches its end once the descendant exits,
			// and stays open while it runs.
			closed := make(chan struct{})
			go func() {
				_, _ = io.Copy(io.Discard, reader)
				close(closed)
			}()
			timeout := 5 * time.Second
			if tt.wantDescendant {
				timeout = 500 * time.Millisecond
			}
			descendantRuns := false
			select {
			case <-closed:
			case <-time.After(timeout):
				descendantRuns = true
			}
			if descendantRuns != tt.wantDescendant {
				t.Errorf("descendant still runs = %v, want %v", descendantRuns, tt.wantDescendant)
			}
		})
	}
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
	// The script creates the file once its descendants are started.
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(os.Getenv("READY")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			fmt.Println("descendants not started")
			os.Exit(1)
		}
	}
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
