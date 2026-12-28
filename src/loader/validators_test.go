package loader

import (
	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/types"
	"testing"
)

func Test_validateProcessConfig(t *testing.T) {
	type args struct {
		p *types.Project
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "Valid",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test": {
							Name:    "test",
							Command: "echo",
						},
						"test2": {
							Name:    "test2",
							Command: "echo",
						},
					},
					IsStrict: true,
				},
			},
			wantErr: false,
		},
		{
			name: "Invalid non strict",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test2": {
							Name:    "test2",
							Command: "echo",
							Extensions: map[string]any{
								"invalid": "invalid",
							},
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "Invalid strict",
			args: args{
				p: &types.Project{
					Processes: types.Processes{
						"test2": {
							Name:    "test2",
							Command: "echo",
							Extensions: map[string]any{
								"invalid": "invalid",
							},
						},
					},
					IsStrict: true,
				},
			},
			wantErr: true,
		},
		{
			name: "Valid extension strict",
			args: args{
				p: &types.Project{
					Processes: types.Processes{

						"test2": {
							Name:    "test2",
							Command: "echo",
							Extensions: map[string]any{
								"x-valid": "valid",
							},
						},
					},
					IsStrict: true,
				},
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateProcessConfig(tt.args.p); (err != nil) != tt.wantErr {
				t.Errorf("validateProcessConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_validateLogLevel(t *testing.T) {
	type args struct {
		p *types.Project
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "Valid",
			args: args{
				p: &types.Project{
					LogLevel: "debug",
					IsStrict: true,
				},
			},
			wantErr: false,
		},
		{
			name: "Invalid non strict",
			args: args{
				p: &types.Project{
					LogLevel: "invalid",
				},
			},
			wantErr: false,
		},
		{
			name: "Invalid strict",
			args: args{
				p: &types.Project{
					LogLevel: "invalid",
					IsStrict: true,
				},
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateLogLevel(tt.args.p); (err != nil) != tt.wantErr {
				t.Errorf("validateLogLevel() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_validateShellConfig(t *testing.T) {
	type args struct {
		p *types.Project
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "Valid",
			args: args{
				p: &types.Project{
					ShellConfig: &command.ShellConfig{
						ShellCommand: "sh",
					},
				},
			},
			wantErr: false,
		},
		{
			name: "Invalid",
			args: args{
				p: &types.Project{
					ShellConfig: &command.ShellConfig{
						ShellCommand: "wrong",
					},
				},
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateShellConfig(tt.args.p); (err != nil) != tt.wantErr {
				t.Errorf("validateShellConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
func Test_validateProject(t *testing.T) {
	type args struct {
		p *types.Project
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "No extensions",
			args: args{
				p: &types.Project{},
			},
			wantErr: false,
		},
		{
			name: "Valid x-extension strict",
			args: args{
				p: &types.Project{
					Extensions: map[string]any{
						"x-foo": "bar",
					},
					IsStrict: true,
				},
			},
			wantErr: false,
		},
		{
			name: "Invalid non strict",
			args: args{
				p: &types.Project{
					Extensions: map[string]any{
						"invalid": "val",
					},
					IsStrict: false,
				},
			},
			wantErr: false,
		},
		{
			name: "Invalid strict",
			args: args{
				p: &types.Project{
					Extensions: map[string]any{
						"invalid": "val",
					},
					IsStrict: true,
				},
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateProject(tt.args.p); (err != nil) != tt.wantErr {
				t.Errorf("validateProject() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_validateNoCircularDependencies(t *testing.T) {
	dependsOn := func(names ...string) types.ProcessConfig {
		deps := types.DependsOnConfig{}
		for _, name := range names {
			deps[name] = types.ProcessDependency{Condition: types.ProcessConditionStarted}
		}
		return types.ProcessConfig{DependsOn: deps}
	}
	tests := []struct {
		name    string
		procs   types.Processes
		wantErr bool
	}{
		{
			name:  "shared dependency",
			procs: types.Processes{"a": dependsOn("c"), "b": dependsOn("c"), "c": dependsOn()},
		},
		{
			// reported as undefined by validateDependencyIsEnabled
			name:  "shared undefined dependency",
			procs: types.Processes{"a": dependsOn("missing"), "b": dependsOn("missing")},
		},
		{
			name:    "cycle",
			procs:   types.Processes{"a": dependsOn("b"), "b": dependsOn("c"), "c": dependsOn("a")},
			wantErr: true,
		},
		{
			name:    "cycle next to an undefined dependency",
			procs:   types.Processes{"a": dependsOn("missing", "b"), "b": dependsOn("missing", "a")},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateNoCircularDependencies(&types.Project{Processes: tt.procs})
			if (err != nil) != tt.wantErr {
				t.Errorf("validateNoCircularDependencies() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
