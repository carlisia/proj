package rex

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/rextest"
)

// claudeCode is the program that the tests look for, as rextest.Stub has it.
var claudeCode = Program{Name: "claude", Resume: "--resume", App: "claude-code"}

// A look finds the panes of the program that it is made for, by how Rex would resume that and by its
// reports, and none of another one.
func TestPanesOfAProgram(t *testing.T) {
	rextest.StartServer(t)
	script := strings.Replace(rextest.Stub, "%", "", 1)
	other := strings.NewReplacer(`"claude", command = {"claude", "--resume"`, `"tern", command = {"tern", "--thread"`, `"claude-code"`, `"tern-app"`).Replace(script)
	tern := Program{Name: "tern", Resume: "--thread", App: "tern-app"}
	want, err := findPanes(claudeCode, script+panesScript)
	if err != nil || len(want) != 1 || want[0].Resumes != "id1" || len(want[0].Reports) != 6 {
		t.Fatalf("got %+v, %v; want one pane with a session and its reports", want, err)
	}
	if got, err := findPanes(tern, other+panesScript); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("another program: got %+v, %v; want %+v", got, err, want)
	}
	for _, half := range []Program{{Name: "claude", Resume: "--thread", App: "tern-app"}, {Name: "tern", Resume: "--resume", App: "tern-app"}, tern, {}} {
		if got, err := findPanes(half, script+panesScript); err != nil || len(got) != 0 {
			t.Errorf("%+v: got %+v, %v; want no panes", half, got, err)
		}
	}
	// By its reports alone it is on another pane too: only the resume record of that one says that the
	// program has ended.
	got, err := findPanes(Program{App: "claude-code"}, script+panesScript)
	if err != nil || len(got) != 2 {
		t.Fatalf("by its reports alone: got %+v, %v; want two panes", got, err)
	}
	for _, p := range got {
		if p.Resumes != "" || len(p.Reports) != 6 {
			t.Errorf("by its reports alone: got %+v; want its reports and no session", p)
		}
	}
}

// A tab is in front when an app shows its Rex session: not a command, not an agent, and not a
// client that Rex has lost.
func TestFrontTakesAnApp(t *testing.T) {
	rextest.StartServer(t)
	const app = `{{info = {kind = "cli"}}, {info = {kind = "app"}}}`
	for clients, want := range map[string]bool{
		app: true,
		`{{info = {kind = "cli"}}, {info = {kind = "other"}}}`:                          true,
		`{{info = {kind = "cli"}}, {info = {}}}`:                                        true,
		`{{info = {kind = "cli"}}, {info = {kind = "agent"}}}`:                          false,
		`{{info = {kind = "cli"}}}`:                                                     false,
		`{{info = {kind = "cli"}}, {info = {kind = "app"}, connection_state = "lost"}}`: false,
		`nil`: false,
	} {
		script := strings.Replace(strings.Replace(rextest.Stub, "%", "", 1), "local clients = "+app, "local clients = "+clients, 1)
		got, err := findPanes(claudeCode, script+panesScript)
		if err != nil || len(got) != 1 || !got[0].Active || got[0].Front != want {
			t.Errorf("with clients %s: %+v, %v; want front %v", clients, got, err, want)
		}
	}
}

