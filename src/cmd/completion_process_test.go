package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/f1bonacc1/process-compose/src/loader"
	"github.com/spf13/cobra"
)

const completionValidConfig = `version: "0.5"
processes:
  postgres:
    command: "echo postgres"
    description: "the database"
  redis:
    command: "echo redis"
  minio:
    command: "echo minio"
`

const completionReplicasConfig = `version: "0.5"
processes:
  web:
    command: "echo web"
    description: "two replicas"
    replicas: 2
  db:
    command: "echo db"
`

const completionUnclosedBraceConfig = `version: "0.5"
processes:
  postgres:
    command: "echo ${UNCLOSED_BRACE"
`

func writeCompletionConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "process-compose.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	return path
}

func TestCompleteProcessNamesFromConfig(t *testing.T) {
	// The helper reads the package-global opts; restore it after the test.
	orig := opts
	t.Cleanup(func() { opts = orig })

	setConfig := func(t *testing.T, content string) {
		opts = &loader.LoaderOptions{FileNames: []string{writeCompletionConfig(t, content)}}
	}

	t.Run("returns names and descriptions in lexicographic order", func(t *testing.T) {
		setConfig(t, completionValidConfig)
		got, directive := completeProcessNamesFromConfig(true)(nil, nil, "")
		if want := []string{"minio", "postgres\tthe database", "redis"}; !slices.Equal(got, want) {
			t.Errorf("names = %v, want %v", got, want)
		}
		if directive != cobra.ShellCompDirectiveNoFileComp {
			t.Errorf("directive = %d, want NoFileComp (%d)", directive, cobra.ShellCompDirectiveNoFileComp)
		}
	})

	t.Run("single falls back to file completion once PROCESS is present", func(t *testing.T) {
		// For `run PROCESS -- ARGS`, whose ARGS are passed to PROCESS.
		setConfig(t, completionValidConfig)
		got, directive := completeProcessNamesFromConfig(true)(nil, []string{"postgres"}, "")
		if len(got) != 0 {
			t.Errorf("names = %v, want none after first positional arg", got)
		}
		if directive != cobra.ShellCompDirectiveDefault {
			t.Errorf("directive = %d, want Default", directive)
		}
	})

	t.Run("non-single completes the remaining names at every position", func(t *testing.T) {
		setConfig(t, completionValidConfig)
		got, _ := completeProcessNamesFromConfig(false)(nil, []string{"postgres"}, "")
		if want := []string{"minio", "redis"}; !slices.Equal(got, want) {
			t.Errorf("names = %v, want %v", got, want)
		}
	})

	t.Run("broken config yields no candidates instead of exiting", func(t *testing.T) {
		// completionUnclosedBraceConfig triggers an envsubst "missing closing
		// brace" error, which is fatal (and would abort the whole test binary)
		// *unless* completeProcessNamesFromConfig properly sets the
		// IsInternalLoader option.
		setConfig(t, completionUnclosedBraceConfig)
		got, directive := completeProcessNamesFromConfig(true)(nil, nil, "")
		if len(got) != 0 {
			t.Errorf("names = %v, want none on a broken config", got)
		}
		if directive != cobra.ShellCompDirectiveNoFileComp {
			t.Errorf("directive = %d, want NoFileComp", directive)
		}
	})
}

// `run` takes the configured name (`web`), not the replica names (`web-0`).
func TestCompleteProcessNamesFromConfigReplicas(t *testing.T) {
	// The helper reads the package-global opts; restore it after the test.
	orig := opts
	t.Cleanup(func() { opts = orig })

	opts = &loader.LoaderOptions{FileNames: []string{writeCompletionConfig(t, completionReplicasConfig)}}
	got, _ := completeProcessNamesFromConfig(true)(nil, nil, "")
	if want := []string{"db", "web\ttwo replicas"}; !slices.Equal(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
}

func TestCompletionEntry(t *testing.T) {
	tests := []struct {
		name, description, want string
	}{
		{"web", "", "web"},
		{"web", "a server", "web\ta server"},
		{"web", "first line\nsecond line", "web\tfirst line"},
		{"web", "has\ttab", "web\thas tab"},
	}
	for _, tt := range tests {
		if got := completionEntry(tt.name, tt.description); got != tt.want {
			t.Errorf("completionEntry(%q, %q) = %q, want %q", tt.name, tt.description, got, tt.want)
		}
	}
}
