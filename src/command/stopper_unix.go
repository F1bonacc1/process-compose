//go:build !windows

package command

import (
	"errors"
	"os"
	"syscall"

	"github.com/rs/zerolog/log"
	puproc "github.com/shirou/gopsutil/v4/process"
)

const (
	min_sig = 1
	max_sig = 31
)

func (c *CmdWrapper) Stop(sig int, parentOnly bool) error {
	if c.cmd == nil {
		return nil
	}
	if sig < min_sig || sig > max_sig {
		sig = int(syscall.SIGTERM)
	}

	log.
		Debug().
		Int("pid", c.Pid()).
		Int("signal", sig).
		Bool("parentOnly", parentOnly).
		Msg("Stop Unix process.")

	if parentOnly {
		return c.cmd.Process.Signal(syscall.Signal(sig))
	}

	pgid, err := syscall.Getpgid(c.Pid())
	if err != nil {
		return err
	}
	if pgid == syscall.Getpgrp() {
		return c.stopInOwnGroup(syscall.Signal(sig))
	}
	return syscall.Kill(-pgid, syscall.Signal(sig))
}

// stopInOwnGroup signals the command and its descendants one by one. A command
// with attached IO stays in the process group of process-compose, so that it can
// read from the terminal, e.g. for a sudo password. Signaling that group would
// also hit process-compose and whatever started it.
//
// Descendants that moved to another process group are left alone, as they are
// when a whole group is signaled.
func (c *CmdWrapper) stopInOwnGroup(sig syscall.Signal) error {
	// Collected before the command is signaled: once it exits, its children are
	// no longer linked to it.
	descendants := descendantPids(c.Pid())

	err := c.cmd.Process.Signal(sig)
	if errors.Is(err, os.ErrProcessDone) {
		// Same as signaling a process group that is gone.
		err = syscall.ESRCH
	}
	for _, pid := range descendants {
		if pgid, pgidErr := syscall.Getpgid(pid); pgidErr != nil || pgid != syscall.Getpgrp() {
			continue
		}
		// Not an error of the stop: the descendant may be gone already, or run
		// as root under sudo, which forwards the signal to it.
		if killErr := syscall.Kill(pid, sig); killErr != nil {
			log.Debug().Err(killErr).Int("pid", pid).Msg("Failed to signal a descendant process")
		}
	}
	return err
}

// descendantPids returns the PIDs of all the processes started by pid, directly
// or not.
func descendantPids(pid int) []int {
	procs, err := puproc.Processes()
	if err != nil {
		log.Error().Err(err).Int("pid", pid).Msg("Failed to list the descendant processes")
		return nil
	}
	children := make(map[int][]int)
	for _, proc := range procs {
		if ppid, err := proc.Ppid(); err == nil {
			children[int(ppid)] = append(children[int(ppid)], int(proc.Pid))
		}
	}
	descendants := children[pid]
	for i := 0; i < len(descendants); i++ {
		descendants = append(descendants, children[descendants[i]]...)
	}
	return descendants
}

func (c *CmdWrapper) SetCmdArgs() {
	c.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
