package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/usage"
)

// allModels names the limit of the week, which counts the use of every model.
const allModels = "All models"

const (
	fiveHours = 5 * time.Hour
	week      = 7 * 24 * time.Hour
)

// Limits and Limit are those that the reader of every provider returns. At is about when
// Claude Code learned of the limits. Looked is before it when Each comes from the status line
// command, which gets no limit of a single model.
type (
	Limits = usage.Limits
	Limit  = usage.Limit
)

// ReadLimits returns the limits of the plan, from what Claude Code keeps of its last look at
// them. While that is missing or old, the limits that the user's status line command saved
// are returned instead if they are newer. When the last look failed, Unknown is why.
func ReadLimits(old time.Duration) Limits {
	limits := lastLimits(old)
	if last := kept(); last.Looked.After(limits.Looked) {
		limits.Looked, limits.Unknown = last.Looked, last.Unknown
	}
	return limits
}

// lastLimits returns those of Claude Code or of the status line command, or none.
func lastLimits(old time.Duration) Limits {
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
		Used   any `json:"utilization"`
		Resets any `json:"resets_at"`
	}
	var state struct {
		Usage struct {
			Fetched int64 `json:"fetchedAtMs"`
			Usage   struct {
				FiveHour window `json:"five_hour"`
				SevenDay window `json:"seven_day"`
				Limits   []struct {
					Group  string `json:"group"`
					Used   any    `json:"percent"`
					Resets any    `json:"resets_at"`
					Scope  struct {
						Model struct {
							Name string `json:"display_name"`
						} `json:"model"`
					} `json:"scope"`
				} `json:"limits"`
			} `json:"utilization"`
		} `json:"cachedUsageUtilization"`
	}
	// A field of another type is passed over, and the error tells of it once the rest is read.
	if err := json.Unmarshal(text, &state); err != nil && !errors.As(err, new(*json.UnmarshalTypeError)) {
		return Limits{}
	}
	usage := state.Usage.Usage
	looked := time.UnixMilli(state.Usage.Fetched)
	// Limits of no known age would pass for new ones. A time still to come is from before the
	// clock was set back.
	if state.Usage.Fetched <= 0 || looked.After(time.Now()) {
		return Limits{}
	}
	limits := Limits{At: looked, Looked: looked}
	add := func(name string, used, resets any, length time.Duration) {
		if share, ok := used.(float64); ok {
			text, _ := resets.(string)
			at, _ := time.Parse(time.RFC3339, text)
			limits.Each = append(limits.Each, Limit{Name: name, Used: percent(share), Resets: at, Window: length})
		}
	}
	add("5h", usage.FiveHour.Used, usage.FiveHour.Resets, fiveHours)
	add(allModels, usage.SevenDay.Used, usage.SevenDay.Resets, week)
	for _, l := range usage.Limits {
		if name := printable(l.Scope.Model.Name); name != "" && l.Group == "weekly" {
			add(name, l.Used, l.Resets, week)
		}
	}
	return limits
}

// savedLimits reads state/rate-limits.json of Claude Code's folder. It holds the rate_limits
// that Claude Code gives a status line command, and its modification time says how old they
// are.
func savedLimits() Limits {
	config, err := ConfigDir()
	if err != nil {
		return Limits{}
	}
	path := filepath.Join(config, "state", "rate-limits.json")
	info, err := os.Stat(path)
	// One from before the clock was set back does not tell how old they are.
	if err != nil || info.ModTime().After(time.Now()) {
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
var refreshLimit = 30 * time.Second

// RefreshLimits makes Claude Code look at the limits of the plan and keep them. That starts
// no conversation, so it uses none of the plan, and leaves no transcript. When Claude Code
// keeps no new ones, those of before stay, and the reason is kept.
//
// One process asks at a time. While another does, and where one has just done so, it returns
// at once: what that one learns is for all of them. One whose context ends asks Claude Code to
// end, so that a file that it is writing is not left in part, and keeps nothing.
func RefreshLimits(ctx context.Context) error {
	// A lock that cannot be had for another reason is no reason to go without new limits.
	if turn, err := lock.Try("limits"); err == nil {
		if turn == nil {
			return nil
		}
		defer turn.Close()
		if time.Since(ReadLimits(0).Looked) < refreshLimit {
			return nil
		}
	}
	reason, err := look(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var last Limits
	if reason != "" {
		last = Limits{Unknown: reason, Looked: time.Now()}
	}
	failed := keep(last)
	if failed != nil {
		unkept.Store(&last)
	} else {
		unkept.Store(nil)
	}
	return errors.Join(err, failed)
}

// keptFile holds why the last look failed, and when that was. It holds no limits, since Claude
// Code keeps those, and is zero after a look that succeeded.
func keptFile() (string, error) {
	cache, err := os.UserCacheDir()
	return filepath.Join(cache, "proj", "claude.json"), err
}

// unkept has what could not be written, as on a full disk, for this process alone.
var unkept atomic.Pointer[Limits]

func kept() Limits {
	if last := unkept.Load(); last != nil {
		return *last
	}
	file, err := keptFile()
	if err != nil {
		return Limits{}
	}
	text, err := os.ReadFile(file)
	if err != nil {
		return Limits{}
	}
	return usage.Kept(text)
}

func keep(last Limits) error {
	file, err := keptFile()
	if err != nil {
		return err
	}
	return usage.Keep(file, last)
}

// signedOut finds what `claude -p` is documented to print when it has no sign-in, or one that
// has ended.
var signedOut = regexp.MustCompile(`Not logged in|OAuth session expired|login reached its time limit`)

// look has Claude Code look at the limits. When it keeps no new ones, the result is the reason
// for the user.
func look(ctx context.Context) (reason string, err error) {
	before := keptLimits().Looked
	ctx, cancel := context.WithTimeout(ctx, refreshLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", "-p", "/usage",
		"--no-session-persistence", "--strict-mcp-config", "--settings", `{"disableAllHooks":true}`)
	// Outside any project, no settings of one apply.
	cmd.Dir = os.TempDir()
	// What it started is in a process group with it, and ends with it. The session of its own has
	// no terminal: in a group alone, it would be stopped at the first use of the board's. One that
	// left the group can hold the output open for as long as WaitDelay.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = usage.End(cmd)
	cmd.WaitDelay = time.Second
	var out usage.Head
	cmd.Stdout, cmd.Stderr = &out, &out
	// Without these it does not take itself for the session of a pane, or for one inside
	// another session.
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "REX_") && !strings.HasPrefix(v, "CLAUDECODE=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	if err = cmd.Run(); errors.Is(err, exec.ErrWaitDelay) {
		err = nil // it ended well, and left a process
	}
	switch {
	case errors.Is(err, exec.ErrNotFound):
		reason = "not installed"
	case ctx.Err() != nil:
		reason, err = "no answer", ctx.Err()
	case err == nil && keptLimits().Looked.After(before):
		return "", nil
	case signedOut.Match(out):
		reason = "signed out"
	case err == nil:
		return "Claude Code gave no new limits", nil
	case errors.As(err, new(*exec.ExitError)):
		reason = "Claude Code gave an error"
	default:
		reason = "no answer"
	}
	if err != nil {
		err = fmt.Errorf("claude -p /usage: %s: %w", reason, err)
	}
	return reason, err
}
