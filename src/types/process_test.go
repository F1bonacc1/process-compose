package types

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/health"
	"github.com/f1bonacc1/process-compose/src/metrics"
	"gopkg.in/yaml.v3"
)

func TestCompareProcessConfigs(t *testing.T) {
	tests := []struct {
		name     string
		p        *ProcessConfig
		another  *ProcessConfig
		expected bool
	}{
		{
			name: "equal process configs",
			p: &ProcessConfig{
				Name:        "test",
				Command:     "cmd",
				LogLocation: "log",
			},
			another: &ProcessConfig{
				Name:        "test",
				Command:     "cmd",
				LogLocation: "log",
			},
			expected: true,
		},
		{
			name: "inequal process configs (simple fields)",
			p: &ProcessConfig{
				Name:        "test",
				Command:     "cmd",
				LogLocation: "log",
			},
			another: &ProcessConfig{
				Name:        "test2",
				Command:     "cmd",
				LogLocation: "log",
			},
			expected: false,
		},
		{
			name: "inequal process configs (complex fields)",
			p: &ProcessConfig{
				Name:        "test",
				Command:     "cmd",
				LogLocation: "log",
				LoggerConfig: &LoggerConfig{
					TimestampFormat: "format",
				},
			},
			another: &ProcessConfig{
				Name:        "test",
				Command:     "cmd",
				LogLocation: "log",
				LoggerConfig: &LoggerConfig{
					TimestampFormat: "format2",
				},
			},
			expected: false,
		},
		{
			name: "equal process configs with nil fields",
			p: &ProcessConfig{
				Name:         "test",
				Command:      "cmd",
				LogLocation:  "log",
				LoggerConfig: nil,
			},
			another: &ProcessConfig{
				Name:         "test",
				Command:      "cmd",
				LogLocation:  "log",
				LoggerConfig: nil,
			},
			expected: true,
		},
		{
			name: "inequal process configs with one nil and one non-nil field",
			p: &ProcessConfig{
				Name:         "test",
				Command:      "cmd",
				LogLocation:  "log",
				LoggerConfig: nil,
			},
			another: &ProcessConfig{
				Name:        "test",
				Command:     "cmd",
				LogLocation: "log",
				LoggerConfig: &LoggerConfig{
					TimestampFormat: "format",
				},
			},
			expected: false,
		},
		{
			name: "inequal process configs with probes",
			p: &ProcessConfig{
				Name:        "test",
				Command:     "cmd",
				LogLocation: "log",
				ReadinessProbe: &health.Probe{
					Exec: &health.ExecProbe{
						Command: "echo 1",
					},
				},
			},
			another: &ProcessConfig{
				Name:        "test",
				Command:     "cmd",
				LogLocation: "log",
				ReadinessProbe: &health.Probe{
					Exec: &health.ExecProbe{
						Command: "echo 2",
					},
				},
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.p.Compare(tt.another); got != tt.expected {
				t.Errorf("Compare() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestProcessStateIsReady(t *testing.T) {
	tests := []struct {
		name    string
		p       *ProcessState
		isReady bool
	}{
		{
			name: "pending, no health probe",
			p: &ProcessState{
				Status:         ProcessStatePending,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
			},
			isReady: false,
		},
		{
			name: "launching, no health probe",
			p: &ProcessState{
				Status:         ProcessStateLaunching,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
			},
			isReady: false,
		},
		{
			name: "restarting, exit ok, no health probe",
			p: &ProcessState{
				Status:         ProcessStateRestarting,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
				ExitCode:       0,
			},
			isReady: true,
		},
		{
			name: "restarting, exit failed, no health probe",
			p: &ProcessState{
				Status:         ProcessStateRestarting,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
				ExitCode:       1,
			},
			isReady: false,
		},
		{
			name: "terminating, no health probe",
			p: &ProcessState{
				Status:         ProcessStateTerminating,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
			},
			isReady: false,
		},
		{
			name: "running, no health probe",
			p: &ProcessState{
				Status:         ProcessStateRunning,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
			},
			isReady: true,
		},
		{
			name: "running, stale exit failure, no health probe",
			p: &ProcessState{
				Status:         ProcessStateRunning,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
				ExitCode:       1,
			},
			isReady: true,
		},
		{
			name: "running, stale exit failure, healthy",
			p: &ProcessState{
				Status:         ProcessStateRunning,
				HasHealthProbe: true,
				Health:         ProcessHealthReady,
				ExitCode:       1,
			},
			isReady: true,
		},
		{
			name: "running, stale exit failure, health unknown",
			p: &ProcessState{
				Status:         ProcessStateRunning,
				HasHealthProbe: true,
				Health:         ProcessHealthUnknown,
				ExitCode:       1,
			},
			isReady: false,
		},
		{
			name: "foreground, no health probe",
			p: &ProcessState{
				Status:         ProcessStateForeground,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
			},
			isReady: true,
		},
		{
			name: "launched, no health probe",
			p: &ProcessState{
				Status:         ProcessStateLaunched,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
			},
			isReady: true,
		},
		{
			name: "completed, exit success, no health probe",
			p: &ProcessState{
				Status:         ProcessStateCompleted,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
				ExitCode:       0,
			},
			isReady: true,
		},
		{
			name: "completed, exit failure, no health probe",
			p: &ProcessState{
				Status:         ProcessStateCompleted,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
				ExitCode:       1,
			},
			isReady: false,
		},
		{
			name: "skipped, no health probe",
			p: &ProcessState{
				Status:         ProcessStateSkipped,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
			},
			isReady: true,
		},
		{
			name: "error, no health probe",
			p: &ProcessState{
				Status:         ProcessStateError,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
			},
			isReady: false,
		},
		{
			name: "disabled, no health probe (disabled processes will only start manually)",
			p: &ProcessState{
				Status:         ProcessStateDisabled,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
			},
			isReady: true,
		},
		{
			name: "running, unhealthy",
			p: &ProcessState{
				Status:         ProcessStateRunning,
				HasHealthProbe: true,
				Health:         ProcessHealthNotReady,
			},
			isReady: false,
		},
		{
			name: "running, healthy",
			p: &ProcessState{
				Status:         ProcessStateRunning,
				HasHealthProbe: true,
				Health:         ProcessHealthReady,
			},
			isReady: true,
		},
		{
			name: "running, no probe, unhealthy",
			p: &ProcessState{
				Status: ProcessStateRunning,
				// This state probably should not be possible, but the type system does not prevent it...
				HasHealthProbe: false,
				Health:         ProcessHealthNotReady,
			},
			isReady: false,
		},
		{
			name: "garbage status and health",
			p: &ProcessState{
				// This is garbage, but again the type system allows it.
				Status:         "puppy",
				HasHealthProbe: true,
				Health:         "doggy",
			},
			isReady: false,
		},
		{
			name: "garbage health",
			p: &ProcessState{
				Status:         ProcessStateRunning,
				HasHealthProbe: true,
				Health:         "doggy",
			},
			isReady: false,
		},
		{
			name: "no health probe, garbage health",
			p: &ProcessState{
				Status:         ProcessStateRunning,
				HasHealthProbe: false,
				Health:         "doggy",
			},
			isReady: false,
		},
		{
			name: "completed, signal exit code in success_exit_codes",
			p: &ProcessState{
				Status:           ProcessStateCompleted,
				HasHealthProbe:   false,
				Health:           ProcessHealthUnknown,
				ExitCode:         130,
				SuccessExitCodes: []int{130},
			},
			isReady: true,
		},
		{
			name: "completed, signal exit code not in success_exit_codes",
			p: &ProcessState{
				Status:           ProcessStateCompleted,
				HasHealthProbe:   false,
				Health:           ProcessHealthUnknown,
				ExitCode:         130,
				SuccessExitCodes: []int{143},
			},
			isReady: false,
		},
		{
			name: "completed, non-zero exit, no success_exit_codes",
			p: &ProcessState{
				Status:         ProcessStateCompleted,
				HasHealthProbe: false,
				Health:         ProcessHealthUnknown,
				ExitCode:       130,
			},
			isReady: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.p.IsReady() != tt.isReady {
				t.Errorf("Expected IsReady() = %v for state %v", tt.isReady, tt.p)
			}
		})
	}
}

func TestRestartPolicyMarshalYAML(t *testing.T) {
	tests := []struct {
		policy   RestartPolicy
		expected string
	}{
		{RestartPolicyNo, "no"},
		{RestartPolicyAlways, "always"},
		{RestartPolicyOnFailure, "on_failure"},
		{RestartPolicyExitOnFailure, "exit_on_failure"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			// Verify MarshalYAML returns the expected string
			got, err := tt.policy.MarshalYAML()
			if err != nil {
				t.Fatalf("MarshalYAML() error: %v", err)
			}
			if got != tt.expected {
				t.Errorf("MarshalYAML() = %q, want %q", got, tt.expected)
			}

			// Verify round-trip through yaml.Marshal/Unmarshal
			data, err := yaml.Marshal(tt.policy)
			if err != nil {
				t.Fatalf("yaml.Marshal() error: %v", err)
			}
			var roundTripped RestartPolicy
			if err := yaml.Unmarshal(data, &roundTripped); err != nil {
				t.Fatalf("yaml.Unmarshal() error: %v", err)
			}
			if roundTripped != tt.policy {
				t.Errorf("Round-trip failed: got %v, want %v", roundTripped, tt.policy)
			}
		})
	}
}

func TestProcessConditionMarshalYAML(t *testing.T) {
	tests := []struct {
		condition ProcessCondition
		expected  string
	}{
		{ProcessConditionCompleted, "process_completed"},
		{ProcessConditionCompletedSuccessfully, "process_completed_successfully"},
		{ProcessConditionHealthy, "process_healthy"},
		{ProcessConditionStarted, "process_started"},
		{ProcessConditionLogReady, "process_log_ready"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			// Verify MarshalYAML returns the expected string
			got, err := tt.condition.MarshalYAML()
			if err != nil {
				t.Fatalf("MarshalYAML() error: %v", err)
			}
			if got != tt.expected {
				t.Errorf("MarshalYAML() = %q, want %q", got, tt.expected)
			}

			// Verify round-trip through yaml.Marshal/Unmarshal
			data, err := yaml.Marshal(tt.condition)
			if err != nil {
				t.Fatalf("yaml.Marshal() error: %v", err)
			}
			var roundTripped ProcessCondition
			if err := yaml.Unmarshal(data, &roundTripped); err != nil {
				t.Fatalf("yaml.Unmarshal() error: %v", err)
			}
			if roundTripped != tt.condition {
				t.Errorf("Round-trip failed: got %v, want %v", roundTripped, tt.condition)
			}
		})
	}
}

func TestDisplayProcessStatus(t *testing.T) {
	now := time.Now()
	next := now.Add(time.Minute)

	tests := []struct {
		name     string
		state    ProcessState
		expected string
	}{
		{
			name: "running process",
			state: ProcessState{
				Status:    ProcessStateRunning,
				IsRunning: true,
			},
			expected: ProcessStateRunning,
		},
		{
			name: "running process with next run (should still show running)",
			state: ProcessState{
				Status:      ProcessStateRunning,
				IsRunning:   true,
				NextRunTime: &next,
			},
			expected: ProcessStateRunning,
		},
		{
			name: "completed process with next run (should show scheduled)",
			state: ProcessState{
				Status:      ProcessStateCompleted,
				IsRunning:   false,
				NextRunTime: &next,
			},
			expected: ProcessStateScheduled,
		},
		{
			name: "failed process with next run (should show scheduled)",
			state: ProcessState{
				Status:      ProcessStateCompleted,
				IsRunning:   false,
				ExitCode:    1,
				NextRunTime: &next,
			},
			expected: ProcessStateScheduled,
		},
		{
			name: "completed process success (no next run)",
			state: ProcessState{
				Status:      ProcessStateCompleted,
				IsRunning:   false,
				ExitCode:    0,
				NextRunTime: nil,
			},
			expected: ProcessStateCompleted,
		},
		{
			name: "completed process failed (no next run)",
			state: ProcessState{
				Status:      ProcessStateCompleted,
				IsRunning:   false,
				ExitCode:    1,
				NextRunTime: nil,
			},
			expected: "Failed",
		},
		{
			name: "completed with signal exit code in success_exit_codes (not failed)",
			state: ProcessState{
				Status:           ProcessStateCompleted,
				IsRunning:        false,
				ExitCode:         130,
				SuccessExitCodes: []int{130},
				NextRunTime:      nil,
			},
			expected: ProcessStateCompleted,
		},
		{
			name: "completed with signal exit code not in success_exit_codes (failed)",
			state: ProcessState{
				Status:           ProcessStateCompleted,
				IsRunning:        false,
				ExitCode:         130,
				SuccessExitCodes: []int{143},
				NextRunTime:      nil,
			},
			expected: "Failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DisplayProcessStatus(tt.state); got != tt.expected {
				t.Errorf("DisplayProcessStatus() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestIsExitCodeSuccess(t *testing.T) {
	tests := []struct {
		name         string
		code         int
		successCodes []int
		want         bool
	}{
		{name: "zero is always success", code: 0, successCodes: nil, want: true},
		{name: "zero success even with a list", code: 0, successCodes: []int{130}, want: true},
		{name: "non-zero not listed is failure", code: 1, successCodes: nil, want: false},
		{name: "non-zero not in list is failure", code: 1, successCodes: []int{130}, want: false},
		{name: "SIGINT exit in list is success", code: 130, successCodes: []int{130}, want: true},
		{name: "SIGTERM exit in list is success", code: 143, successCodes: []int{0, 130, 143}, want: true},
		{name: "in-list among many", code: 130, successCodes: []int{2, 130, 143}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isExitCodeSuccess(tt.code, tt.successCodes); got != tt.want {
				t.Errorf("isExitCodeSuccess(%d, %v) = %v, want %v", tt.code, tt.successCodes, got, tt.want)
			}
			cfg := &ProcessConfig{SuccessExitCodes: tt.successCodes}
			if got := cfg.IsExitCodeSuccess(tt.code); got != tt.want {
				t.Errorf("ProcessConfig.IsExitCodeSuccess(%d) = %v, want %v", tt.code, got, tt.want)
			}
			state := &ProcessState{ExitCode: tt.code, SuccessExitCodes: tt.successCodes}
			if got := state.IsExitCodeSuccess(); got != tt.want {
				t.Errorf("ProcessState.IsExitCodeSuccess() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestProcessConfigCompareSuccessExitCodes(t *testing.T) {
	a := &ProcessConfig{Name: "p", SuccessExitCodes: []int{0, 130}}
	same := &ProcessConfig{Name: "p", SuccessExitCodes: []int{0, 130}}
	diff := &ProcessConfig{Name: "p", SuccessExitCodes: []int{0, 143}}

	if !a.Compare(same) {
		t.Errorf("Compare() = false for identical SuccessExitCodes, want true")
	}
	if a.Compare(diff) {
		t.Errorf("Compare() = true for differing SuccessExitCodes, want false")
	}
}

func TestValidateProcessConfigSuccessExitCodes(t *testing.T) {
	if err := (&ProcessConfig{Name: "p", SuccessExitCodes: []int{0, 130, 143, 255}}).ValidateProcessConfig(); err != nil {
		t.Errorf("ValidateProcessConfig() unexpected error for valid codes: %v", err)
	}
	if err := (&ProcessConfig{Name: "p", SuccessExitCodes: []int{256}}).ValidateProcessConfig(); err == nil {
		t.Errorf("ValidateProcessConfig() expected error for out-of-range code 256, got nil")
	}
	if err := (&ProcessConfig{Name: "p", SuccessExitCodes: []int{-1}}).ValidateProcessConfig(); err == nil {
		t.Errorf("ValidateProcessConfig() expected error for negative code, got nil")
	}
}

func TestValidateProcessConfigSendKeys(t *testing.T) {
	keys := ShutDownParams{SendKeys: "q"}
	if err := (&ProcessConfig{Name: "p", IsInteractive: true, ShutDownParams: keys}).ValidateProcessConfig(); err != nil {
		t.Errorf("ValidateProcessConfig() unexpected error for interactive send_keys: %v", err)
	}
	if err := (&ProcessConfig{Name: "p", IsTty: true, ShutDownParams: keys}).ValidateProcessConfig(); err != nil {
		t.Errorf("ValidateProcessConfig() unexpected error for tty send_keys: %v", err)
	}
	if err := (&ProcessConfig{Name: "p", ShutDownParams: keys}).ValidateProcessConfig(); err == nil {
		t.Errorf("ValidateProcessConfig() expected error for send_keys without is_interactive, got nil")
	}
}

// TestCompareSurvivesJSONRoundTrip covers the representation differences that
// `project update` introduces: the project reaches the server as JSON, so an
// int var returns as a float64, and an empty map or slice returns as nil. The
// config did not change, so neither may Compare.
func TestCompareSurvivesJSONRoundTrip(t *testing.T) {
	original := &ProcessConfig{
		Name:        "proc",
		ReplicaName: "proc",
		Command:     "sleep 1000",
		Vars: Vars{
			"PC_REPLICA_NUM": 0,
			"port":           3000,
			"ratio":          1.5,
			"label":          "web",
			"nested":         map[string]any{"retries": 3},
		},
		Extensions:       map[string]any{"x-tool": map[string]any{"weight": 10}},
		DependsOn:        DependsOnConfig{},
		Environment:      Environment{},
		Args:             []string{},
		SuccessExitCodes: []int{},
	}

	roundTripped := jsonRoundTrip(t, original)
	if !original.Compare(roundTripped) {
		t.Errorf("Compare() = false after a JSON round trip, want true")
	}
	if !roundTripped.Compare(original) {
		t.Errorf("Compare() = false in the reverse direction after a JSON round trip, want true")
	}
}

// TestCompareDetectsChangesAcrossJSONRoundTrip makes sure the tolerance added
// for the round trip does not hide a real change.
func TestCompareDetectsChangesAcrossJSONRoundTrip(t *testing.T) {
	base := &ProcessConfig{
		Name:        "proc",
		ReplicaName: "proc",
		Command:     "sleep 1000",
		Vars:        Vars{"PC_REPLICA_NUM": 0, "port": 3000},
		Extensions:  map[string]any{"x-tool": map[string]any{"weight": 10}},
		DependsOn:   DependsOnConfig{"other": {Condition: ProcessConditionStarted}},
		Environment: Environment{"A=1"},
	}

	tests := []struct {
		name   string
		modify func(p *ProcessConfig)
	}{
		{"changed var value", func(p *ProcessConfig) { p.Vars = Vars{"PC_REPLICA_NUM": 0, "port": 3001} }},
		{"added var", func(p *ProcessConfig) { p.Vars = Vars{"PC_REPLICA_NUM": 0, "port": 3000, "host": "localhost"} }},
		{"removed var", func(p *ProcessConfig) { p.Vars = Vars{"PC_REPLICA_NUM": 0} }},
		{"changed extension", func(p *ProcessConfig) { p.Extensions = map[string]any{"x-tool": map[string]any{"weight": 11}} }},
		{"changed dependency condition", func(p *ProcessConfig) {
			p.DependsOn = DependsOnConfig{"other": {Condition: ProcessConditionCompleted}}
		}},
		{"removed dependency", func(p *ProcessConfig) { p.DependsOn = DependsOnConfig{} }},
		{"changed environment", func(p *ProcessConfig) { p.Environment = Environment{"A=2"} }},
		{"emptied environment", func(p *ProcessConfig) { p.Environment = Environment{} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated := jsonRoundTrip(t, base)
			tt.modify(updated)
			if base.Compare(updated) {
				t.Errorf("Compare() = true for a %s, want false", tt.name)
			}
		})
	}
}

func TestEqualConfigField(t *testing.T) {
	tests := []struct {
		name string
		a    any
		b    any
		want bool
	}{
		{"int and the float64 it decodes to", Vars{"n": 1}, Vars{"n": float64(1)}, true},
		{"nil map and empty map", Vars(nil), Vars{}, true},
		{"nil slice and empty slice", Environment(nil), Environment{}, true},
		{"nil pointers", (*WatchConfig)(nil), (*WatchConfig)(nil), true},
		{"different numbers", Vars{"n": 1}, Vars{"n": 2}, false},
		{"empty map and populated map", Vars{}, Vars{"n": 1}, false},
		{"nil pointer and value", (*WatchConfig)(nil), &WatchConfig{Cascade: true}, false},
		{"different string values", Vars{"s": "a"}, Vars{"s": "b"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := equalConfigField(tt.a, tt.b); got != tt.want {
				t.Errorf("equalConfigField(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func jsonRoundTrip(t *testing.T, proc *ProcessConfig) *ProcessConfig {
	t.Helper()
	data, err := json.Marshal(proc)
	if err != nil {
		t.Fatalf("failed to marshal process config: %v", err)
	}
	roundTripped := &ProcessConfig{}
	if err := json.Unmarshal(data, roundTripped); err != nil {
		t.Fatalf("failed to unmarshal process config: %v", err)
	}
	return roundTripped
}

func TestCompareProcessConfigsSchedule(t *testing.T) {
	base := &ProcessConfig{Schedule: &ScheduleConfig{Interval: "1h"}}
	tests := []struct {
		name     string
		schedule *ScheduleConfig
		equal    bool
	}{
		{"same interval", &ScheduleConfig{Interval: "1h"}, true},
		{"changed interval", &ScheduleConfig{Interval: "2h"}, false},
		{"changed cron", &ScheduleConfig{Cron: "0 0 * * *"}, false},
		{"changed timezone", &ScheduleConfig{Interval: "1h", Timezone: "UTC"}, false},
		{"changed run on start", &ScheduleConfig{Interval: "1h", RunOnStart: true}, false},
		{"changed concurrency", &ScheduleConfig{Interval: "1h", MaxConcurrent: 2}, false},
		{"removed schedule", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if equal := base.Compare(&ProcessConfig{Schedule: tt.schedule}); equal != tt.equal {
				t.Fatalf("Compare() = %v, want %v", equal, tt.equal)
			}
		})
	}
}

func TestCompareDetectsStartSettings(t *testing.T) {
	base := func() *ProcessConfig {
		return &ProcessConfig{
			Name:          "proc",
			Entrypoint:    []string{"python3.12", "app.py"},
			Executable:    "python3.12",
			Args:          []string{"app.py"},
			LaunchTimeout: DefaultLaunchTimeout,
		}
	}
	if !base().Compare(jsonRoundTrip(t, base())) {
		t.Fatal("Compare() = false for an unchanged process, want true")
	}

	tests := []struct {
		name   string
		modify func(p *ProcessConfig)
	}{
		{"entrypoint program", func(p *ProcessConfig) {
			p.Entrypoint = []string{"python3.13", "app.py"}
			p.Executable = "python3.13"
		}},
		{"launch_timeout_seconds", func(p *ProcessConfig) { p.LaunchTimeout = 30 }},
		{"is_dotenv_disabled", func(p *ProcessConfig) { p.DisableDotEnv = true }},
		{"color", func(p *ProcessConfig) { p.Color = "cyan" }},
		{"disable_stderr_color", func(p *ProcessConfig) { p.DisableStderrColor = true }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated := jsonRoundTrip(t, base())
			tt.modify(updated)
			if base().Compare(updated) {
				t.Errorf("Compare() = true for a changed %s, want false", tt.name)
			}
		})
	}
}

func TestAssignProcessExecutableAndArgs(t *testing.T) {
	shell := &command.ShellConfig{
		ShellCommand:     "bash",
		ShellArgument:    "-c",
		ElevatedShellCmd: "sudo",
		ElevatedShellArg: "-S",
	}
	tests := []struct {
		name           string
		proc           ProcessConfig
		elevatedArg    string
		wantExecutable string
		wantArgs       []string
	}{
		{
			name:           "command",
			proc:           ProcessConfig{Command: "app --serve"},
			wantExecutable: "bash",
			wantArgs:       []string{"-c", "app --serve"},
		},
		{
			name:           "elevated command",
			proc:           ProcessConfig{Command: "app --serve", IsElevated: true},
			elevatedArg:    "-S",
			wantExecutable: "bash",
			wantArgs:       []string{"-c", "sudo -S app --serve"},
		},
		{
			name:           "elevated command without argument",
			proc:           ProcessConfig{Command: "app --serve", IsElevated: true},
			wantExecutable: "bash",
			wantArgs:       []string{"-c", "sudo app --serve"},
		},
		{
			name:           "entrypoint",
			proc:           ProcessConfig{Entrypoint: []string{"app", "--serve"}},
			wantExecutable: "app",
			wantArgs:       []string{"--serve"},
		},
		{
			name:           "elevated entrypoint",
			proc:           ProcessConfig{Entrypoint: []string{"app", "--serve"}, IsElevated: true},
			elevatedArg:    "-S",
			wantExecutable: "sudo",
			wantArgs:       []string{"-S", "app", "--serve"},
		},
		{
			// An empty argument would be taken for the program to run.
			name:           "elevated entrypoint without argument",
			proc:           ProcessConfig{Entrypoint: []string{"app", "--serve"}, IsElevated: true},
			wantExecutable: "sudo",
			wantArgs:       []string{"app", "--serve"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proc := tt.proc
			entrypoint := slices.Clone(proc.Entrypoint)
			// The loader assigns once, and an update assigns again.
			for _, pass := range []string{"first", "second"} {
				proc.AssignProcessExecutableAndArgs(shell, tt.elevatedArg)
				if proc.Executable != tt.wantExecutable || !slices.Equal(proc.Args, tt.wantArgs) {
					t.Errorf("%s pass: got %q %q, want %q %q",
						pass, proc.Executable, proc.Args, tt.wantExecutable, tt.wantArgs)
				}
				if !slices.Equal(proc.Entrypoint, entrypoint) {
					t.Errorf("%s pass: Entrypoint = %q, want it unchanged %q", pass, proc.Entrypoint, entrypoint)
				}
			}
		})
	}
}

func TestValidateProcessConfigMetricsProbe(t *testing.T) {
	for _, probe := range []*metrics.UsageProbe{
		{},
		{Exec: &health.ExecProbe{}},
		{Exec: &health.ExecProbe{Command: "usage"}, Mode: "subtract"},
	} {
		if err := (&ProcessConfig{Name: "p", MetricsProbe: probe}).ValidateProcessConfig(); err == nil {
			t.Errorf("expected an error for an invalid metrics_probe: %+v", probe)
		}
	}
	for _, mode := range []metrics.Mode{"", metrics.ModeAdd, metrics.ModeReplace} {
		valid := ProcessConfig{Name: "p", MetricsProbe: &metrics.UsageProbe{Exec: &health.ExecProbe{Command: "usage"}, Mode: mode}}
		if err := valid.ValidateProcessConfig(); err != nil {
			t.Errorf("mode %q: unexpected error: %v", mode, err)
		}
	}
}

func TestCompareDetectsMetricsProbeChange(t *testing.T) {
	conf := func(cmd string) *ProcessConfig {
		return &ProcessConfig{Name: "p", MetricsProbe: &metrics.UsageProbe{Exec: &health.ExecProbe{Command: cmd}}}
	}
	if !conf("a").Compare(conf("a")) {
		t.Error("equal metrics probes compare as different")
	}
	if conf("a").Compare(conf("b")) {
		t.Error("a changed metrics probe was not detected")
	}
}
