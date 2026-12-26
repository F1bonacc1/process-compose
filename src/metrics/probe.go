// Package metrics collects the resource usage that a process consumes outside
// its own process tree, such as the containers started by `docker compose`.
package metrics

import (
	"errors"
	"fmt"

	"github.com/f1bonacc1/process-compose/src/health"
)

const (
	defaultPeriodSeconds  = 10
	defaultTimeoutSeconds = 5
)

// Mode is how the reported usage is combined with that of the process itself.
type Mode string

const (
	// ModeAdd is for a command that reports only what the process itself lacks.
	// It is the default.
	ModeAdd Mode = "add"
	// ModeReplace is for a command that measures the process itself as well.
	ModeReplace Mode = "replace"
)

// UsageProbe configures a user supplied command that reports resource usage.
type UsageProbe struct {
	Exec           *health.ExecProbe `yaml:"exec,omitempty" json:"exec,omitempty"`
	Mode           Mode              `yaml:"mode,omitempty" json:"mode,omitempty" jsonschema:"enum=add,enum=replace"`
	InitialDelay   int               `yaml:"initial_delay_seconds,omitempty" json:"initialDelay,omitempty"`
	PeriodSeconds  int               `yaml:"period_seconds,omitempty" json:"periodSeconds,omitempty"`
	TimeoutSeconds int               `yaml:"timeout_seconds,omitempty" json:"timeoutSeconds,omitempty"`
}

// Clone returns a deep copy, so that every replica can be rendered on its own.
func (p *UsageProbe) Clone() *UsageProbe {
	if p == nil {
		return nil
	}
	newProbe := *p
	if p.Exec != nil {
		exec := *p.Exec
		newProbe.Exec = &exec
	}
	return &newProbe
}

// Validate returns an error for a probe that can't work.
func (p *UsageProbe) Validate() error {
	if p.Exec == nil || p.Exec.Command == "" {
		return errors.New("metrics_probe requires exec.command")
	}
	switch p.Mode {
	case "", ModeAdd, ModeReplace:
		return nil
	default:
		return fmt.Errorf("invalid metrics_probe mode '%s', expected '%s' or '%s'", p.Mode, ModeAdd, ModeReplace)
	}
}

// ValidateAndSetDefaults replaces unset or out of range values.
func (p *UsageProbe) ValidateAndSetDefaults() {
	if p.Mode == "" {
		p.Mode = ModeAdd
	}
	if p.InitialDelay < 0 {
		p.InitialDelay = 0
	}
	if p.PeriodSeconds < 1 {
		p.PeriodSeconds = defaultPeriodSeconds
	}
	if p.TimeoutSeconds < 1 {
		p.TimeoutSeconds = defaultTimeoutSeconds
	}
}
