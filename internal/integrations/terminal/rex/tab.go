package rex

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	// ErrMoved is the error of Focus, CloseTab, Prompt and Type for a pane that is in another Rex
	// session by now, and of CloseTab for one that is in another tab of the same one.
	ErrMoved = errors.New("it is in another tab now")

	// ErrJoined is the error of CloseTab for a tab that has got another pane since the look.
	ErrJoined = errors.New("its tab has another pane now")
)

// CloseTab closes the tab of a pane that a look found, or only the pane where the look found other
// panes in Beside, which then stay. It returns once the programs that it closed have ended: Rex
// hangs up on each, and ends one that goes on. It closes nothing when that is no longer the tab
// that the look found: with the pane in it, and, for a tab that closes whole, with no other pane.
// Nor does it when another program has the keys in the pane, as an editor does while the program is
// stopped.
func CloseTab(p Pane) error {
	return leftTab(p, talkingTo(p.RexSession, func(t *talk) error {
		// Rex answers for another session only once the talk is attached to it.
		var attached struct {
			View view `json:"view"`
		}
		if err := t.call("session.attach", in(p.RexSession, map[string]any{}), &attached); err != nil {
			return err
		}
		tab, panes := "", []string(nil)
		for _, w := range attached.View.Windows {
			var there []string
			has := false
			for _, l := range w.Layers {
				for _, b := range l.Blocks {
					has = has || b.ID == p.ID
					if known := b.ID == p.ID || b.ID == os.Getenv("REX_BLOCK") || slices.Contains(p.Beside, b.ID); !known && (l.Kind != "floating" || !t.isBoard(p.RexSession, b.ID)) {
						there = append(there, b.ID)
					}
				}
			}
			if has {
				tab, panes = w.ID, there
			}
		}
		switch {
		case tab == "":
			return errNotFound
		case tab != p.Tab:
			return ErrMoved
		case len(p.Beside) == 0 && len(panes) > 0:
			return ErrJoined
		}
		if on, err := t.process(p.RexSession, p.ID); err != nil && !errors.Is(err, errNotFound) {
			return err
		} else if p.PID > 0 && on.Front != nil && !on.inFront(p.PID) {
			return ErrAway
		}
		method, what := "session.close_window", map[string]any{"window_id": tab}
		if len(p.Beside) > 0 {
			method, what = "block.close", map[string]any{"block_id": p.ID}
		}
		return t.call(method, in(p.RexSession, what), nil)
	}))
}

// leftTab returns an error of a talk with the Rex session of a pane, or, where that did not find the
// session or the pane, whether the pane has closed or is in another Rex session.
func leftTab(p Pane, err error) error {
	if !errors.Is(err, errNotFound) {
		return err
	}
	_, err = processOn(p.ID)
	switch {
	case err == nil:
		return ErrMoved
	case errors.Is(err, errNotFound):
		return ErrClosed
	}
	return err
}

// isBoard reports whether a board runs in a pane.
func (t *talk) isBoard(session, pane string) bool {
	var status struct {
		Records []struct {
			App string `json:"effective_app"`
		} `json:"records"`
	}
	err := t.call("block.method", in(session, map[string]any{"block_id": pane, "method": "program_status"}), &status)
	if err != nil {
		return false
	}
	for _, r := range status.Records {
		if r.App == "proj" {
			return true
		}
	}
	return false
}

// ErrAway is the error of CloseTab, Prompt and Type for a program that does not have the keys in its
// pane, such as one that ctrl+z stopped. Prompt and Type give it for a pane without a process ID too.
var ErrAway = errors.New("another program takes the keys in its tab")

var errNoPrompt = errors.New("its prompt cannot be read")

// Prompt has read find the prompt of a program on the end of its screen, which has its escape
// sequences. It fails when read reports false, as for a screen without a prompt.
func Prompt(p Pane, read func(screen string) (found bool)) error {
	return leftTab(p, talkingTo(p.RexSession, func(t *talk) error {
		if err := t.call("session.attach", in(p.RexSession, map[string]any{}), nil); err != nil {
			return err
		}
		screen, err := t.screen(p)
		if err == nil && !read(screen) {
			err = errNoPrompt
		}
		return err
	}))
}

// inFront reports whether a program, by its process ID, has the keys in a pane. It can run under a
// shell that waits for it: the two are in one process group, which has the shell's ID. A shell that
// has the user's program in the background is in another.
func (on process) inFront(pid int) bool {
	if on.Front == nil {
		return false
	}
	group, err := groupOf(pid)
	return err == nil && (on.Front.PID == group || on.Front.PID == pid)
}

