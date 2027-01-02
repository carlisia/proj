package rex

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/rextest"
)

func TestMain(m *testing.M) {
	if rextest.IsStandIn() {
		return
	}
	os.Exit(m.Run())
}

// readPrompt finds the prompt of a stand-in on a screen, as Type takes it. It takes any text.
func readPrompt(screen string) (typed string, takes func() error, found bool) {
	const mark = "\u276f\u00a0"
	at := strings.LastIndex(screen, mark)
	if at < 0 {
		return "", nil, false
	}
	line, _, _ := strings.Cut(screen[at+len(mark):], "\n")
	return strings.Join(strings.Fields(ansi.Strip(line)), ""), func() error { return nil }, true
}

// typedIn returns what is typed in the prompt of a stand-in.
func typedIn(p Pane) (typed string, err error) {
	err = Prompt(p, func(screen string) (found bool) {
		typed, _, found = readPrompt(screen)
		return found
	})
	return typed, err
}

// newTab opens a tab in a Rex session that runs a command, and returns its pane.
func newTab(t *testing.T, session string, command ...string) string {
	t.Helper()
	return made(t, append([]string{"window", "new", "-s", session, "tab", "--json", "--"}, command...))
}

// split puts another pane beside one.
func split(t *testing.T, session, pane string, command ...string) string {
	t.Helper()
	return made(t, append([]string{"split", "-s", session, "-b", pane, "--shell=none", "--json", "--"}, command...))
}

func made(t *testing.T, args []string) string {
	t.Helper()
	var tab struct {
		Pane  string   `json:"block_id"`
		Panes []string `json:"block_ids"`
	}
	if err := query(&tab, args...); err != nil {
		t.Fatal(err)
	}
	if len(tab.Panes) > 0 {
		return tab.Panes[0]
	}
	return tab.Pane
}

