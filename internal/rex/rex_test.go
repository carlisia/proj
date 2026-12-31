package rex

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/claude"
)

// startServer runs a Rex server of its own, which the rex command then uses.
func startServer(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("rex"); err != nil {
		t.Skip("needs the rex command")
	}
	// The path of a socket has to be short, which t.TempDir's is not.
	dir, err := os.MkdirTemp("/tmp", "proj")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "s")
	t.Setenv("HOME", dir)
	t.Setenv("REX_SERVER", "unix://"+socket)
	t.Setenv("REX_BLOCK", "gone")
	// The shell ends the server once its input closes, which it does with this process too.
	server := exec.Command("/bin/sh", "-c", `trap '' INT; rex server run --listen "$0" & read -r _; kill $!; wait`, socket)
	input, err := server.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = input.Close()
		_ = server.Wait()
	})
	// A busy computer can take seconds to start it.
	for range 600 {
		if _, err := os.Stat(socket); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the Rex server did not start")
}

func same(a, b OpenSession) bool { return reflect.DeepEqual(a, b) }

// stub answers the script's calls in place of the server. Its Rex session s1 has a pane with
// Claude Code, an ended one, one that closed, and a shell; s2 closed after being listed.
// Claude Code reports what it started in the background before it reports itself. The tab of
// s1 is up, and a command and an app are attached to it.
const stub = `
local failing = "%"
local clients = {{info = {kind = "cli"}}, {info = {kind = "app"}}}
rex.args.here = "shell"
rex.call = function(method, a)
  local what = method .. " " .. (a and a.method or "") .. " " .. (a and a.block_id or "")
  if failing ~= "" and what:find(failing, 1, true) then return nil, "timed out (status=500 code=internal)" end
  if method == "session.list" then return {sessions = {{session_id = "s1"}, {session_id = "s2"}}} end
  if a.session_id == "s2" then return nil, "session s2 not found (status=404 code=session_not_found)" end
  if method == "session.attach" then return {} end
  if method == "session.view" then return {active_window_id = "w1"} end
  if method == "session.list_clients" then return {clients = clients} end
  if method == "session.list_blocks" then
    local blocks = {}
    for i, id in ipairs({"closed", "claude", "shell", "ended"}) do
      blocks[i] = {block_id = id, window_id = "w1", label = "A1 - " .. id, creator_name = "com.superlogical.terminal"}
    end
    return {blocks = blocks}
  end
  if a.block_id == "closed" then return nil, "no such block (status=404 code=not_found)" end
  if a.block_id == "shell" then return {records = {}} end
  if a.method == "program_status" then
    return {records = {
      {id = "task/1", effective_app = "claude-code", state = "working", title = "npm run  dev", updated_at = "2026-12-24T11:00:00Z"},
      {id = "task/2", effective_app = "claude-code", state = "done", title = "go test", updated_at = "2026-12-24T11:00:00Z"},
      {id = "task/3", effective_app = "claude-code", state = "working", msg = "watch the log"},
      {id = "task/4", effective_app = "claude-code", state = "working"},
      {id = "task/5", effective_app = "claude-code", state = "blocked", kind = "permission", title = "review the  diff", msg = "approve  Bash", updated_at = "2026-12-24T11:30:00Z"},
      {effective_app = "proj", state = "idle"},
      {effective_app = "claude-code", state = "blocked", kind = "permission", msg = "approve  it", updated_at = "2026-12-24T10:00:00Z"},
    }}
  end
  if a.block_id == "ended" then
    return {records = {{program = "claude", command = {"claude", "--resume", "id2"}, owner = {pid = 99999999}}}}
  end
  return {records = {{program = "claude", command = {"claude", "--resume", "id1"}}}}
end
`

