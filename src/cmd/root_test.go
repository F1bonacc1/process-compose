package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/f1bonacc1/process-compose/src/config"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

func Test_shouldCheckForUpdates(t *testing.T) {
	saved := config.CheckForUpdates
	config.CheckForUpdates = "true"
	t.Cleanup(func() { config.CheckForUpdates = saved })

	tests := []struct {
		name string
		cmd  *cobra.Command
		want bool
	}{
		{"root", rootCmd, true},
		{"up", upCmd, true},
		{"version", versionCmd, true},
		{"version update", versionUpdateCmd, false},
		{"process logs", logsCmd, false},
		{"process logs truncate", truncateCmd, false},
		{"process list", listCmd, false},
		{"project is-ready", isReadyCmd, false},
		{"namespace list", namespaceListCmd, false},
		{"attach", attachCmd, false},
		{"down", downCmd, false},
		{"graph", graphCmd, false},
		{"analyze critical-chain", analyzeCriticalChainCmd, false},
		// cobra creates these commands itself, inside Execute.
		{"shell completion", &cobra.Command{Use: cobra.ShellCompRequestCmd}, false},
		{"completion bash", childCmd("completion", "bash"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldCheckForUpdates(tt.cmd); got != tt.want {
				t.Errorf("shouldCheckForUpdates(%s) = %v, want %v", tt.cmd.CommandPath(), got, tt.want)
			}
		})
	}

	t.Run("disabled at build time", func(t *testing.T) {
		config.CheckForUpdates = "false"
		defer func() { config.CheckForUpdates = "true" }()
		if shouldCheckForUpdates(upCmd) {
			t.Error("shouldCheckForUpdates(up) = true with CheckForUpdates=false")
		}
	})
}

// childCmd returns a stand-in for the command `parent child`.
func childCmd(parent, child string) *cobra.Command {
	c := &cobra.Command{Use: child}
	(&cobra.Command{Use: parent}).AddCommand(c)
	return c
}

// Shells run `process-compose __complete ...` on every <TAB>, and shell startup
// files often run `process-compose completion <shell>`, both while a server may
// be running. Neither may truncate the server's log, and neither should start
// the background update check, which can delay them by up to 500ms.
func TestCompletionKeepsServerLogAndSkipsUpdateCheck(t *testing.T) {
	for _, args := range [][]string{
		{"__complete", "x"},
		// cobra binds this command's output to rootCmd's at the first Execute
		// in the test binary, so the script may go to another test's buffer
		// rather than to io.Discard below.
		{"completion", "bash"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			testCompletionKeepsServerLog(t, args)
		})
	}
}

// testCompletionKeepsServerLog runs `process-compose ARGS...` with a stand-in
// server log, and checks that the log is untouched and that no update check
// started.
func testCompletionKeepsServerLog(t *testing.T, args []string) {
	dir := t.TempDir()
	serverLog := filepath.Join(dir, "server.log")
	if err := os.WriteFile(serverLog, []byte("server output\n"), 0o600); err != nil {
		t.Fatalf("write server log: %v", err)
	}
	// Client-mode invocations log to PC_CLIENT_LOG_FILE when it is set.
	t.Setenv(config.ClientLogPathEnvVarName, filepath.Join(dir, "client.log"))

	// Execute mutates process-wide state; restore it.
	origUDS, origLog, origCheck := *pcFlags.IsUnixSocket, *pcFlags.LogFile, config.CheckForUpdates
	origLogFile, origLogger := logFile, log.Logger
	t.Cleanup(func() {
		if logFile != nil && logFile != origLogFile {
			_ = logFile.Close() // so that t.TempDir() can be removed on Windows
		}
		*pcFlags.IsUnixSocket, *pcFlags.LogFile, config.CheckForUpdates = origUDS, origLog, origCheck
		logFile, log.Logger = origLogFile, origLogger
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	})
	*pcFlags.LogFile = serverLog // stands in for the default (server) log path
	config.CheckForUpdates = "true"
	updateMsg = nil // set by checkForUpdatesInBackground

	rootCmd.SetOut(io.Discard)
	rootCmd.SetErr(io.Discard)
	rootCmd.SetArgs(args)
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute %v: %v", args, err)
	}

	if got, err := os.ReadFile(serverLog); err != nil || string(got) != "server output\n" {
		t.Errorf("server log = %q (err: %v), want it untouched", got, err)
	}
	if updateMsg != nil {
		t.Error("completion started the background update check")
	}
}
