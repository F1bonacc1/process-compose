package pclog

import (
	"strings"
	"testing"

	"github.com/fatih/color"
)

// forceColor turns on color output for the test: fatih/color disables it
// when stdout is not a terminal, which would make every comparison pass.
func forceColor(t *testing.T) {
	t.Helper()
	prev := color.NoColor
	color.NoColor = false
	t.Cleanup(func() { color.NoColor = prev })
}

func TestParseColor(t *testing.T) {
	forceColor(t)
	tests := []struct {
		spec    string
		want    string // the opening SGR sequence
		wantErr bool
	}{
		{spec: "cyan", want: "\x1b[36;1m"},
		{spec: " Bright-Blue ", want: "\x1b[94;1m"},
		{spec: "75", want: "\x1b[38;5;75;1m"},
		{spec: "0", want: "\x1b[38;5;0;1m"},
		{spec: "255", want: "\x1b[38;5;255;1m"},
		{spec: "#5fafff", want: "\x1b[1;38;2;95;175;255m"},
		{spec: "#5FAFFF", want: "\x1b[1;38;2;95;175;255m"},
		{spec: "", wantErr: true},
		{spec: "orange", wantErr: true},
		{spec: "256", wantErr: true},
		{spec: "-1", wantErr: true},
		{spec: "#fff", wantErr: true},
		{spec: "#5fafffff", wantErr: true},
		{spec: "#zzzzzz", wantErr: true},
		{spec: "#+fafff", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			c, err := ParseColor(tt.spec)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseColor(%q) = nil error, want an error", tt.spec)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseColor(%q) error: %v", tt.spec, err)
			}
			if got := c.Sprint("x"); !strings.HasPrefix(got, tt.want+"x") {
				t.Errorf("ParseColor(%q).Sprint = %q, want it to start with %q", tt.spec, got, tt.want+"x")
			}
		})
	}
}

func TestProcColor(t *testing.T) {
	forceColor(t)
	const name = "api"
	byName := Name2Color(name)("x")

	if got := ProcColor("", name)("x"); got != byName {
		t.Errorf("unset color: got %q, want the name color %q", got, byName)
	}
	if got := ProcColor("not-a-color", name)("x"); got != byName {
		t.Errorf("invalid color: got %q, want the name color %q", got, byName)
	}
	if got, want := ProcColor("cyan", name)("x"), "\x1b[36;1mx"; !strings.HasPrefix(got, want) {
		t.Errorf("configured color: got %q, want it to start with %q", got, want)
	}
}