func TestFindSessions(t *testing.T) {
	startServer(t)
	want := OpenSession{Pane: "claude", Claude: "id1", RexSession: "s1", Tab: "w1", Here: true, Active: true, Front: true, Label: "A1 - claude", Beside: []string{"closed", "ended"}, WithBoard: true}
	seen := want
	seen.State, seen.Kind, seen.Message = "blocked", "permission", "approve it"
	// A worker has the time of its record, and none where Rex has none.
	began := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	seen.Workers = []Worker{
		{Name: "npm run dev", State: "working", Since: began}, {Name: "watch the log", State: "working"}, {Name: unnamed, State: "working"},
		{Name: "review the diff", State: "blocked", Note: "approve Bash", Since: began.Add(30 * time.Minute)},
	}
	seen.Since = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	// Rex not saying who is attached costs no look: the tab then counts as not in front.
	unwatched := seen
	unwatched.Front = false
	// Neither does Rex not saying what a pane with a session to resume reports. The reports
	// of any other pane are what tells whether Claude Code runs there.
	for failing, want := range map[string]*OpenSession{
		"":                       &seen,
		"program_status claude":  &want,
		"program_status shell":   nil,
		"session.list_clients":   &unwatched,
		"session.list ":          nil,
		"session.attach":         nil,
		"session.list_blocks":    nil,
		"program_resume_records": nil,
	} {
		t.Run(failing, func(t *testing.T) {
			got, err := findSessions(strings.Replace(stub, "%", failing, 1) + panesScript)
			if want == nil {
				if err == nil || !strings.Contains(err.Error(), "timed out") {
					t.Errorf("got %v, %v; want the error", got, err)
				}
				return
			}
			if err != nil || len(got) != 1 || !reflect.DeepEqual(got["id1"], *want) {
				t.Errorf("got %+v, %v; want %+v", got, err, *want)
			}
		})
	}
}

