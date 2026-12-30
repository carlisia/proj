// Package amp reads what is left of the user's credit with Amp.
package amp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/carlisia/rex-proj/internal/usage"
)

// store has the balance that Amp reported last.
var store = usage.Store{Name: "amp"}

// ReadLimits returns the balance of the last day that RefreshLimits kept, and the reason when
// Amp has given none since. Amp reports no limit and no reset.
func ReadLimits(time.Duration) usage.Limits { return store.Recent() }

// askLimit is how long Amp may take to report the balance.
var askLimit = 30 * time.Second

// RefreshLimits asks Amp for the balance and keeps it, see usage.Store.Refresh. That starts no
// thread, so it uses none of it.
func RefreshLimits(ctx context.Context) error { return store.Refresh(ctx, askLimit, ask) }

// ask gets the balance from Amp. With an error, the result is the reason for the user.
func ask(ctx context.Context) (usage.Limits, error) {
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "amp", "usage")
	// Outside any project, no settings of one apply.
	cmd.Dir = os.TempDir()
	// What it started is in a process group with it, and ends with it. One that left the group
	// can hold the output open for as long as WaitDelay.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = usage.End(cmd)
	cmd.WaitDelay = time.Second
	var out, errs usage.Head
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	var failed *exec.ExitError
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return unknown("not installed", err)
	case ctx.Err() != nil:
		return unknown("no answer", ctx.Err())
	case errors.As(err, &failed):
		return unknown(refusal(string(errs)), err)
	case err != nil && !errors.Is(err, exec.ErrWaitDelay): // that one ended well, and left a process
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
