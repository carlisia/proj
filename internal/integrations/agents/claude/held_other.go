//go:build !darwin

package claude

// liveProcess is for macOS, where proj runs. Elsewhere no process is known to be alive, so no
// session has a holder.
func liveProcess(int) (began int64, terminal int32, stopped, alive bool) { return 0, 0, false, false }