// Rex answers with an empty list for a session that has reported nothing. The script hands
// that over as no records at all: an empty table of its own would read as {}, not as a list.
func TestSessionWithoutAReport(t *testing.T) {
	startServer(t)
	asked := `if a.method == "program_status" then`
	quiet := strings.Replace(stub, asked, asked+" return {records = {}} end\n  if false then", 1)
	got, err := findSessions(strings.Replace(quiet, "%", "", 1) + panesScript)
	want := OpenSession{Pane: "claude", Claude: "id1", RexSession: "s1", Tab: "w1", Here: true, Active: true, Front: true, Label: "A1 - claude", Beside: []string{"closed", "ended"}, WithBoard: true}
	if err != nil || len(got) != 1 || !reflect.DeepEqual(got["id1"], want) {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
}

// A Claude Code that reports its status runs in its pane, whether or not Rex has a session to
// resume there. Such a pane goes by the session that Claude Code keeps for its process, and by
// its own ID when Claude Code keeps none or Rex does not name the process.
func TestSessionWithoutAResumeRecord(t *testing.T) {
	startServer(t)
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	me := os.Getpid()
	const resumed = `return {records = {{program = "claude", command = {"claude", "--resume", "id1"}}}}`
	const own = `{effective_app = "claude-code", state = "blocked", kind = "permission", msg = "approve  it", `
	script := strings.Replace(strings.Replace(stub, "%", "", 1), resumed, "return {records = {}}", 1)
	if !strings.Contains(stub, resumed) || !strings.Contains(stub, own) {
		t.Fatal("the stub has changed")
	}
	want := OpenSession{Pane: "claude", RexSession: "s1", Tab: "w1", Here: true, Active: true, Front: true, Label: "A1 - claude", Beside: []string{"closed", "ended"}, WithBoard: true}
	want.State, want.Kind, want.Message = "blocked", "permission", "approve it"
	began := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	want.Workers = []Worker{
		{Name: "npm run dev", State: "working", Since: began}, {Name: "watch the log", State: "working"}, {Name: unnamed, State: "working"},
		{Name: "review the diff", State: "blocked", Note: "approve Bash", Since: began.Add(30 * time.Minute)},
	}
	want.Since = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	t.Run("no process", func(t *testing.T) {
		got, err := findSessions(script + panesScript)
		if err != nil || len(got) != 1 || !reflect.DeepEqual(got["claude"], want) {
			t.Errorf("got %+v, %v; want it under its pane's ID: %+v", got, err, want)
		}
	})

	script = strings.Replace(script, own, own+fmt.Sprintf("owner = {pid = %d}, ", me), 1)
	want.PID = me
	t.Run("a process without a session", func(t *testing.T) {
		got, err := findSessions(script + panesScript)
		if err != nil || len(got) != 1 || !reflect.DeepEqual(got["claude"], want) {
			t.Errorf("got %+v, %v; want it under its pane's ID: %+v", got, err, want)
		}
	})

	if err := os.Mkdir(filepath.Join(config, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	record := fmt.Appendf(nil, `{"pid":%d,"sessionId":"id1"}`, me)
	if err := os.WriteFile(filepath.Join(config, "sessions", fmt.Sprint(me)+".json"), record, 0o600); err != nil {
		t.Fatal(err)
	}
	want.Claude = "id1"
	t.Run("a process with a session", func(t *testing.T) {
		got, err := findSessions(script + panesScript)
		if err != nil || len(got) != 1 || !reflect.DeepEqual(got["id1"], want) {
			t.Errorf("got %+v, %v; want it under its session's ID: %+v", got, err, want)
		}
	})

	// What another program reports makes no session of its pane.
	other := strings.ReplaceAll(script, `effective_app = "claude-code"`, `effective_app = "proj"`)
	if got, err := findSessions(other + panesScript); err != nil || len(got) != 0 {
		t.Errorf("with the reports of another program: got %+v, %v; want no sessions", got, err)
	}
}

// A tab is in front when an app shows its Rex session: not a command, not an agent, and not a
// client that Rex has lost.
func TestFrontTakesAnApp(t *testing.T) {
	startServer(t)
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
		script := strings.Replace(strings.Replace(stub, "%", "", 1), "local clients = "+app, "local clients = "+clients, 1)
		got, err := findSessions(script + panesScript)
		if err != nil || !got["id1"].Active || got["id1"].Front != want {
			t.Errorf("with clients %s: front %v, active %v, %v; want front %v", clients, got["id1"].Front, got["id1"].Active, err, want)
		}
	}
}

// A pane is hidden when something of its own tab is over it, or its own layer is minimized. The
// focus of its tab is on a board when the pane there reports as one.
func TestAPaneUnderAnother(t *testing.T) {
	startServer(t)
	const view = `return {active_window_id = "w1"}`
	const reports = `if a.block_id == "shell" then return {records = {}} end`
	if !strings.Contains(stub, view) || !strings.Contains(stub, reports) {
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
		script := strings.Replace(stub, "%", "", 1)
		script = strings.Replace(script, view, `return {active_window_id = "w1", windows = {{window_id = "w0", layers = {}}, {window_id = "w1", `+tt.window+`}}}`, 1)
		script = strings.Replace(script, reports, `if a.block_id == "shell" then return {records = {{effective_app = "proj", state = "idle"}}} end`, 1)
		got, err := findSessions(script + panesScript)
		if one := got["id1"]; err != nil || len(got) != 1 || !one.Front || one.Hidden != tt.hidden || one.OnBoard != tt.onBoard {
			t.Errorf("%s: %v, hidden %v and on a board %v; want %v and %v", what, err, one.Hidden, one.OnBoard, tt.hidden, tt.onBoard)
		}
	}
}

// A Watcher finds what findSessions finds, look after look and through one rex command, and makes
// a look with a command of its own when the script fails or its command has ended.
func TestWatcher(t *testing.T) {
	startServer(t)
	want, err := findSessions(strings.Replace(stub, "%", "", 1) + panesScript)
	if err != nil || len(want) != 1 {
		t.Fatalf("findSessions: %v, %v", want, err)
	}
	w := &Watcher{script: strings.Replace(stub, "%", "", 1) + panesScript}
	defer w.Close()
	var first *os.Process
	for look := range 4 {
		got, err := w.OpenSessions()
		if err != nil || !maps.EqualFunc(got, want, same) {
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
	if got, err := w.OpenSessions(); err != nil || !maps.EqualFunc(got, want, same) {
		t.Errorf("after the command ended: got %+v, %v", got, err)
	}
	if got, err := w.OpenSessions(); err != nil || !maps.EqualFunc(got, want, same) || w.cmd == nil || w.cmd.Process == first {
		t.Errorf("the look after that: got %+v, %v, and no other command", got, err)
	}

	failing := &Watcher{script: strings.Replace(stub, "%", "session.attach", 1) + panesScript}
	defer failing.Close()
	for look := range 2 {
		if got, err := failing.OpenSessions(); err == nil || !strings.Contains(err.Error(), "timed out") {
			t.Errorf("look %d of a script that fails: got %v, %v; want the error of findSessions", look, got, err)
		}
	}
	if failing.cmd == nil {
		t.Error("a script that failed ended its command")
	}

	t.Setenv("REX_SERVER", "unix:///tmp/proj-no-such-server")
	gone := new(Watcher)
	defer gone.Close()
	for look := range 2 {
		if _, err := gone.OpenSessions(); err == nil {
			t.Errorf("look %d without a server: no error", look)
		}
	}
	if !time.Now().Before(gone.again) {
		t.Error("a command that never answered is started again at every look")
	}
}

// The calls themselves, against a real server and for a pane that is gone.
func TestOpenSessionsOnAServer(t *testing.T) {
	startServer(t)
	if _, err := OpenSessions(); err == nil {
		t.Error("no error without a session, though this has to run in one")
	}
	for _, name := range []string{"one", "two"} {
		if out, err := exec.Command("rex", "new", name).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	if got, err := OpenSessions(); err != nil || len(got) != 0 {
		t.Errorf("got %v, %v; want no sessions", got, err)
	}
}

// Against a real server: a program that reports the status of Claude Code from the front of a
// pane makes a session of the pane, though Rex has no session to resume there. Rex keeps the
// report only while the program runs, so the pane is none once the program has ended.
func TestOpenSessionsByAReportOnAServer(t *testing.T) {
	startServer(t)
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	if out, err := exec.Command("rex", "new", "one").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	// The report is an escape sequence of Rex's Program Status Protocol.
	const reporter = `printf '\033]7501;state=working:app=claude-code\033\\'; exec sleep 600`
	if out, err := exec.Command("rex", "run", "-s", "one", "--shell=none", "--", "/bin/sh", "-c", reporter).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	look := func(want int) map[string]OpenSession {
		t.Helper()
		var got map[string]OpenSession
		var err error
		for range 100 {
			if got, err = OpenSessions(); err != nil || len(got) == want {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if err != nil || len(got) != want {
			t.Fatalf("got %+v, %v; want %d sessions", got, err, want)
		}
		return got
	}
	var session OpenSession
	for id, found := range look(1) {
		if session = found; id != session.Pane || session.State != "working" || session.PID <= 0 || session.RexSession == "" {
			t.Fatalf("got %+v under %q; want a working session with a process, under its pane's ID", session, id)
		}
	}

	// Claude Code names the session of that process.
	if err := os.Mkdir(filepath.Join(config, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	record := fmt.Appendf(nil, `{"pid":%d,"sessionId":"id1"}`, session.PID)
	if err := os.WriteFile(filepath.Join(config, "sessions", fmt.Sprint(session.PID)+".json"), record, 0o600); err != nil {
		t.Fatal(err)
	}
	session.Claude = "id1"
	if got := look(1); !reflect.DeepEqual(got["id1"], session) {
		t.Errorf("got %+v; want the same one under its session's ID: %+v", got, session)
	}

	if err := syscall.Kill(session.PID, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	look(0)
}

// A tab goes away with a command that ended well, and stays with a shell after a failure.
func TestOpenTabAfterItsCommand(t *testing.T) {
	startServer(t)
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
	startServer(t)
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
	p1 := OpenSession{Pane: "p1", RexSession: "s1", Tab: "w1", Here: true}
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
					open, err := Switch(func() (map[string]OpenSession, error) { return map[string]OpenSession{"id1": p1}, nil }, "id1")
					if !open {
						t.Error("Switch did not find the session")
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
				if got := strings.Join(strings.Fields(string(starts)), " "); got != want {
					t.Errorf("%s started %q, want %q", way, got, want)
				}
			}
		})
	}
}

// Switch says why it cannot look, and leaves a session that is not open alone.
func TestSwitchWithoutTheSession(t *testing.T) {
	startServer(t)
	why := errors.New("no server")
	if open, err := Switch(func() (map[string]OpenSession, error) { return nil, why }, "id"); open || !errors.Is(err, why) || !strings.Contains(err.Error(), "cannot tell whether the session is open") {
		t.Errorf("a look that fails: %v, %v", open, err)
	}
	if open, err := Switch(func() (map[string]OpenSession, error) { return nil, nil }, "id"); open || err != nil {
		t.Errorf("a session that is not open: %v, %v", open, err)
	}
}

// The calls themselves, against a real server without an app, for tabs in this Rex session and in
// another one.
func TestFocusOnAServer(t *testing.T) {
	startServer(t)
	t.Setenv("SHELL", "/bin/sh")
	active := func(session string) string {
		t.Helper()
		var v view
		if err := query(&v, "api", "call", "-s", session, "session.view"); err != nil {
			t.Fatal(err)
		}
		return v.Active
	}
	at := map[string]OpenSession{}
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
			for _, here := range []string{front.Pane, "block:01a2cafa-acf2-7c7b-a283-4fd046f1c969"} {
				newTab(t, name, "/bin/cat")
				was := os.Getenv("REX_BLOCK")
				_ = os.Setenv("REX_BLOCK", here)
				open, err := Switch(func() (map[string]OpenSession, error) { return map[string]OpenSession{"id": p}, nil }, "id")
				_ = os.Setenv("REX_BLOCK", was)
				if !open || !shown(err) || active(name) != p.Tab {
					t.Errorf("Switch in %s from %s: %v, %v, with tab %s in front", name, here, open, err, active(name))
				}
			}
		}
		if err := Show(p.Pane); !shown(err) {
			t.Errorf("Show in %s: %v", name, err)
		}
		if out, err := run("block", "close", p.Pane, "-s", name); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		for range 100 {
			if _, err := processOn(p.Pane); err != nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if err := Focus(p); !errors.Is(err, ErrClosed) {
			t.Errorf("Focus in %s on a pane that is gone: %v", name, err)
		}
		if err := Show(p.Pane); err == nil || err.Error() != "the tab has closed again" {
			t.Errorf("Show in %s of a pane that is gone: %v", name, err)
		}
		if on, err := FocusRunning(p.Pane); on || err != nil {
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
	session := OpenSession{Pane: "p", RexSession: "s", Tab: "w", Here: true}
	calls := map[string]func() error{
		"do":     func() error { _, err := OpenSessions(); return err },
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

// The session's own record is the one without an ID, wherever it stands, and its kind counts
// only while it is blocked.
func TestReadSessions(t *testing.T) {
	read := func(records string) OpenSession {
		t.Helper()
		sessions, err := readSessions([]byte(`{"sessions":1,"panes":[{"claude":"id1","records":[` + records + `]}]}`))
		if err != nil {
			t.Fatal(err)
		}
		return sessions["id1"]
	}
	own := func(state, more string) string {
		return `{"effective_app":"claude-code","state":"` + state + `"` + more + `}`
	}
	worker := func(id, state, title string) string {
		return `{"id":"` + id + `","effective_app":"claude-code","state":"` + state + `","title":"` + title + `"}`
	}
	for name, tt := range map[string]struct {
		records string
		want    OpenSession
	}{
		"only the session":             {own("done", ""), OpenSession{State: "done"}},
		"a worker before the session":  {worker("a", "working", "serve") + "," + own("done", ""), OpenSession{State: "done", Workers: []Worker{{Name: "serve", State: "working"}}}},
		"a worker after the session":   {own("idle", "") + "," + worker("a", "working", "serve"), OpenSession{State: "idle", Workers: []Worker{{Name: "serve", State: "working"}}}},
		"a worker that ended":          {own("done", "") + "," + worker("a", "done", "serve") + "," + worker("b", "error", "x"), OpenSession{State: "done"}},
		"a worker without the session": {worker("a", "working", "serve"), OpenSession{Workers: []Worker{{Name: "serve", State: "working"}}}},
		"a worker that waits":          {own("working", "") + "," + worker("a", "blocked", "review"), OpenSession{State: "working", Workers: []Worker{{Name: "review", State: "blocked"}}}},
		"a worker that waits unnamed":  {`{"id":"a","effective_app":"claude-code","state":"blocked","msg":"approve Bash"},` + own("idle", ""), OpenSession{State: "idle", Workers: []Worker{{Name: unnamed, State: "blocked", Note: "approve Bash"}}}},
		"a question":                   {own("blocked", `,"kind":"question","msg":"Which one?"`), OpenSession{State: "blocked", Kind: "question", Message: "Which one?"}},
		"a kind left on a report":      {own("working", `,"kind":"permission"`), OpenSession{State: "working"}},
		"another program's report":     {`{"effective_app":"proj","state":"blocked"},` + own("working", ""), OpenSession{State: "working"}},
		"no report":                    {"", OpenSession{}},
	} {
		t.Run(name, func(t *testing.T) {
			tt.want.Claude = "id1"
			if got := read(tt.records); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}

	// A pane names the process of its Claude Code, when Rex gives it.
	me := os.Getpid()
	sessions, err := readSessions(fmt.Appendf(nil, `{"sessions":1,"panes":[{"claude":"id1","pid":%d},{"claude":"id2"}]}`, me))
	if err != nil || sessions["id1"].PID != me || sessions["id2"].PID != 0 {
		t.Errorf("the sessions name the processes %d and %d, want %d and none: %v", sessions["id1"].PID, sessions["id2"].PID, me, err)
	}
}

// The ID of a worker tells a shell command from every other kind, whatever its state.
func TestReadSessionsTellsAShell(t *testing.T) {
	for name, tt := range map[string]struct {
		id    string
		shell bool
	}{
		"a command in the background": {"bd145y3mc", true},
		"a monitor of a websocket":    {"sgzi1g681", false},
		"a subagent":                  {"af7c5950f5a82cef5", false},
		"a workflow":                  {"wc7db5gp0", false},
		"a word that starts with b":   {"build", false},
		"a longer ID":                 {"bd145y3mc0", false},
		"a path":                      {"task/bd145y3mc", false},
		"a path under a command":      {"bd145y3mc/1", false},
		"capitals":                    {"bD145Y3MC", false},
	} {
		t.Run(name, func(t *testing.T) {
			for _, state := range []string{"working", "blocked"} {
				sessions, err := readSessions(fmt.Appendf(nil, `{"sessions":1,"panes":[{"claude":"id1","records":[`+
					`{"id":%q,"effective_app":"claude-code","state":%q,"title":"steep the tea"}]}]}`, tt.id, state))
				want := []Worker{{Name: "steep the tea", State: state, Shell: tt.shell}}
				if got := sessions["id1"].Workers; err != nil || !reflect.DeepEqual(got, want) {
					t.Errorf("%s: got %+v, %v; want %+v", state, got, err, want)
				}
			}
		})
	}
}

// A session that is open in several panes has one of them under its ID and each other one
// under that pane's own, so that none hides what another waits for.
func TestReadSessionsOnSeveralPanes(t *testing.T) {
	pane := func(id, state string) string {
		return `{"claude":"id1","block_id":"` + id + `","records":[{"effective_app":"claude-code","state":"` + state + `"}]}`
	}
	sessions, err := readSessions([]byte(`{"sessions":1,"panes":[` + pane("b1", "blocked") + "," + pane("b2", "idle") + "," + pane("b3", "working") + `]}`))
	want := map[string]OpenSession{
		"id1": {Pane: "b1", Claude: "id1", State: "blocked"},
		"b2":  {Pane: "b2", Claude: "id1", State: "idle"},
		"b3":  {Pane: "b3", Claude: "id1", State: "working"},
	}
	if err != nil || !reflect.DeepEqual(sessions, want) {
		t.Errorf("got %+v, %v; want %+v", sessions, err, want)
	}
}

// What Rex gives in text is shown as one line, with nothing in it for a terminal to obey.
func TestOneLine(t *testing.T) {
	for text, want := range map[string]string{
		"two  words\n and\tmore":                   "two words and more",
		"red \x1b[31mink\x1b[0m":                   "red ink",
		"a title \x1b]0;evil\a ends":               "a title ends",
		"bell\aname":                               "bell name",
		"shift\x0eout":                             "shift out",
		"back\b\bspace":                            "back space",
		"del\x7fete":                               "del ete",
		"c1 csi \u009b31mred":                      "c1 csi 31mred",
		"next\u0085line":                           "next line",
		"rm \u202egnp.x\u202c \u2067a\u2069\u200f": "rm gnp.x a",
		"a joined \U0001f469\u200d\U0001f4bb":      "a joined \U0001f469\u200d\U0001f4bb",
	} {
		if got := claude.OneLine(text); got != want {
			t.Errorf("%q becomes %q; want %q", text, got, want)
		}
	}
	// A tab's name and what its session asks for come that way.
	sessions, err := readSessions([]byte(`{"sessions":1,"panes":[{"claude":"id1","label":"a\u0007tab","records":[` +
		`{"effective_app":"claude-code","state":"blocked","msg":"approve Bash: printf '\u0008\u009b'"}]}]}`))
	if got := sessions["id1"]; err != nil || got.Label != "a tab" || got.Message != "approve Bash: printf ' '" {
		t.Errorf("the session has the label %q and the message %q: %v", got.Label, got.Message, err)
	}
}

// A label that Rex gives a pane by itself is none, and the session then has the folder that Claude
// Code runs in. Any other label stays, one with the name of another pane too.
func TestLabelsThatNobodyGave(t *testing.T) {
	const pane = "11111111-1111-7111-8111-111111111111"
	config, me := t.TempDir(), os.Getpid()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	if err := os.Mkdir(filepath.Join(config, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	record := fmt.Appendf(nil, `{"pid":%d,"sessionId":"id1","cwd":"/work/tides"}`, me)
	if err := os.WriteFile(filepath.Join(config, "sessions", fmt.Sprint(me)+".json"), record, 0o600); err != nil {
		t.Fatal(err)
	}
	for label, want := range map[string]string{
		"shell": "", "Block 11111111": "", "": "",
		"Block 89abcdef": "Block 89abcdef", "Shell": "Shell", "shell scripts": "shell scripts", "A1 - shell": "A1 - shell", "tides": "tides",
	} {
		sessions, err := readSessions(fmt.Appendf(nil, `{"sessions":1,"panes":[{"claude":"id1","block_id":%q,"label":%q,"pid":%d}]}`, pane, label, me))
		dir := ""
		if want == "" {
			dir = "/work/tides"
		}
		if got := sessions["id1"]; err != nil || got.Label != want || got.Dir != dir {
			t.Errorf("the label %q is %q, in the folder %q, want %q in %q: %v", label, got.Label, got.Dir, want, dir, err)
		}
	}
}

func TestCount(t *testing.T) {
	session := OpenSession{Workers: []Worker{{Name: "a", State: "working"}, {Name: "b", State: "blocked"}, {Name: "c", State: "working"}}}
	for state, want := range map[string]int{"working": 2, "blocked": 1, "idle": 0} {
		if got := session.Count(state); got != want {
			t.Errorf("%d workers are %s, want %d", got, state, want)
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
	startServer(t)
	if out, err := run("new", "one", "--shell=none", "--", "/bin/cat"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := MarkTab(newTab(t, "one", "/bin/cat"), false); err != nil {
		t.Error(err)
	}
}
