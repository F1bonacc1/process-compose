package loader

import (
	"testing"

	"github.com/f1bonacc1/process-compose/src/health"
	"github.com/f1bonacc1/process-compose/src/types"
)

// Only a readiness probe can release a process_healthy dependent (#567).
func Test_validateHealthDependencyHasHealthCheck(t *testing.T) {
	probe := &health.Probe{Exec: &health.ExecProbe{Command: "true"}}
	tests := []struct {
		name     string
		dep      types.ProcessConfig
		isStrict bool
		wantErr  bool
	}{
		{name: "no probes (strict)", isStrict: true, wantErr: true},
		{name: "liveness only (strict)", dep: types.ProcessConfig{LivenessProbe: probe}, isStrict: true, wantErr: true},
		{name: "liveness only (non-strict)", dep: types.ProcessConfig{LivenessProbe: probe}},
		{name: "liveness and ready log line (strict)", dep: types.ProcessConfig{LivenessProbe: probe, ReadyLogLine: "ready"}, isStrict: true, wantErr: true},
		{name: "ready log line only (strict)", dep: types.ProcessConfig{ReadyLogLine: "ready"}, isStrict: true, wantErr: true},
		{name: "readiness only (strict)", dep: types.ProcessConfig{ReadinessProbe: probe}, isStrict: true},
		{name: "liveness and readiness (strict)", dep: types.ProcessConfig{LivenessProbe: probe, ReadinessProbe: probe}, isStrict: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &types.Project{
				IsStrict: tt.isStrict,
				Processes: types.Processes{
					"app": tt.dep,
					"dependent": {
						DependsOn: types.DependsOnConfig{
							"app": {Condition: types.ProcessConditionHealthy},
						},
					},
				},
			}
			if err := validateHealthDependencyHasHealthCheck(p); (err != nil) != tt.wantErr {
				t.Errorf("validateHealthDependencyHasHealthCheck() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
