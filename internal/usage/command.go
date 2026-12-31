package usage

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/process"
)

// Command is the reader of a provider whose own command reports what is used. Its fields are what
// differs from one provider to the next.
//
// The command is looked for on the PATH, and runs outside any project, so that no settings of one
// apply. It has askLimit to answer, 1 MiB for the answer, and ends with all that it started. It has
// the board's environment, less what Rex sets there for the pane of the board.
type Command struct {
	// Name is the provider's, such as "Codex". Its command has that name in lower case, and so has
	// the file with what it reported last.
	Name string

	// Args are its arguments. In place of Folder it gets the path of a new folder.
	Args []string

	// Refusals are what the provider is known to say in place of its limits. For anything else that
	// it refuses with, the user reads that it gave an error.
	Refusals []Refusal

	// Parse reads the limits from an answer. The time and what no terminal can show are seen to
	// after it. An error means that the answer has another form, unless it is a Refused.
	Parse func(answer []byte) (Limits, error)

	// Talk gets the answer from a command that is asked on its input, which ends once Talk returns.
	// The command then has the rest of its time to end by itself, unless it Stays. An error is a
	// Refused, ErrForm or one of encoding/json for an answer of another form, and else means that
	// there was no answer.
	//
	// Without Talk the answer is what the command prints, and one that exits with an error has
	// refused with what it wrote to its standard error.
	Talk func(in io.Writer, out io.Reader) ([]byte, error)

	// Stays is for a command that is not known to end once its input does. It is ended after Talk.
	Stays bool

	named sync.Once
	store Store
}

// Folder stands in Args for an empty folder, for what the command writes at each run and nobody reads.
// It is there for that run alone.
const Folder = "{folder}"

// Refusal is a text that a provider says somewhere in what it refuses with, and what that means in
// a few words for the user.
type Refusal struct{ Says, Means string }

// Refused is the error for a provider that answers with something else than its limits: what it says.
type Refused string

// Error leaves out what the provider says, which can name the user's account.
func (Refused) Error() string { return "it refused" }

// ErrForm is the error for an answer of another form than the one that is known.
var ErrForm = errors.New("the answer has another form")

// askLimit is how long a provider may take to answer.
var askLimit = 30 * time.Second

// keepFor is how old limits may be that Read returns. Older ones say little about today, and why
// there are no newer ones says more.
const keepFor = 24 * time.Hour

// kept is where the last answer is.
func (c *Command) kept() *Store {
	c.named.Do(func() { c.store.Name = c.command() })
	return &c.store
}

func (c *Command) command() string { return strings.ToLower(c.Name) }

// Read returns the limits of the last day that Refresh kept, and the reason when the provider has
// given none since. Limits have the same age for every reader here, so it needs none.
func (c *Command) Read(time.Duration) Limits {
	last := c.kept().Last()
	if last.Known() && time.Since(last.At) < keepFor {
		return last
	}
	return Limits{Unknown: last.Unknown, Looked: last.Looked}
}

