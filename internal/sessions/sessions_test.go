package sessions

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/terminal/rex"
	"github.com/carlisia/rex-proj/internal/rextest"
)

func TestMain(m *testing.M) {
	if rextest.IsStandIn() {
		return
	}
	os.Exit(m.Run())
}

// madeUp puts a rex command first on the path.
func madeUp(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rex"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// findSessions makes a look on the server with a script before that of the look, which answers its
// calls.
func findSessions(t *testing.T, before string) (map[string]OpenSession, error) {
	t.Helper()
	t.Setenv("PROJ_TEST_BEFORE", before)
	return OpenSessions()
}

// stubbed has findSessions put its script before that of a look.
func stubbed(t *testing.T) {
	t.Helper()
	rextest.StartServer(t)
	path, err := exec.LookPath("rex")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROJ_TEST_REX", path)
	madeUp(t, `exec "$PROJ_TEST_REX" "$1" "$2" "$3" "$4" "$5" "$PROJ_TEST_BEFORE$6"`)
}

// readSessions makes a look that finds what a script found.
func readSessions(t *testing.T, found []byte) (map[string]OpenSession, error) {
	t.Helper()
	t.Setenv("PROJ_TEST_FOUND", string(found))
	madeUp(t, `printf '%s' "$PROJ_TEST_FOUND"`)
	return OpenSessions()
}

func TestFindSessions(t *testing.T) {
	stubbed(t)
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
			got, err := findSessions(t, strings.Replace(rextest.Stub, "%", failing, 1))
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
	stubbed(t)
	asked := `if a.method == "program_status" then`
	quiet := strings.Replace(rextest.Stub, asked, asked+" return {records = {}} end\n  if false then", 1)
	got, err := findSessions(t, strings.Replace(quiet, "%", "", 1))
	want := OpenSession{Pane: "claude", Claude: "id1", RexSession: "s1", Tab: "w1", Here: true, Active: true, Front: true, Label: "A1 - claude", Beside: []string{"closed", "ended"}, WithBoard: true}
	if err != nil || len(got) != 1 || !reflect.DeepEqual(got["id1"], want) {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
}

// A Claude Code that reports its status runs in its pane, whether or not Rex has a session to
// resume there. Such a pane goes by the session that Claude Code keeps for its process, and by
// its own ID when Claude Code keeps none or Rex does not name the process.
func TestSessionWithoutAResumeRecord(t *testing.T) {
	stubbed(t)
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	me := os.Getpid()
	const resumed = `return {records = {{program = "claude", command = {"claude", "--resume", "id1"}}}}`
	const own = `{effective_app = "claude-code", state = "blocked", kind = "permission", msg = "approve  it", `
	script := strings.Replace(strings.Replace(rextest.Stub, "%", "", 1), resumed, "return {records = {}}", 1)
	if !strings.Contains(rextest.Stub, resumed) || !strings.Contains(rextest.Stub, own) {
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
		got, err := findSessions(t, script)
		if err != nil || len(got) != 1 || !reflect.DeepEqual(got["claude"], want) {
			t.Errorf("got %+v, %v; want it under its pane's ID: %+v", got, err, want)
		}
	})

	script = strings.Replace(script, own, own+fmt.Sprintf("owner = {pid = %d}, ", me), 1)
	want.PID = me
	t.Run("a process without a session", func(t *testing.T) {
		got, err := findSessions(t, script)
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
		got, err := findSessions(t, script)
		if err != nil || len(got) != 1 || !reflect.DeepEqual(got["id1"], want) {
			t.Errorf("got %+v, %v; want it under its session's ID: %+v", got, err, want)
		}
	})

	// What another program reports makes no session of its pane.
	other := strings.ReplaceAll(script, `effective_app = "claude-code"`, `effective_app = "proj"`)
	if got, err := findSessions(t, other); err != nil || len(got) != 0 {
		t.Errorf("with the reports of another program: got %+v, %v; want no sessions", got, err)
	}
}

// Against a real server: a program that reports the status of Claude Code from the front of a
// pane makes a session of the pane, though Rex has no session to resume there. Rex keeps the
// report only while the program runs, so the pane is none once the program has ended.
func TestOpenSessionsByAReportOnAServer(t *testing.T) {
	rextest.StartServer(t)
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

// Switch says why it cannot look, and leaves a session that is not open alone.
func TestSwitchWithoutTheSession(t *testing.T) {
	rextest.StartServer(t)
	why := errors.New("no server")
	if open, err := Switch(func() (map[string]OpenSession, error) { return nil, why }, "id"); open || !errors.Is(err, why) || !strings.Contains(err.Error(), "cannot tell whether the session is open") {
		t.Errorf("a look that fails: %v, %v", open, err)
	}
	if open, err := Switch(func() (map[string]OpenSession, error) { return nil, nil }, "id"); open || err != nil {
		t.Errorf("a session that is not open: %v, %v", open, err)
	}
}

// The session's own record is the one without an ID, wherever it stands, and its kind counts
// only while it is blocked.
func TestReadSessions(t *testing.T) {
	read := func(records string) OpenSession {
		t.Helper()
		sessions, err := readSessions(t, []byte(`{"sessions":1,"panes":[{"resumes":"id1","records":[`+records+`]}]}`))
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
	sessions, err := readSessions(t, fmt.Appendf(nil, `{"sessions":1,"panes":[{"resumes":"id1","pid":%d},{"resumes":"id2"}]}`, me))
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
				sessions, err := readSessions(t, fmt.Appendf(nil, `{"sessions":1,"panes":[{"resumes":"id1","records":[`+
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
		return `{"resumes":"id1","block_id":"` + id + `","records":[{"effective_app":"claude-code","state":"` + state + `"}]}`
	}
	sessions, err := readSessions(t, []byte(`{"sessions":1,"panes":[`+pane("b1", "blocked")+","+pane("b2", "idle")+","+pane("b3", "working")+`]}`))
	want := map[string]OpenSession{
		"id1": {Pane: "b1", Claude: "id1", State: "blocked"},
		"b2":  {Pane: "b2", Claude: "id1", State: "idle"},
		"b3":  {Pane: "b3", Claude: "id1", State: "working"},
	}
	if err != nil || !reflect.DeepEqual(sessions, want) {
		t.Errorf("got %+v, %v; want %+v", sessions, err, want)
	}
}

// A tab's name and what its session asks for are one line, with nothing for a terminal to obey.
func TestReadSessionsOnOneLine(t *testing.T) {
	sessions, err := readSessions(t, []byte(`{"sessions":1,"panes":[{"resumes":"id1","label":"a\u0007tab","records":[`+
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
		sessions, err := readSessions(t, fmt.Appendf(nil, `{"sessions":1,"panes":[{"resumes":"id1","block_id":%q,"label":%q,"pid":%d}]}`, pane, label, me))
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

// What the user has in a prompt is told from what Claude Code suggests there, and /rex-proj-checkpoint is sent only
// where the user has nothing in it.
func TestTypeOnAServer(t *testing.T) {
	rextest.StartServer(t)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	if out, err := exec.Command("rex", "new", "one", "--shell=none", "--", "/bin/cat").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	// Any tab names the Rex session that this runs in.
	here, err := rex.OpenTab("here", t.TempDir(), "", []string{"/bin/cat"})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REX_BLOCK", here)
	for _, tt := range []struct{ odd, says, heard, prompt string }{
		{odd: "nothing", heard: "/rex-proj-checkpoint work/26"},
		{odd: "suggests", heard: "/rex-proj-checkpoint work/26"},
		{odd: "half-written", says: "its prompt has text in it", prompt: "runthe"},
		{odd: "chooses", says: "its prompt cannot be read"},
	} {
		t.Run(tt.odd, func(t *testing.T) {
			sent := filepath.Join(t.TempDir(), "sent")
			pane, err := rex.OpenTab(tt.odd, t.TempDir(), "", rextest.StandIn(t, tt.odd, sent))
			if err != nil {
				t.Fatal(err)
			}
			var p OpenSession
			for range 200 { // until it has drawn its prompt
				found, _ := OpenSessions()
				p = found[pane]
				if _, err := Prompt(p); err == nil || tt.odd == "chooses" && p.PID > 0 {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			err = Type(p, "/rex-proj-checkpoint work/26")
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
			if err := rex.CloseTab(p.RexPane()); err != nil {
				t.Error(err)
			}
		})
	}
}

// A Watcher finds the sessions that a look of its own finds.
func TestWatcher(t *testing.T) {
	stubbed(t)
	want, err := findSessions(t, strings.Replace(rextest.Stub, "%", "", 1))
	if err != nil || len(want) != 1 {
		t.Fatalf("a look: %v, %v", want, err)
	}
	// Its command has the script of the look inside another one, so the calls are answered there too.
	w := NewWatcher()
	defer w.Close()
	if got, err := w.OpenSessions(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
}