// lookFor returns the pane of an ID, once a look finds one that is as it should be.
func lookFor(t *testing.T, pane string, is func(Pane) bool) Pane {
	t.Helper()
	var found []Pane
	for range 200 {
		found, _ = Panes(claudeCode)
		for _, p := range found {
			if p.ID == pane && is(p) {
				return p
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("no such pane as %s in %+v", pane, found)
	return Pane{}
}

const reportsClaude = `printf '\033]7501;state=idle:app=claude-code\033\\'; exec sleep 600`

// The tab of a session closes whole, in this Rex session or another one, with what runs in it. It
// stays when it is no longer the one that the look found. Beside other panes, only its pane closes.
func TestCloseTabOnAServer(t *testing.T) {
	rextest.StartServer(t)
	t.Setenv("SHELL", "/bin/sh")
	for _, name := range []string{"one", "two"} {
		if out, err := run("new", name, "--shell=none", "--", "/bin/cat"); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	var now view
	if err := query(&now, "api", "call", "-s", "one", "session.view"); err != nil {
		t.Fatal(err)
	}
	board := now.Windows[0].Layers[0].Blocks[0].ID
	t.Setenv("REX_BLOCK", board)
	any := func(Pane) bool { return true }
	isThere := func(pane string) bool {
		_, err := processOn(pane)
		return !errors.Is(err, errNotFound)
	}
	closed := func(what string, p Pane) {
		t.Helper()
		if err := CloseTab(p); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		if isThere(p.ID) || slices.ContainsFunc(p.Beside, isThere) {
			t.Errorf("%s: its panes are still there", what)
		}
		if err := CloseTab(p); !errors.Is(err, ErrClosed) {
			t.Errorf("%s, closed again: %v", what, err)
		}
	}
	stays := func(what string, p Pane, want error) {
		t.Helper()
		if err := CloseTab(p); !errors.Is(err, want) || !isThere(p.ID) {
			t.Errorf("%s: %v, and it is there: %v; want %v", what, err, isThere(p.ID), want)
		}
	}

	alone := lookFor(t, newTab(t, "one", "/bin/sh", "-c", reportsClaude), any)
	if len(alone.Beside) != 0 || alone.WithBoard {
		t.Errorf("a tab with one pane has %+v", alone)
	}
	closed("a tab with one pane", alone)
	elsewhere := lookFor(t, newTab(t, "two", "/bin/sh", "-c", reportsClaude), any)
	closed("a tab of another Rex session", elsewhere)

	// One that ignores the hangup is ended too.
	pane := newTab(t, "one", "/bin/sh", "-c", `trap '' HUP; `+strings.Replace(reportsClaude, "exec sleep 600", "while kill -0 $PPID; do sleep 1; done", 1))
	closed("a tab whose program ignores a hangup", lookFor(t, pane, any))

	pane = newTab(t, "one", "/bin/sh", "-c", reportsClaude)
	before := lookFor(t, pane, any)
	other := split(t, "one", pane, "/bin/cat")
	stays("a tab with a new pane", before, ErrJoined)
	both := lookFor(t, pane, func(p Pane) bool { return len(p.Beside) > 0 })
	if !slices.Equal(both.Beside, []string{other}) {
		t.Errorf("beside the session is %q, want %q", both.Beside, other)
	}
	was := both
	was.Tab = before.Tab + "x"
	stays("a session in another tab", was, ErrMoved)
	if err := CloseTab(both); err != nil || isThere(pane) || !isThere(other) {
		t.Errorf("a pane beside another: %v; it is there: %v, the other is: %v", err, isThere(pane), isThere(other))
	}
	if err := CloseTab(both); !errors.Is(err, ErrClosed) {
		t.Errorf("a pane beside another, closed again: %v", err)
	}

	// One that ignores the hangup is ended too, and a pane that joined since the look stays.
	pane = newTab(t, "one", "/bin/sh", "-c", `trap '' HUP; `+strings.Replace(reportsClaude, "exec sleep 600", "while kill -0 $PPID; do sleep 1; done", 1))
	other = split(t, "one", pane, "/bin/cat")
	both = lookFor(t, pane, func(p Pane) bool { return len(p.Beside) > 0 })
	joined := split(t, "one", pane, "/bin/cat")
	if err := CloseTab(both); err != nil || isThere(pane) || !isThere(other) || !isThere(joined) {
		t.Errorf("a pane that ignores a hangup: %v; it is there: %v, the others are: %v %v", err, isThere(pane), isThere(other), isThere(joined))
	}

	// The pane of this process, and a board that floats, are no other panes.
	beside := split(t, "one", board, "/bin/sh", "-c", reportsClaude)
	if with := lookFor(t, beside, any); !with.WithBoard || len(with.Beside) != 0 {
		t.Errorf("beside the board: %+v", with)
	}
	pane = newTab(t, "one", "/bin/sh", "-c", reportsClaude)
	before = lookFor(t, pane, any)
	program := filepath.Join(t.TempDir(), "proj")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf '\\033]7501;state=idle:app=proj\\033\\\\'; exec sleep 600\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Float("Projects", []string{program}, nil, nil); err != nil {
		t.Fatal(err)
	}
	under := lookFor(t, pane, func(p Pane) bool { return p.OnBoard })
	if len(under.Beside) != 0 {
		t.Errorf("a floating board counts as a pane: %+v", under)
	}
	closed("a tab under a board that came up since the look", before)
}

// A pane that has left its tab, and one where another program has the keys, stay as they are: the
// user was asked about neither.
func TestCloseTabLeavesWhatItWasNotAskedAbout(t *testing.T) {
	rextest.StartServer(t)
	t.Setenv("SHELL", "/bin/sh")
	for _, name := range []string{"one", "two"} {
		if out, err := run("new", name, "--shell=none", "--", "/bin/cat"); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	var one, two view
	if err := errors.Join(query(&one, "api", "call", "-s", "one", "session.view"), query(&two, "api", "call", "-s", "two", "session.view")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REX_BLOCK", one.Windows[0].Layers[0].Blocks[0].ID)
	call := func(method, input string) {
		t.Helper()
		if out, err := run("api", "call", "-s", "one", method, input); err != nil {
			t.Fatalf("%s: %v: %s", method, err, out)
		}
	}
	any := func(Pane) bool { return true }
	for _, tt := range []struct {
		name, program string
		happens       func(Pane)
		want          error
	}{
		{"its tab went to another Rex session", reportsClaude, func(p Pane) {
			call("session.transfer_window", fmt.Sprintf(`{"window_id":%q,"to_session_id":%q}`, p.Tab, two.Session))
		}, ErrMoved},
		{"its pane was taken out of the tab", reportsClaude, func(p Pane) {
			call("session.detach_block", fmt.Sprintf(`{"block_id":%q}`, p.ID))
		}, ErrMoved},
		// The report takes a moment to reach Rex, which gives it to the program that is in front then.
		{"it is stopped, with another program in front", `/bin/sh -c "${1%exec*} sleep 0.3; kill -STOP \$\$"; exec /bin/cat`, func(p Pane) {
			for range 200 {
				if on, err := processOn(p.ID); err == nil && on.runs("cat") {
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			t.Error("the other program never starts")
		}, ErrAway},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := lookFor(t, newTab(t, "one", "/bin/sh", "-i", "-c", tt.program, "sh", reportsClaude), any)
			tt.happens(p)
			err := CloseTab(p)
			if _, gone := processOn(p.ID); !errors.Is(err, tt.want) || gone != nil {
				t.Errorf("closing says %v, want %v; asking for its pane says %v", err, tt.want, gone)
			}
		})
	}
}

// A message is sent through the prompt as the user does it, and only where that is safe: nothing is
// sent, and nothing of the user's is lost, where the prompt has text, does not show, or shows
// something else than what was typed.
func TestTypeOnAServer(t *testing.T) {
	rextest.StartServer(t)
	t.Setenv("SHELL", "/bin/sh")
	was := typeLimit
	typeLimit = 500 * time.Millisecond
	t.Cleanup(func() { typeLimit = was })
	if out, err := run("new", "one", "--shell=none", "--", "/bin/cat"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var now view
	if err := query(&now, "api", "call", "-s", "one", "session.view"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REX_BLOCK", now.Windows[0].Layers[0].Blocks[0].ID)
	for _, tt := range []struct {
		odd, shell    string // the shell is what the stand-in is started from
		message       string // "/rex-proj-checkpoint work/26" when it is empty
		says          string // the error
		heard, prompt string
	}{
		{odd: "nothing", heard: "/rex-proj-checkpoint work/26"},
		{odd: "nothing", shell: `"$@" || exec sh`, heard: "/rex-proj-checkpoint work/26"},
		{odd: "nothing", message: "/rex-proj-checkpoint work\rmore/26", says: "a character that is a key"},
		{odd: "half-written", says: "its prompt has text in it", prompt: "runthe"},
		{odd: "chooses", says: "its prompt cannot be read"},
		{odd: "deaf", says: "does not show what was typed"},
		{odd: "is typed in", says: "something else was typed", prompt: "me:"},
		{odd: "is typed in after", says: "look whether some of", prompt: "/rex-proj-checkpointwork/26andme"},
	} {
		t.Run(tt.odd+tt.shell+tt.message, func(t *testing.T) {
			sent := filepath.Join(t.TempDir(), "sent")
			command := rextest.StandIn(t, tt.odd, sent)
			if tt.shell != "" {
				command = append([]string{"/bin/sh", "-c", tt.shell, "sh"}, command...)
			}
			p := lookFor(t, newTab(t, "one", command...), func(p Pane) bool { return p.PID > 0 })
			var err error
			for range 100 { // until it has drawn its prompt
				if _, err = typedIn(p); err == nil || tt.odd == "chooses" {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			message := cmp.Or(tt.message, "/rex-proj-checkpoint work/26")
			err = Type(p, message, readPrompt)
			if tt.says == "" && err != nil || tt.says != "" && (err == nil || !strings.Contains(err.Error(), tt.says)) {
				t.Errorf("typing says %v, want %q", err, tt.says)
			}
			time.Sleep(200 * time.Millisecond)
			if got, _ := os.ReadFile(sent); strings.TrimSpace(string(got)) != tt.heard {
				t.Errorf("it was sent %q, want %q", got, tt.heard)
			}
			if left, _ := typedIn(p); left != tt.prompt {
				t.Errorf("its prompt has %q now, want %q", left, tt.prompt)
			}
			if err := CloseTab(p); err != nil {
				t.Error(err)
			}
			if err := Type(p, "/rex-proj-checkpoint 26", readPrompt); !errors.Is(err, ErrClosed) {
				t.Errorf("typing in a pane that is gone: %v", err)
			}
		})
	}

	// A process that is not in the group in front does not get the keys: another program does.
	sent := filepath.Join(t.TempDir(), "sent")
	p := lookFor(t, newTab(t, "one", rextest.StandIn(t, "nothing", sent)...), func(p Pane) bool { return p.PID > 0 })
	p.PID = os.Getpid()
	if err := Type(p, "/rex-proj-checkpoint 26", readPrompt); !errors.Is(err, ErrAway) {
		t.Errorf("typing where another program has the keys: %v", err)
	}
	if got, _ := os.ReadFile(sent); len(got) != 0 {
		t.Errorf("the other program got %q", got)
	}
}

// A pane is reached by its own Rex session, also from a process whose pane is gone, as one in tmux
// can be. One that went to another Rex session is not taken for one that closed.
func TestTabFromAPaneThatIsGone(t *testing.T) {
	rextest.StartServer(t)
	t.Setenv("SHELL", "/bin/sh")
	for _, name := range []string{"one", "two"} {
		if out, err := run("new", name, "--shell=none", "--", "/bin/cat"); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	var two view
	if err := query(&two, "api", "call", "-s", "two", "session.view"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REX_BLOCK", "block:11111111-1111-7111-8111-111111111111")
	sent := filepath.Join(t.TempDir(), "sent")
	p := lookFor(t, newTab(t, "one", rextest.StandIn(t, "nothing", sent)...), func(p Pane) bool { return p.PID > 0 })
	var err error
	for range 100 { // until it has drawn its prompt
		if _, err = typedIn(p); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Errorf("reading its prompt: %v", err)
	}
	if err := Type(p, "/rex-proj-checkpoint 26", readPrompt); err != nil {
		t.Errorf("typing: %v", err)
	}

	if out, err := run("api", "call", "-s", "one", "session.transfer_window", fmt.Sprintf(`{"window_id":%q,"to_session_id":%q}`, p.Tab, two.Session)); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	_, reads := typedIn(p)
	for what, err := range map[string]error{"reading its prompt": reads, "typing": Type(p, "/rex-proj-checkpoint 27", readPrompt), "focusing": Focus(p), "closing": CloseTab(p)} {
		if !errors.Is(err, ErrMoved) {
			t.Errorf("%s once it moved: %v, want %v", what, err, ErrMoved)
		}
	}
	if err := CloseTab(lookFor(t, p.ID, func(p Pane) bool { return p.RexSession == two.Session })); err != nil {
		t.Errorf("closing: %v", err)
	}
	if got, _ := os.ReadFile(sent); strings.TrimSpace(string(got)) != "/rex-proj-checkpoint 26" {
		t.Errorf("it was sent %q", got)
	}
}
