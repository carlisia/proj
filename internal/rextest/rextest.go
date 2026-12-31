// Package rextest gives a test a Rex server of its own, and a stand-in for Claude Code to run there.
package rextest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/term"
)

// StartServer runs a Rex server of its own, which the rex command then uses.
func StartServer(t *testing.T) {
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

// Stub answers the script's calls in place of the server. Its Rex session s1 has a pane with
// Claude Code, an ended one, one that closed, and a shell; s2 closed after being listed.
// Claude Code reports what it started in the background before it reports itself. The tab of
// s1 is up, and a command and an app are attached to it.
const Stub = `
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

// asClaude is set for a process that stands in for Claude Code, to what is odd about it, and
// heard names the file that it notes in what it is sent.
const (
	asClaude = "PROJ_TEST_AS_CLAUDE"
	heard    = "PROJ_TEST_HEARD"
)

// StandIn returns the command of a stand-in for Claude Code, with what is odd about it. It notes in a
// file what it is sent. The command is the test binary, whose TestMain has to call IsStandIn.
func StandIn(t *testing.T, odd, notes string) []string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return []string{"/usr/bin/env", asClaude + "=" + odd, heard + "=" + notes, self}
}

// IsStandIn reports whether this process was a stand-in for Claude Code, once that has ended.
func IsStandIn() bool {
	odd := os.Getenv(asClaude)
	if odd != "" {
		standIn(odd)
	}
	return odd != ""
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