// A pane is hidden when something of its own tab is over it, or its own layer is minimized. The
// focus of its tab is on a board when the pane there reports as one.
func TestAPaneUnderAnother(t *testing.T) {
	rextest.StartServer(t)
	const view = `return {active_window_id = "w1"}`
	const reports = `if a.block_id == "shell" then return {records = {}} end`
	if !strings.Contains(rextest.Stub, view) || !strings.Contains(rextest.Stub, reports) {
		t.Fatal("the stub has changed")
	}
	layer := func(kind, state, pane string) string {
		return fmt.Sprintf(`{kind = %q, state = %s, blocks = {{block_id = %q}}}`, kind, state, pane)
	}
	tiled, tiledToo := layer("tiled", "nil", "claude"), `{kind = "tiled", blocks = {{block_id = "claude"}, {block_id = "shell"}}}`
	over, away := layer("floating", "nil", "shell"), layer("floating", `"minimized"`, "shell")
	for what, tt := range map[string]struct {
		window          string
		hidden, onBoard bool
	}{
		"alone":                       {`focused_block_id = "claude", layers = {` + tiled + `}`, false, false},
		"under a floating board":      {`focused_block_id = "shell", layers = {` + tiled + `, ` + over + `}`, true, true},
		"with a board that is hidden": {`focused_block_id = "claude", layers = {` + tiled + `, ` + away + `}`, false, false},
		"beside a board":              {`focused_block_id = "shell", layers = {` + tiledToo + `}`, false, true},
		"beside one without focus":    {`focused_block_id = "claude", layers = {` + tiledToo + `}`, false, false},
		"beside a zoomed one":         {`focused_block_id = "shell", tiled_zoomed_block_id = "shell", layers = {` + tiledToo + `}`, true, true},
		"zoomed":                      {`focused_block_id = "claude", tiled_zoomed_block_id = "claude", layers = {` + tiledToo + `}`, false, false},
		"zoomed, under a board":       {`focused_block_id = "shell", tiled_zoomed_block_id = "claude", layers = {` + tiled + `, ` + over + `}`, true, true},
		"floating itself":             {`focused_block_id = "claude", layers = {` + layer("tiled", "nil", "shell") + `, ` + layer("floating", "nil", "claude") + `}`, false, false},
		"floating, over another":      {`focused_block_id = "claude", layers = {{kind = "tiled"}, ` + over + `, ` + layer("floating", "nil", "claude") + `}`, false, false},
		"floating itself, minimized":  {`focused_block_id = "ended", layers = {` + layer("tiled", "nil", "ended") + `, ` + layer("floating", `"minimized"`, "claude") + `}`, true, false},
	} {
		script := strings.Replace(rextest.Stub, "%", "", 1)
		script = strings.Replace(script, view, `return {active_window_id = "w1", windows = {{window_id = "w0", layers = {}}, {window_id = "w1", `+tt.window+`}}}`, 1)
		script = strings.Replace(script, reports, `if a.block_id == "shell" then return {records = {{effective_app = "proj", state = "idle"}}} end`, 1)
		got, err := findPanes(claudeCode, script+panesScript)
		if err != nil || len(got) != 1 || !got[0].Front || got[0].Hidden != tt.hidden || got[0].OnBoard != tt.onBoard {
			t.Errorf("%s: %+v, %v; want hidden %v and on a board %v", what, got, err, tt.hidden, tt.onBoard)
		}
	}
}

// A Watcher finds what findPanes finds, look after look and through one rex command, and makes
// a look with a command of its own when the script fails or its command has ended.
func TestWatcher(t *testing.T) {
	rextest.StartServer(t)
	want, err := findPanes(claudeCode, strings.Replace(rextest.Stub, "%", "", 1)+panesScript)
	if err != nil || len(want) != 1 {
		t.Fatalf("findPanes: %v, %v", want, err)
	}
	w := &Watcher{Program: claudeCode, script: strings.Replace(rextest.Stub, "%", "", 1) + panesScript}
	defer w.Close()
	var first *os.Process
	for look := range 4 {
		got, err := w.Panes()
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("look %d: got %+v, %v; want %+v", look, got, err, want)
		}
		if w.cmd == nil || first != nil && w.cmd.Process != first {
			t.Fatalf("look %d: the rex command did not stay up", look)
		}
		first = w.cmd.Process
	}

	// The command is ended from outside, as when the server restarts.
	_ = first.Kill()
	time.Sleep(100 * time.Millisecond)
	if got, err := w.Panes(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("after the command ended: got %+v, %v", got, err)
	}
	if got, err := w.Panes(); err != nil || !reflect.DeepEqual(got, want) || w.cmd == nil || w.cmd.Process == first {
		t.Errorf("the look after that: got %+v, %v, and no other command", got, err)
	}

	failing := &Watcher{Program: claudeCode, script: strings.Replace(rextest.Stub, "%", "session.attach", 1) + panesScript}
	defer failing.Close()
	for look := range 2 {
		if got, err := failing.Panes(); err == nil || !strings.Contains(err.Error(), "timed out") {
			t.Errorf("look %d of a script that fails: got %v, %v; want the error of findPanes", look, got, err)
		}
	}
	if failing.cmd == nil {
		t.Error("a script that failed ended its command")
	}

	t.Setenv("REX_SERVER", "unix:///tmp/proj-no-such-server")
	gone := new(Watcher)
	defer gone.Close()
	for look := range 2 {
		if _, err := gone.Panes(); err == nil {
			t.Errorf("look %d without a server: no error", look)
		}
	}
	if !time.Now().Before(gone.again) {
		t.Error("a command that never answered is started again at every look")
	}
}

