package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/f1bonacc1/process-compose/src/loader"
)

// TestReloadProject_DisableDotenv makes sure that a reload treats the .env file
// the same way as the start did, so reloading unchanged files updates nothing.
func TestReloadProject_DisableDotenv(t *testing.T) {
	for _, tt := range []struct {
		name          string
		disableDotenv bool
		wantCommand   string
	}{
		{"dotenv disabled", true, "echo default"},
		{"dotenv enabled", false, "echo from_dotenv"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// getProjectRunner reads and changes the package globals.
			savedOpts, savedFlags := opts, *pcFlags
			t.Cleanup(func() { opts, *pcFlags = savedOpts, savedFlags })

			envFile := filepath.Join(t.TempDir(), ".env")
			if err := os.WriteFile(envFile, []byte("PC_TEST_RELOAD=from_dotenv\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			opts = &loader.LoaderOptions{
				FileNames: []string{writeCompletionConfig(t, `
processes:
  web:
    command: "echo ${PC_TEST_RELOAD:-default}"
    disabled: true
`)},
				EnvFileNames: []string{envFile},
			}
			isTuiEnabled, isOrderedShutdown := false, false
			pcFlags.IsTuiEnabled = &isTuiEnabled
			pcFlags.IsOrderedShutdown = &isOrderedShutdown
			pcFlags.DisableDotEnv = &tt.disableDotenv

			runner, _ := getProjectRunner([]string{}, false, "", []string{})
			checkCommand := func(when string) {
				t.Helper()
				web, err := runner.GetProcessInfo("web")
				if err != nil {
					t.Fatal(err)
				}
				if web.Command != tt.wantCommand {
					t.Errorf("command after %s = %q, want %q", when, web.Command, tt.wantCommand)
				}
			}
			checkCommand("start")

			status, err := runner.ReloadProject()
			if err != nil {
				t.Fatalf("ReloadProject() error = %v", err)
			}
			if len(status) != 0 {
				t.Errorf("ReloadProject() = %v, want no updates for unchanged files", status)
			}
			checkCommand("reload")
		})
	}
}
