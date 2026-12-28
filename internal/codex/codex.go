// Package codex tells how much is used of what Codex lets the user use.
package codex

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/usage"
)

// keepFor is how old limits may be that ReadLimits returns. Older ones say little about today,
// and why there are no newer ones says more.
const keepFor = 24 * time.Hour

// ReadLimits returns the limits that RefreshLimits kept last, or the reason why there are none
// of the last day.
func ReadLimits(time.Duration) usage.Limits {
	last := kept()
	if last.Known() && time.Since(last.At) < keepFor {
		last.Unknown = ""
		return last
	}
	return usage.Limits{Unknown: last.Unknown, Looked: last.Looked}
}

// askLimit is how long Codex may take to tell of the limits.
var askLimit = 30 * time.Second

// RefreshLimits asks Codex for the limits and keeps them. That starts no conversation, so it
// uses none of them. When Codex tells of none, the limits of before stay, with the reason.
//
// One process asks at a time. While another does, and where one has just done so, it returns
// at once: what that one learns is for all of them. One whose context ends keeps nothing, so
// that the next one asks at once.
func RefreshLimits(ctx context.Context) error {
	// A lock that cannot be had for another reason is no reason to go without new limits.
	if turn, err := lock.Try("codex limits"); err == nil {
		if turn == nil {
			return nil
		}
		defer turn.Close()
		if time.Since(kept().Looked) < askLimit {
			return nil
		}
	}
	limits, err := ask(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !limits.Known() {
		reason := limits.Unknown
		limits = kept()
		limits.Unknown = reason
	}
	limits.Looked = time.Now()
	failed := keep(limits)
	if failed != nil {
		unkept.Store(&limits)
	} else {
		unkept.Store(nil)
	}
	return errors.Join(err, failed)
}

// keptFile holds the limits that Codex told of last. Its Unknown is why the last question had
// no answer, also while there are limits of before.
func keptFile() (string, error) {
	cache, err := os.UserCacheDir()
	return filepath.Join(cache, "proj", "codex.json"), err
}

// unkept has what could not be written, as on a full disk, for this process alone.
var unkept atomic.Pointer[usage.Limits]

func kept() usage.Limits {
	if limits := unkept.Load(); limits != nil {
		return *limits
	}
	file, err := keptFile()
	if err != nil {
		return usage.Limits{}
	}
	text, err := os.ReadFile(file)
	if err != nil {
		return usage.Limits{}
	}
	return usage.Kept(text)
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

// message is a line that the app server of Codex writes: an answer, or something that it tells
// or asks by itself, which has a method.
type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// ask has Codex tell of the limits. With an error, the result is the reason for the user.
func ask(ctx context.Context) (usage.Limits, error) {
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "codex", "app-server")
	// Outside any project, no settings of one apply.
	cmd.Dir = os.TempDir()
	// What it started is in a process group with it, and ends with it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = usage.End(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return unknown("no answer", err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return unknown("no answer", err)
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return unknown("not installed", err)
		}
		return unknown("no answer", err)
	}
	// It ends by itself once its input does, and is given the rest of the time for that.
	defer func() { _ = cmd.Wait() }()
	defer func() { _ = in.Close() }()
	// A process that left the group can hold the output open after the end of Codex.
	defer context.AfterFunc(ctx, func() { _ = out.Close() })()

	lines := json.NewDecoder(io.LimitReader(out, 1<<20))
	call := func(id, request string) (message, error) {
		if _, err := io.WriteString(in, request); err != nil {
			return message{}, err
		}
		for {
			var m message
			if err := lines.Decode(&m); err != nil {
				return message{}, err
			}
			if m.Method == "" && string(m.ID) == id {
				return m, nil
			}
		}
	}
	answer, err := call("0", `{"id":0,"method":"initialize","params":{"clientInfo":{"name":"proj","version":"0"}}}`+"\n")
	if err == nil && answer.Error == nil {
		// The details of the credits that reset a limit would cost Codex one more request.
		answer, err = call("1", `{"method":"initialized"}`+"\n"+
			`{"id":1,"method":"account/rateLimits/read","params":{"excludeResetCreditDetails":true}}`+"\n")
	}
	var syntax *json.SyntaxError
	var kind *json.UnmarshalTypeError
	switch {
	case ctx.Err() != nil:
		return unknown("no answer", ctx.Err())
	case errors.As(err, &syntax), errors.As(err, &kind):
		return unknown("answer not understood", err)
	case err != nil:
		return unknown("no answer", err)
	case answer.Error != nil:
		return unknown(refusal(answer.Error.Message), errors.New(answer.Error.Message))
	}
	return parse(answer.Result)
}

