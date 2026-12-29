package worker

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// zombie is the state of a process that has ended and waits for its parent to ask how.
const zombie = 5

// process tells whether a process runs, and when it started, as a text that no other
// process with the same ID has. The text is empty when it cannot be known.
func process(pid int) (born string, runs bool) {
	if pid <= 0 || gone(pid) {
		return "", false
	}
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return "", true
	}
	if info.Proc.P_stat == zombie {
		return "", false
	}
	return fmt.Sprintf("%d.%06d", info.Proc.P_starttime.Sec, info.Proc.P_starttime.Usec), true
}