// screenEnd is how much of the end of a screen has its prompt, in bytes with the escape sequences.
const screenEnd = 1 << 16

// screen returns the end of the screen of a program that has the keys in its pane, for a talk
// that is attached to the Rex session.
func (t *talk) screen(p Pane) (string, error) {
	on, err := t.process(p.RexSession, p.ID)
	if err != nil {
		return "", err
	}
	if on.Front == nil {
		return "", errNoPrompt // Rex does not say who has the keys, and CloseTab closes then
	}
	if p.PID <= 0 || !on.inFront(p.PID) {
		return "", ErrAway
	}
	terminal := func(method string, args map[string]any, into any) error {
		return t.call("block.method", in(p.RexSession, map[string]any{"block_id": p.ID, "method": method, "args": args}), into)
	}
	// The answer has the start of what was scrolled away too, so the end is asked for apart.
	var screen struct {
		Content string `json:"content"`
		ID      int    `json:"id"`
		Total   int    `json:"total"`
	}
	if err := terminal("format", map[string]any{"format": "vt", "max_bytes": 1}, &screen); err != nil {
		return "", err
	}
	text := screen.Content
	if screen.ID != 0 {
		var end struct {
			Data string `json:"data"`
		}
		from := max(0, screen.Total-screenEnd)
		if err := terminal("blob_read", map[string]any{"id": screen.ID, "offset": from, "max_bytes": 8 * screenEnd}, &end); err != nil {
			return "", err
		}
		if text = end.Data; from > 0 {
			_, text, _ = strings.Cut(text, "\n") // the first line is most likely cut
		}
	}
	return text, nil
}

// typeLimit is how long a prompt has to show what was typed in it.
var typeLimit = 3 * time.Second

// Type sends a program a message, as the user does who types it in the prompt and presses enter.
// It types only in an empty prompt that takes text, and presses enter only once the prompt has
// that text and nothing else. Else it takes back what it typed, where it can see that, and
// returns why. An error says so where some of the message may be left in the prompt.
//
// A message with a control character is not typed: that is a key, which could send a part of it.
//
// read finds the prompt on a screen, as in Prompt. typed is what the user has in it, without any
// spaces, and takes returns why nothing must be typed there, or nil. Type calls takes once, before
// it types, since telling that can take more than the screen.
func Type(p Pane, message string, read func(screen string) (typed string, takes func() error, found bool)) error {
	if strings.ContainsFunc(message, unicode.IsControl) {
		return errors.New("what is to be typed there has a character that is a key")
	}
	mayBeLeft := false
	err := leftTab(p, talkingTo(p.RexSession, func(t *talk) error {
		if err := t.call("session.attach", in(p.RexSession, map[string]any{}), nil); err != nil {
			return err
		}
		write := func(text string) error {
			return t.call("block.method", in(p.RexSession, map[string]any{"block_id": p.ID, "method": "write", "args": map[string]any{"data": text}}), nil)
		}
		prompt := func() (typed string, takes func() error, err error) {
			screen, err := t.screen(p)
			if err != nil {
				return "", nil, err
			}
			typed, takes, found := read(screen)
			if !found {
				return "", nil, errNoPrompt
			}
			return typed, takes, nil
		}
		typed, takes, err := prompt()
		if err != nil {
			return err
		}
		if err := takes(); err != nil {
			return err
		}
		if typed != "" {
			return errors.New("its prompt has text in it")
		}
		mayBeLeft = true
		if err := write(message); err != nil {
			return err
		}
		want := strings.Join(strings.Fields(message), "")
		for began := time.Now(); ; time.Sleep(20 * time.Millisecond) {
			typed, _, err = prompt()
			if err == nil && typed == want {
				return write("\r")
			}
			if errors.Is(err, errNotFound) || errors.Is(err, errSilent) {
				return err
			}
			if time.Since(began) > typeLimit {
				break
			}
		}
		// The delete key takes what is at the end, which is the user's when they typed after it.
		if err == nil && strings.HasSuffix(typed, want) {
			if err := write(strings.Repeat("\x7f", utf8.RuneCountInString(message))); err != nil {
				return err
			}
			mayBeLeft = false
			return errors.New("something else was typed in its prompt")
		}
		return errors.New("its prompt does not show what was typed there")
	}))
	if err != nil && mayBeLeft && !errors.Is(err, ErrClosed) {
		return fmt.Errorf("%w; look whether some of \"%s\" is left in its prompt", err, message)
	}
	return err
}
