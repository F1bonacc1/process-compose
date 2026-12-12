package app

import (
	"strings"
	"testing"

	"github.com/f1bonacc1/process-compose/src/types"
	"github.com/fatih/color"
)

func TestFormatPrintedLine(t *testing.T) {
	// fatih/color disables color when stdout is not a terminal, which would
	// make every comparison below pass.
	prev := color.NoColor
	color.NoColor = false
	t.Cleanup(func() { color.NoColor = prev })

	const red = "\x1b[91m"
	conf := &types.ProcessConfig{Name: "api", ReplicaName: "api", Color: "cyan"}

	colored := NewProcess(withProcConf(conf))
	if got := colored.formatPrintedLine("boom", true); !strings.Contains(got, red+"boom") {
		t.Errorf("stderr line isn't red by default: %q", got)
	}
	if got := colored.formatPrintedLine("hello", false); strings.Contains(got, red) {
		t.Errorf("stdout line is red: %q", got)
	}
	if got, prefix := colored.formatPrintedLine("hello", false), "[\x1b[36;1mapi"; !strings.HasPrefix(got, prefix) {
		t.Errorf("name prefix doesn't use the configured color: got %q, want prefix %q", got, prefix)
	}

	plain := NewProcess(withProcConf(conf), withDisableStderrColor(true))
	if got := plain.formatPrintedLine("boom", true); strings.Contains(got, red) || !strings.HasSuffix(got, "] boom\n") {
		t.Errorf("stderr line is still colored with disable_stderr_color: %q", got)
	}
}
