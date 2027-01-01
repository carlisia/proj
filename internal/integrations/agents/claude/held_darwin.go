package claude

import "golang.org/x/sys/unix"

// The states of a process that is stopped, and of one that has ended and waits for its parent
// to ask how.
const (
	processStopped = 4
	processEnded   = 5
)

// liveProcess returns the second in which a process began, the device of its terminal, which is
// not above zero when it has none, and whether it is stopped. alive is false when there is no
// such process, when it has ended, and when the system does not say.
func liveProcess(pid int) (began int64, terminal int32, stopped, alive bool) {
	if pid <= 0 {
		return 0, 0, false, false
	}
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(info.Proc.P_pid) != pid || info.Proc.P_stat == processEnded {
		return 0, 0, false, false
	}
	return info.Proc.P_starttime.Sec, info.Eproc.Tdev, info.Proc.P_stat == processStopped, true
}
