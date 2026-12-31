package loader

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func Test_autoDiscoverComposeFile(t *testing.T) {
	type args struct {
		opts *LoaderOptions
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "Should not find",
			args: args{
				opts: &LoaderOptions{
					workingDir: "../../fixtures",
					FileNames:  nil,
					projects:   nil,
				},
			},
			wantErr: true,
		},
		{
			name: "Should find process-compose.yaml",
			args: args{
				opts: &LoaderOptions{
					workingDir: "../../",
					FileNames:  nil,
					projects:   nil,
				},
			},
			wantErr: false,
		},
		{
			name: "Should find process-compose.yaml no CWD",
			args: args{
				opts: &LoaderOptions{
					workingDir: "",
					FileNames:  []string{"../../process-compose.yaml"},
					projects:   nil,
				},
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := autoDiscoverComposeFile(tt.args.opts); (err != nil) != tt.wantErr {
				t.Errorf("autoDiscoverComposeFile() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				filesNum := len(tt.args.opts.FileNames)
				if filesNum == 0 {
					t.Errorf("autoDiscoverComposeFile() filesNum = %v, want Files %v", filesNum, 1)
				}
			}
		})
	}
}

func Test_autoDiscoverComposeFileOrder(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  []string
	}{
		{
			name:  "process-compose wins over compose",
			files: []string{"compose.yml", "compose.yaml", "process-compose.yaml"},
			want:  []string{"process-compose.yaml"},
		},
		{
			name: "process-compose override wins over compose override",
			files: []string{
				"process-compose.yml", "compose.override.yml", "process-compose.override.yaml",
			},
			want: []string{"process-compose.yml", "process-compose.override.yaml"},
		},
		{
			name:  "compose names are still discovered",
			files: []string{"compose.yaml", "compose.override.yaml"},
			want:  []string{"compose.yaml", "compose.override.yaml"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, f := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, f), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			opts := &LoaderOptions{workingDir: dir}
			if err := autoDiscoverComposeFile(opts); err != nil {
				t.Fatalf("autoDiscoverComposeFile() error = %v", err)
			}
			var got []string
			for _, f := range opts.FileNames {
				got = append(got, filepath.Base(f))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("autoDiscoverComposeFile() files = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLoadExtendProject(t *testing.T) {
	fixture := filepath.Join("..", "..", "fixtures-code", "process-compose-with-log.yaml")
	opts := &LoaderOptions{
		FileNames:        []string{fixture},
		IsInternalLoader: true,
	}
	project, err := Load(opts)
	if err != nil {
		t.Error("failed to load project", err.Error())
		return
	}
	t.Run("no extend", func(t *testing.T) {
		err = loadExtendProject(project, opts, "", 0)
		if err != nil {
			t.Error("failed to load project", err.Error())
			return
		}
		if len(opts.projects) != 1 {
			t.Errorf("expected 1 project, got %d", len(opts.projects))
		}
	})
	t.Run("extend", func(t *testing.T) {
		project.ExtendsProject = "process-compose-chain.yaml"
		err = loadExtendProject(project, opts, fixture, 0)
		if err != nil {
			t.Error("failed to load project", err.Error())
			return
		}
		if len(opts.projects) != 2 {
			t.Errorf("expected 2 projects, got %d", len(opts.projects))
			return
		}
		if len(opts.FileNames) != 2 {
			t.Errorf("expected 2 files, got %d", len(opts.FileNames))
			return
		}
		//check files order
		if opts.FileNames[0] != project.ExtendsProject {
			t.Errorf("expected %s, got %s", project.ExtendsProject, opts.FileNames[0])
		}
		if opts.FileNames[1] != fixture {
			t.Errorf("expected %s, got %s", fixture, opts.FileNames[1])
		}
	})
	t.Run("prevent same project", func(t *testing.T) {
		project.ExtendsProject = filepath.Base(fixture)
		err = loadExtendProject(project, opts, fixture, 0)
		if err == nil {
			t.Error("expected error for same project, got nil")
			return
		}
	})
	t.Run("missing file", func(t *testing.T) {
		project.ExtendsProject = "missing.yaml"
		err = loadExtendProject(project, opts, "", 0)
		if err == nil {
			t.Error("expected error for missing extend project file, got nil")
			return
		}
	})
}

func TestLoadFileWithExtendProject(t *testing.T) {
	fixture := filepath.Join("..", "..", "fixtures-code", "process-compose-with-extends.yaml")
	opts := &LoaderOptions{
		FileNames:        []string{fixture},
		IsInternalLoader: true,
	}
	project, err := Load(opts)
	if err != nil {
		t.Error("failed to load project", err.Error())
		return
	}
	if len(opts.projects) != 2 {
		t.Errorf("expected 2 project, got %d", len(opts.projects))
	}
	if len(opts.FileNames) != 2 {
		t.Fatalf("expected 2 file, got %d", len(opts.FileNames))
	}

	//check files order
	expected := filepath.Join("..", "..", "fixtures-code", "process-compose-chain.yaml")
	if opts.FileNames[0] != expected {
		t.Errorf("expected %s, got %s", expected, opts.FileNames[1])
	}
	if opts.FileNames[1] != fixture {
		t.Errorf("expected %s, got %s", fixture, opts.FileNames[0])
	}
	if project.Processes["process1"].Command != "echo extending" {
		t.Errorf("expected %s, got %s", "echo extending", project.Processes["process1"].Command)
	}

	//check working dir assignment
	expected = filepath.Join("..", "..", "fixtures-code")
	for _, proc := range opts.projects[0].Processes {
		// check ABS working dir for process2
		if proc.Name == "process2" {
			expectedDir := filepath.FromSlash("/tmp")
			if runtime.GOOS == "windows" {
				expectedDir = filepath.Join(expected, filepath.FromSlash("/tmp"))
			}
			if proc.WorkingDir != expectedDir {
				t.Errorf("expected %s, got %s", expectedDir, proc.WorkingDir)
			}
			continue
		}
		// check REL working dir for process3
		if proc.Name == "process3" {
			if proc.WorkingDir != filepath.FromSlash("../../..") {
				t.Errorf("expected %s, got %s", filepath.FromSlash("../../.."), proc.WorkingDir)
			}
			continue
		}
		if proc.WorkingDir != expected {
			t.Errorf("expected %s, got %s", expected, proc.WorkingDir)
		}
	}
	for _, proc := range opts.projects[1].Processes {
		if proc.WorkingDir != expected {
			t.Errorf("expected %s, got %s", expected, proc.WorkingDir)
		}
	}
}

// TestLoad_MultipleFilesWithExtends checks that with several -f files, each
// extended project is merged right before the file that extends it, so
// `-f a -f b` behaves like `-f <a's base> -f a -f <b's base> -f b`.
func TestLoad_MultipleFilesWithExtends(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"top.yaml": "processes:\n  top:\n    command: echo top\n",
		"c.yaml":   "processes:\n  p:\n    command: echo from-c\n",
		"a.yaml":   "extends: c.yaml\nprocesses:\n  p:\n    command: echo from-a\n",
		"e.yaml":   "processes:\n  p:\n    command: echo from-e\n  r:\n    command: echo from-e\n",
		"d.yaml":   "extends: e.yaml\nprocesses:\n  p:\n    command: echo from-d\n",
		"b.yaml":   "extends: d.yaml\nprocesses:\n  q:\n    command: echo q\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	paths := func(names ...string) []string {
		out := make([]string, len(names))
		for i, n := range names {
			out[i] = filepath.Join(dir, n)
		}
		return out
	}

	tests := []struct {
		name      string
		files     []string
		wantOrder []string
		wantP     string
	}{
		{
			name:      "two files with extends",
			files:     paths("a.yaml", "b.yaml"),
			wantOrder: paths("c.yaml", "a.yaml", "e.yaml", "d.yaml", "b.yaml"),
			wantP:     "echo from-d",
		},
		{
			name:      "plain file first",
			files:     paths("top.yaml", "a.yaml", "b.yaml"),
			wantOrder: paths("top.yaml", "c.yaml", "a.yaml", "e.yaml", "d.yaml", "b.yaml"),
			wantP:     "echo from-d",
		},
		{
			name:      "extending file last",
			files:     paths("b.yaml", "a.yaml"),
			wantOrder: paths("e.yaml", "d.yaml", "b.yaml", "c.yaml", "a.yaml"),
			wantP:     "echo from-a",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := &LoaderOptions{
				FileNames:        tt.files,
				IsInternalLoader: true,
			}
			project, err := Load(opts)
			if err != nil {
				t.Fatalf("failed to load project: %v", err)
			}
			if !slices.Equal(opts.FileNames, tt.wantOrder) {
				t.Errorf("merge order = %v, want %v", opts.FileNames, tt.wantOrder)
			}
			if got := project.Processes["p"].Command; got != tt.wantP {
				t.Errorf("p command = %q, want %q", got, tt.wantP)
			}
			if got := project.Processes["r"].Command; got != "echo from-e" {
				t.Errorf("r command = %q, want %q", got, "echo from-e")
			}
		})
	}
}

// TestLoad_ReloadAfterExtends locks in the fix for the reload-after-extends
// bug: Load() must persist the user-supplied FileNames on the returned project,
// not the slice that loadExtendProject mutates while resolving `extends:`.
// ProjectRunner.ReloadProject reuses project.FileNames as input to the next
// Load(); if the extends target leaks into that slice, the Contains check in
// loadExtendProject false-fires on the loader's own bookkeeping.
func TestLoad_ReloadAfterExtends(t *testing.T) {
	fixture := filepath.Join("..", "..", "fixtures-code", "process-compose-with-extends.yaml")

	opts1 := &LoaderOptions{
		FileNames:        []string{fixture},
		IsInternalLoader: true,
	}
	project1, err := Load(opts1)
	if err != nil {
		t.Fatalf("initial load failed: %v", err)
	}
	if len(project1.FileNames) != 1 || project1.FileNames[0] != fixture {
		t.Fatalf("project.FileNames = %v, want [%s]", project1.FileNames, fixture)
	}

	// Mimic ProjectRunner.ReloadProject: feed the previous project's FileNames
	// as the next Load's input. Before the fix this fails with
	// "project ... is already specified in files to load".
	opts2 := &LoaderOptions{
		FileNames:        project1.FileNames,
		IsInternalLoader: true,
	}
	if _, err := Load(opts2); err != nil {
		t.Fatalf("reload after extends failed: %v", err)
	}
}

// A ready_log_line can gate process_log_ready dependents while a readiness
// probe gates process_healthy dependents of the same process (#531).
func TestLoad_ReadyLogLineWithReadinessProbe(t *testing.T) {
	file := filepath.Join(t.TempDir(), "process-compose.yaml")
	yaml := `
processes:
  db:
    command: "echo booted && sleep 10"
    ready_log_line: "booted"
    readiness_probe:
      exec:
        command: "true"
  init:
    command: "echo init"
    depends_on:
      db:
        condition: process_log_ready
  app:
    command: "sleep 10"
    depends_on:
      db:
        condition: process_healthy
      init:
        condition: process_completed_successfully
`
	if err := os.WriteFile(file, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}

	project, err := Load(&LoaderOptions{
		FileNames:        []string{file},
		IsInternalLoader: true,
	})
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	db := project.Processes["db"]
	if db.ReadyLogLine != "booted" || db.ReadinessProbe == nil {
		t.Errorf("db lost its ready_log_line or readiness probe: line=%q probe=%v", db.ReadyLogLine, db.ReadinessProbe)
	}
}

// A file that doesn't set log_length must not reset the value of the files
// merged before it to the default.
func TestLoad_LogLengthWithMultipleFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"plain.yaml":    "processes:\n  a:\n    command: echo a\n",
		"length.yaml":   "log_length: 300\nprocesses:\n  b:\n    command: echo b\n",
		"override.yaml": "log_length: 500\n",
		"extends.yaml":  "extends: length.yaml\nprocesses:\n  c:\n    command: echo c\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name  string
		files []string
		want  int
	}{
		{name: "not set", files: []string{"plain.yaml"}, want: defaultLogLength},
		{name: "not set in any file", files: []string{"plain.yaml", "plain.yaml"}, want: defaultLogLength},
		{name: "set in the base file only", files: []string{"length.yaml", "plain.yaml"}, want: 300},
		{name: "set in the override file only", files: []string{"plain.yaml", "length.yaml"}, want: 300},
		{name: "set in both files", files: []string{"length.yaml", "override.yaml"}, want: 500},
		{name: "set in the extended file only", files: []string{"extends.yaml"}, want: 300},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := &LoaderOptions{IsInternalLoader: true}
			for _, f := range tt.files {
				opts.FileNames = append(opts.FileNames, filepath.Join(dir, f))
			}
			project, err := Load(opts)
			if err != nil {
				t.Fatalf("failed to load project: %v", err)
			}
			if project.LogLength != tt.want {
				t.Errorf("LogLength = %d, want %d", project.LogLength, tt.want)
			}
		})
	}
}

