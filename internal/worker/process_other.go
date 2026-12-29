//go:build !darwin && !linux

package worker

// process tells whether a process runs. When it started cannot be known here.
func process(pid int) (born string, runs bool) { return "", pid > 0 && !gone(pid) }
