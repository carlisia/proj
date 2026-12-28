package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
)

// SessionOf returns the session that a running Claude Code holds, by its process ID. Claude
// Code keeps a file for each of its processes, named after the process and naming the
// session. The result is empty when there is no such file, or when it is of another process.
func SessionOf(pid int) string {
	config, err := ConfigDir()
	if err != nil || pid <= 0 {
		return ""
	}
	record, err := os.ReadFile(filepath.Join(config, "sessions", strconv.Itoa(pid)+".json"))
	if err != nil {
		return ""
	}
	var running struct {
		PID     int    `json:"pid"`
		Session string `json:"sessionId"`
	}
	if json.Unmarshal(record, &running) != nil || running.PID != pid {
		return ""
	}
	return running.Session
}
