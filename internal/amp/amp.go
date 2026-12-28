// Package amp tells what is left of the user's credit with Amp.
package amp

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
	"syscall"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/usage"
)

// keepFor is how old a balance may be that ReadLimits returns. An older one says little about
// today, and why there is no newer one says more.
const keepFor = 24 * time.Hour

// ReadLimits returns the balance that RefreshLimits kept last, or the reason why there is none
// of the last day. Amp tells of no limit and of no reset.
func ReadLimits(time.Duration) usage.Limits {
	last := kept()
	if last.Known() && time.Since(last.At) < keepFor {
		last.Unknown = ""
		return last
	}
	return usage.Limits{Unknown: last.Unknown, Looked: last.Looked}
}

// askLimit is how long Amp may take to tell of the balance.
var askLimit = 30 * time.Second

// RefreshLimits asks Amp for the balance and keeps it. That starts no thread, so it uses none
// of it. When Amp does not tell, the balance of before stays, with the reason.
//
// One process asks at a time. While another does, and where one has just done so, it returns
// at once: what that one learns is for all of them.
func RefreshLimits() error {
	// A lock that cannot be had for another reason is no reason to go without a new balance.
	if turn, err := lock.Try("amp limits"); err == nil {
		if turn == nil {
			return nil
		}
		defer turn.Close()
		if time.Since(kept().Looked) < askLimit {
			return nil
		}
	}
	limits, err := ask()
	if err != nil {
		reason := limits.Unknown
		limits = kept()
		limits.Unknown = reason
	}
	limits.Looked = time.Now()
	return errors.Join(err, keep(limits))
}

// keptFile holds the balance that Amp told of last. Its Unknown is why the last question had no
// answer, also while there is a balance of before.
func keptFile() (string, error) {
	cache, err := os.UserCacheDir()
	return filepath.Join(cache, "proj", "amp.json"), err
}

func kept() usage.Limits {
	file, err := keptFile()
	if err != nil {
		return usage.Limits{}
	}
	text, err := os.ReadFile(file)
	if err != nil {
		return usage.Limits{}
	}
	var limits usage.Limits
	if json.Unmarshal(text, &limits) != nil {
		return usage.Limits{}
	}
	return limits
}

func keep(limits usage.Limits) error {
	file, err := keptFile()
	if err != nil {
		return err
	}
	text, err := json.Marshal(limits)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	// A board can read the file at any moment, so it is never there in part.
	if err := os.WriteFile(file+".tmp", text, 0o600); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}

// ask has Amp tell of the balance. With an error, the result is the reason for the user.
func ask() (usage.Limits, error) {
	ctx, cancel := context.WithTimeout(context.Background(), askLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "amp", "usage")
	// Outside any project, no settings of one apply.
	cmd.Dir = os.TempDir()
	// What it started is in a process group with it, and ends with it. One that left the group
	// can hold the output open for as long as WaitDelay.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	var failed *exec.ExitError
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return unknown("not installed", err)
	case ctx.Err() != nil:
		return unknown("no answer", ctx.Err())
	case errors.As(err, &failed):
		return unknown(refusal(string(failed.Stderr)), err)
	case err != nil:
		return unknown("no answer", err)
	}
	return parse(string(out))
}

func unknown(reason string, err error) (usage.Limits, error) {
	return usage.Limits{Unknown: reason}, fmt.Errorf("amp usage: %s: %w", reason, err)
}

// refusal says in a few words what Amp writes in place of the balance.
func refusal(message string) string {
	switch {
	case strings.Contains(message, "Invalid or missing API key"):
		return "signed out"
	case strings.Contains(message, "Cannot reach Amp servers"):
		return "Amp cannot be reached"
	}
	return "Amp gave an error"
}

// credits is the line of the balance. Amp has no other form of it than this text, made for a
// person, so a line of another form counts as not understood and not as a balance.
var credits = regexp.MustCompile(`(?m)^Individual credits: (-?\$[0-9][0-9,]*(?:\.[0-9]+)?) remaining\b`)

func parse(text string) (usage.Limits, error) {
	found := credits.FindStringSubmatch(text)
	if found == nil {
		return unknown("answer not understood", errors.New("no line of the individual credits"))
	}
	return usage.Limits{At: time.Now(), Balance: found[1] + " of credit left"}, nil
}
