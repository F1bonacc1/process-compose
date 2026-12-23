package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/f1bonacc1/process-compose/src/loader"
	"github.com/f1bonacc1/process-compose/src/types"
)

// TestUpdateElevatedProcess makes sure that updating an elevated process adds
// the elevated command once, and that a later update without changes leaves the
// process alone. The project goes through the loader and JSON, as it does in
// `project update`.
func TestUpdateElevatedProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script in place of the elevated command")
	}
	const name = "elevated"
	forms := map[string]string{
		"command":    `command: "sleep %d"`,
		"entrypoint": `entrypoint: ["sleep", "%d"]`,
	}
	for form, line := range forms {
		for _, isTuiOn := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s TUI on %v", form, isTuiOn), func(t *testing.T) {
				dir := t.TempDir()
				// Stands in for sudo.
				elevate := filepath.Join(dir, "elevate")
				script := "#!/bin/sh\n[ \"$1\" = -S ] && shift\nexec \"$@\"\n"
				if err := os.WriteFile(elevate, []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
				load := func(seconds int, tuiDisabled bool) *types.Project {
					t.Helper()
					file := filepath.Join(dir, "process-compose.yaml")
					config := fmt.Sprintf(`
shell:
  shell_command: bash
  shell_argument: -c
  elevated_shell_command: %s
  elevated_shell_argument: -S
processes:
  other:
    command: sleep 60
  %s:
    is_elevated: true
    `+line+"\n", elevate, name, seconds)
					if err := os.WriteFile(file, []byte(config), 0o600); err != nil {
						t.Fatal(err)
					}
					opts := &loader.LoaderOptions{FileNames: []string{file}, IsInternalLoader: true}
					opts.WithTuiDisabled(tuiDisabled)
					project, err := loader.Load(opts)
					if err != nil {
						t.Fatal(err)
					}
					return project
				}

				runner, err := NewProjectRunner((&ProjectOpts{}).
					WithProject(load(50, !isTuiOn)).
					WithIsTuiOn(isTuiOn))
				if err != nil {
					t.Fatal(err)
				}
				go func() { _ = runner.Run() }()
				t.Cleanup(func() { _ = runner.ShutDownProject() })
				waitForProcessState(t, runner, name, types.ProcessStateRunning, 10*time.Second)

				update := func(seconds int, tuiDisabled bool) map[string]string {
					t.Helper()
					data, err := json.Marshal(load(seconds, tuiDisabled))
					if err != nil {
						t.Fatal(err)
					}
					project := &types.Project{}
					if err := json.Unmarshal(data, project); err != nil {
						t.Fatal(err)
					}
					status, err := runner.UpdateProject(project)
					if err != nil {
						t.Fatal(err)
					}
					return status
				}

				if status := update(51, !isTuiOn); status[name] != types.ProcessUpdateUpdated {
					t.Fatalf("changed process: status = %v, want it updated", status)
				}
				waitForProcessState(t, runner, name, types.ProcessStateRunning, 10*time.Second)
				elevateArgs := []string{}
				if isTuiOn {
					elevateArgs = append(elevateArgs, "-S")
				}
				want := slices.Concat([]string{elevate}, elevateArgs, []string{"sleep", "51"})
				if form == "command" {
					want = []string{"bash", "-c", elevate + " sleep 51"}
					if isTuiOn {
						want[2] = elevate + " -S sleep 51"
					}
				}
				proc := runner.getRunningProcess(name)
				if proc == nil {
					t.Fatal("updated process is not running")
				}
				if got := proc.getCommand(); !slices.Equal(got, want) {
					t.Errorf("updated process runs %q, want %q", got, want)
				}

				// The client doesn't know whether the server runs with the TUI,
				// so its answer must not matter.
				for _, tuiDisabled := range []bool{!isTuiOn, isTuiOn, !isTuiOn} {
					if status := update(51, tuiDisabled); len(status) != 0 {
						t.Errorf("unchanged process, client TUI disabled %v: status = %v, want no updates",
							tuiDisabled, status)
					}
				}
			})
		}
	}
}

// TestUpdateElevatedProcessMCPStdio makes sure that an update without changes
// leaves an elevated process alone when the MCP server uses stdio. That turns the
// TUI off by itself, so the loader has to take it into account as well.
func TestUpdateElevatedProcessMCPStdio(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses env in place of the elevated command")
	}
	file := filepath.Join(t.TempDir(), "process-compose.yaml")
	config := `
mcp_server:
  transport: stdio
shell:
  shell_command: bash
  shell_argument: -c
  elevated_shell_command: env
  elevated_shell_argument: -S
processes:
  elevated:
    is_elevated: true
    command: sleep 60
`
	if err := os.WriteFile(file, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	load := func() *types.Project {
		t.Helper()
		project, err := loader.Load(&loader.LoaderOptions{FileNames: []string{file}, IsInternalLoader: true})
		if err != nil {
			t.Fatal(err)
		}
		return project
	}

	project := load()
	// As the command line does once the project is loaded.
	project.IsTuiDisabled = project.IsTuiDisabled || project.MCPServer.IsStdio()
	runner, err := NewProjectRunner((&ProjectOpts{}).WithProject(project))
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = runner.Run() }()
	t.Cleanup(func() { _ = runner.ShutDownProject() })
	waitForProcessState(t, runner, "elevated", types.ProcessStateRunning, 10*time.Second)

	status, err := runner.UpdateProject(load())
	if err != nil {
		t.Fatal(err)
	}
	if len(status) != 0 {
		t.Errorf("unchanged process: status = %v, want no updates", status)
	}
}
