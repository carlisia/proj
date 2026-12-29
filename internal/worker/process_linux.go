package worker

import (
	"os"
	"strconv"
	"strings"
)

// process tells whether a process runs, and when it started, as a text that no other
// process with the same ID has. The text is empty when it cannot be known.
func process(pid int) (born string, runs bool) {
	if pid <= 0 || gone(pid) {
		return "", false
	}
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return "", true
	}
	return started(string(stat))
}

// started reads a line of /proc/PID/stat: whether the process runs, and when it started, in
// ticks of the clock since the computer did.
func started(stat string) (born string, runs bool) {
	// The name of the program is in brackets and can itself hold brackets and spaces. The
	// state follows it, and the time of the start is the 20th field from there.
	at := strings.LastIndex(stat, ") ")
	if at < 0 {
		return "", true
	}
	fields := strings.Fields(stat[at+2:])
	if len(fields) < 20 {
		return "", true
	}
	// Z has ended and waits for its parent to ask how, and X is about to be gone.
	if fields[0] == "Z" || fields[0] == "X" {
		return "", false
	}
	return fields[19], true
}
