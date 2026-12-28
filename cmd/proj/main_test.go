package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/rex"
	"github.com/carlisia/rex-proj/internal/task"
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
// $FAKE_REX/tabs, and floating panes are files in $FAKE_REX/layers. With $FAKE_REX/closed,
// the panes are listed and cannot be focused, as ones that closed a moment ago.
//
// As in Rex, the server's active tab, $FAKE_REX/active, and the one that the app shows,
// $FAKE_REX/screen, are apart: focus and new tabs change the first, session.select both.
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
	set := func(name, text string) { _ = os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644) }
	var answer any = map[string]any{}
	switch {
	case strings.HasPrefix(line, "do --json"):
		panes := []map[string]any{}
		for _, pane := range names("panes") {
			panes = append(panes, map[string]any{"claude": pane, "block_id": pane, "session_id": "s1", "window_id": "w-" + pane, "here": true})
		}
		answer = map[string]any{"sessions": 1, "panes": panes}
		if _, err := os.Stat(filepath.Join(dir, "empty")); err == nil {
			answer = map[string]any{"sessions": 0}
		}
	case strings.HasPrefix(line, "block call -s tab"):
		shell, err := os.ReadFile(filepath.Join(dir, "tab"))
		if err != nil {
			return 3
		}
		answer = map[string]any{"child": map[string]string{"argv0": string(shell)}}
	case strings.HasPrefix(line, "block inspect"):
		answer = map[string]any{"session_id": "s1", "block": map[string]string{"window_id": "w-" + args[2]}}
	case strings.HasPrefix(line, "whoami"):
		answer = map[string]any{"session_id": "s1"}
	case strings.HasPrefix(line, "focus -s s1 "):
		if _, err := os.Stat(filepath.Join(dir, "closed")); err == nil {
			return 3
		}
		set("active", "w-"+args[3])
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

// open opens a project. When that succeeds, the app has to show the tab with the focus.
func (w *world) open(p project.Project, fresh bool) error {
	w.t.Helper()
	err := open(io.Discard, p, fresh)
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

func TestOpenFailsWhenItCannotLook(t *testing.T) {
	t.Run("failed answer", func(t *testing.T) {
		w := newWorld(t)
		w.write(filepath.Join(w.fake, "fail"), "do --json")
		if err := w.open(w.p, false); err == nil || len(w.tabs()) != 0 {
			t.Errorf("err = %v, tabs = %q", err, w.tabs())
		}
	})
	t.Run("empty answer", func(t *testing.T) {
		w := newWorld(t)
		w.write(filepath.Join(w.fake, "empty"), "")
		if err := w.open(w.p, false); err == nil || len(w.tabs()) != 0 {
			t.Errorf("err = %v, tabs = %q", err, w.tabs())
		}
	})
}

func TestOpenTwiceMakesOneTab(t *testing.T) {
	for _, fresh := range []bool{false, true} {
		w := newWorld(t)
		w.write(filepath.Join(w.fake, "silent"), "")
		if err := w.open(w.p, fresh); err == nil || !strings.Contains(err.Error(), "no tab appeared") {
			t.Fatalf("err = %v, though Rex named no tab", err)
		}
		if err := w.open(w.p, fresh); err == nil || len(w.tabs()) != 1 {
			t.Errorf("fresh %v: err = %v, tabs = %q", fresh, err, w.tabs())
		}
		w.later()
		if err := os.Remove(filepath.Join(w.fake, "silent")); err != nil {
			t.Fatal(err)
		}
		if err := w.open(w.p, fresh); err != nil {
			t.Errorf("fresh %v, later: %v", fresh, err)
		}
	}
}

func TestOpenAfterTheDirectoryIsGone(t *testing.T) {
	w := newWorld(t)
	if err := os.Remove(w.cwd); err != nil {
		t.Fatal(err)
	}
	if err := w.open(w.p, false); err == nil || !strings.Contains(err.Error(), "--fresh") {
		t.Errorf("err = %v, want one that points to --fresh", err)
	}
	if err := w.open(w.p, true); err != nil {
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
		if err := w.open(w.p, true); err != nil {
			t.Fatal(err)
		}
		w.later()
	}
	if err := w.open(w.load(w.p.Dir), false); err != nil {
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
	err := w.open(w.p, true)
	if err := os.Chmod(w.p.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err == nil || len(w.tabs()) != 0 {
		t.Errorf("err = %v, tabs = %q", err, w.tabs())
	}
	if err := w.open(w.p, true); err != nil {
		t.Errorf("again: %v", err)
	}
}

func TestOpenReadsTheProjectAgain(t *testing.T) {
	w := newWorld(t)
	stale := w.p
	stale.Session = "22222222-2222-2222-2222-222222222222"
	if err := w.open(stale, false); err != nil {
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
	if err := w.open(p, true); err == nil || !strings.Contains(err.Error(), "proj record PATH") {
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
	if err := w.open(w.p, false); err != nil {
		t.Fatal(err)
	}
	if active := w.read("active"); active != "w-"+old || len(w.tabs()) != 0 {
		t.Errorf("%q has the focus, tabs = %q", active, w.tabs())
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
			if err := w.open(w.p, test.first); err != nil {
				t.Fatal(err)
			}
			if err := w.open(w.p, test.second); err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("w-tab%d", test.tabs)
			if tabs := w.tabs(); len(tabs) != test.tabs || w.read("active") != want {
				t.Errorf("%q has the focus, want %q; tabs = %q", w.read("active"), want, tabs)
			}
		})
	}
}

func TestOpenAgainWhenTheTabCannotBeSeen(t *testing.T) {
	w := newWorld(t)
	if err := w.open(w.p, false); err != nil {
		t.Fatal(err)
	}
	w.write(filepath.Join(w.fake, "fail"), "process")
	if err := w.open(w.p, false); err == nil || len(w.tabs()) != 1 {
		t.Errorf("err = %v, tabs = %q", err, w.tabs())
	}
}

func TestOpenLeavesOtherFoldersAlone(t *testing.T) {
	w := newWorld(t)
	repo := filepath.Join(t.TempDir(), "repo")
	readme := filepath.Join(repo, "README.md")
	w.write(readme, "# Repo\n")
	if err := w.open(w.load(repo), false); err == nil || len(w.tabs()) != 0 {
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
			if err := w.open(w.load(w.p.Dir), false); err != nil {
				t.Fatal(err)
			}
			p, tabs := w.load(w.p.Dir), w.tabs()
			if p.Session == "" || p.Session == "lost" || len(tabs) != 1 || tabs[0] != w.p.Dir+" "+p.Session {
				t.Errorf("session = %q, tabs = %q", p.Session, tabs)
			}
		})
	}
}

func TestCommitted(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git command")
	}
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "fix: The  old one", "--date=2020-01-01T00:00:00Z")
	offered := time.Now().Add(-time.Minute)
	elsewhere := t.TempDir()
	for name, tt := range map[string]struct {
		commit claude.Commit
		want   bool
	}{
		"made since":       {claude.Commit{Title: "fix: The old one", Dir: repo, At: offered}, true},
		"another title":    {claude.Commit{Title: "feat: A new one", Dir: repo, At: offered}, false},
		"no title":         {claude.Commit{Title: claude.Untitled, Dir: repo, At: offered}, true},
		"made before":      {claude.Commit{Title: "fix: The old one", Dir: repo, At: time.Now().Add(time.Hour)}, false},
		"not a repository": {claude.Commit{Title: "fix: The old one", Dir: t.TempDir(), At: offered}, false},
		"no directory":     {claude.Commit{Title: "fix: The old one", At: offered}, false},
		"another repository": {claude.Commit{Title: "fix: The old one", Dir: elsewhere,
			Worked: []string{elsewhere, filepath.Join(repo, "a", "b")}, At: offered}, true},
		"no title, another repository": {claude.Commit{Title: claude.Untitled, Dir: elsewhere,
			Worked: []string{repo}, At: offered}, false},
		"a directory that is gone": {claude.Commit{Title: "fix: The old one",
			Dir: filepath.Join(repo, "worktrees", "gone"), At: offered}, true},
		"no time": {claude.Commit{Title: "fix: The old one", Dir: repo}, false},
	} {
		if got := committed(tt.commit); got != tt.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

// git is asked about an offer once, and again when the repository's history has moved.
func TestCommitsAsksGitWhenHistoryMoved(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=x", "-c", "user.email=x@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "the first")
	asked := 0
	k := &commits{ask: func(repo string, c claude.Commit) bool { asked++; return committedIn(repo, c) }}
	offered := claude.Commit{Title: "fix: The one", Dir: repo, At: time.Now().Add(-time.Minute)}
	for range 3 {
		if k.committed(offered) {
			t.Fatal("committed before the commit")
		}
	}
	if asked != 1 {
		t.Errorf("git was asked %d times about a repository that stayed as it was", asked)
	}
	git("commit", "-q", "--allow-empty", "-m", "fix: The one")
	for range 3 {
		if !k.committed(offered) {
			t.Fatal("not committed after the commit")
		}
	}
	if asked != 2 {
		t.Errorf("git was asked %d times in all, and the history moved once", asked)
	}

	// A worktree has a history of its own, and no log means no answer is kept.
	tree := filepath.Join(t.TempDir(), "tree")
	git("worktree", "add", "-q", tree)
	if log := headLog(tree); log == nil {
		t.Error("no log of HEAD for a worktree")
	}
	bare := t.TempDir()
	if log := headLog(bare); log != nil {
		t.Error("a log of HEAD where there is no repository")
	}
	asked = 0
	for range 2 {
		k.committedIn(bare, offered)
	}
	if asked != 2 {
		t.Errorf("git was asked %d times of 2 where there is no log to go by", asked)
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
	w := newWorld(t)
	for _, name := range []string{"P-007 y", "P-007 z"} {
		if err := os.MkdirAll(filepath.Join(filepath.Dir(w.p.Dir), "x_inActive", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		args  []string
		typed string
		want  string
	}{
		{nil, "", "P-001 x"},
		{[]string{"1"}, "", ""},
		{[]string{"7"}, "", "y,z"},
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

// record runs "proj record" as the session does, and returns what it prints.
func (w *world) record(session string, args ...string) (string, error) {
	w.t.Setenv("CLAUDE_CODE_SESSION_ID", session)
	cmd := recordCmd()
	var out strings.Builder
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SilenceUsage = true
	err := cmd.Execute()
	return out.String(), err
}

// session adds a session that has a transcript.
func (w *world) session(id string) {
	w.write(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "-w", id+".jsonl"), fmt.Sprintf("{\"cwd\":%q}\n", w.cwd))
}

const other = "33333333-3333-3333-3333-333333333333"

func TestRecordSaysWhatChanged(t *testing.T) {
	w := newWorld(t)
	w.session(other)
	root := filepath.Dir(w.p.Dir)
	w.write(filepath.Join(root, "P-002 y", "c-1", "README.md"), "# C\n")
	out, err := w.record(other, filepath.Join(root, "P-002 y", "c-1"))
	if want := "\nP-002 y: status active, checkpoint c-1/README.md\n"; err != nil || !strings.Contains(out, want) {
		t.Errorf("out = %q, %v; want %q", out, err, want)
	}
	if out, err = w.record(other, "1"); err != nil || !strings.Contains(out, "\nP-002 y resumes this session too\n") {
		t.Errorf("shared: out = %q, %v", out, err)
	}
	repo := t.TempDir()
	if out, err = w.record(other, repo); err != nil || !strings.Contains(out, "\nthis is not a project in "+root) {
		t.Errorf("elsewhere: out = %q, %v", out, err)
	}
}

func TestRecordOffersTheWayBack(t *testing.T) {
	w := newWorld(t)
	w.session(other)
	want := fmt.Sprintf("to go back to the session before it: proj record %q --session %s\n", w.p.Name, old)
	for _, arg := range []string{"1", w.p.Dir, "1"} {
		if out, err := w.record(other, arg); err != nil || !strings.HasSuffix(out, want) {
			t.Errorf("record %s: %q, %v", arg, out, err)
		}
	}
	if _, err := w.record(other, w.p.Name, "--session", old); err != nil {
		t.Fatal(err)
	}
	if p := w.load(w.p.Dir); p.Session != old || p.Previous != other {
		t.Errorf("p = %+v", p)
	}
}

func TestRecordForgetsASessionThatIsGone(t *testing.T) {
	w := newWorld(t)
	w.session(other)
	w.write(filepath.Join(w.p.Dir, "README.md"), "---\nclaude_session: 44444444-4444-4444-4444-444444444444\nclaude_previous: 55555555-5555-5555-5555-555555555555\n---\n")
	if out, err := w.record(other, "1"); err != nil || strings.Contains(out, "go back") {
		t.Errorf("out = %q, %v", out, err)
	}
}

func TestRecordOutsideClaudeCode(t *testing.T) {
	w := newWorld(t)
	if _, err := w.record("", "1", "x"); err == nil || !strings.Contains(err.Error(), "\"! proj record 1 x\"") {
		t.Errorf("err = %v, want one that says where it works", err)
	}
	w.write(filepath.Join(w.p.Dir, "c-2", "README.md"), "# C\n")
	if out, err := w.record("", filepath.Join(w.p.Dir, "c-2")); err != nil || strings.Contains(out, "recorded session") {
		t.Errorf("out = %q, %v", out, err)
	}
	if p := w.load(w.p.Dir); p.Session != old || p.Checkpoint != filepath.Join(w.p.Dir, "c-2", "README.md") {
		t.Errorf("p = %+v", p)
	}
	repo := t.TempDir()
	w.write(filepath.Join(repo, "README.md"), "# R\n")
	for _, dir := range []string{repo, filepath.Join(w.p.Dir, "none")} {
		if _, err := w.record("", dir); err == nil {
			t.Errorf("%s became a checkpoint", dir)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(repo, "README.md")); string(data) != "# R\n" {
		t.Errorf("the repository changed: %q", data)
	}
}

func TestRecordAloneListsTheProjects(t *testing.T) {
	w := newWorld(t)
	if out, err := w.record(old); err == nil || !strings.Contains(out, w.p.Name) {
		t.Errorf("out = %q, %v", out, err)
	}
}

func TestRecordTakesWhatNamesTheFolder(t *testing.T) {
	w := newWorld(t)
	readme := filepath.Join(w.p.Dir, "c-2", "README.md")
	w.write(readme, "# C\n")
	if _, err := w.record(old, readme); err != nil || w.load(w.p.Dir).Checkpoint != readme {
		t.Errorf("err = %v, checkpoint %q", err, w.load(w.p.Dir).Checkpoint)
	}
	t.Chdir(w.p.Dir)
	if _, err := w.record(old, "c-2"); err == nil || !strings.Contains(err.Error(), "\"./c-2\"") {
		t.Errorf("err = %v, want one that says how to name a folder", err)
	}
}

func TestRecordNoneUnlinks(t *testing.T) {
	w := newWorld(t)
	w.write(filepath.Join(w.p.Dir, "README.md"), "# X\n")
	if out, err := w.record(old, "1"); err != nil || !strings.HasSuffix(out, "to unlink it: proj record \"P-001 x\" --session none\n") {
		t.Errorf("out = %q, %v", out, err)
	}
	sub := filepath.Join(w.p.Dir, "c-1", "README.md")
	w.write(sub, "# C\n")
	for _, arg := range []string{"1", w.p.Dir, filepath.Dir(sub), sub} {
		if _, err := w.record(old, "1"); err != nil {
			t.Fatal(err)
		}
		out, err := w.record(old, arg, "--session", "none")
		if err != nil || out != "P-001 x has no session now\n" || w.load(w.p.Dir).Session != "" {
			t.Errorf("%s: out = %q, %v, p = %+v", arg, out, err, w.load(w.p.Dir))
		}
	}
	if data, _ := os.ReadFile(sub); string(data) != "# C\n" {
		t.Errorf("the checkpoint changed: %q", data)
	}
	w.write(filepath.Join(w.p.Dir, "README.md"), "# X\n\n## Sessions\n\n- 2026-01-02 "+other+"\n")
	if out, err := w.record(old, "1", "--session", "none"); err != nil || !strings.Contains(out, "now resumes session "+other) {
		t.Errorf("listed: out = %q, %v", out, err)
	}
}

func TestNewTabSaysWhyItIsAnotherSession(t *testing.T) {
	const gone = "44444444-4444-4444-4444-444444444444"
	for name, c := range map[string]struct{ readme, want string }{
		"new":      {"---\nclaude_session: " + gone + "\n---\n", "This is a new session, because session " + gone},
		"previous": {"---\nclaude_session: " + gone + "\nclaude_previous: " + old + "\n---\n", "This is the session before " + gone},
		"folder":   {"---\nclaude_session: " + gone + "\nclaude_cwd: /not/there\n---\n", "/not/there is gone"},
		"usual":    {"---\nclaude_session: " + old + "\n---\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.write(filepath.Join(w.p.Dir, "README.md"), c.readme)
			var out strings.Builder
			if err := open(&out, w.p, false); err != nil {
				t.Fatal(err)
			}
			note, err := os.ReadFile(filepath.Join(w.fake, "note"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(note), c.want) || !strings.Contains(out.String(), c.want) {
				t.Errorf("note = %q, out = %q; want %q in both", note, out.String(), c.want)
			}
			if c.want == "" && len(note) > 0 {
				t.Errorf("a note without a reason: %q", note)
			}
		})
	}
}

func TestOpenFollowsARenamedFolder(t *testing.T) {
	w := newWorld(t)
	stale := w.p
	if err := os.Rename(w.p.Dir, filepath.Join(filepath.Dir(w.p.Dir), "P-001 y")); err != nil {
		t.Fatal(err)
	}
	if err := w.open(stale, false); err != nil || len(w.tabs()) != 1 {
		t.Errorf("err = %v, tabs = %q", err, w.tabs())
	}
}

func TestOpenStartsFromTheCheckpointWhenTheSessionIsGone(t *testing.T) {
	w := newWorld(t)
	w.write(filepath.Join(w.p.Dir, "README.md"), "---\nclaude_session: lost\n---\n# X\n")
	if err := w.open(w.p, false); err != nil {
		t.Fatal(err)
	}
	note, _ := os.ReadFile(filepath.Join(w.fake, "note"))
	if p := w.load(w.p.Dir); p.Session == "lost" || len(w.tabs()) != 1 || !strings.Contains(string(note), "session lost has no transcript") {
		t.Errorf("p = %+v, tabs = %q, note = %q", p, w.tabs(), note)
	}
}

func TestNewTakesATitleWithoutQuotes(t *testing.T) {
	w := newWorld(t)
	cmd := newCmd()
	var out strings.Builder
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"Website", "newsletter"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(filepath.Dir(w.p.Dir), "P-002 Website newsletter") + "\n"; out.String() != want {
		t.Errorf("out = %q, want %q", out.String(), want)
	}
	cmd = newCmd()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "title") {
		t.Errorf("err = %v", err)
	}
}

func TestNewNamesAProjectWithTheSameTitle(t *testing.T) {
	newWorld(t)
	for title, want := range map[string]string{"X": "note: P-001 x has the same title\n", "y": ""} {
		cmd := newCmd()
		var out, notes strings.Builder
		cmd.SetOut(&out)
		cmd.SetErr(&notes)
		cmd.SetArgs([]string{title})
		if err := cmd.Execute(); err != nil || notes.String() != want || strings.Count(out.String(), "\n") != 1 {
			t.Errorf("%s: out = %q, notes = %q, %v", title, out.String(), notes.String(), err)
		}
	}
}

func TestNewMakesTheFirstProjectOfAVault(t *testing.T) {
	newWorld(t)
	vault := t.TempDir()
	run := func() error {
		cmd := newCmd()
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		cmd.SetArgs([]string{"first"})
		return cmd.Execute()
	}
	t.Setenv("VAULT_MAIN", vault)
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(vault, "01 Projects", "P-001 first")); err != nil {
		t.Error(err)
	}
	missing := filepath.Join(vault, "typo")
	t.Setenv("VAULT_MAIN", missing)
	if err := run(); err == nil || !strings.Contains(err.Error(), "VAULT_MAIN") {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("made a vault out of a typo")
	}
}

func TestNewOpens(t *testing.T) {
	w := newWorld(t)
	cmd := newCmd()
	cmd.SetOut(io.Discard)
	cmd.SetArgs([]string{"y", "--open"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if tabs := w.tabs(); len(tabs) != 1 || !strings.Contains(tabs[0], "P-002 y") {
		t.Errorf("tabs = %q", tabs)
	}
}

func TestBoardCompletesNoFiles(t *testing.T) {
	if f := boardCmd().ValidArgsFunction; f == nil {
		t.Fatal("Tab offers files")
	} else if _, directive := f(nil, nil, ""); directive != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("directive = %v", directive)
	}
}

func TestCompleteProjectStartsWithTheNewest(t *testing.T) {
	w := newWorld(t)
	for _, name := range []string{"P-002 y", "P-010 z"} {
		if err := os.Mkdir(filepath.Join(filepath.Dir(w.p.Dir), name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got, directive := completeProject(nil, nil, "")
	if strings.Join(got, ",") != "P-010 z,P-002 y,P-001 x" || directive&cobra.ShellCompDirectiveKeepOrder == 0 {
		t.Errorf("offers = %q, directive = %v", got, directive)
	}
}

func TestCompleteProjectFindsAnInactiveOne(t *testing.T) {
	w := newWorld(t)
	if err := os.MkdirAll(filepath.Join(filepath.Dir(w.p.Dir), "x_inActive", "P-002 old thing"), 0o755); err != nil {
		t.Fatal(err)
	}
	for typed, want := range map[string]bool{"": false, "0": false, "X": false, "old": true} {
		if got, _ := completeProject(nil, nil, typed); slices.Contains(got, "P-002 old thing") != want || !slices.Contains(got, "P-001 x") {
			t.Errorf("%q offers %q", typed, got)
		}
	}
}

// The Rex app can stay on another tab when only the server changes tabs.
func TestOpenShowsTheTabInTheApp(t *testing.T) {
	for name, c := range map[string]struct{ file, text, screen, err string }{
		"app":         {screen: "w-" + old},
		"no app":      {file: "no app"},
		"app refuses": {file: "fail", text: "session.select", err: "the Rex app may still show another tab"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.write(filepath.Join(w.fake, "panes", old), "")
			if c.file != "" {
				w.write(filepath.Join(w.fake, c.file), c.text)
			}
			err := w.open(w.p, false)
			if c.err == "" && err != nil || c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)) {
				t.Errorf("got error %v; want %q", err, c.err)
			}
			if active, screen := w.read("active"), w.read("screen"); active != "w-"+old || screen != c.screen {
				t.Errorf("%q has the focus and the app shows %q; want %q", active, screen, c.screen)
			}
		})
	}
}

func TestOpenShowsANewTabInTheApp(t *testing.T) {
	for _, fresh := range []bool{false, true} {
		t.Run(fmt.Sprintf("fresh %v", fresh), func(t *testing.T) {
			w := newWorld(t)
			w.write(filepath.Join(w.fake, "tab"), "/bin/sh")
			if err := w.open(w.p, fresh); err != nil || w.read("screen") != "w-tab1" {
				t.Errorf("err = %v, the app shows %q", err, w.read("screen"))
			}
		})
		t.Run(fmt.Sprintf("fresh %v, app refuses", fresh), func(t *testing.T) {
			w := newWorld(t)
			w.write(filepath.Join(w.fake, "tab"), "/bin/sh")
			w.write(filepath.Join(w.fake, "fail"), "session.select")
			err := w.open(w.p, fresh)
			if err == nil || !strings.Contains(err.Error(), "in a new tab; the tab is focused, but the Rex app may still show another") {
				t.Errorf("err = %v", err)
			}
			if err := os.Remove(filepath.Join(w.fake, "fail")); err != nil {
				t.Fatal(err)
			}
			if err := w.open(w.p, fresh); err != nil || w.read("screen") != "w-tab1" || len(w.tabs()) != 1 {
				t.Errorf("again: err = %v, the app shows %q, tabs = %q", err, w.read("screen"), w.tabs())
			}
		})
	}
}

func TestRunNotify(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("OUT", out)
	notice := board.Notice{Name: "P-001 a; touch /nope", State: "needs you", Text: `approve "ls" $(id)`, Count: 2}
	command := `printf '%s|%s|%s|%s' "$PROJ_NOTIFY_NAME" "$PROJ_NOTIFY_STATE" "$PROJ_NOTIFY_TEXT" "$PROJ_NOTIFY_COUNT" > "$OUT"`
	if err := runNotify(command, notice); err != nil {
		t.Fatal(err)
	}
	// The words of a session arrive as they are, and the shell runs none of them.
	got, err := os.ReadFile(out)
	if want := `P-001 a; touch /nope|needs you|approve "ls" $(id)|2`; err != nil || string(got) != want {
		t.Errorf("the command got %q, %v, want %q", got, err, want)
	}
	if err := runNotify("echo no such service >&2; exit 3", notice); err == nil || !strings.Contains(err.Error(), "notify: exit status 3: no such service") {
		t.Errorf("a failing command: %v", err)
	}
}

// The limit holds for a command that starts programs of its own, which outlive its shell.
func TestNotifyEndsWhatItsCommandStarted(t *testing.T) {
	start := time.Now()
	err := notifyWithin(300*time.Millisecond, "sleep 30; true", board.Notice{})
	if err == nil || !strings.Contains(err.Error(), "notify: no answer in") {
		t.Errorf("a command that hangs: %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("it took %s to give up", took.Round(time.Second))
	}
}

func TestOneBoardGivesTheNotices(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	given := map[string]int{}
	board1 := oneNotifier(func(board.Notice) error { given["first"]++; return nil })
	board2 := oneNotifier(func(board.Notice) error { given["second"]++; return nil })
	for range 2 {
		for _, give := range []func(board.Notice) error{board1, board2} {
			if err := give(board.Notice{}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if given["first"] != 2 || given["second"] != 0 {
		t.Errorf("two boards gave %v, want every notice from the first alone", given)
	}
}

// A tab can close between the look that lists it and the focus on it.
func TestOpenResumesWhenTheTabClosedMeanwhile(t *testing.T) {
	w := newWorld(t)
	w.write(filepath.Join(w.fake, "panes", old), "")
	w.write(filepath.Join(w.fake, "closed"), "")
	if err := w.open(w.p, false); err != nil {
		t.Fatal(err)
	}
	if tabs := w.tabs(); len(tabs) != 1 || !strings.HasSuffix(tabs[0], old) {
		t.Errorf("tabs = %q, want one that resumes the session", tabs)
	}
}

// Of two runs at once with one title, the later one says so.
func TestNewNotesATitleTakenMeanwhile(t *testing.T) {
	newWorld(t)
	root, err := project.Root()
	if err != nil {
		t.Fatal(err)
	}
	held, err := lock.On(root)
	if err != nil {
		t.Fatal(err)
	}
	cmd := newCmd()
	var out, notes strings.Builder
	cmd.SetOut(&out)
	cmd.SetErr(&notes)
	cmd.SetArgs([]string{"Meanwhile"})
	done := make(chan error)
	go func() { done <- cmd.Execute() }()
	time.Sleep(300 * time.Millisecond) // the run waits for the lock by now
	if err := os.Mkdir(filepath.Join(root, "P-002 meanwhile"), 0o755); err != nil {
		t.Fatal(err)
	}
	held.Close()
	if err := <-done; err != nil || notes.String() != "note: P-002 meanwhile has the same title\n" || !strings.HasSuffix(out.String(), "P-003 Meanwhile\n") {
		t.Errorf("out = %q, notes = %q, %v", out.String(), notes.String(), err)
	}
}

// A session that Claude Code has named and not yet saved is not recorded, and the error says
// what to do.
func TestRecordOfASessionNotYetSaved(t *testing.T) {
	w := newWorld(t)
	before := w.load(w.p.Dir).Session
	_, err := w.record("named-and-not-saved", "1")
	if err == nil || !strings.Contains(err.Error(), "no transcript") || !strings.Contains(err.Error(), "record again") {
		t.Errorf("got %v; want what to do about a session with no transcript", err)
	}
	if now := w.load(w.p.Dir).Session; now != before {
		t.Errorf("the project's session went from %q to %q", before, now)
	}
}

func TestRecordRefusesASessionThatIsAPath(t *testing.T) {
	w := newWorld(t)
	before := w.load(w.p.Dir).Session
	if out, err := w.record("x/../"+old, "1"); err == nil || !strings.Contains(err.Error(), "is a path") {
		t.Errorf("out = %q, %v", out, err)
	}
	if now := w.load(w.p.Dir).Session; now != before {
		t.Errorf("the session became %q", now)
	}
}

// Process IDs that no system gives out, for a Claude Code that the tests do not run.
const (
	nobody  = 99999999
	another = 99999998
)

// tasksOf gives a test a task store of its own, and the environment of a Claude Code session
// in a Rex pane. An empty session is an environment that names none.
func tasksOf(t *testing.T, session string) task.Store {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv(task.ParentEnv, "")
	t.Setenv(task.IDEnv, "")
	t.Setenv("CLAUDE_CODE_SESSION_ID", session)
	t.Setenv("REX_BLOCK", "")
	t.Setenv("CLAUDE_PID", "")
	if session != "" {
		t.Setenv("REX_BLOCK", "block:b1")
		t.Setenv("CLAUDE_PID", strconv.Itoa(nobody))
	}
	store, err := task.Open()
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// tasksOn says what the board is given: each pane's tasks as "session: name state note".
func tasksOn(store task.Store, panes map[string]rex.Pane) string {
	var all []string
	for session, pane := range withTasks(store, panes) {
		for _, on := range pane.Tasks {
			all = append(all, strings.TrimSpace(session+": "+on.Name+" "+on.State+" "+on.Note))
		}
	}
	slices.Sort(all)
	return strings.Join(all, ", ")
}

// A session's card gets the workers that were reported for it, each with its state, after
// what Claude Code itself runs. Workers of a session that is not open are on no card.
func TestBoardGetsReportedTasks(t *testing.T) {
	store := tasksOf(t, "")
	mine := task.Parent{Session: "s1", Block: "b1", PID: nobody}
	at := time.Now()
	for i, reported := range []task.Task{
		{ID: "fm/api", Title: "api tests", State: task.Working, Parent: mine},
		{ID: "fm/docs", State: task.Blocked, Note: "approve Bash: git push", Parent: mine},
		{ID: "fm/idle", State: task.Idle, Parent: mine},
		{ID: "fm/over", State: task.Working, Parent: mine, PID: nobody},
		{ID: "fm/late", State: task.Working, Parent: mine, Until: at.Add(-time.Minute)},
		{ID: "closed", State: task.Working, Parent: task.Parent{Session: "s9", Block: "b9", PID: another}},
	} {
		reported.Since = at.Add(time.Duration(i) * time.Second)
		if err := store.Put(reported); err != nil {
			t.Fatal(err)
		}
	}
	panes := map[string]rex.Pane{
		"s1": {ID: "block:b1", PID: nobody, State: "done", Tasks: []rex.Task{{Name: "npm run dev", State: "working"}}},
		"s2": {ID: "block:b2", PID: another, State: "done"},
	}
	got := withTasks(store, panes)
	// A worker has the time that it was reported at, whatever its state is. What Claude
	// Code runs has the time that Rex gave it, which here is none.
	want := []rex.Task{
		{Name: "npm run dev", State: "working"},
		{Name: "api tests", State: "working", Since: at},
		{Name: "fm/docs", State: "blocked", Note: "approve Bash: git push", Since: at.Add(time.Second)},
		{Name: "fm/idle", State: "idle", Since: at.Add(2 * time.Second)},
	}
	same := func(a, b rex.Task) bool {
		return a.Name == b.Name && a.State == b.State && a.Note == b.Note && a.Since.Equal(b.Since)
	}
	if !slices.EqualFunc(got["s1"].Tasks, want, same) {
		t.Errorf("the session's pane has %+v, want %+v", got["s1"].Tasks, want)
	}
	if len(got["s2"].Tasks) != 0 || len(got) != 2 {
		t.Errorf("another session's pane has %+v, of %d panes", got["s2"].Tasks, len(got))
	}
	if got["s1"].Count("working") != 2 || got["s1"].Count("blocked") != 1 {
		t.Errorf("%d at work and %d that wait", got["s1"].Count("working"), got["s1"].Count("blocked"))
	}
	// The worker of the closed session stays on record for when the session is back.
	if on := tasksOn(store, map[string]rex.Pane{"s9": {ID: "block:b7", PID: nobody}}); on != "s9: closed working" {
		t.Errorf("after its session was resumed: %s", on)
	}
	if on := tasksOn(store, nil); on != "" {
		t.Errorf("with no pane: %s", on)
	}
}

// A worker stays on its session's card when a clear gives the session another ID, and when
// the session is closed and resumed in another pane, in whatever order.
func TestBoardKeepsTasksThroughClearAndResume(t *testing.T) {
	store := tasksOf(t, "")
	put := func(id string, parent task.Parent) {
		t.Helper()
		if err := store.Put(task.Task{ID: id, State: task.Working, Parent: parent, Since: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	pane := func(block string, pid int) rex.Pane { return rex.Pane{ID: "block:" + block, PID: pid, State: "done"} }
	put("w", task.Parent{Session: "s1", Block: "b1", PID: nobody})
	for _, step := range []struct {
		name  string
		panes map[string]rex.Pane
		want  string
	}{
		{"reported", map[string]rex.Pane{"s1": pane("b1", nobody)}, "s1: w working"},
		{"cleared: another session ID", map[string]rex.Pane{"s2": pane("b1", nobody)}, "s2: w working"},
		{"closed", map[string]rex.Pane{"s8": pane("b8", 1)}, ""},
		{"resumed in another pane, and a new session in the old one",
			map[string]rex.Pane{"s2": pane("b2", another), "s9": pane("b1", 1)}, "s2: w working"},
		{"cleared again", map[string]rex.Pane{"s3": pane("b2", another)}, "s3: w working"},
		{"the session from before the clear is resumed beside it",
			map[string]rex.Pane{"s3": pane("b2", another), "s2": pane("b5", 1)}, "s3: w working"},
		{"resumed where Rex does not tell the process", map[string]rex.Pane{"s3": pane("b6", 0)}, "s3: w working"},
	} {
		if got := tasksOn(store, step.panes); got != step.want {
			t.Fatalf("%s: %q, want %q", step.name, got, step.want)
		}
	}
	tasks, err := store.List()
	if err != nil || len(tasks) != 1 || tasks[0].Parent != (task.Parent{Session: "s3", Block: "b2", PID: another}) {
		t.Errorf("on record at the end: %+v, %v", tasks, err)
	}

	// The process counts for more than the session ID: the Claude Code that reported the
	// worker keeps it when the session it had before is open in another pane.
	put("x", task.Parent{Session: "s1", Block: "b1", PID: nobody})
	if got := tasksOn(store, map[string]rex.Pane{"s2": pane("b1", nobody), "s1": pane("b4", 1)}); got != "s2: x working" {
		t.Errorf("with the old session open elsewhere: %s", got)
	}
	// A pane of another Claude Code that got the same process ID is not the parent.
	me := os.Getpid()
	put("y", task.Parent{Session: "gone", Block: "b3", PID: me, Born: "1.000000"})
	if got := tasksOn(store, map[string]rex.Pane{"s7": pane("b3", me)}); got != "" {
		t.Errorf("with a later process under the parent's ID: %s", got)
	}
}
