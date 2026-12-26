package loader

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/config"
	"github.com/f1bonacc1/process-compose/src/health"
	"github.com/f1bonacc1/process-compose/src/metrics"
	"github.com/f1bonacc1/process-compose/src/types"
)

func Test_assignDefaultProcessValues(t *testing.T) {
	type args struct {
		p *types.Project
	}
	tests := []struct {
		name string
		args args
	}{
		{
			name: "test",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test2": {
							Name: "test2",
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assignDefaultProcessValues(tt.args.p)
			for _, p := range tt.args.p.Processes {
				if len(p.Namespace) == 0 {
					t.Error("Expected namespace to be set")
				}
				if p.Replicas == 0 {
					t.Error("Expected replicas to be set")
				}
				if p.Name == "" {
					t.Error("Expected name to be set")
				}
			}
		})
	}
}

func Test_setDefaultShell(t *testing.T) {
	type args struct {
		p *types.Project
	}
	tests := []struct {
		name string
		args args
	}{
		{
			name: "valid",
			args: args{
				p: &types.Project{
					ShellConfig: &command.ShellConfig{
						ShellCommand:  "bash",
						ShellArgument: "-c",
					},
				},
			},
		},
		{
			name: "use default bash",
			args: args{
				p: &types.Project{
					ShellConfig: nil,
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hasOrig := tt.args.p.ShellConfig != nil
			origCmd := ""
			origArg := ""
			if hasOrig {
				origCmd = tt.args.p.ShellConfig.ShellCommand
				origArg = tt.args.p.ShellConfig.ShellArgument
			}
			setDefaultShell(tt.args.p)
			wantCmd := origCmd
			wantArg := origArg
			if !hasOrig {
				wantCmd = "bash"
				wantArg = "-c"
				if runtime.GOOS == "windows" {
					wantCmd = "cmd"
					wantArg = "/C"
				}
			}
			if tt.args.p.ShellConfig.ShellCommand != wantCmd {
				t.Errorf("Expected shell command to be %s, got %s", wantCmd, tt.args.p.ShellConfig.ShellCommand)
			}
			if tt.args.p.ShellConfig.ShellArgument != wantArg {
				t.Errorf("Expected shell argument to be '%s', got '%s'", wantArg, tt.args.p.ShellConfig.ShellArgument)
			}
		})
	}
}

func Test_copyWorkingDirToProbes(t *testing.T) {

	procNoWorkingDir := "noWorkingDir"
	procWithWorkingDir := "withWorkingDir"

	type args struct {
		p *types.Project
	}
	tests := []struct {
		name string
		args args
	}{
		{
			name: "test",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						procNoWorkingDir: {
							Name:       procNoWorkingDir,
							WorkingDir: filepath.FromSlash("/tmp"),
							LivenessProbe: &health.Probe{
								Exec: &health.ExecProbe{
									Command: "echo",
								},
							},
							ReadinessProbe: &health.Probe{
								Exec: &health.ExecProbe{
									Command: "echo",
								},
							},
						},
						procWithWorkingDir: {
							Name:       procWithWorkingDir,
							WorkingDir: filepath.FromSlash("/tmp"),
							LivenessProbe: &health.Probe{
								Exec: &health.ExecProbe{
									WorkingDir: filepath.FromSlash("/another"),
								},
							},
							ReadinessProbe: &health.Probe{
								Exec: &health.ExecProbe{
									WorkingDir: filepath.FromSlash("/another"),
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			copyWorkingDirToProbes(tt.args.p)
			for _, p := range tt.args.p.Processes {
				switch p.Name {
				case procWithWorkingDir:
					if p.LivenessProbe.Exec.WorkingDir != filepath.FromSlash("/another") {
						t.Error("Expected liveness probe working dir to be another")
					}
					if p.ReadinessProbe.Exec.WorkingDir != filepath.FromSlash("/another") {
						t.Error("Expected readiness probe working dir to be another")
					}
				case procNoWorkingDir:
					if p.LivenessProbe.Exec.WorkingDir != filepath.FromSlash("/tmp") {
						t.Error("Expected lieveness probe working dir to be tmp")
					}
					if p.ReadinessProbe.Exec.WorkingDir != filepath.FromSlash("/tmp") {
						t.Error("Expected readiness probe working dir to be tmp")
					}
				default:
					t.Error("Expected process to exist")
				}
			}
		})
	}
}

func Test_cloneReplicas(t *testing.T) {
	type replica struct {
		name        string
		num         int
		replicaName string
	}

	type procParams struct {
		Name     string
		Replicas int
	}

	procs := []procParams{
		{
			Name:     "p0",
			Replicas: 0,
		},
		{
			Name:     "p1",
			Replicas: 1,
		},
		{
			Name:     "p2",
			Replicas: 2,
		},
		{
			Name:     "p10",
			Replicas: 10,
		},
	}

	for _, p := range procs {
		p1 := &types.Project{
			Processes: types.Processes{
				p.Name: {
					Name:     p.Name,
					Replicas: p.Replicas,
				},
			},
		}
		assignDefaultProcessValues(p1)
		cloneReplicas(p1)
		replicas := []replica{}
		switch p.Replicas {
		case 0:
			replicas = append(replicas, replica{
				name:        p.Name,
				num:         0,
				replicaName: "p0",
			})
		case 1:
			replicas = append(replicas, replica{
				name:        p.Name,
				num:         0,
				replicaName: p.Name,
			})
		case 2:
			replicas = append(replicas, replica{
				name:        fmt.Sprintf("%s-0", p.Name),
				num:         0,
				replicaName: fmt.Sprintf("%s-0", p.Name),
			},
				replica{
					name:        fmt.Sprintf("%s-1", p.Name),
					num:         1,
					replicaName: fmt.Sprintf("%s-1", p.Name),
				},
			)
		case 10:
			replicas = append(replicas, replica{
				name:        fmt.Sprintf("%s-00", p.Name),
				num:         0,
				replicaName: fmt.Sprintf("%s-00", p.Name),
			},
				replica{
					name:        fmt.Sprintf("%s-01", p.Name),
					num:         1,
					replicaName: fmt.Sprintf("%s-01", p.Name),
				},
				replica{
					name:        fmt.Sprintf("%s-09", p.Name),
					num:         9,
					replicaName: fmt.Sprintf("%s-09", p.Name),
				},
			)

		}
		for _, r := range replicas {
			proc, ok := p1.Processes[r.name]
			if !ok {
				t.Errorf("Expected process %s to exist", r.name)
			}
			if proc.ReplicaNum != r.num {
				t.Errorf("Expected replica num to be %d, got %d", r.num, proc.ReplicaNum)
			}
			if proc.ReplicaName != r.replicaName {
				t.Errorf("Expected replica name to be %s, got %s", r.replicaName, proc.ReplicaName)
			}
		}
	}
}

func Test_cloneReplicas_DependsOn(t *testing.T) {
	p := &types.Project{
		Processes: types.Processes{
			"p0": {
				Name: "p0",
			},
			"p1": {
				Name:     "p1",
				Replicas: 2,
			},
			"t0": {
				Name: "t0",
				DependsOn: types.DependsOnConfig{
					"p0": {Condition: types.ProcessConditionStarted},
				},
			},
			"t1": {
				Name: "t1",
				DependsOn: types.DependsOnConfig{
					"p1": {Condition: types.ProcessConditionHealthy},
				},
			},
			"t2": {
				Name: "t2",
				DependsOn: types.DependsOnConfig{
					"p0":   {Condition: types.ProcessConditionStarted},
					"p1-0": {Condition: types.ProcessConditionHealthy},
				},
			},
			"t3": {
				Name: "t3",
				DependsOn: types.DependsOnConfig{
					"p1":   {Condition: types.ProcessConditionStarted},
					"p1-1": {Condition: types.ProcessConditionHealthy},
				},
			},
		},
	}
	assignDefaultProcessValues(p)
	cloneReplicas(p)

	// depends on p0, no expansion needed
	if len(p.Processes["t0"].DependsOn) != 1 {
		t.Errorf("t0 should depend on a single process")
	}
	if _, ok := p.Processes["t0"].DependsOn["p0"]; !ok {
		t.Errorf("t0 should depend on p0")
	}

	// depends on p1, expansion is needed
	if len(p.Processes["t1"].DependsOn) != 2 {
		t.Errorf("t1 should depend on exactly 2 processes")
	}
	if _, ok := p.Processes["t1"].DependsOn["p1-0"]; !ok {
		t.Errorf("t1 should depend on p1-0")
	}
	if _, ok := p.Processes["t1"].DependsOn["p1-1"]; !ok {
		t.Errorf("t1 should depend on p1-1")
	}

	// depends on p0 and p1-0, explicitly
	if len(p.Processes["t2"].DependsOn) != 2 {
		t.Errorf("t2 should depend on exactly 2 processes")
	}
	if _, ok := p.Processes["t2"].DependsOn["p0"]; !ok {
		t.Errorf("t2 should depend on p0")
	}
	if p.Processes["t2"].DependsOn["p0"].Condition != types.ProcessConditionStarted {
		condition := p.Processes["t2"].DependsOn["p0"].Condition
		t.Errorf("t2 should depend on p0 and it should be Started, got %+v", condition)
	}
	if p.Processes["t2"].DependsOn["p1-0"].Condition != types.ProcessConditionHealthy {
		condition := p.Processes["t2"].DependsOn["p1-0"].Condition
		t.Errorf("t2 should depend on p1-0 and it should be Healthy, got %+v", condition)
	}

	// depends on p1, with an override for p1-1
	if len(p.Processes["t3"].DependsOn) != 2 {
		t.Errorf("t3 should depend on exactly 2 processes")
	}
	if p.Processes["t3"].DependsOn["p1-0"].Condition != types.ProcessConditionStarted {
		condition := p.Processes["t3"].DependsOn["p1-0"].Condition
		t.Errorf("t3 should depend on p1-0 and it should be Started, got %v", condition)
	}
	if p.Processes["t3"].DependsOn["p1-1"].Condition != types.ProcessConditionHealthy {
		condition := p.Processes["t3"].DependsOn["p1-1"].Condition
		t.Errorf("t3's dependency on p1-1 should be Healthy, got %v", condition)
	}
}

func Test_renderTemplates(t *testing.T) {
	procNoWorkingDir := "noWorkingDir"

	type args struct {
		p *types.Project
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "no vars",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						procNoWorkingDir: {
							Name:    procNoWorkingDir,
							Command: "echo {{ .TEST }}",
							LivenessProbe: &health.Probe{
								Exec: &health.ExecProbe{
									Command: "echo {{ .TEST }}",
								},
							},
							ReadinessProbe: &health.Probe{
								Exec: &health.ExecProbe{
									Command: "echo {{ .TEST }}",
								},
							},
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "no proc vars",
			args: args{
				p: &types.Project{
					Vars: map[string]any{
						"TEST": "test",
					},
					Processes: types.Processes{
						procNoWorkingDir: {
							Name:    procNoWorkingDir,
							Command: "echo {{ .TEST }}",
							LivenessProbe: &health.Probe{
								Exec: &health.ExecProbe{
									Command: "echo {{ .PROC_TEST }}",
								},
							},
							ReadinessProbe: &health.Probe{
								Exec: &health.ExecProbe{
									Command: "echo {{ .PROC_TEST }}",
								},
							},
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "with all vars",
			args: args{
				p: &types.Project{
					Vars: map[string]any{
						"TEST": "test",
					},
					Processes: types.Processes{
						procNoWorkingDir: {
							Vars: map[string]any{
								"PROC_TEST": "proc test",
							},
							Name:    procNoWorkingDir,
							Command: "echo {{ .TEST }}",
							LivenessProbe: &health.Probe{
								Exec: &health.ExecProbe{
									Command: "echo {{ .PROC_TEST }}",
								},
							},
							ReadinessProbe: &health.Probe{
								Exec: &health.ExecProbe{
									Command: "echo {{ .PROC_TEST }}",
								},
							},
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "no global vars",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						procNoWorkingDir: {
							Vars: map[string]any{
								"PROC_TEST": "proc test",
							},
							Name:    procNoWorkingDir,
							Command: "echo {{ .TEST }}",
							LivenessProbe: &health.Probe{
								Exec: &health.ExecProbe{
									Command: "echo {{ .PROC_TEST }}",
								},
							},
							ReadinessProbe: &health.Probe{
								Exec: &health.ExecProbe{
									Command: "echo {{ .PROC_TEST }}",
								},
							},
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "with http",
			args: args{
				p: &types.Project{
					Vars: map[string]any{
						"PROJ_PATH": "prj_path",
						"HOST":      "host",
						"SCHEME":    "https",
					},
					Processes: types.Processes{
						procNoWorkingDir: {
							Vars: map[string]any{
								"PROC_PATH": "proc_path",
								"TEST":      "test",
							},
							Name:    procNoWorkingDir,
							Command: "echo {{ .TEST }}",
							LivenessProbe: &health.Probe{
								HttpGet: &health.HttpProbe{
									Path:   "/{{.PROJ_PATH}}/{{.PROC_PATH}}",
									Scheme: "{{.SCHEME}}",
									Host:   "{{.HOST}}",
								},
							},
							ReadinessProbe: &health.Probe{
								HttpGet: &health.HttpProbe{
									Path:   "/{{.PROJ_PATH}}/{{.PROC_PATH}}",
									Scheme: "{{.SCHEME}}",
									Host:   "{{.HOST}}",
								},
							},
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "with error",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						procNoWorkingDir: {
							Vars: map[string]any{
								"TEST": "test",
							},
							Name:    procNoWorkingDir,
							Command: "echo {{ TEST }}",
						},
					},
				},
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := renderTemplates(tt.args.p); (err != nil) != tt.wantErr {
				t.Errorf("renderTemplates() error = %v, wantErr %v", err, tt.wantErr)
			}
			for _, p := range tt.args.p.Processes {
				switch tt.name {
				case "no vars":
					expected := "echo <no value>"
					compareStrings(t, expected, p.ReadinessProbe.Exec.Command, "readiness probe command")
					compareStrings(t, expected, p.LivenessProbe.Exec.Command, "liveness probe command")
					compareStrings(t, expected, p.Command, "process command")
				case "no proc vars":
					compareStrings(t, "echo <no value>", p.ReadinessProbe.Exec.Command, "readiness probe command")
					compareStrings(t, "echo <no value>", p.LivenessProbe.Exec.Command, "liveness probe command")
					compareStrings(t, "echo test", p.Command, "process command")
				case "with all vars":
					compareStrings(t, "echo proc test", p.ReadinessProbe.Exec.Command, "readiness probe command")
					compareStrings(t, "echo proc test", p.LivenessProbe.Exec.Command, "liveness probe command")
					compareStrings(t, "echo test", p.Command, "process command")
				case "no global vars":
					compareStrings(t, "echo proc test", p.ReadinessProbe.Exec.Command, "readiness probe command")
					compareStrings(t, "echo proc test", p.LivenessProbe.Exec.Command, "liveness probe command")
					compareStrings(t, "echo <no value>", p.Command, "process command")
				case "with http":
					compareStrings(t, "/prj_path/proc_path", p.ReadinessProbe.HttpGet.Path, "readiness probe path")
					compareStrings(t, "host", p.ReadinessProbe.HttpGet.Host, "readiness probe host")
					compareStrings(t, "https", p.ReadinessProbe.HttpGet.Scheme, "readiness probe scheme")
					compareStrings(t, "https", p.LivenessProbe.HttpGet.Scheme, "liveness probe scheme")
					compareStrings(t, "host", p.LivenessProbe.HttpGet.Host, "liveness probe host")
					compareStrings(t, "/prj_path/proc_path", p.LivenessProbe.HttpGet.Path, "liveness probe path")
					compareStrings(t, "echo test", p.Command, "process command")
				}
			}
		})
	}
}

func compareStrings(t *testing.T, expected, actual, scope string) {
	t.Helper()
	if expected != actual {
		t.Errorf("Expected %s '%s' to be '%s'", scope, expected, actual)
	}
}

func Test_convertStrDisabledToBool(t *testing.T) {
	type args struct {
		p *types.Project
	}
	tests := []struct {
		name         string
		args         args
		wantDisabled bool
	}{
		{
			name: "disabled",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test": {
							IsDisabled: "true",
						},
					},
				},
			},
			wantDisabled: true,
		},
		{
			name: "enabled",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test": {
							IsDisabled: "false",
						},
					},
				},
			},
			wantDisabled: false,
		},
		{
			name: "undefined",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test": {
							IsDisabled: "",
						},
					},
				},
			},
			wantDisabled: false,
		},
		{
			name: "undefined with disabled",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test": {
							IsDisabled: "",
							Disabled:   true,
						},
					},
				},
			},
			wantDisabled: true,
		},
		{
			name: "enabled with disabled",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test": {
							IsDisabled: "false",
							Disabled:   true,
						},
					},
				},
			},
			wantDisabled: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			convertStrDisabledToBool(tt.args.p)
			for _, p := range tt.args.p.Processes {
				if p.Disabled != tt.wantDisabled {
					t.Errorf("Expected process disabled to be %t", tt.wantDisabled)
				}
			}
		})
	}
}
func Test_convertEnvToDisabled(t *testing.T) {
	t.Setenv(config.EnvVarDisabledProcs, "test1,test2")
	type args struct {
		p *types.Project
	}
	tests := []struct {
		name         string
		args         args
		wantDisabled bool
	}{
		{
			name: "disabled",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test": {
							Disabled: true,
						},
					},
				},
			},
			wantDisabled: true,
		},
		{
			name: "enabled",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test": {
							Disabled: false,
						},
					},
				},
			},
			wantDisabled: false,
		},
		{
			name: "disabled with env1",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test1": {
							Disabled: false,
						},
					},
				},
			},
			wantDisabled: true,
		},
		{
			name: "disabled with env2",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test2": {
							Disabled: false,
						},
					},
				},
			},
			wantDisabled: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			disableProcsInEnv(tt.args.p)
			for _, p := range tt.args.p.Processes {
				if p.Disabled != tt.wantDisabled {
					t.Errorf("Expected process disabled to be %t", tt.wantDisabled)
				}
			}
		})
	}
}