// The calls themselves, against a real server and for a pane that is gone.
func TestPanesOnAServer(t *testing.T) {
	rextest.StartServer(t)
	if _, err := Panes(claudeCode); err == nil {
		t.Error("no error without a session, though this has to run in one")
	}
	for _, name := range []string{"one", "two"} {
		if out, err := exec.Command("rex", "new", name).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	if got, err := Panes(claudeCode); err != nil || len(got) != 0 {
		t.Errorf("got %v, %v; want no panes", got, err)
	}
}

// A tab goes away with a command that ended well, and stays with a shell after a failure.
func TestOpenTabAfterItsCommand(t *testing.T) {
	rextest.StartServer(t)
	t.Setenv("SHELL", "/bin/sh")
	if out, err := exec.Command("rex", "new", "one").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	open := func(exit string) string {
		t.Helper()
		id, err := OpenTab("tab", t.TempDir(), "", []string{"/bin/sh", "-c", "exit " + exit})
		if err != nil || id == "" {
			t.Fatalf("pane %q, %v", id, err)
		}
		return id
	}
	gone := func(id string) bool {
		_, err := run("block", "inspect", id, "--json")
		if err != nil && !errors.Is(err, errNotFound) {
			t.Fatal(err)
		}
		return err != nil
	}
	failed, ended := open("1"), open("0")
	for range 100 {
		if gone(ended) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !gone(ended) {
		t.Error("the tab stays after its command ended well")
	}
	if gone(failed) {
		t.Error("the tab closed on a failure, and took the error with it")
	}
}

// Rex takes no label that is long, has control characters, or looks like an option.
func TestOpenTabWithAnyName(t *testing.T) {
	rextest.StartServer(t)
	if out, err := exec.Command("rex", "new", "one").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for name, want := range map[string]string{
		"P-001 x":                "P-001 x",
		strings.Repeat("é", 129): strings.Repeat("é", 128),
		"a\nb\ac\u0085d":         "a b c d",
		"\x1b[31mred\x1b[0m ink": "[31mred [0m ink",
		"lone \x1b escape":       "lone escape",
		"x \x1b]0;with no end":   "x ]0;with no end",
		"left \u202eright":       "left right",
		"--help me":              "help me",
		"-":                      "",
	} {
		id, err := OpenTab(name, t.TempDir(), "", []string{"/bin/sh", "-c", "sleep 9"})
		if err != nil || id == "" {
			t.Errorf("%q: pane %q, %v", name, id, err)
		}
		if got := tabLabel(name); got != want {
			t.Errorf("%q becomes %q; want %q", name, got, want)
		}
	}
}

// One rex command brings a pane to the front and has the app show its tab. Another one picks among
// several apps, and gives the reason of an app that does not do it. An app that may still do it is
// not asked again.
func TestFocusStartsOneCommand(t *testing.T) {
	p1 := Pane{ID: "p1", RexSession: "s1", Tab: "w1", Here: true}
	const app = `{"client_id":"a1","connection_state":"connected"}`
	const failed = `{"failed":"stream response \"control-4\" failed: %s"}`
	for name, tt := range map[string]struct {
		apps, answer, client, closed string
		starts, err                  string
	}{
		"an app":                {apps: app, starts: "talk"},
		"no app":                {starts: "talk select"},
		"two apps":              {apps: app + "," + app, starts: "talk select"},
		"an app that is lost":   {apps: `{"client_id":"a1","connection_state":"lost"}`, starts: "talk select"},
		"an app of the user's":  {apps: app, client: "a2", starts: "talk select"},
		"an app that refuses":   {apps: app, answer: fmt.Sprintf(failed, "off (status=403 code=refused)"), starts: "talk select"},
		"an app that is slow":   {apps: app, answer: fmt.Sprintf(failed, "slow (status=504 code=timeout)"), starts: "talk", err: "the tab is focused, but the Rex app may still show another tab: rex api: Error:"},
		"a pane that is closed": {apps: app, closed: `{"failed":"gone (status=404 code=not_found)"}`, starts: "talk", err: "closed"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			script := `#!/bin/sh
cd "` + dir + `" || exit
if [ "$2" = session.select ]; then
	echo select "$3" "$4" >>starts
	exit 0
fi
if [ "$1" = block ]; then
	echo process of "$4" >>starts
	exit 3
fi
echo talk "$3" >>starts
while read -r line; do
	case $line in
	*'"process"'*) echo '{"found":{"child":{"argv0":"` + tabShell + `"}}}' ;;
	*session.attach*) echo '{"found":{}}' ;;
	*session.view*) echo '{"found":{"session_id":"s1","windows":[{"window_id":"w1","layers":[{"blocks":[{"block_id":"p1"},{"block_id":"here"}]}]}]}}' ;;
	*'"p1"'*session.focus_block*) echo '` + cmp.Or(tt.closed, `{"found":{}}`) + `' ;;
	*'["app"]'*client.list*) echo '{"found":{"clients":[` + tt.apps + `]}}' ;;
	*'"session_id":"s1","window_id":"w1"'*'"a1"'*client.perform*) printf '%s\n' '` + cmp.Or(tt.answer, `{"found":{}}`) + `' ;;
	*) echo "{\"failed\":\"not expected\"}" ;;
	esac
done
`
			if err := os.WriteFile(filepath.Join(dir, "rex"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("REX_BLOCK", "here")
			t.Setenv("REX_CLIENT", tt.client)
			for way, call := range map[string]struct {
				do func() error
				in string
			}{
				"Focus": {func() error { return Focus(p1) }, "s1"},
				"Switch": {func() error {
					open, err := Switch(func() (Pane, bool, error) { return p1, true, nil })
					if !open {
						t.Error("Switch did not find the pane")
					}
					return err
				}, "here"},
				"Show":         {func() error { return Show("p1") }, "p1"},
				"FocusRunning": {func() error { _, err := FocusRunning("p1"); return err }, "p1"},
			} {
				if way == "Show" && tt.closed != "" {
					continue // it gives the focus to nothing
				}
				_ = os.Remove(filepath.Join(dir, "starts"))
				err := call.do()
				if tt.err == "" && err != nil || tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)) {
					t.Errorf("%s: got %v, want %q", way, err, tt.err)
				}
				starts, _ := os.ReadFile(filepath.Join(dir, "starts"))
				want := strings.NewReplacer("talk", "talk "+call.in, "select", "select session_id=s1 window_id=w1").Replace(tt.starts)
				if way == "Switch" && tt.closed != "" {
					want += " talk s1" // it makes sure with a talk of the pane's own Rex session
				}
				if tt.closed != "" {
					want += " process of p1" // which tells a pane that moved from one that closed
				}
				if got := strings.Join(strings.Fields(string(starts)), " "); got != want {
					t.Errorf("%s started %q, want %q", way, got, want)
				}
			}
		})
	}
}

// The calls themselves, against a real server without an app, for tabs in this Rex session and in
// another one.
func TestFocusOnAServer(t *testing.T) {
	rextest.StartServer(t)
	t.Setenv("SHELL", "/bin/sh")
	active := func(session string) string {
		t.Helper()
		var v view
		if err := query(&v, "api", "call", "-s", session, "session.view"); err != nil {
			t.Fatal(err)
		}
		return v.Active
	}
	at := map[string]Pane{}
	for _, name := range []string{"one", "two"} {
		if out, err := run("new", name, "--shell=none", "--", "/bin/cat"); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		first := newTab(t, name, tabShell, "-c", "exec sleep 600", tabShell)
		if name == "one" {
			t.Setenv("REX_BLOCK", first)
		}
		if err := talkingTo(first, func(tk *talk) (err error) { at[name], err = tk.find(first); return err }); err != nil {
			t.Fatal(err)
		}
		if at[name].Here != (name == "one") || at[name].Tab != active(name) {
			t.Errorf("%s: got %+v, with tab %s in front", name, at[name], active(name))
		}
		newTab(t, name, "/bin/cat")
	}
	for name, p := range at {
		if p.Tab == active(name) {
			t.Fatalf("%s: the newest tab is not in front", name)
		}
		// Without an app, a tab in another Rex session cannot be shown.
		shown := func(err error) bool {
			return p.Here && err == nil || !p.Here && err != nil && strings.Contains(err.Error(), "another Rex session, which could not be shown")
		}
		if err := Focus(p); !shown(err) || active(name) != p.Tab {
			t.Errorf("Focus in %s: %v, with tab %s in front", name, err, active(name))
		}
		for _, front := range at {
			// The talk of a pane that is gone is no way to that of another session.
			for _, here := range []string{front.ID, "block:11111111-1111-7111-8111-111111111111"} {
				newTab(t, name, "/bin/cat")
				was := os.Getenv("REX_BLOCK")
				_ = os.Setenv("REX_BLOCK", here)
				open, err := Switch(func() (Pane, bool, error) { return p, true, nil })
				_ = os.Setenv("REX_BLOCK", was)
				if !open || !shown(err) || active(name) != p.Tab {
					t.Errorf("Switch in %s from %s: %v, %v, with tab %s in front", name, here, open, err, active(name))
				}
			}
		}
		if err := Show(p.ID); !shown(err) {
			t.Errorf("Show in %s: %v", name, err)
		}
		if out, err := run("block", "close", p.ID, "-s", name); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		for range 100 {
			if _, err := processOn(p.ID); err != nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if err := Focus(p); !errors.Is(err, ErrClosed) {
			t.Errorf("Focus in %s on a pane that is gone: %v", name, err)
		}
		if err := Show(p.ID); err == nil || err.Error() != "the tab has closed again" {
			t.Errorf("Show in %s of a pane that is gone: %v", name, err)
		}
		if on, err := FocusRunning(p.ID); on || err != nil {
			t.Errorf("FocusRunning in %s on a pane that is gone: %v, %v", name, on, err)
		}
	}
}

// A rex command that hangs must not end the looks of the board for good, nor leave "proj open"
// without an end.
func TestCallsEndWhenRexHangs(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rex"), []byte("#!/bin/sh\nsleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("REX_BLOCK", "here")
	t.Setenv("HOME", t.TempDir()) // Float keeps a lock there
	t.Setenv("XDG_CACHE_HOME", "")
	was := callLimit
	callLimit = 300 * time.Millisecond
	t.Cleanup(func() { callLimit = was })
	session := Pane{ID: "p", RexSession: "s", Tab: "w", Here: true}
	calls := map[string]func() error{
		"do":     func() error { _, err := Panes(claudeCode); return err },
		"do ":    func() error { return MarkTab("p", true) },
		"window": func() error { _, err := OpenTab("x", t.TempDir(), "", []string{"true"}); return err },
		"api":    func() error { return Focus(session) },
		"api ":   func() error { return Show("p") },
		"api  ":  func() error { return Float("x", []string{"true"}, nil, nil) },
	}
	for name, call := range calls {
		ended := make(chan error, 1)
		go func() { ended <- call() }()
		select {
		case err := <-ended:
			if err == nil || !strings.Contains(err.Error(), "rex "+strings.TrimSpace(name)+": no answer in") {
				t.Errorf("rex %s that hangs: %v", name, err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("rex %s that hangs: no end in 5 seconds", name)
		}
	}
}

// MarkTab names the pane and the mark each time: without them Rex toggles, or takes the tab in
// front. A pane or an app that is not there is no error, and anything else is, in Rex's words.
func TestMarkTab(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, unread := range []bool{true, false} {
		for name, tt := range map[string]struct{ ends, want string }{
			"it works":           {"exit 0", ""},
			"no app or no pane":  {`echo "Error: client target default not found: no app client is connected" >&2; exit 3`, ""},
			"an action too new":  {`echo "Error: unknown action" >&2; exit 1`, "the tab could not be marked in Rex: rex do: Error: unknown action"},
			"more apps than one": {`echo "Error: ambiguous" >&2; exit 2`, "the tab could not be marked in Rex: rex do: Error: ambiguous"},
		} {
			script := "#!/bin/sh\necho \"$*\" >\"" + dir + "/got\"\n" + tt.ends + "\n"
			if err := os.WriteFile(filepath.Join(dir, "rex"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			said := ""
			if err := MarkTab("p1", unread); err != nil {
				said = err.Error()
			}
			got, _ := os.ReadFile(filepath.Join(dir, "got"))
			if want := fmt.Sprintf("do client.tab.unread block_id=p1 unread=%v\n", unread); string(got) != want || said != tt.want {
				t.Errorf("%s: rex got %q and the error is %q; want %q and %q", name, got, said, want, tt.want)
			}
		}
	}
}

// A server without an app takes no mark, which is no error.
func TestMarkTabOnAServer(t *testing.T) {
	rextest.StartServer(t)
	if out, err := run("new", "one", "--shell=none", "--", "/bin/cat"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := MarkTab(newTab(t, "one", "/bin/cat"), false); err != nil {
		t.Error(err)
	}
}

// A shell that takes the place of a program in its tab has the program's process ID there, and what
// the program reported is not left to it.
func TestOpenTabAfterAProgramThatFailed(t *testing.T) {
	rextest.StartServer(t)
	t.Setenv("SHELL", "/bin/sh")
	if out, err := run("new", "one", "--shell=none", "--", "/bin/cat"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	fails := filepath.Join(t.TempDir(), "fails")
	pane, err := OpenTab("a tab", t.TempDir(), "", []string{"/bin/sh", "-c", `printf '\033]7501;state=done:app=claude-code\033\\'; until [ -e "$0" ]; do sleep 0.1; done; exit 1`, fails})
	if err != nil {
		t.Fatal(err)
	}
	lookFor(t, pane, func(Pane) bool { return true })
	if err := os.WriteFile(fails, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var found []Pane
	for range 100 {
		if found, err = Panes(claudeCode); err == nil && len(found) == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, there := processOn(pane); err != nil || len(found) != 0 || there != nil {
		t.Errorf("the look finds %+v, %v; want no pane with the program, and the tab still there: %v", found, err, there)
	}
}