// Shell parameter expansion that envsubst doesn't support must not fail the
// load of a file that disabled the expansion.
func TestLoad_DisableEnvExpansionWithShellSyntax(t *testing.T) {
	const command = `hosts=(a b); echo "${hosts[@]}" $$ $HOME`
	load := func(t *testing.T, header string) (string, error) {
		t.Helper()
		file := filepath.Join(t.TempDir(), "process-compose.yaml")
		yaml := header + "\nprocesses:\n  list:\n    command: '" + command + "'\n"
		if err := os.WriteFile(file, []byte(yaml), 0o600); err != nil {
			t.Fatal(err)
		}
		project, err := Load(&LoaderOptions{
			FileNames:        []string{file},
			IsInternalLoader: true,
		})
		if err != nil {
			return "", err
		}
		return project.Processes["list"].Command, nil
	}

	got, err := load(t, "disable_env_expansion: true")
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if got != command {
		t.Errorf("Command = %q, want %q", got, command)
	}

	if _, err = load(t, "disable_env_expansion: false"); err == nil {
		t.Error("expected the unsupported syntax to fail the load when the expansion is enabled")
	}
}

// With a YAML error the flag can't be read, so the expansion fails first. The
// message must still name the YAML error.
func TestLoad_DisableEnvExpansionWithYamlError(t *testing.T) {
	file := filepath.Join(t.TempDir(), "process-compose.yaml")
	content := "disable_env_expansion: true\nprocesses:\n  list:\n    command: 'echo ${hosts[@]}\n"
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(&LoaderOptions{
		FileNames:        []string{file},
		IsInternalLoader: true,
	})
	if err == nil {
		t.Fatal("expected the load to fail")
	}
	if !strings.Contains(err.Error(), "not valid YAML: yaml:") {
		t.Errorf("error does not name the YAML error: %v", err)
	}
}
