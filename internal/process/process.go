// Package process has how a command that rex-proj starts ends.
package process

import (
	"os/exec"
	"syscall"
	"time"
)

// EndsWhole puts a command in a process group of its own, which ends as a whole with the
// command's context: what the command started can outlive it and hold its output open.
func EndsWhole(cmd *exec.Cmd) {
	cmd.SysProcAttr = ownGroup()
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
}

// EndsAsked is EndsWhole for a command that writes files of its own. Its group is asked to end
// before it is killed, so that a file is not left in part. It has no terminal: it could write over
// the board there, and would be stopped where it asks something, such as for a password.
func EndsAsked(cmd *exec.Cmd) {
	EndsWhole(cmd)
	cmd.SysProcAttr = ownSession()
	kill := cmd.Cancel
	cmd.Cancel = func() error {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		time.Sleep(200 * time.Millisecond)
		return kill()
	}
}