// The names in PC_DISABLED_PROCESSES are the ones from the config file, so a
// scaled process is disabled by its own name, and a single replica by its
// replica name.
func TestLoad_DisabledProcessesEnvWithReplicas(t *testing.T) {
	file := filepath.Join(t.TempDir(), "process-compose.yaml")
	yaml := `
processes:
  worker:
    command: "echo worker"
    replicas: 2
  api:
    command: "echo api"
    replicas: 2
  web:
    command: "echo web"
`
	if err := os.WriteFile(file, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		env  string
		want []string
	}{
		{env: "worker", want: []string{"worker-0", "worker-1"}},
		{env: "api-1", want: []string{"api-1"}},
		{env: "web, worker", want: []string{"web", "worker-0", "worker-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.env, func(t *testing.T) {
			t.Setenv(config.EnvVarDisabledProcs, tt.env)
			project, err := Load(&LoaderOptions{
				FileNames:        []string{file},
				IsInternalLoader: true,
			})
			if err != nil {
				t.Fatalf("load failed: %v", err)
			}
			var got []string
			for name, proc := range project.Processes {
				if proc.Disabled {
					got = append(got, name)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("disabled processes = %v, want %v", got, tt.want)
			}
		})
	}
}

// Test_renderTemplatesPerReplica pins that every replica renders its own copy
// of the pointer-held config. Before probes and the logger config were deep
// copied in cloneProcess, all replicas shared one pointer, so whichever replica
// the loader visited first substituted PC_REPLICA_NUM for all of them - the
// documented "404{{.PC_REPLICA_NUM}}" readiness probe silently probed replica
// 0's port from every replica.
func Test_renderTemplatesPerReplica(t *testing.T) {
	p := &types.Project{
		Vars: types.Vars{},
		Processes: types.Processes{
			"server": {
				Name:     "server",
				Command:  "http.server 404{{.PC_REPLICA_NUM}}",
				Replicas: 3,
				ReadinessProbe: &health.Probe{
					HttpGet: &health.HttpProbe{Port: "404{{.PC_REPLICA_NUM}}"},
				},
				LivenessProbe: &health.Probe{
					Exec: &health.ExecProbe{Command: "check 404{{.PC_REPLICA_NUM}}"},
				},
				LoggerConfig: &types.LoggerConfig{
					Rotation: &types.LogRotationConfig{Filename: "server-{{.PC_REPLICA_NUM}}.log"},
				},
			},
		},
	}
	assignDefaultProcessValues(p)
	cloneReplicas(p)
	if err := renderTemplates(p); err != nil {
		t.Fatalf("renderTemplates() error = %v", err)
	}

	if len(p.Processes) != 3 {
		t.Fatalf("expected 3 replicas, got %d", len(p.Processes))
	}
	for name, proc := range p.Processes {
		num := strconv.Itoa(proc.ReplicaNum)
		checks := []struct{ field, got, want string }{
			{"command", proc.Command, "http.server 404" + num},
			{"readiness_probe.http_get.port", proc.ReadinessProbe.HttpGet.Port, "404" + num},
			{"liveness_probe.exec.command", proc.LivenessProbe.Exec.Command, "check 404" + num},
			{"log rotation filename", proc.LoggerConfig.Rotation.Filename, "server-" + num + ".log"},
		}
		for _, c := range checks {
			if c.got != c.want {
				t.Errorf("%s: %s = %q, want %q", name, c.field, c.got, c.want)
			}
		}
	}
}

// Test_renderTemplatesProbeWorkingDir pins that an exec probe inheriting the
// process working_dir gets the rendered value. copyWorkingDirToProbes runs
// before renderTemplates, so the probe receives the raw template and has to be
// rendered in its own right.
func Test_renderTemplatesProbeWorkingDir(t *testing.T) {
	p := &types.Project{
		Vars: types.Vars{"DIR": "/srv/web"},
		Processes: types.Processes{
			"web": {
				Name:       "web",
				Command:    "serve",
				WorkingDir: "{{.DIR}}",
				ReadinessProbe: &health.Probe{
					Exec: &health.ExecProbe{Command: "check"},
				},
			},
		},
	}
	assignDefaultProcessValues(p)
	cloneReplicas(p)
	copyWorkingDirToProbes(p)
	if err := renderTemplates(p); err != nil {
		t.Fatalf("renderTemplates() error = %v", err)
	}
	if got := p.Processes["web"].ReadinessProbe.Exec.WorkingDir; got != "/srv/web" {
		t.Errorf("readiness_probe.exec.working_dir = %q, want %q", got, "/srv/web")
	}
}

// Test_renderTemplatesErrorNamesField pins that a broken template reports which
// field it came from.
func Test_renderTemplatesErrorNamesField(t *testing.T) {
	p := &types.Project{
		Vars: types.Vars{"Key": "Value"},
		Processes: types.Processes{
			"web": {
				Name:           "web",
				Command:        "serve",
				ShutDownParams: types.ShutDownParams{ShutDownCommand: "{{ invalid .Key }}"},
			},
		},
	}
	err := renderTemplates(p)
	if err == nil {
		t.Fatal("expected an error but got nil")
	}
	if !strings.Contains(err.Error(), "field shutdown.command") {
		t.Errorf("expected the error to name the field, got %q", err.Error())
	}
}

// Test_metricsProbeMutators pins that a metrics probe inherits the working dir
// of the process and is rendered separately for every replica.
func Test_metricsProbeMutators(t *testing.T) {
	p := &types.Project{
		Processes: types.Processes{
			"web": {
				Name:       "web",
				Command:    "serve",
				WorkingDir: "/srv",
				Replicas:   2,
				MetricsProbe: &metrics.UsageProbe{
					Exec: &health.ExecProbe{Command: "usage {{.PC_REPLICA_NUM}}"},
				},
			},
		},
	}
	assignDefaultProcessValues(p)
	cloneReplicas(p)
	copyWorkingDirToProbes(p)
	if err := renderTemplates(p); err != nil {
		t.Fatalf("renderTemplates() error = %v", err)
	}
	for name, want := range map[string]string{"web-0": "usage 0", "web-1": "usage 1"} {
		probe := p.Processes[name].MetricsProbe
		if probe.Exec.Command != want {
			t.Errorf("%s: command = %q, want %q", name, probe.Exec.Command, want)
		}
		if probe.Exec.WorkingDir != "/srv" {
			t.Errorf("%s: working_dir = %q, want /srv", name, probe.Exec.WorkingDir)
		}
	}
}

func Test_metricsProbeCommandRenderingOptOut(t *testing.T) {
	const cmd = "docker stats --format '{{.MemUsage}}'"
	p := &types.Project{
		Processes: types.Processes{
			"web": {
				Name:                    "web",
				DisableCommandRendering: true,
				MetricsProbe:            &metrics.UsageProbe{Exec: &health.ExecProbe{Command: cmd}},
			},
		},
	}
	if err := renderTemplates(p); err != nil {
		t.Fatalf("renderTemplates() error = %v", err)
	}
	if got := p.Processes["web"].MetricsProbe.Exec.Command; got != cmd {
		t.Errorf("command = %q, want it unrendered", got)
	}
}
