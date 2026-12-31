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

	"golang.org/x/term"
)

// asClaude is set for a process that stands in for Claude Code, to what is odd about it, and
// heard names the file that it notes in what it is sent.
const (
	asClaude = "PROJ_TEST_AS_CLAUDE"
	heard    = "PROJ_TEST_HEARD"
)

func TestMain(m *testing.M) {
	if odd := os.Getenv(asClaude); odd != "" {
		standIn(odd)
		return
	}
	os.Exit(m.Run())
}

// standIn reports itself to Rex as Claude Code, draws a prompt as that does, and takes keys in it.
func standIn(odd string) {
	was, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		panic(err)
	}
	defer func() { _ = term.Restore(int(os.Stdin.Fd()), was) }()
	fmt.Print("\x1b]7501;state=idle:app=claude-code\x1b\\")
	fmt.Print(strings.Repeat("what was said before\r\n", 5000)) // more than a part of the screen that is read
	typed := map[string]string{"half-written": "run the"}[odd]
	line := strings.Repeat("\u2500", 60)
	keys := make([]byte, 99)
	for {
		shows := "\u276f\u00a0" + typed
		switch {
		case odd == "suggests" && typed == "":
			shows += "\x1b[7mr\x1b[0m\x1b[2mun the tests\x1b[0m"
		case odd == "chooses":
			shows = " Bash command\r\n\u276f 1. Yes\r\n  2. No"
		case odd == "deaf":
			shows = "\u276f\u00a0"
		}
		if fmt.Print("\x1b[2J\x1b[H", line, "\r\n", shows, "\r\n"); odd != "chooses" {
			fmt.Print(line, "\r\n  42%\r\n")
		}
		n, err := os.Stdin.Read(keys)
		if err != nil {
			return
		}
		for _, r := range string(keys[:n]) {
			switch r {
			case '\r':
				note(typed)
				typed = ""
			case '\x7f':
				typed = typed[:max(0, len(typed)-1)]
			default:
				typed += string(r)
			}
		}
		if odd == "is typed in after" && strings.HasSuffix(typed, "26") {
			typed += " and me"
		}
		if odd == "is typed in" && !strings.HasPrefix(typed, "me: ") {
			typed = "me: " + typed
		}
	}
}

