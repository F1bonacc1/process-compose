package types

import (
	"slices"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestNamespaceConfig_FromYAML(t *testing.T) {
	const doc = `
namespaces:
  service:
    max_concurrent_startups: 4
    startup_timeout: 90s
    startup_delay: 5s
processes:
  api:
    command: ./api
    namespace: service
`
	var p Project
	if err := yaml.Unmarshal([]byte(doc), &p); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	cfg, ok := p.Namespaces["service"]
	if !ok {
		t.Fatalf("namespaces = %+v, want a 'service' entry", p.Namespaces)
	}
	if cfg.MaxConcurrentStartups != 4 {
		t.Errorf("MaxConcurrentStartups = %d, want 4", cfg.MaxConcurrentStartups)
	}
	if d, err := cfg.GetStartupTimeout(); err != nil || d != 90*time.Second {
		t.Errorf("GetStartupTimeout() = %v, %v, want 90s", d, err)
	}
	if d, err := cfg.GetStartupDelay(); err != nil || d != 5*time.Second {
		t.Errorf("GetStartupDelay() = %v, %v, want 5s", d, err)
	}
	if _, ok := p.Extensions["namespaces"]; ok {
		t.Error("namespaces also landed in Extensions, it would be reported as an unknown field")
	}
}

func TestNamespaceConfig_Defaults(t *testing.T) {
	var cfg NamespaceConfig
	if cfg.LimitsStartups() {
		t.Error("LimitsStartups() = true for a zero config, want false")
	}
	if d, err := cfg.GetStartupTimeout(); err != nil || d != DefaultStartupTimeout {
		t.Errorf("GetStartupTimeout() = %v, %v, want %v", d, err, DefaultStartupTimeout)
	}
	if d, err := cfg.GetStartupDelay(); err != nil || d != 0 {
		t.Errorf("GetStartupDelay() = %v, %v, want 0", d, err)
	}
}

func TestNamespacesConfig_StartupLimited(t *testing.T) {
	cfg := NamespacesConfig{
		"default": {MaxConcurrentStartups: 1},
		"svc":     {MaxConcurrentStartups: 2},
		"node":    {MaxConcurrentStartups: 3},
		"web":     {StartupDelay: "1s"},
	}
	tests := []struct {
		name string
		ns   Namespaces
		want []string
	}{
		{name: "no namespace is the default one", ns: nil, want: []string{"default"}},
		{name: "one limited", ns: Namespaces{"svc"}, want: []string{"svc"}},
		{name: "unlimited only", ns: Namespaces{"web"}, want: nil},
		{name: "not configured", ns: Namespaces{"other"}, want: nil},
		{name: "keeps the listed order", ns: Namespaces{"node", "web", "svc"}, want: []string{"node", "svc"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cfg.StartupLimited(tt.ns); !slices.Equal(got, tt.want) {
				t.Errorf("StartupLimited(%v) = %v, want %v", tt.ns, got, tt.want)
			}
		})
	}
}
