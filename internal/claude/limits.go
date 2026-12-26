package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Limits is how much the user's plan still allows, as Claude Code last told its status line.
type Limits struct {
	FiveHour, Week *Limit    // nil when unknown
	At             time.Time // about when Claude Code learned of them
}

// Limit is what is left of the plan's allowance for one window of time.
type Limit struct {
	Left   int // percent, rounded down
	Resets time.Time
}

// ReadLimits returns the limits that the user's status line command saved, in
// state/rate-limits.json of Claude Code's folder. The file holds the rate_limits that Claude
// Code gives that command, and its modification time says how old they are. The result is
// zero when there is no such file, or it cannot be read.
func ReadLimits() Limits {
	config, err := configDir()
	if err != nil {
		return Limits{}
	}
	path := filepath.Join(config, "state", "rate-limits.json")
	info, err := os.Stat(path)
	if err != nil {
		return Limits{}
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return Limits{}
	}
	type window struct {
		Used   *float64 `json:"used_percentage"`
		Resets float64  `json:"resets_at"` // in Unix seconds
	}
	var saved struct {
		FiveHour window `json:"five_hour"`
		SevenDay window `json:"seven_day"`
	}
	if json.Unmarshal(text, &saved) != nil {
		return Limits{}
	}
	limit := func(w window) *Limit {
		if w.Used == nil {
			return nil
		}
		return &Limit{Left: int(min(100, max(0, 100-*w.Used))), Resets: time.Unix(int64(w.Resets), 0)}
	}
	return Limits{FiveHour: limit(saved.FiveHour), Week: limit(saved.SevenDay), At: info.ModTime()}
}
