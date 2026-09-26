package cmd

import (
	"io"
	"os"
	"path/filepath"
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
		// cobra creates this command itself, inside Execute.
		{"shell completion", &cobra.Command{Use: cobra.ShellCompRequestCmd}, false},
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

// Shells run `process-compose __complete ...` on every <TAB>, often while a
// server is running, so completion must not truncate the server's log. It also
// shouldn't start the background update check, which can delay every <TAB>.
func TestCompletionKeepsServerLogAndSkipsUpdateCheck(t *testing.T) {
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
	rootCmd.SetArgs([]string{"__complete", "x"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute __complete: %v", err)
	}

	if got, err := os.ReadFile(serverLog); err != nil || string(got) != "server output\n" {
		t.Errorf("server log = %q (err: %v), want it untouched", got, err)
	}
	if updateMsg != nil {
		t.Error("completion started the background update check")
	}
}
