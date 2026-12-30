package command

import (
	"syscall"
	"time"
)

const cancelWaitDelay = time.Second

// KillTreeOnCancel makes the cancellation of the command's context kill the
// processes it started as well, and not only the shell. It must be called before
// the command is started, on a command built with a context.
func (c *CmdWrapper) KillTreeOnCancel() {
	c.SetCmdArgs()
	c.cmd.Cancel = func() error {
		return c.Stop(int(syscall.SIGKILL), false)
	}
	// Don't wait forever for a descendant that escaped and holds a pipe open.
	c.cmd.WaitDelay = cancelWaitDelay
}