func unknown(reason string, err error) (usage.Limits, error) {
	return usage.Limits{Unknown: reason}, fmt.Errorf("codex app-server: %s: %w", reason, err)
}

// refusal says in a few words what Codex answers in place of the limits.
func refusal(message string) string {
	switch {
	case strings.HasPrefix(message, "codex account authentication required"):
		return "signed out"
	case strings.HasPrefix(message, "chatgpt authentication required"):
		return "signed in without a ChatGPT plan"
	}
	return "Codex gave an error"
}

// bucket is what one group of models may use: up to two windows, and credits.
type bucket struct {
	ID        string  `json:"limitId"`
	Name      string  `json:"limitName"` // empty for the group of all models
	Primary   *window `json:"primary"`
	Secondary *window `json:"secondary"`
	Credits   struct {
		Has       bool   `json:"hasCredits"`
		Unlimited bool   `json:"unlimited"`
		Balance   string `json:"balance"`
	} `json:"credits"`
}

type window struct {
	Used    *float64 `json:"usedPercent"`
	Minutes int64    `json:"windowDurationMins"`
	Resets  int64    `json:"resetsAt"` // in Unix seconds; zero when it is not told
}

// parse reads the answer to account/rateLimits/read. The main group comes first, and then the
// others by their ID.
func parse(result []byte) (usage.Limits, error) {
	var answer struct {
		Main *bucket           `json:"rateLimits"`
		All  map[string]bucket `json:"rateLimitsByLimitId"` // the main one too
	}
	if err := json.Unmarshal(result, &answer); err != nil {
		return unknown("answer not understood", err)
	}
	if answer.Main == nil {
		return unknown("answer not understood", errors.New("no rateLimits"))
	}
	limits := usage.Limits{At: time.Now(), Balance: answer.Main.balance()}
	buckets := []bucket{*answer.Main}
	for _, id := range slices.Sorted(maps.Keys(answer.All)) {
		if id != cmp.Or(answer.Main.ID, "codex") {
			buckets = append(buckets, answer.All[id])
		}
	}
	for _, b := range buckets {
		for _, w := range []*window{b.Primary, b.Secondary} {
			if w == nil || w.Used == nil {
				continue
			}
			l := usage.Limit{Used: int(min(100, max(0, *w.Used))), Window: time.Duration(w.Minutes) * time.Minute}
			l.Name = nameOf(printable(b.Name), l.Window)
			// One past the year 5000 is no count of seconds, and JSON has no years over 9999.
			if w.Resets > 0 && w.Resets < 1e11 {
				l.Resets = time.Unix(w.Resets, 0)
			}
			limits.Each = append(limits.Each, l)
		}
	}
	if !limits.Known() {
		limits.Unknown = "Codex names no limit"
	}
	return limits, nil
}

// nameOf names a limit for the models that count toward it, which is all when models is empty.
// A window of up to a day has its length in the name, as Claude's has.
func nameOf(models string, window time.Duration) string {
	if window <= 0 || window > 24*time.Hour {
		return cmp.Or(models, "All models")
	}
	length := fmt.Sprintf("%dh", window/time.Hour)
	if window%time.Hour != 0 {
		length = fmt.Sprintf("%dm", window/time.Minute)
	}
	return strings.TrimSpace(models + " " + length)
}

// balance is what is left of the user's credits, in words. Codex counts them in a unit of its
// own, and tells of parts of one that say nothing to a person.
func (b bucket) balance() string {
	if b.Credits.Unlimited {
		return "unlimited credits"
	}
	left, err := strconv.ParseFloat(b.Credits.Balance, 64)
	if !b.Credits.Has || err != nil {
		return ""
	}
	return fmt.Sprintf("credits left: %d", int(left))
}

// printable drops what would move the cursor of a terminal or color it.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if strconv.IsPrint(r) {
			return r
		}
		return -1
	}, s)
}