func note(text string) {
	f, err := os.OpenFile(os.Getenv(heard), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	fmt.Fprintln(f, text)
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

// lookFor returns the session on a pane, once a look finds one that is as it should be.
func lookFor(t *testing.T, pane string, is func(OpenSession) bool) OpenSession {
	t.Helper()
	var found map[string]OpenSession
	for range 200 {
		found, _ = OpenSessions()
		for _, p := range found {
			if p.Pane == pane && is(p) {
				return p
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("no such session on %s in %+v", pane, found)
	return OpenSession{}
}

const reportsClaude = `printf '\033]7501;state=idle:app=claude-code\033\\'; exec sleep 600`

// The tab of a session closes whole, in this Rex session or another one, with what runs in it. It
// stays when it is no longer the one that the look found. Beside other panes, only its pane closes.
func TestCloseTabOnAServer(t *testing.T) {
	startServer(t)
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
	any := func(OpenSession) bool { return true }
	isThere := func(pane string) bool {
		_, err := find(pane)
		return !errors.Is(err, errNotFound)
	}
	closed := func(what string, p OpenSession) {
		t.Helper()
		if err := CloseTab(p); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		if isThere(p.Pane) || slices.ContainsFunc(p.Beside, isThere) {
			t.Errorf("%s: its panes are still there", what)
		}
		if err := CloseTab(p); !errors.Is(err, ErrClosed) {
			t.Errorf("%s, closed again: %v", what, err)
		}
	}
	stays := func(what string, p OpenSession, want error) {
		t.Helper()
		if err := CloseTab(p); !errors.Is(err, want) || !isThere(p.Pane) {
			t.Errorf("%s: %v, and it is there: %v; want %v", what, err, isThere(p.Pane), want)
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
	both := lookFor(t, pane, func(p OpenSession) bool { return len(p.Beside) > 0 })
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
	both = lookFor(t, pane, func(p OpenSession) bool { return len(p.Beside) > 0 })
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
	under := lookFor(t, pane, func(p OpenSession) bool { return p.OnBoard })
	if len(under.Beside) != 0 {
		t.Errorf("a floating board counts as a pane: %+v", under)
	}
	closed("a tab under a board that came up since the look", before)
}

// A pane that has left its tab, and one where another program has the keys, stay as they are: the
// user was asked about neither.
func TestCloseTabLeavesWhatItWasNotAskedAbout(t *testing.T) {
	startServer(t)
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
	if at, err := find(two.Windows[0].Layers[0].Blocks[0].ID); err != nil || at.RexSession != two.Session || at.Here {
		t.Errorf("a pane of another Rex session: %+v, %v", at, err)
	}
	any := func(OpenSession) bool { return true }
	for _, tt := range []struct {
		name, program string
		happens       func(OpenSession)
		want          error
	}{
		{"its tab went to another Rex session", reportsClaude, func(p OpenSession) {
			call("session.transfer_window", fmt.Sprintf(`{"window_id":%q,"to_session_id":%q}`, p.Tab, two.Session))
		}, ErrMoved},
		{"its pane was taken out of the tab", reportsClaude, func(p OpenSession) {
			call("session.detach_block", fmt.Sprintf(`{"block_id":%q}`, p.Pane))
		}, ErrMoved},
		// The report takes a moment to reach Rex, which gives it to the program that is in front then.
		{"it is stopped, with another program in front", `/bin/sh -c "${1%exec*} sleep 0.3; kill -STOP \$\$"; exec /bin/cat`, func(p OpenSession) {
			for range 200 {
				if on, err := processOn(p.Pane); err == nil && on.runs("cat") {
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			t.Error("the other program never starts")
		}, errAway},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := lookFor(t, newTab(t, "one", "/bin/sh", "-i", "-c", tt.program, "sh", reportsClaude), any)
			tt.happens(p)
			err := CloseTab(p)
			if _, gone := processOn(p.Pane); !errors.Is(err, tt.want) || gone != nil {
				t.Errorf("closing says %v, want %v; asking for its pane says %v", err, tt.want, gone)
			}
		})
	}
}

// A message is sent through the prompt as the user does it, and only where that is safe: nothing is
// sent, and nothing of the user's is lost, where the prompt has text, does not show, or shows
// something else than what was typed.
func TestTypeOnAServer(t *testing.T) {
	startServer(t)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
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
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		odd, shell    string // the shell is what the stand-in is started from
		message       string // "/proj work/26" when it is empty
		says          string // the error
		heard, prompt string
	}{
		{odd: "nothing", heard: "/proj work/26"},
		{odd: "suggests", heard: "/proj work/26"},
		{odd: "nothing", shell: `"$@" || exec sh`, heard: "/proj work/26"},
		{odd: "nothing", message: "/proj work\rmore/26", says: "a character that is a key"},
		{odd: "half-written", says: "its prompt has text in it", prompt: "runthe"},
		{odd: "chooses", says: "its prompt cannot be read"},
		{odd: "deaf", says: "does not show what was typed"},
		{odd: "is typed in", says: "something else was typed", prompt: "me:"},
		{odd: "is typed in after", says: "look whether some of", prompt: "/projwork/26andme"},
	} {
		t.Run(tt.odd+tt.shell+tt.message, func(t *testing.T) {
			sent := filepath.Join(t.TempDir(), "sent")
			command := []string{"/usr/bin/env", asClaude + "=" + tt.odd, heard + "=" + sent, self}
			if tt.shell != "" {
				command = append([]string{"/bin/sh", "-c", tt.shell, "sh"}, command...)
			}
			p := lookFor(t, newTab(t, "one", command...), func(p OpenSession) bool { return p.PID > 0 })
			var err error
			for range 100 { // until it has drawn its prompt
				if _, err = Prompt(p); err == nil || tt.odd == "chooses" {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			message := cmp.Or(tt.message, "/proj work/26")
			err = Type(p, message)
			if tt.says == "" && err != nil || tt.says != "" && (err == nil || !strings.Contains(err.Error(), tt.says)) {
				t.Errorf("typing says %v, want %q", err, tt.says)
			}
			time.Sleep(200 * time.Millisecond)
			if got, _ := os.ReadFile(sent); strings.TrimSpace(string(got)) != tt.heard {
				t.Errorf("it was sent %q, want %q", got, tt.heard)
			}
			if left, _ := Prompt(p); left.Typed != tt.prompt {
				t.Errorf("its prompt has %q now, want %q", left.Typed, tt.prompt)
			}
			if err := CloseTab(p); err != nil {
				t.Error(err)
			}
			if err := Type(p, "/proj 26"); !errors.Is(err, ErrClosed) {
				t.Errorf("typing in a pane that is gone: %v", err)
			}
		})
	}

	// A process that is not in the group in front does not get the keys: another program does.
	sent := filepath.Join(t.TempDir(), "sent")
	p := lookFor(t, newTab(t, "one", "/usr/bin/env", asClaude+"=nothing", heard+"="+sent, self), func(p OpenSession) bool { return p.PID > 0 })
	p.PID = os.Getpid()
	if err := Type(p, "/proj 26"); !errors.Is(err, errAway) {
		t.Errorf("typing where another program has the keys: %v", err)
	}
	if got, _ := os.ReadFile(sent); len(got) != 0 {
		t.Errorf("the other program got %q", got)
	}
}
