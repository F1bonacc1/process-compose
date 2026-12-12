package loader

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/f1bonacc1/process-compose/src/types"
)

func loadYamls(t *testing.T, yamls ...string) (*types.Project, error) {
	t.Helper()
	dir := t.TempDir()
	files := make([]string, 0, len(yamls))
	for i, y := range yamls {
		file := filepath.Join(dir, "pc"+string(rune('0'+i))+".yaml")
		if err := os.WriteFile(file, []byte(y), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	return Load(&LoaderOptions{
		FileNames:        files,
		IsInternalLoader: true,
	})
}

func TestLoad_OutputColorsSurviveMerge(t *testing.T) {
	base := `
disable_stderr_color: true
processes:
  api:
    command: "sleep 1"
    color: 75
    disable_stderr_color: true
  worker:
    command: "sleep 1"
`
	// The override file doesn't mention either setting: an unset bool must
	// not reset a true one, and an unset color must keep the base color.
	override := `
processes:
  api:
    command: "sleep 2"
  worker:
    color: "#5fafff"
    disable_stderr_color: true
`
	project, err := loadYamls(t, base, override)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if !project.DisableStderrColor {
		t.Error("project disable_stderr_color was reset by the override file")
	}
	api := project.Processes["api"]
	if api.Command != "sleep 2" {
		t.Errorf("api command = %q, want the override", api.Command)
	}
	if api.Color != "75" || !api.DisableStderrColor {
		t.Errorf("api lost its output settings: color=%q disable_stderr_color=%v", api.Color, api.DisableStderrColor)
	}
	worker := project.Processes["worker"]
	if worker.Color != "#5fafff" || !worker.DisableStderrColor {
		t.Errorf("worker didn't get the override settings: color=%q disable_stderr_color=%v", worker.Color, worker.DisableStderrColor)
	}
}

func TestLoad_ProjectDisableStderrColorFromOverride(t *testing.T) {
	project, err := loadYamls(t, `
processes:
  api:
    command: "sleep 1"
`, `
disable_stderr_color: true
`)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if !project.DisableStderrColor {
		t.Error("project disable_stderr_color from the override file was lost")
	}
}

func TestLoad_ReplicasShareColor(t *testing.T) {
	project, err := loadYamls(t, `
processes:
  api:
    command: "sleep 1"
    replicas: 2
    color: cyan
`)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	for _, name := range []string{"api-0", "api-1"} {
		if got := project.Processes[name].Color; got != "cyan" {
			t.Errorf("%s color = %q, want cyan", name, got)
		}
	}
}

func TestLoad_InvalidProcessColor(t *testing.T) {
	cfg := `
processes:
  api:
    command: "sleep 1"
    color: orange
`
	if _, err := loadYamls(t, cfg); err != nil {
		t.Errorf("non-strict load failed on an invalid color: %v", err)
	}
	if _, err := loadYamls(t, "is_strict: true\n"+cfg); err == nil {
		t.Error("strict load accepted an invalid color")
	}
}
