package types

import (
	"fmt"
	"time"
)

// DefaultStartupTimeout is how long a process of a namespace with
// max_concurrent_startups counts as starting when it never becomes ready.
const DefaultStartupTimeout = 60 * time.Second

// NamespacesConfig holds per-namespace settings, keyed by namespace name.
type NamespacesConfig map[string]NamespaceConfig

// NamespaceConfig holds the settings that apply to every process in one
// namespace.
//
// Durations are strings rather than time.Duration for the same reasons as
// WatchConfig.Debounce.
type NamespaceConfig struct {
	// MaxConcurrentStartups caps how many processes of the namespace can be
	// starting at the same time. A process is starting from its launch until
	// it becomes ready, exits, or StartupTimeout passes. 0 means no limit.
	MaxConcurrentStartups int `yaml:"max_concurrent_startups,omitempty" json:"max_concurrent_startups,omitempty"`

	// StartupTimeout bounds how long a process counts as starting, e.g. "90s".
	// The process keeps running once it passes. Defaults to 60s.
	StartupTimeout string `yaml:"startup_timeout,omitempty" json:"startup_timeout,omitempty"`

	// StartupDelay is how long a process with no readiness signal (neither a
	// readiness_probe nor a ready_log_line) counts as starting, e.g. "5s".
	// Defaults to 0.
	StartupDelay string `yaml:"startup_delay,omitempty" json:"startup_delay,omitempty"`
}

// LimitsStartups reports whether the namespace caps its concurrent startups.
func (c NamespaceConfig) LimitsStartups() bool {
	return c.MaxConcurrentStartups > 0
}

// GetStartupTimeout parses StartupTimeout, defaulting to DefaultStartupTimeout.
func (c NamespaceConfig) GetStartupTimeout() (time.Duration, error) {
	if c.StartupTimeout == "" {
		return DefaultStartupTimeout, nil
	}
	d, err := time.ParseDuration(c.StartupTimeout)
	if err != nil {
		return 0, err
	}
	if d <= 0 {
		return 0, fmt.Errorf("must be positive, got %s", c.StartupTimeout)
	}
	return d, nil
}

// GetStartupDelay parses StartupDelay, defaulting to 0.
func (c NamespaceConfig) GetStartupDelay() (time.Duration, error) {
	if c.StartupDelay == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(c.StartupDelay)
	if err != nil {
		return 0, err
	}
	if d < 0 {
		return 0, fmt.Errorf("must not be negative, got %s", c.StartupDelay)
	}
	return d, nil
}

// Validate reports the first malformed setting.
func (c NamespaceConfig) Validate() error {
	if c.MaxConcurrentStartups < 0 {
		return fmt.Errorf("max_concurrent_startups must not be negative, got %d", c.MaxConcurrentStartups)
	}
	if _, err := c.GetStartupTimeout(); err != nil {
		return fmt.Errorf("invalid startup_timeout %q: %w", c.StartupTimeout, err)
	}
	if _, err := c.GetStartupDelay(); err != nil {
		return fmt.Errorf("invalid startup_delay %q: %w", c.StartupDelay, err)
	}
	return nil
}

// StartupLimited returns the namespaces of ns that cap their concurrent
// startups, in the order ns lists them. A process without a namespace belongs
// to DefaultNamespace.
func (n NamespacesConfig) StartupLimited(ns Namespaces) []string {
	var limited []string
	for _, name := range ns.Normalized() {
		if cfg, ok := n[name]; ok && cfg.LimitsStartups() {
			limited = append(limited, name)
		}
	}
	return limited
}
