package loader

import (
	"testing"

	"github.com/f1bonacc1/process-compose/src/types"
)

// namespacesProject builds a strict project with one process per entry of
// procNamespaces (process name -> its namespaces) and the given namespace
// settings.
func namespacesProject(namespaces types.NamespacesConfig, procNamespaces map[string]types.Namespaces) *types.Project {
	procs := types.Processes{}
	for name, ns := range procNamespaces {
		procs[name] = types.ProcessConfig{
			Name:         name,
			ReplicaName:  name,
			Namespace:    ns,
			ReadyLogLine: "ready",
		}
	}
	return &types.Project{
		Processes:  procs,
		Namespaces: namespaces,
		IsStrict:   true,
	}
}

func Test_validateNamespacesConfig(t *testing.T) {
	tests := []struct {
		name       string
		namespaces types.NamespacesConfig
		procs      map[string]types.Namespaces
		wantErr    bool
	}{
		{
			name:       "No namespace settings",
			namespaces: nil,
			procs:      map[string]types.Namespaces{"a": {"svc"}},
		},
		{
			name: "Valid limit with durations",
			namespaces: types.NamespacesConfig{
				"svc": {MaxConcurrentStartups: 2, StartupTimeout: "90s", StartupDelay: "5s"},
			},
			procs: map[string]types.Namespaces{"a": {"svc"}, "b": {"svc"}},
		},
		{
			name:       "Limit on the default namespace",
			namespaces: types.NamespacesConfig{"default": {MaxConcurrentStartups: 1}},
			procs:      map[string]types.Namespaces{"a": nil, "b": nil},
		},
		{
			name:       "Negative limit",
			namespaces: types.NamespacesConfig{"svc": {MaxConcurrentStartups: -1}},
			procs:      map[string]types.Namespaces{"a": {"svc"}},
			wantErr:    true,
		},
		{
			name:       "Malformed startup_timeout",
			namespaces: types.NamespacesConfig{"svc": {MaxConcurrentStartups: 1, StartupTimeout: "soon"}},
			procs:      map[string]types.Namespaces{"a": {"svc"}},
			wantErr:    true,
		},
		{
			name:       "Zero startup_timeout",
			namespaces: types.NamespacesConfig{"svc": {MaxConcurrentStartups: 1, StartupTimeout: "0s"}},
			procs:      map[string]types.Namespaces{"a": {"svc"}},
			wantErr:    true,
		},
		{
			name:       "Negative startup_delay",
			namespaces: types.NamespacesConfig{"svc": {MaxConcurrentStartups: 1, StartupDelay: "-1s"}},
			procs:      map[string]types.Namespaces{"a": {"svc"}},
			wantErr:    true,
		},
		{
			name: "Process in two limited namespaces",
			namespaces: types.NamespacesConfig{
				"svc":  {MaxConcurrentStartups: 2},
				"node": {MaxConcurrentStartups: 1},
			},
			procs:   map[string]types.Namespaces{"a": {"svc", "node"}},
			wantErr: true,
		},
		{
			name: "Process in one limited and one unlimited namespace",
			namespaces: types.NamespacesConfig{
				"svc":  {MaxConcurrentStartups: 2},
				"node": {StartupDelay: "1s"},
			},
			procs: map[string]types.Namespaces{"a": {"svc", "node"}},
		},
		{
			name:       "Limited namespace with no processes",
			namespaces: types.NamespacesConfig{"svc": {MaxConcurrentStartups: 2}},
			procs:      map[string]types.Namespaces{"a": {"other"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := namespacesProject(tt.namespaces, tt.procs)
			if err := validateNamespacesConfig(p); (err != nil) != tt.wantErr {
				t.Errorf("validateNamespacesConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// Outside strict mode a rejected setting is logged, not returned, like the
// other validators.
func Test_validateNamespacesConfig_NotStrict(t *testing.T) {
	p := namespacesProject(
		types.NamespacesConfig{"svc": {MaxConcurrentStartups: -1}},
		map[string]types.Namespaces{"a": {"svc"}},
	)
	p.IsStrict = false
	if err := validateNamespacesConfig(p); err != nil {
		t.Errorf("validateNamespacesConfig() error = %v, want nil outside strict mode", err)
	}
}

// An override file that sets only some fields of a namespace keeps the others
// from the base file, the same way process settings merge.
func Test_mergeProjects_NamespacesFieldByField(t *testing.T) {
	base := &types.Project{
		Namespaces: types.NamespacesConfig{
			"svc":  {MaxConcurrentStartups: 4, StartupTimeout: "30s"},
			"jobs": {MaxConcurrentStartups: 2},
		},
	}
	override := &types.Project{
		Namespaces: types.NamespacesConfig{
			"svc": {MaxConcurrentStartups: 2},
			"web": {MaxConcurrentStartups: 1},
		},
	}
	if err := mergeProjects(base, override); err != nil {
		t.Fatalf("mergeProjects() error = %v", err)
	}
	want := types.NamespacesConfig{
		"svc":  {MaxConcurrentStartups: 2, StartupTimeout: "30s"},
		"jobs": {MaxConcurrentStartups: 2},
		"web":  {MaxConcurrentStartups: 1},
	}
	if len(base.Namespaces) != len(want) {
		t.Fatalf("merged namespaces = %+v, want %+v", base.Namespaces, want)
	}
	for ns, cfg := range want {
		if got := base.Namespaces[ns]; got != cfg {
			t.Errorf("namespace %s = %+v, want %+v", ns, got, cfg)
		}
	}
}
