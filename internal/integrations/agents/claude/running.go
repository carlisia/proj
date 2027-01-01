package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// running is the file that Claude Code keeps for each of its processes, named after the process.
type running struct {
	PID     int    `json:"pid"`
	Session string `json:"sessionId"`
	Dir     string `json:"cwd"`

	// Began is when the process began, in the form of heldSince. A file of a Claude Code
	// that does not write it has none. It is of any type, so that another one is not an error.
	Began any `json:"procStart"`
}

// leftBehind reports whether the file is that of a process which ended without taking it away,
// and whose ID another process has by now: that one began at another time than the file says.
// Where either time is not known, it is not.
func (r running) leftBehind() bool {
	text, _ := r.Began.(string)
	wrote, err := time.Parse(heldSince, text)
	began, _, _, known := liveProcess(r.PID)
	return err == nil && known && wrote.Unix() != began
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
	if json.Unmarshal(record, &r) != nil || r.PID != pid || r.leftBehind() {
		return running{}
	}
	return r
}

// SessionOf returns the session that a running Claude Code holds, by its process ID. It is empty
// when that is not known.
func SessionOf(pid int) string { return runningAs(pid).Session }

// DirOf returns the folder that a running Claude Code is in, by its process ID, as SessionOf does.
func DirOf(pid int) string { return runningAs(pid).Dir }
