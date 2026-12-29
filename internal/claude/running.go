package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
)

// running is the file that Claude Code keeps for each of its processes, named after the process.
type running struct {
	PID     int    `json:"pid"`
	Session string `json:"sessionId"`
	Dir     string `json:"cwd"`
}

// runningAs returns what Claude Code keeps for a process, by its ID. It is zero when there is no
// such file, or when it is of another process.
func runningAs(pid int) running {
	config, err := ConfigDir()
	if err != nil || pid <= 0 {
		return running{}
	}
	record, err := os.ReadFile(filepath.Join(config, "sessions", strconv.Itoa(pid)+".json"))
	if err != nil {
		return running{}
	}
	var r running
	if json.Unmarshal(record, &r) != nil || r.PID != pid {
		return running{}
	}
	return r
}

// SessionOf returns the session that a running Claude Code holds, by its process ID. It is empty
// when that is not known.
func SessionOf(pid int) string { return runningAs(pid).Session }

// DirOf returns the folder that a running Claude Code is in, by its process ID, as SessionOf does.
func DirOf(pid int) string { return runningAs(pid).Dir }
