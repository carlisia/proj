package rex

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	server := exec.Command("rex", "server", "run", "--listen", socket)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = server.Process.Signal(os.Interrupt)
		_ = server.Wait()
	})
	for range 100 {
		if _, err := os.Stat(socket); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the Rex server did not start")
}

// stub answers the script's calls in place of the server. Its session s1 has a pane with
// Claude Code, an ended one, one that closed, and a shell; s2 closed after being listed.
const stub = `
local failing = "%"
rex.args.here = "shell"
rex.call = function(method, a)
  local what = method .. " " .. (a and a.method or "")
  if failing ~= "" and what:find(failing, 1, true) then return nil, "timed out (status=500 code=internal)" end
  if method == "session.list" then return {sessions = {{session_id = "s1"}, {session_id = "s2"}}} end
  if a.session_id == "s2" then return nil, "session s2 not found (status=404 code=session_not_found)" end
  if method == "session.attach" then return {} end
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
    return {records = {{effective_app = "claude-code", state = "blocked", msg = "approve  it", updated_at = "2026-12-24T10:00:00Z"}}}
  end
  if a.block_id == "ended" then
    return {records = {{program = "claude", command = {"claude", "--resume", "id2"}, owner = {pid = 99999999}}}}
  end
  return {records = {{program = "claude", command = {"claude", "--resume", "id1"}}}}
end
`

func TestFindPanes(t *testing.T) {
	startServer(t)
	want := Pane{ID: "claude", Session: "s1", Window: "w1", Here: true, Label: "A1 - claude"}
	seen := want
	seen.State, seen.Message = "blocked", "approve it"
	seen.Since = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	for failing, want := range map[string]*Pane{
		"":                       &seen,
		"program_status":         &want,
		"session.list ":          nil,
		"session.attach":         nil,
		"session.list_blocks":    nil,
		"program_resume_records": nil,
	} {
		t.Run(failing, func(t *testing.T) {
			got, err := findPanes(strings.Replace(stub, "%", failing, 1) + panesScript)
			if want == nil {
				if err == nil || !strings.Contains(err.Error(), "timed out") {
					t.Errorf("got %v, %v; want the error", got, err)
				}
				return
			}
			if err != nil || len(got) != 1 || got["id1"] != *want {
				t.Errorf("got %+v, %v; want %+v", got, err, *want)
			}
		})
	}
}

// A Watcher finds what findPanes finds, look after look and through one rex command, and makes
// a look with a command of its own when the script fails or its command has ended.
func TestWatcher(t *testing.T) {
	startServer(t)
	want, err := findPanes(strings.Replace(stub, "%", "", 1) + panesScript)
	if err != nil || len(want) != 1 {
		t.Fatalf("findPanes: %v, %v", want, err)
	}
	w := &Watcher{script: strings.Replace(stub, "%", "", 1) + panesScript}
	defer w.Close()
	var first *os.Process
	for look := range 4 {
		got, err := w.ClaudePanes()
		if err != nil || !maps.Equal(got, want) {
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
	if got, err := w.ClaudePanes(); err != nil || !maps.Equal(got, want) {
		t.Errorf("after the command ended: got %+v, %v", got, err)
	}
	if got, err := w.ClaudePanes(); err != nil || !maps.Equal(got, want) || w.cmd == nil || w.cmd.Process == first {
		t.Errorf("the look after that: got %+v, %v, and no other command", got, err)
	}

	failing := &Watcher{script: strings.Replace(stub, "%", "session.attach", 1) + panesScript}
	defer failing.Close()
	for look := range 2 {
		if got, err := failing.ClaudePanes(); err == nil || !strings.Contains(err.Error(), "timed out") {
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
		if _, err := gone.ClaudePanes(); err == nil {
			t.Errorf("look %d without a server: no error", look)
		}
	}
	if !gone.unfit {
		t.Error("a command that never answered is started again at every look")
	}
}

// The calls themselves, against a real server and for a pane that is gone.
func TestClaudePanesOnAServer(t *testing.T) {
	startServer(t)
	if _, err := ClaudePanes(); err == nil {
		t.Error("no error without a session, though this has to run in one")
	}
	for _, name := range []string{"one", "two"} {
		if out, err := exec.Command("rex", "new", name).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	if got, err := ClaudePanes(); err != nil || len(got) != 0 {
		t.Errorf("got %v, %v; want no panes", got, err)
	}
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
	was := callLimit
	callLimit = 300 * time.Millisecond
	t.Cleanup(func() { callLimit = was })
	pane := Pane{ID: "p", Session: "s", Window: "w", Here: true}
	calls := map[string]func() error{
		"do":     func() error { _, err := ClaudePanes(); return err },
		"focus":  func() error { return Focus(pane) },
		"block":  func() error { return Show("p") },
		"window": func() error { _, err := OpenTab("x", t.TempDir(), "", []string{"true"}); return err },
		"api":    func() error { return Float("x", []string{"true"}, nil) },
	}
	for name, call := range calls {
		ended := make(chan error, 1)
		go func() { ended <- call() }()
		select {
		case err := <-ended:
			if err == nil || !strings.Contains(err.Error(), "rex "+name+": no answer in") {
				t.Errorf("rex %s that hangs: %v", name, err)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("rex %s that hangs: no end in 5 seconds", name)
		}
	}
}
