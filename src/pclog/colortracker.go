package pclog

import (
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"
	"sync"

	"github.com/fatih/color"
)

type ColorTracker struct {
	clrMtx    sync.Mutex
	colors    map[string]func(a ...any) string
	maxColors int
}

func NewColorTracker() *ColorTracker {
	return &ColorTracker{
		colors:    map[string]func(a ...any) string{},
		maxColors: int(color.FgHiWhite) - int(color.FgHiBlack),
	}
}

// GetColor returns the color for the given name.
func (c *ColorTracker) GetColor(name string) func(a ...any) string {
	c.clrMtx.Lock()
	defer c.clrMtx.Unlock()
	if fn, ok := c.colors[name]; ok {
		return fn
	}
	fn := color.New(color.FgHiBlack+color.Attribute(stringToInt(name)%c.maxColors), color.Bold).SprintFunc()
	c.colors[name] = fn
	return fn
}

// Name2Color returns the color for the given name.
func Name2Color(name string) func(a ...any) string {
	maxColors := int(color.FgHiWhite) - int(color.FgHiBlack)
	return color.New(color.FgHiBlack+color.Attribute(stringToInt(name)%maxColors), color.Bold).SprintFunc()
}

var namedColors = map[string]color.Attribute{
	"black":          color.FgBlack,
	"red":            color.FgRed,
	"green":          color.FgGreen,
	"yellow":         color.FgYellow,
	"blue":           color.FgBlue,
	"magenta":        color.FgMagenta,
	"cyan":           color.FgCyan,
	"white":          color.FgWhite,
	"bright-black":   color.FgHiBlack,
	"bright-red":     color.FgHiRed,
	"bright-green":   color.FgHiGreen,
	"bright-yellow":  color.FgHiYellow,
	"bright-blue":    color.FgHiBlue,
	"bright-magenta": color.FgHiMagenta,
	"bright-cyan":    color.FgHiCyan,
	"bright-white":   color.FgHiWhite,
}

// ParseColor parses a process color spec: a color name ("cyan",
// "bright-cyan"), a 256-color palette index ("75") or a hex RGB value
// ("#5fafff"). The returned color is bold, matching the default name colors.
func ParseColor(spec string) (*color.Color, error) {
	s := strings.ToLower(strings.TrimSpace(spec))
	if s == "" {
		return nil, fmt.Errorf("empty color")
	}
	if attr, ok := namedColors[s]; ok {
		return color.New(attr, color.Bold), nil
	}
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		rgb, err := strconv.ParseUint(hex, 16, 32)
		if len(hex) != 6 || err != nil {
			return nil, fmt.Errorf("invalid hex color %q: expected #rrggbb", spec)
		}
		return color.New(color.Bold).AddRGB(int(rgb>>16&0xff), int(rgb>>8&0xff), int(rgb&0xff)), nil
	}
	if idx, err := strconv.Atoi(s); err == nil {
		if idx < 0 || idx > 255 {
			return nil, fmt.Errorf("invalid color index %d: expected 0-255", idx)
		}
		// 38;5;n selects the foreground from the 256-color palette.
		return color.New(38, 5, color.Attribute(idx), color.Bold), nil
	}
	return nil, fmt.Errorf("invalid color %q: expected a color name, a 0-255 index or #rrggbb", spec)
}

// ProcColor returns the color for a process name prefix: the configured spec
// when it is valid, otherwise the color derived from the process name.
func ProcColor(spec, name string) func(a ...any) string {
	if spec != "" {
		if c, err := ParseColor(spec); err == nil {
			return c.SprintFunc()
		}
	}
	return Name2Color(name)
}

func stringToInt(s string) int {
	// Create a hash of the string using FNV-1a algorithm
	hash := fnv.New32a()
	hash.Write([]byte(s))

	// Convert the hash to an integer
	return int(hash.Sum32())
}
