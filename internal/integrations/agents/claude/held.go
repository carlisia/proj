package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Holder is a process of Claude Code that is alive and has a session open, by the record that
// Claude Code keeps of each of its processes.
type Holder struct {
	PID      int
	Dir      string // the folder that it runs in
	Stopped  bool   // whether it is stopped, as after ctrl+z
	terminal int32  // the device of its terminal, as liveProcess returns it
}

// heldSince is how a record writes when its process began, as `ps -o lstart=` says it in UTC.
const heldSince = "Mon Jan _2 15:04:05 2006"

// HolderOf returns the process that has a session open, and false when no record names one
// that is alive. A record counts only when the process with its ID began at the second that the
// record says. So the record of a process that ended without taking it away holds nothing, also
// when another program has its ID by now, and neither does a record that cannot be read or does
// not say when its process began.
func HolderOf(session string) (Holder, bool) {
	config, err := ConfigDir()
	if err != nil || session == "" {
		return Holder{}, false
	}
	files, _ := os.ReadDir(filepath.Join(config, "sessions"))
	for _, file := range files {
		var record struct {
			PID     int    `json:"pid"`
			Session string `json:"sessionId"`
			Dir     string `json:"cwd"`
			Began   string `json:"procStart"`
		}
		text, err := os.ReadFile(filepath.Join(config, "sessions", file.Name()))
		if err != nil || json.Unmarshal(text, &record) != nil || record.Session != session || file.Name() != strconv.Itoa(record.PID)+".json" {
			continue
		}
		said, err := time.Parse(heldSince, record.Began)
		began, terminal, stopped, alive := liveProcess(record.PID)
		if err == nil && alive && began == said.Unix() {
			return Holder{PID: record.PID, Dir: record.Dir, Stopped: stopped, terminal: terminal}, true
		}
	}
	return Holder{}, false
}

// SharesTerminal reports whether another process has the terminal of the holder, as two programs
// do that were started in one pane.
func (h Holder) SharesTerminal(pid int) bool {
	_, terminal, _, alive := liveProcess(pid)
	return alive && h.terminal > 0 && terminal == h.terminal
}

// HasTerminal reports whether the holder runs in a terminal. One that an editor or an app started
// has none.
func (h Holder) HasTerminal() bool { return h.terminal > 0 }
