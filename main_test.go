package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/carlisia/proj/internal/project"
	"github.com/carlisia/proj/internal/rex"
)

const old = "11111111-1111-1111-1111-111111111111"

// The test binary stands in for the rex command when it runs under that name.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "rex" {
		os.Exit(fakeRex(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// fakeRex has one pane per file in $FAKE_REX/panes, named after its Claude Code session. A
// call that contains the text in $FAKE_REX/fail fails. New tabs are listed in
// $FAKE_REX/tabs, and floating panes are files in $FAKE_REX/layers.
func fakeRex(args []string) int {
	dir, line := os.Getenv("FAKE_REX"), strings.Join(args, " ")
	if fail, err := os.ReadFile(filepath.Join(dir, "fail")); err == nil && strings.Contains(line, string(fail)) {
		fmt.Fprintln(os.Stderr, "Error: timed out")
		return 1
	}
	names := func(folder string) (all []string) {
		entries, _ := os.ReadDir(filepath.Join(dir, folder))
		for _, e := range entries {
			all = append(all, e.Name())
		}
		return all
	}
	var answer any = map[string]any{}
	switch {
	case strings.HasPrefix(line, "do --json"):
		panes := []map[string]any{}
		for _, pane := range names("panes") {
			panes = append(panes, map[string]any{"claude": pane, "block_id": pane, "session_id": "s1", "here": true})
		}
		answer = map[string]any{"sessions": 1, "panes": panes}
		if _, err := os.Stat(filepath.Join(dir, "empty")); err == nil {
			answer = map[string]any{"sessions": 0}
		}
	case strings.HasPrefix(line, "block call -s tab -b tab process"):
		shell, err := os.ReadFile(filepath.Join(dir, "tab"))
		if err != nil {
			return 3
		}
		answer = map[string]any{"child": map[string]string{"argv0": string(shell)}}
	case strings.HasPrefix(line, "block inspect"), strings.HasPrefix(line, "whoami"):
		answer = map[string]string{"session_id": "s1"}
	case strings.HasPrefix(line, "focus"):
		_ = os.WriteFile(filepath.Join(dir, "focused"), []byte(line), 0o644)
	case strings.HasPrefix(line, "window new"):
		answer = map[string]any{"block_ids": []string{"tab"}}
		if _, err := os.Stat(filepath.Join(dir, "silent")); err == nil {
			answer = map[string]any{}
		}
		f, _ := os.OpenFile(filepath.Join(dir, "tabs"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		fmt.Fprintln(f, args[4], args[slices.Index(args, "claude")+2])
	case strings.HasSuffix(line, "session.view"):
		layers := []any{}
		for _, id := range names("layers") {
			layers = append(layers, map[string]any{"layer_id": id, "kind": "floating", "blocks": []any{map[string]string{"label": "Projects"}}})
		}
		answer = map[string]any{"active_window_id": "w", "windows": []any{map[string]any{"window_id": "w", "layers": layers}}}
	case strings.Contains(line, "session.new_layer"):
		_ = os.WriteFile(filepath.Join(dir, "layers", fmt.Sprint(os.Getpid())), nil, 0o644)
	}
	_ = json.NewEncoder(os.Stdout).Encode(answer)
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
	vault, config, bin := t.TempDir(), t.TempDir(), t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(bin, "rex")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("FAKE_REX", w.fake)
	t.Setenv("GORACE", "atexit_sleep_ms=0") // or every call of the fake takes a second with -race
	t.Setenv("REX_BLOCK", "here")
	t.Setenv("VAULT_MAIN", vault)
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	w.write(filepath.Join(config, "projects", "-w", old+".jsonl"), fmt.Sprintf("{\"cwd\":%q}\n", w.cwd))
	w.write(filepath.Join(w.fake, "panes", "other"), "")
	w.write(filepath.Join(w.fake, "layers", "x"), "")
	if err := os.Remove(filepath.Join(w.fake, "layers", "x")); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(vault, "01 Projects", "P-001 x")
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

func TestOpenFailsWhenItCannotLook(t *testing.T) {
	t.Run("failed answer", func(t *testing.T) {
		w := newWorld(t)
		w.write(filepath.Join(w.fake, "fail"), "do --json")
		if err := open(io.Discard, w.p, false); err == nil || len(w.tabs()) != 0 {
			t.Errorf("err = %v, tabs = %q", err, w.tabs())
		}
	})
	t.Run("empty answer", func(t *testing.T) {
		w := newWorld(t)
		w.write(filepath.Join(w.fake, "empty"), "")
		if err := open(io.Discard, w.p, false); err == nil || len(w.tabs()) != 0 {
			t.Errorf("err = %v, tabs = %q", err, w.tabs())
		}
	})
}

func TestOpenTwiceMakesOneTab(t *testing.T) {
	for _, fresh := range []bool{false, true} {
		w := newWorld(t)
		w.write(filepath.Join(w.fake, "silent"), "")
		if err := open(io.Discard, w.p, fresh); err != nil {
			t.Fatal(err)
		}
		if err := open(io.Discard, w.p, fresh); err == nil || len(w.tabs()) != 1 {
			t.Errorf("fresh %v: err = %v, tabs = %q", fresh, err, w.tabs())
		}
		w.later()
		if err := open(io.Discard, w.p, fresh); err != nil {
			t.Errorf("fresh %v, later: %v", fresh, err)
		}
	}
}

func TestOpenAfterTheDirectoryIsGone(t *testing.T) {
	w := newWorld(t)
	if err := os.Remove(w.cwd); err != nil {
		t.Fatal(err)
	}
	if err := open(io.Discard, w.p, false); err == nil || !strings.Contains(err.Error(), "--fresh") {
		t.Errorf("err = %v, want one that points to --fresh", err)
	}
	if err := open(io.Discard, w.p, true); err != nil {
		t.Fatal(err)
	}
	if got := w.load(w.p.Dir); got.Cwd != w.p.Dir {
		t.Errorf("Cwd = %q", got.Cwd)
	}
}

// A fresh session that never started must not hide the one before it, however often.
func TestOpenGoesBackAfterFailedStarts(t *testing.T) {
	w := newWorld(t)
	for range 2 {
		if err := open(io.Discard, w.p, true); err != nil {
			t.Fatal(err)
		}
		w.later()
	}
	if err := open(io.Discard, w.load(w.p.Dir), false); err != nil {
		t.Fatal(err)
	}
	if tabs := w.tabs(); !strings.HasSuffix(tabs[len(tabs)-1], " "+old) {
		t.Errorf("tabs = %q, want the last one to resume %s", tabs, old)
	}
}

func TestFreshSessionIsRecordedBeforeItRuns(t *testing.T) {
	w := newWorld(t)
	w.write(filepath.Join(w.fake, "tab"), "/bin/sh")
	if err := os.Chmod(w.p.Dir, 0o555); err != nil {
		t.Fatal(err)
	}
	err := open(io.Discard, w.p, true)
	if err := os.Chmod(w.p.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err == nil || len(w.tabs()) != 0 {
		t.Errorf("err = %v, tabs = %q", err, w.tabs())
	}
	if err := open(io.Discard, w.p, true); err != nil {
		t.Errorf("again: %v", err)
	}
}

func TestOpenReadsTheProjectAgain(t *testing.T) {
	w := newWorld(t)
	stale := w.p
	stale.Session = "22222222-2222-2222-2222-222222222222"
	if err := open(io.Discard, stale, false); err != nil {
		t.Fatal(err)
	}
	if tabs := w.tabs(); len(tabs) != 1 || !strings.HasSuffix(tabs[0], old) {
		t.Errorf("tabs = %q", tabs)
	}
}

func TestRecordNumberKeepsTheCheckpoint(t *testing.T) {
	w := newWorld(t)
	readme := filepath.Join(w.p.Dir, "README.md")
	w.write(readme, "---\ncheckpoint: 2026-12-01\n---\n# X\n")
	cmd := recordCmd()
	cmd.SetArgs([]string{"1", "--session", old})
	cmd.SetOut(io.Discard)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	p := w.load(w.p.Dir)
	if p.Session != old || p.Checkpoint != filepath.Join(w.p.Dir, "2026-12-01", "README.md") {
		t.Errorf("p = %+v", p)
	}
	if err := open(io.Discard, p, true); err == nil || !strings.Contains(err.Error(), "proj record PATH") {
		t.Errorf("err = %v, want one that says how to set another checkpoint", err)
	}
}

func TestFloatTwiceMakesOnePane(t *testing.T) {
	w := newWorld(t)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := rex.Float("Projects", []string{"proj"}, nil); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if layers, _ := os.ReadDir(filepath.Join(w.fake, "layers")); len(layers) != 1 {
		t.Errorf("%d panes", len(layers))
	}
}

func TestOpenSwitchesToAnOpenSession(t *testing.T) {
	w := newWorld(t)
	w.write(filepath.Join(w.fake, "panes", old), "")
	if err := open(io.Discard, w.p, false); err != nil {
		t.Fatal(err)
	}
	focused, _ := os.ReadFile(filepath.Join(w.fake, "focused"))
	if string(focused) != "focus -s s1 "+old || len(w.tabs()) != 0 {
		t.Errorf("focused = %q, tabs = %q", focused, w.tabs())
	}
}

func TestOpenAgainRightAway(t *testing.T) {
	for _, test := range []struct {
		name          string
		tab           string // what runs in the tab that was opened first; "" when it is closed
		first, second bool   // whether each one is fresh
		tabs          int
	}{
		{"still starting", "/bin/sh", false, false, 1},
		{"fresh and still starting", "/bin/sh", true, true, 1},
		{"resume while a fresh one starts", "/bin/sh", true, false, 1},
		{"fresh beside a resumed one", "/bin/sh", false, true, 2},
		{"Claude Code ended", "/bin/fish", false, false, 2},
		{"closed", "", false, false, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := newWorld(t)
			if test.tab != "" {
				w.write(filepath.Join(w.fake, "tab"), test.tab)
			}
			if err := open(io.Discard, w.p, test.first); err != nil {
				t.Fatal(err)
			}
			if err := open(io.Discard, w.p, test.second); err != nil {
				t.Fatal(err)
			}
			focused, _ := os.ReadFile(filepath.Join(w.fake, "focused"))
			if tabs := w.tabs(); len(tabs) != test.tabs || (string(focused) == "focus -s s1 tab") != (test.tabs == 1) {
				t.Errorf("tabs = %q, focused = %q", tabs, focused)
			}
		})
	}
}

func TestOpenAgainWhenTheTabCannotBeSeen(t *testing.T) {
	w := newWorld(t)
	if err := open(io.Discard, w.p, false); err != nil {
		t.Fatal(err)
	}
	w.write(filepath.Join(w.fake, "fail"), "process")
	if err := open(io.Discard, w.p, false); err == nil || len(w.tabs()) != 1 {
		t.Errorf("err = %v, tabs = %q", err, w.tabs())
	}
}

func TestOpenLeavesOtherFoldersAlone(t *testing.T) {
	w := newWorld(t)
	repo := filepath.Join(t.TempDir(), "repo")
	readme := filepath.Join(repo, "README.md")
	w.write(readme, "# Repo\n")
	if err := open(io.Discard, w.load(repo), false); err == nil || len(w.tabs()) != 0 {
		t.Errorf("err = %v, tabs = %q", err, w.tabs())
	}
	if text, _ := os.ReadFile(readme); string(text) != "# Repo\n" {
		t.Errorf("README.md = %q", text)
	}
}

func TestOpenStartsTheFirstSession(t *testing.T) {
	for name, readme := range map[string]string{"no README": "", "a README": "# X\n", "a lost session": "---\nclaude_session: lost\n---\n"} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			path := filepath.Join(w.p.Dir, "README.md")
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if readme != "" {
				w.write(path, readme)
			}
			if err := open(io.Discard, w.load(w.p.Dir), false); err != nil {
				t.Fatal(err)
			}
			p, tabs := w.load(w.p.Dir), w.tabs()
			if p.Session == "" || p.Session == "lost" || len(tabs) != 1 || tabs[0] != w.p.Dir+" "+p.Session {
				t.Errorf("session = %q, tabs = %q", p.Session, tabs)
			}
		})
	}
}

func TestPick(t *testing.T) {
	many := []project.Project{}
	for i := range 20 {
		many = append(many, project.Project{Name: fmt.Sprintf("P-%03d Note %d", i+5, i+5)})
	}
	two := []project.Project{{Name: "P-021 Nvim config"}, {Name: "P-021 Tmux setup"}}
	for _, test := range []struct {
		found  []project.Project
		answer string
		want   string // the names, joined
	}{
		{two, "2", "P-021 Tmux setup"},
		{two, "nvim", "P-021 Nvim config"},
		{two, "21", "P-021 Nvim config,P-021 Tmux setup"},
		{two, "21 tmux", "P-021 Tmux setup"},
		{two, "3", ""},
		{two, "0", ""},
		{two, "", ""},
		{many, "7", "P-007 Note 7"}, // a number that is a place too, among too many for places
	} {
		names := []string{}
		for _, p := range pick(test.found, strings.Fields(test.answer)) {
			names = append(names, p.Name)
		}
		if got := strings.Join(names, ","); got != test.want {
			t.Errorf("pick(%q) = %q, want %q", test.answer, got, test.want)
		}
	}
}

func TestOpenSaysHowToGoOn(t *testing.T) {
	w := newWorld(t)
	if _, err := choose(strings.NewReader(""), io.Discard, []string{"62"}); err == nil || !strings.Contains(err.Error(), `"proj open" lists them`) {
		t.Errorf("no match: %v", err)
	}
	if err := os.RemoveAll(w.p.Dir); err != nil {
		t.Fatal(err)
	}
	if _, err := choose(strings.NewReader(""), io.Discard, nil); err == nil || !strings.Contains(err.Error(), "proj new") {
		t.Errorf("empty vault: %v", err)
	}
}

func TestCompleteProject(t *testing.T) {
	newWorld(t)
	for _, test := range []struct {
		args  []string
		typed string
		want  string
	}{
		{nil, "", "P-001 x"},
		{[]string{"1"}, "", "x"},
		{[]string{"2"}, "", ""},
		{nil, "./", ""},
	} {
		if got, _ := completeProject(nil, test.args, test.typed); strings.Join(got, ",") != test.want {
			t.Errorf("completeProject(%q, %q) = %q, want %q", test.args, test.typed, got, test.want)
		}
	}
}

func TestOpenInsideAProject(t *testing.T) {
	w := newWorld(t)
	sub := filepath.Join(w.p.Dir, "2026-12-01")
	w.write(filepath.Join(sub, "README.md"), "# Checkpoint\n")
	run := func(args ...string) {
		t.Helper()
		cmd := openCmd()
		cmd.SetArgs(args)
		cmd.SetOut(io.Discard)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
	}
	run(sub)
	if tabs := w.tabs(); len(tabs) != 1 || !strings.HasSuffix(tabs[0], old) {
		t.Errorf("tabs = %q", tabs)
	}
	w.later()
	run(sub, "--fresh")
	if p := w.load(w.p.Dir); p.Checkpoint != filepath.Join(sub, "README.md") {
		t.Errorf("a fresh session from a checkpoint: Checkpoint = %q", p.Checkpoint)
	}
}

func TestFreshSaysHowToGoBack(t *testing.T) {
	w := newWorld(t)
	var out strings.Builder
	cmd := openCmd()
	cmd.SetArgs([]string{"1", "--fresh"})
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "proj record \"P-001 x\" --session "+old) {
		t.Fatalf("out = %q", out.String())
	}
	back := recordCmd()
	back.SetArgs([]string{"P-001 x", "--session", old})
	back.SetOut(io.Discard)
	if err := back.Execute(); err != nil || w.load(w.p.Dir).Session != old {
		t.Errorf("err = %v, session = %q", err, w.load(w.p.Dir).Session)
	}
}
