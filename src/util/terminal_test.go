package util

import (
	"io"
	"os"
	"testing"
)

// TestSetTerminalTitleNotATerminal is a regression test for issue #583: when
// stdout is piped or redirected, the title escape must not be written, or it
// corrupts the output of `process-compose run`.
func TestSetTerminalTitleNotATerminal(t *testing.T) {
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	defer r.Close()
	os.Stdout = w

	SetTerminalTitle("test-title")
	SetProjectNameAsTerminalTitle(&mockProjectNamer{name: "my-project"})

	w.Close()
	os.Stdout = oldStdout

	output, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("Failed to read from pipe: %v", err)
	}
	if len(output) != 0 {
		t.Errorf("wrote %q to a non-terminal stdout, want nothing", output)
	}
}

type mockProjectNamer struct {
	name string
	err  error
}

func (m *mockProjectNamer) GetProjectName() (string, error) {
	return m.name, m.err
}
