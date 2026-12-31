package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

const old = "11111111-1111-1111-1111-111111111111"

// asSleeper is set for a process that only has to be there, under whatever name and arguments.
const asSleeper = "PROJ_TEST_AS_SLEEPER"

// The test binary stands in for the rex command when it runs under that name.
func TestMain(m *testing.M) {
	if os.Getenv(asSleeper) != "" {
		time.Sleep(time.Minute)
		return
	}
	if filepath.Base(os.Args[0]) == "rex" {
		os.Exit(fakeRex(os.Args[1:], os.Stdout))
	}
	os.Exit(m.Run())
}

// fakeRex has one pane per file in $FAKE_REX/panes, named after its Claude Code session. The text
// of that file is the state that the session reports, or empty for none. A
// call that contains the text in $FAKE_REX/fail fails. New tabs are listed in
// $FAKE_REX/tabs, and floating panes are files in $FAKE_REX/layers. With $FAKE_REX/closed,
// the panes are listed and cannot be focused, as ones that closed a moment ago.
// The file of a floating pane holds its state, its block is "pane-" and the name of the file,
// and what was asked for the last one is in $FAKE_REX/floated.
//
// As in Rex, the server's active tab, $FAKE_REX/active, and the one that the app shows,
// $FAKE_REX/screen, are apart: focus and new tabs change the first, session.select both.
func fakeRex(args []string, out io.Writer) int {
	dir, line := os.Getenv("FAKE_REX"), strings.Join(args, " ")
	if fail, err := os.ReadFile(filepath.Join(dir, "fail")); err == nil && strings.Contains(line, string(fail)) {
		fmt.Fprintln(os.Stderr, "Error: timed out")
		return 1
	}
	// A script that calls one method after another, see talk in internal/integrations/terminal/rex.
	if strings.HasPrefix(line, "do -s ") {
		for asks := json.NewDecoder(os.Stdin); ; {
			var ask struct {
				Method string          `json:"method"`
				Input  json.RawMessage `json:"input"`
			}
			if asks.Decode(&ask) != nil {
				return 0
			}
			var found bytes.Buffer
			switch fakeRex([]string{"api", "call", "-s", args[2], ask.Method, string(ask.Input)}, &found) {
			case 0:
				fmt.Fprintf(out, "{\"found\":%s}\n", bytes.TrimSpace(found.Bytes()))
			case 3:
				fmt.Fprintln(out, `{"failed":"gone (code=not_found)"}`)
			default:
				fmt.Fprintln(out, `{"failed":"timed out"}`)
			}
		}
	}
	names := func(folder string) (all []string) {
		entries, _ := os.ReadDir(filepath.Join(dir, folder))
		for _, e := range entries {
			all = append(all, e.Name())
		}
		return all
	}
	set := func(name, text string) { _ = os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644) }
	var answer any = map[string]any{}
	switch {
	case strings.HasPrefix(line, "do --json"):
		panes := []map[string]any{}
		for _, pane := range names("panes") {
			state, _ := os.ReadFile(filepath.Join(dir, "panes", pane))
			records := []map[string]string{{"effective_app": "claude-code", "state": string(state)}}
			panes = append(panes, map[string]any{"resumes": pane, "block_id": pane, "session_id": "s1", "window_id": "w-" + pane, "here": true, "records": records})
		}
		answer = map[string]any{"sessions": 1, "panes": panes}
		if _, err := os.Stat(filepath.Join(dir, "empty")); err == nil {
			answer = map[string]any{"sessions": 0}
		}
	case strings.HasPrefix(line, "block call -s tab"), strings.HasPrefix(line, "api call -s tab") && strings.Contains(line, "block.method"):
		shell, err := os.ReadFile(filepath.Join(dir, "tab"))
		if err != nil {
			return 3
		}
		answer = map[string]any{"child": map[string]string{"argv0": string(shell)}}
	case strings.HasPrefix(line, "block call "):
		if _, err := os.Stat(filepath.Join(dir, "closed")); err == nil {
			return 3
		}
	case strings.Contains(line, "session.focus_block"):
		if _, err := os.Stat(filepath.Join(dir, "closed")); err == nil {
			return 3
		}
		var on struct {
			Pane string `json:"block_id"`
		}
		if json.Unmarshal([]byte(args[len(args)-1]), &on) != nil {
			return 1
		}
		set("active", "w-"+on.Pane)
	case strings.Contains(line, "client.list"):
		if _, err := os.Stat(filepath.Join(dir, "no app")); err != nil {
			answer = map[string]any{"clients": []any{map[string]string{"client_id": "app", "connection_state": "connected"}}}
		}
	case strings.Contains(line, "client.perform"):
		var ask struct {
			Action string
			Args   struct {
				Session string `json:"session_id"`
				Window  string `json:"window_id"`
			}
		}
		if json.Unmarshal([]byte(args[len(args)-1]), &ask) != nil || ask.Action != "session.select" || ask.Args.Session != "s1" {
			return 1
		}
		set("active", ask.Args.Window)
		set("screen", ask.Args.Window)
	case strings.HasPrefix(line, "do session.select"):
		if _, err := os.Stat(filepath.Join(dir, "no app")); err == nil {
			return 3
		}
		_, window, _ := strings.Cut(line, "session_id=s1 window_id=")
		set("active", window)
		set("screen", window)
	case strings.HasPrefix(line, "window new"):
		made, _ := os.ReadFile(filepath.Join(dir, "tabs"))
		tab := fmt.Sprintf("tab%d", strings.Count(string(made), "\n")+1)
		set("active", "w-"+tab)
		answer = map[string]any{"block_ids": []string{tab}}
		if _, err := os.Stat(filepath.Join(dir, "silent")); err == nil {
			answer = map[string]any{}
		}
		f, _ := os.OpenFile(filepath.Join(dir, "tabs"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		at := slices.Index(args, "claude")
		fmt.Fprintln(f, args[4], args[at+2])
		set("note", args[at-1])
	case strings.Contains(line, "session.view"):
		layers := []any{map[string]any{"kind": "tiled", "blocks": []any{map[string]string{"block_id": os.Getenv("REX_BLOCK")}}}}
		for _, id := range names("layers") {
			state, _ := os.ReadFile(filepath.Join(dir, "layers", id))
			layers = append(layers, map[string]any{"layer_id": id, "kind": "floating", "state": string(state), "blocks": []any{map[string]string{"block_id": "pane-" + id, "label": "Projects"}}})
		}
		windows := []any{map[string]any{"window_id": "w", "layers": layers}}
		if id := args[3]; strings.HasPrefix(id, "tab") {
			windows = append(windows, map[string]any{"window_id": "w-" + id, "layers": []any{map[string]any{"blocks": []any{map[string]string{"block_id": id}}}}})
		}
		answer = map[string]any{"session_id": "s1", "active_window_id": "w", "windows": windows}
	case strings.Contains(line, "session.new_layer"):
		set(filepath.Join("layers", fmt.Sprint(os.Getpid())), "")
		set("floated", args[len(args)-1])
	case strings.Contains(line, "session.set_layer_state"):
		var to struct {
			Layer string `json:"layer_id"`
			State string `json:"state"`
		}
		if json.Unmarshal([]byte(args[len(args)-1]), &to) != nil {
			return 1
		}
		set(filepath.Join("layers", to.Layer), strings.TrimPrefix(to.State, "normal"))
	}
	_ = json.NewEncoder(out).Encode(answer)
	return 0
}

type world struct {
	t         *testing.T
	fake, cwd string
	p         project.Project
}

// newWorld has one project, whose recorded session can be resumed and is not open.
func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, fake: t.TempDir(), cwd: t.TempDir()}
	workspace, config, bin := t.TempDir(), t.TempDir(), t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(bin, "rex")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("FAKE_REX", w.fake)
	t.Setenv("GORACE", "atexit_sleep_ms=0") // or every call of the fake takes a second with -race
	t.Setenv("REX_BLOCK", "here")
	t.Setenv("REXPROJ", workspace)
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	w.write(filepath.Join(config, "projects", "-w", old+".jsonl"), fmt.Sprintf("{\"cwd\":%q}\n", w.cwd))
	w.write(filepath.Join(w.fake, "panes", "other"), "")
	w.write(filepath.Join(w.fake, "layers", "x"), "")
	if err := os.Remove(filepath.Join(w.fake, "layers", "x")); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(workspace, "P-001 x")
	w.write(filepath.Join(dir, "README.md"), "---\nstatus: active\nclaude_session: "+old+"\nclaude_cwd: "+w.cwd+"\n---\n# X\n")
	w.p = w.load(dir)
	return w
}