// Refresh asks the provider for its limits and keeps them. When it gives none, those of before stay,
// with the reason, or as they are when they cannot be read.
//
// One process asks at a time. While another does, and where one has just done so, it returns
// at once: what that one learns is for all of them. One whose context ends keeps nothing, so
// that the next one asks at once.
func (c *Command) Refresh(ctx context.Context) error {
	store := c.kept()
	// A lock that cannot be had for another reason is no reason to go without new limits.
	if turn, err := lock.Try(store.Name + " limits"); err == nil {
		if turn == nil {
			return nil
		}
		defer turn.Close()
		if time.Since(store.Last().Looked) < askLimit {
			return nil
		}
	}
	limits, err := c.ask(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !limits.Known() {
		reason := limits.Unknown
		var unread error
		if limits, unread = store.last(); unread != nil {
			return errors.Join(err, unread) // those of before stay, though not seen at this look
		}
		limits.Unknown = reason
	}
	limits.Looked = time.Now()
	return errors.Join(err, store.Keep(limits))
}

// ask gets the limits from the provider. When there are none, Unknown is the reason for the user,
// also without an error.
func (c *Command) ask(ctx context.Context) (Limits, error) {
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()
	args := slices.Clone(c.Args)
	var err error
	if i := slices.Index(args, Folder); i >= 0 {
		args[i], err = os.MkdirTemp("", "proj-")
		defer func() { _ = os.RemoveAll(args[i]) }()
	}
	var answer []byte
	if err == nil {
		cmd := exec.CommandContext(ctx, c.command(), args...)
		cmd.Dir = os.TempDir()
		// Without Rex's names for the board's pane it does not take itself for the program there.
		cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "REX_") })
		process.EndsAsked(cmd)
		if c.Talk != nil {
			answer, err = c.talk(ctx, cmd)
		} else {
			answer, err = c.run(ctx, cmd)
		}
	}
	var limits Limits
	if err == nil {
		limits, err = c.Parse(answer)
		if _, refused := errors.AsType[Refused](err); err != nil && !refused {
			err = fmt.Errorf("%w: %w", ErrForm, err)
		}
	}
	if err != nil {
		reason := c.reason(err)
		return Limits{Unknown: reason}, fmt.Errorf("%s: %s: %w", c.command(), reason, err)
	}
	limits.At = time.Now()
	limits.Balance = printable(limits.Balance)
	for i := range limits.Each {
		limits.Each[i].Name = cmp.Or(strings.TrimSpace(printable(limits.Each[i].Name)), AllModels)
	}
	if !limits.Known() {
		limits.Unknown = c.Name + " names no limit"
	}
	return limits, nil
}

// run returns what the command prints. A process that it leaves behind can hold its output open for
// as long as WaitDelay, and takes nothing from the answer.
func (c *Command) run(ctx context.Context, cmd *exec.Cmd) ([]byte, error) {
	var out, errs Head
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	_, failed := errors.AsType[*exec.ExitError](err)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case failed:
		return nil, Refused(errs)
	case err != nil && !errors.Is(err, exec.ErrWaitDelay):
		return nil, err
	}
	return out, nil
}

// talk returns what Talk gets from the command.
func (c *Command) talk(ctx context.Context, cmd *exec.Cmd) ([]byte, error) {
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() { _ = cmd.Wait() }()
	if c.Stays {
		defer func() { _ = cmd.Cancel() }()
	}
	defer func() { _ = in.Close() }()
	// A process that left the group can hold the output open after the end of the command.
	defer context.AfterFunc(ctx, func() { _ = out.Close() })()
	answer, err := c.Talk(in, io.LimitReader(out, 1<<20))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return answer, err
}

// reason says in a few words why there are no limits.
func (c *Command) reason(err error) string {
	if said, ok := errors.AsType[Refused](err); ok {
		for _, r := range c.Refusals {
			if strings.Contains(string(said), r.Says) {
				return r.Means
			}
		}
		return c.Name + " gave an error"
	}
	_, syntax := errors.AsType[*json.SyntaxError](err)
	_, kind := errors.AsType[*json.UnmarshalTypeError](err)
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return "not installed"
	case syntax, kind, errors.Is(err, ErrForm):
		return "answer not understood"
	}
	return "no answer"
}

// Answer returns the result of the JSON-RPC request with this ID, for a Talk. next reads one message
// into a value. What the command says or asks by itself has a method, and is passed over.
func Answer(next func(message any) error, id string) ([]byte, error) {
	for {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := next(&m); err != nil {
			return nil, err
		}
		switch {
		case m.Method != "" || string(m.ID) != id:
		case m.Error != nil:
			return nil, Refused(m.Error.Message)
		default:
			return m.Result, nil
		}
	}
}

// Percent returns a share as Limit.Used has it.
func Percent(share float64) int { return int(min(100, max(0, share))) }

// printable drops what would move the cursor of a terminal, color it or reorder its text.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if strconv.IsPrint(r) {
			return r
		}
		return -1
	}, s)
}
