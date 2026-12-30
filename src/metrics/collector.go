package metrics

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/rs/zerolog/log"
)

// Usage is what a metrics command prints to its standard output, as JSON.
// A field that is omitted contributes nothing.
type Usage struct {
	// Mem is the resident memory in bytes.
	Mem *int64 `json:"mem"`
	// CPU is in percent of a single core, so it may exceed 100.
	CPU *float64 `json:"cpu"`
}

func parseUsage(output []byte) (Usage, error) {
	var usage Usage
	if err := json.Unmarshal(bytes.TrimSpace(output), &usage); err != nil {
		return Usage{}, fmt.Errorf("invalid metrics output: %w", err)
	}
	if usage.Mem == nil && usage.CPU == nil {
		return Usage{}, errors.New(`invalid metrics output: neither "mem" nor "cpu" is set`)
	}
	if (usage.Mem != nil && *usage.Mem < 0) || (usage.CPU != nil && *usage.CPU < 0) {
		return Usage{}, errors.New("invalid metrics output: values must not be negative")
	}
	return usage, nil
}

// Collector runs the metrics command periodically in the background and keeps
// the latest result, so that reading the process state never waits for it.
type Collector struct {
	name        string
	probe       UsageProbe
	env         []string
	shellConfig command.ShellConfig

	mtx    sync.Mutex
	cancel context.CancelFunc
	latest Usage
}

// NewCollector returns a collector for the given probe. It does nothing until
// Start is called.
func NewCollector(name string, probe UsageProbe, env []string, shellConfig command.ShellConfig) (*Collector, error) {
	if err := probe.Validate(); err != nil {
		return nil, err
	}
	probe.ValidateAndSetDefaults()
	return &Collector{
		name:        name,
		probe:       probe,
		env:         env,
		shellConfig: shellConfig,
	}, nil
}

// Start begins collecting. A collector that is already running is restarted.
// extraEnv is what is known only once the process runs, such as its PID.
func (c *Collector) Start(extraEnv ...string) {
	c.mtx.Lock()
	defer c.mtx.Unlock()
	c.stopLocked()
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	go c.run(ctx, slices.Concat(c.env, extraEnv))
}

// Stop ends collecting, kills a command that is still running and discards the
// latest result.
func (c *Collector) Stop() {
	c.mtx.Lock()
	defer c.mtx.Unlock()
	c.stopLocked()
}

func (c *Collector) stopLocked() {
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	c.latest = Usage{}
}

// Apply combines the result of the last run with the usage of the process itself,
// where -1 stands for unknown. A value that the last run did not report, or
// all of them if it failed, is left as it is.
func (c *Collector) Apply(mem int64, cpu float64) (int64, float64) {
	reported := c.Latest()
	if reported.Mem != nil {
		mem = combine(c.probe.Mode, mem, *reported.Mem)
	}
	if reported.CPU != nil {
		cpu = combine(c.probe.Mode, cpu, *reported.CPU)
	}
	return mem, cpu
}

func combine[T int64 | float64](mode Mode, own, reported T) T {
	if mode == ModeReplace {
		return reported
	}
	return max(own, 0) + reported
}

// Latest returns the result of the last run. It is empty if that run failed.
func (c *Collector) Latest() Usage {
	c.mtx.Lock()
	defer c.mtx.Unlock()
	return c.latest
}

func (c *Collector) run(ctx context.Context, env []string) {
	timer := time.NewTimer(time.Duration(c.probe.InitialDelay) * time.Second)
	defer timer.Stop()
	failing := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}

		usage, err := c.collect(ctx, env)
		if !c.store(ctx, usage) {
			return
		}
		// Log only the first of consecutive failures, to not flood the log.
		if err != nil && !failing {
			log.Warn().Err(err).Str("process", c.name).Msg("Failed to collect metrics")
		}
		failing = err != nil
		timer.Reset(time.Duration(c.probe.PeriodSeconds) * time.Second)
	}
}

// store saves the result, unless the run it belongs to was stopped meanwhile.
func (c *Collector) store(ctx context.Context, usage Usage) bool {
	c.mtx.Lock()
	defer c.mtx.Unlock()
	if ctx.Err() != nil {
		return false
	}
	c.latest = usage
	return true
}

func (c *Collector) collect(ctx context.Context, env []string) (Usage, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(c.probe.TimeoutSeconds)*time.Second)
	defer cancel()

	cmd := command.BuildCommandShellArgContext(ctx, c.shellConfig, c.probe.Exec.Command)
	cmd.SetDir(c.probe.Exec.WorkingDir)
	cmd.SetEnv(env)
	cmd.KillTreeOnCancel()

	output, err := cmd.Output()
	if err != nil {
		return Usage{}, fmt.Errorf("metrics command failed: %w", err)
	}
	return parseUsage(output)
}