func (w *world) write(path, text string) {
	w.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) load(dir string) project.Project {
	w.t.Helper()
	p, err := project.Load(dir)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

// open opens a project. When that succeeds, the app has to show the tab with the focus.
func (w *world) open(p project.Project, fresh bool) error {
	w.t.Helper()
	err := open(io.Discard, sessions.OpenSessions, p, fresh)
	_, noApp := os.Stat(filepath.Join(w.fake, "no app"))
	if active := w.read("active"); err == nil && noApp != nil && (active == "" || w.read("screen") != active) {
		w.t.Errorf("the app shows %q while %q has the focus", w.read("screen"), active)
	}
	return err
}

// read returns what the fake keeps under a name, or "".
func (w *world) read(name string) string {
	data, _ := os.ReadFile(filepath.Join(w.fake, name))
	return string(data)
}

// tabs returns "directory session" for each tab that was opened.
func (w *world) tabs() []string {
	data, _ := os.ReadFile(filepath.Join(w.fake, "tabs"))
	return strings.FieldsFunc(string(data), func(r rune) bool { return r == '\n' })
}

// later ends the time that a new tab gets to start in.
func (w *world) later() {
	w.t.Helper()
	cache, err := os.UserCacheDir()
	if err != nil {
		w.t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(cache, "proj")); err != nil {
		w.t.Fatal(err)
	}
}
