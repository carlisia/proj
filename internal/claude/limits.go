package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
)

// allModels names the limit of the week, which counts the use of every model.
const allModels = "All models"

const (
	fiveHours = 5 * time.Hour
	week      = 7 * 24 * time.Hour
)

// Limits is how much of the user's plan is used.
type Limits struct {
	Each []Limit
	At   time.Time // about when Claude Code learned of them

	// Looked is when Claude Code last looked at all limits. It is before At when Each comes
	// from the status line command, which gets no limit of a single model.
	Looked time.Time
}

// Limit is what is used of the plan's allowance for one window of time.
type Limit struct {
	Name   string
	Used   int // percent
	Resets time.Time
	Window time.Duration // up to Resets
}

// ReadLimits returns the limits of the plan, from what Claude Code keeps of its last look at
// them. While that is missing or old, the limits that the user's status line command saved
// are returned instead if they are newer. The result is zero when there are neither.
func ReadLimits(old time.Duration) Limits {
	kept := keptLimits()
	if len(kept.Each) > 0 && time.Since(kept.At) < old {
		return kept
	}
	if saved := savedLimits(); len(saved.Each) > 0 && saved.At.After(kept.At) {
		saved.Looked = kept.Looked
		return saved
	}
	return kept
}

// keptLimits reads the usage that Claude Code keeps in its own state file. The format is
// Claude Code's own and undocumented, so whatever is not as expected is left out.
func keptLimits() Limits {
	path, err := stateFile()
	if err != nil {
		return Limits{}
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return Limits{}
	}
	type window struct {
		Used   *float64  `json:"utilization"`
		Resets time.Time `json:"resets_at"`
	}
	var state struct {
		Usage struct {
			Fetched int64 `json:"fetchedAtMs"`
			Usage   struct {
				FiveHour *window `json:"five_hour"`
				SevenDay *window `json:"seven_day"`
				Limits   []struct {
					Group  string    `json:"group"`
					Used   *float64  `json:"percent"`
					Resets time.Time `json:"resets_at"`
					Scope  struct {
						Model struct {
							Name string `json:"display_name"`
						} `json:"model"`
					} `json:"scope"`
				} `json:"limits"`
			} `json:"utilization"`
		} `json:"cachedUsageUtilization"`
	}
	if json.Unmarshal(text, &state) != nil {
		return Limits{}
	}
	usage := state.Usage.Usage
	looked := time.UnixMilli(state.Usage.Fetched)
	limits := Limits{At: looked, Looked: looked}
	if w := usage.FiveHour; w != nil && w.Used != nil {
		limits.Each = append(limits.Each, Limit{Name: "5h", Used: percent(*w.Used), Resets: w.Resets, Window: fiveHours})
	}
	if w := usage.SevenDay; w != nil && w.Used != nil {
		limits.Each = append(limits.Each, Limit{Name: allModels, Used: percent(*w.Used), Resets: w.Resets, Window: week})
	}
	for _, l := range usage.Limits {
		if name := printable(l.Scope.Model.Name); name != "" && l.Group == "weekly" && l.Used != nil {
			limits.Each = append(limits.Each, Limit{Name: name, Used: percent(*l.Used), Resets: l.Resets, Window: week})
		}
	}
	return limits
}

// savedLimits reads state/rate-limits.json of Claude Code's folder. It holds the rate_limits
// that Claude Code gives a status line command, and its modification time says how old they
// are.
func savedLimits() Limits {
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
	limits := Limits{At: info.ModTime()}
	add := func(name string, w window, length time.Duration) {
		if w.Used != nil {
			limits.Each = append(limits.Each, Limit{Name: name, Used: percent(*w.Used), Resets: time.Unix(int64(w.Resets), 0), Window: length})
		}
	}
	add("5h", saved.FiveHour, fiveHours)
	add(allModels, saved.SevenDay, week)
	return limits
}

func percent(v float64) int { return int(min(100, max(0, v))) }

// refreshLimit is how long Claude Code may take to look at the limits.
const refreshLimit = 30 * time.Second

// RefreshLimits makes Claude Code look at the limits of the plan and keep them. That starts
// no conversation, so it uses none of the plan, and leaves no transcript.
//
// One process asks at a time. While another does, and where one has just done so, it returns
// at once: what that one learns is for all of them.
func RefreshLimits() error {
	// A lock that cannot be had for another reason is no reason to go without new limits.
	if turn, err := lock.Try("limits"); err == nil {
		if turn == nil {
			return nil
		}
		defer turn.Close()
		if time.Since(keptLimits().Looked) < refreshLimit {
			return nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), refreshLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", "-p", "/usage",
		"--no-session-persistence", "--strict-mcp-config", "--settings", `{"disableAllHooks":true}`)
	// Outside any project, no settings of one apply.
	cmd.Dir = os.TempDir()
	// Without these it does not take itself for the session of a pane, or for one inside
	// another session.
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "REX_") && !strings.HasPrefix(v, "CLAUDECODE=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("claude -p /usage: %w", err)
	}
	return nil
}
