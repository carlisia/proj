package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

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

// A Rex that takes longer over a new tab than a claim holds gets no second one to make: not while
// the first is on its way, and not right after Rex failed to say whether it made it.
func TestOpenWhileRexIsSlow(t *testing.T) {
	for _, fresh := range []bool{false, true} {
		for _, meanwhile := range []bool{true, false} {
			t.Run(fmt.Sprintf("fresh %v, meanwhile %v", fresh, meanwhile), func(t *testing.T) { openWhileRexIsSlow(t, fresh, meanwhile) })
		}
	}
}

// openWhileRexIsSlow opens a project again once the first tab has come, and before too when
// meanwhile is set.
func openWhileRexIsSlow(t *testing.T, fresh, meanwhile bool) {
	w := newWorld(t)
	// The made-up rex answers "window new" once the file "go" is there, or this process is gone.
	slow := t.TempDir()
	w.write(filepath.Join(slow, "rex"), `#!/bin/sh
if [ "$1" = window ]; then
  echo $$ >>"$FAKE_REX/asked"
  while [ ! -e "$FAKE_REX/go" ] && kill -0 $PPID 2>/dev/null; do /bin/sleep 0.02; done
fi
exec "`+filepath.Join(os.Getenv("PATH"), "rex")+`" "$@"
`)
	if err := os.Chmod(filepath.Join(slow, "rex"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", slow+string(os.PathListSeparator)+os.Getenv("PATH"))
	w.write(filepath.Join(w.fake, "silent"), "")
	var runs sync.WaitGroup
	t.Cleanup(func() { // also when the test fails before it lets them go
		w.write(filepath.Join(w.fake, "go"), "")
		runs.Wait()
	})
	start := func() chan error {
		ended := make(chan error, 1)
		runs.Go(func() { ended <- open(io.Discard, sessions.OpenSessions, w.p, fresh) })
		return ended
	}
	until := func(what string, done func() bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s took too long", what)
			}
		}
	}
	first := start()
	until("the first tab", func() bool { return w.read("asked") != "" })
	w.age(startup + time.Second)
	if meanwhile {
		second := start()
		until("the second run", func() bool { return strings.Count(w.read("asked"), "\n") > 1 || len(second) > 0 })
		if len(second) == 0 {
			t.Error("a second tab is asked for while the first is on its way")
		} else if err := <-second; err == nil || !strings.Contains(err.Error(), "its tab may still be starting; try again in 15 seconds") {
			t.Errorf("while the first tab is on its way: %v", err)
		}
	}
	w.write(filepath.Join(w.fake, "go"), "")
	if err := <-first; err == nil || !strings.Contains(err.Error(), "if no tab appeared, try again in 15 seconds") {
		t.Errorf("the first run: %v", err)
	}
	if err := w.open(w.load(w.p.Dir), fresh); err == nil || !strings.Contains(err.Error(), "its tab may still be starting") {
		t.Errorf("right after the first run failed: %v", err)
	}
	if tabs := w.tabs(); len(tabs) != 1 {
		t.Errorf("tabs = %q, want one", tabs)
	}
}

// age makes every claim older.
func (w *world) age(by time.Duration) {
	w.t.Helper()
	cache, err := os.UserCacheDir()
	if err != nil {
		w.t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(cache, "proj", "*"))
	if err != nil || len(files) == 0 {
		w.t.Fatalf("no claim to age: %v", err)
	}
	for _, file := range files {
		if err := os.Chtimes(file, time.Time{}, time.Now().Add(-by)); err != nil {
			w.t.Fatal(err)
		}
	}
}

func TestOpenAfterTheDirectoryIsGone(t *testing.T) {
	w := newWorld(t)
	if err := os.Remove(w.cwd); err != nil {
		t.Fatal(err)
	}
	err := w.open(w.p, false)
	if err == nil || !strings.Contains(err.Error(), "--fresh") {
		t.Fatalf("err = %v, want one that points to --fresh", err)
	}
	if said := onBoard(err).Error(); !strings.Contains(said, "; the R key starts a fresh one") || strings.Contains(said, "--fresh") {
		t.Errorf("on the board it says %q", said)
	}
	if other := errors.New("no such pane"); onBoard(other) != other {
		t.Error("the board changes an error that has no advice")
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

// namedBack returns the arguments of the "proj record" that a text names as the way back.
func namedBack(t *testing.T, text string) []string {
	t.Helper()
	found := regexp.MustCompile(`(?m)^to go back to the session before it:\nproj record '(.+)' --session (\S+)$`).FindStringSubmatch(text)
	if found == nil {
		t.Fatalf("no way back in %q", text)
	}
	return []string{found[1], "--session", found[2]}
}

// Whatever starts a project fresh says how to go back, and so does the new tab. The command
// that it names does go back: the next "proj open" is in the old session, also right away,
// while the tab of the fresh one still starts.
func TestFreshSaysHowToGoBack(t *testing.T) {
	for name, start := range map[string]func(w *world, out io.Writer) error{
		"the command": func(_ *world, out io.Writer) error {
			cmd := openCmd()
			cmd.SetArgs([]string{"1", "--fresh"})
			cmd.SetOut(out)
			return cmd.Execute()
		},
		"the board": func(w *world, out io.Writer) error { return open(out, sessions.OpenSessions, w.p, true) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.write(filepath.Join(w.fake, "tab"), "/bin/sh")
			var out strings.Builder
			if err := start(w, &out); err != nil {
				t.Fatal(err)
			}
			if strings.Count(out.String(), "go back") != 1 {
				t.Errorf("out = %q, want the way back once", out.String())
			}
			args := namedBack(t, out.String())
			if inTab := namedBack(t, w.read("note")); !slices.Equal(inTab, args) {
				t.Errorf("the new tab names %q, and the output %q", inTab, args)
			}
			back := recordCmd()
			back.SetArgs(args)
			back.SetOut(io.Discard)
			if err := back.Execute(); err != nil || w.load(w.p.Dir).Session != old {
				t.Fatalf("err = %v, session = %q", err, w.load(w.p.Dir).Session)
			}
			if err := w.open(w.load(w.p.Dir), false); err != nil {
				t.Fatal(err)
			}
			if tabs := w.tabs(); len(tabs) != 2 || !strings.HasSuffix(tabs[1], " "+old) || w.read("active") != "w-tab2" {
				t.Errorf("%q has the focus, and the tabs are %q; want the last one to resume %s", w.read("active"), tabs, old)
			}
		})
	}
}

// There is a way back only to a session that can be resumed and that the fresh one replaced.
func TestFreshNamesNoWayBackWithoutOne(t *testing.T) {
	for name, readme := range map[string]string{
		"no session":             "---\nstatus: active\n---\n# X\n",
		"a session that is gone": "---\nclaude_session: 44444444-4444-4444-4444-444444444444\n---\n# X\n",
	} {
		w := newWorld(t)
		w.write(filepath.Join(w.p.Dir, "README.md"), readme)
		var out strings.Builder
		if err := open(&out, sessions.OpenSessions, w.load(w.p.Dir), true); err != nil || strings.Contains(out.String()+w.read("note"), "go back") {
			t.Errorf("%s: %v, out = %q, note = %q", name, err, out.String(), w.read("note"))
		}
	}
	// A second start right after the first one goes to its tab, and replaces nothing.
	w := newWorld(t)
	w.write(filepath.Join(w.fake, "tab"), "/bin/sh")
	if err := w.open(w.p, true); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := open(&out, sessions.OpenSessions, w.load(w.p.Dir), true); err != nil || len(w.tabs()) != 1 || strings.Contains(out.String(), "go back") {
		t.Errorf("again: %v, out = %q, tabs = %q", err, out.String(), w.tabs())
	}
}

// The way back names the project by its number, which fits in a line with the ID, where that
// finds it and no other. A folder inside the project names the project, whose session it was.
func TestTheWayBackNamesTheProject(t *testing.T) {
	w := newWorld(t) // with P-001 x in no category
	root := w.filed("work", "personal/P-032 shed", "work/P-032 api", "work/P-033 one", "work/P-033 two", "work/P-001 y")
	outside := filepath.Join(t.TempDir(), "P-009 elsewhere")
	readme := "---\nclaude_session: " + old + "\nclaude_cwd: " + w.cwd + "\n---\n# X\n"
	for folder, want := range map[string]string{
		filepath.Join(root, "personal", "P-032 shed"): "personal/P-032",
		filepath.Join(root, "work", "P-032 api"):      "work/P-032",
		filepath.Join(root, "work", "P-033 one"):      "work/P-033 one",
		w.p.Dir:                                       "P-001 x",
		outside:                                       outside,
	} {
		w.write(filepath.Join(folder, "README.md"), readme)
		w.write(filepath.Join(folder, "c-1", "README.md"), "# C\n")
		for _, from := range []string{folder, filepath.Join(folder, "c-1")} {
			if folder == outside && from != folder {
				continue // a folder in one that is no project of the workspace is not of a project
			}
			w.write(filepath.Join(folder, "README.md"), readme)
			var out strings.Builder
			if err := open(&out, sessions.OpenSessions, w.load(from), true); err != nil {
				t.Fatalf("%s: %v", from, err)
			}
			args := namedBack(t, out.String())
			if args[0] != want {
				t.Errorf("%s is named %q, want %q", from, args[0], want)
			}
			back := recordCmd()
			back.SetArgs(args)
			back.SetOut(io.Discard)
			back.SetErr(io.Discard)
			if err := back.Execute(); err != nil || w.load(folder).Session != old {
				t.Errorf("proj record %q: %v, and the session is %q", args, err, w.load(folder).Session)
			}
			w.later()
		}
	}
}

func TestNewTabSaysWhyItIsAnotherSession(t *testing.T) {
	const gone = "44444444-4444-4444-4444-444444444444"
	const why = "the last session has no conversation on this computer. Either it was never used, it's on another computer, " +
		"or Claude Code deleted it. Claude Code deletes conversations after 30 days by default"
	for name, c := range map[string]struct{ readme, want string }{
		"new":      {"---\nclaude_session: " + gone + "\n---\n", "Starting fresh: " + why},
		"previous": {"---\nclaude_session: " + gone + "\nclaude_previous: " + old + "\n---\n", "Resuming the session before the last one: " + why},
		"neither":  {"---\nclaude_session: " + gone + "\nclaude_previous: " + gone[:35] + "5\n---\n", "Starting fresh: " + why},
		"folder":   {"---\nclaude_session: " + gone + "\nclaude_cwd: /not/there\n---\n", "/not/there is gone"},
		"usual":    {"---\nclaude_session: " + old + "\n---\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.write(filepath.Join(w.p.Dir, "README.md"), c.readme)
			var out strings.Builder
			if err := open(&out, sessions.OpenSessions, w.p, false); err != nil {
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

// A session that was started in its project's folder is resumed in the folder that the project
// has now, and one that starts fresh starts there without a word about the old one.
func TestOpenFollowsAProjectThatMoved(t *testing.T) {
	for _, fresh := range []bool{false, true} {
		w := newWorld(t)
		config := os.Getenv("CLAUDE_CONFIG_DIR")
		w.write(filepath.Join(config, "projects", "-w", old+".jsonl"), fmt.Sprintf("{\"cwd\":%q}\n", w.p.Dir))
		w.write(filepath.Join(w.p.Dir, "README.md"), "---\nclaude_session: "+old+"\nclaude_cwd: "+w.p.Dir+"\n---\n# X\n")
		moved := filepath.Join(filepath.Dir(w.p.Dir), "home", "P-001 x")
		if err := os.Mkdir(filepath.Dir(moved), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(w.p.Dir, moved); err != nil {
			t.Fatal(err)
		}
		if err := w.open(w.load(moved), fresh); err != nil {
			t.Errorf("fresh %v: %v", fresh, err)
			continue
		}
		if tabs := w.tabs(); len(tabs) != 1 || !strings.Contains(tabs[0], moved) || strings.Contains(w.read("note"), "gone") {
			t.Errorf("fresh %v: tabs = %q, note %q", fresh, tabs, w.read("note"))
		}
	}
}

func TestOpenStartsFromTheCheckpointWhenTheSessionIsGone(t *testing.T) {
	w := newWorld(t)
	w.write(filepath.Join(w.p.Dir, "README.md"), "---\nclaude_session: lost\n---\n# X\n")
	if err := w.open(w.p, false); err != nil {
		t.Fatal(err)
	}
	note, _ := os.ReadFile(filepath.Join(w.fake, "note"))
	if p := w.load(w.p.Dir); p.Session == "lost" || len(w.tabs()) != 1 || !strings.HasPrefix(string(note), "Starting fresh: the last session has no conversation on this computer.") {
		t.Errorf("p = %+v, tabs = %q, note = %q", p, w.tabs(), note)
	}
}

// The setting is read where the project's sessions run: a file of that folder comes before the user's own.
func TestTheNoteReadsTheSettingsOfTheFolder(t *testing.T) {
	w := newWorld(t)
	w.write(filepath.Join(w.p.Dir, "README.md"), "---\nclaude_session: lost\nclaude_cwd: "+w.cwd+"\n---\n# X\n")
	w.write(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "settings.json"), `{"cleanupPeriodDays": 365}`)
	var out strings.Builder
	if err := open(&out, sessions.OpenSessions, w.load(w.p.Dir), false); err != nil || !strings.Contains(out.String(), "; yours is set to 365 days (cleanupPeriodDays in "+os.Getenv("CLAUDE_CONFIG_DIR")+"/settings.json).\n") {
		t.Errorf("the user's own: %v, %q", err, out.String())
	}
	w.later()
	local := filepath.Join(w.cwd, ".claude", "settings.local.json")
	w.write(local, `{"cleanupPeriodDays": 7}`)
	w.write(filepath.Join(w.p.Dir, "README.md"), "---\nclaude_session: lost\nclaude_cwd: "+w.cwd+"\n---\n# X\n")
	out.Reset()
	if err := open(&out, sessions.OpenSessions, w.load(w.p.Dir), false); err != nil || !strings.Contains(out.String(), "; yours is set to 7 days (cleanupPeriodDays in "+local+").\n") {
		t.Errorf("the folder's: %v, %q", err, out.String())
	}
}

// Two computers can have the same workspace, each with the transcripts of its own sessions.
func TestOpenOnASecondComputer(t *testing.T) {
	w := newWorld(t)
	first := os.Getenv("CLAUDE_CONFIG_DIR")
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	var out strings.Builder
	if err := open(&out, sessions.OpenSessions, w.p, false); err != nil || !strings.Contains(out.String(), "\nStarting fresh: the last session has no conversation on this computer. Either it was never used, it's on another computer, or Claude Code deleted it. Claude Code deletes conversations after 30 days by default") {
		t.Errorf("on the second: %v, %q", err, out.String())
	}
	w.later()
	t.Setenv("CLAUDE_CONFIG_DIR", first)
	out.Reset()
	if err := open(&out, sessions.OpenSessions, w.load(w.p.Dir), false); err != nil || !strings.Contains(out.String(), "\nResuming the session before the last one: the last session has no conversation on this computer.") {
		t.Errorf("back on the first: %v, %q", err, out.String())
	}
	if tabs := w.tabs(); len(tabs) != 2 || !strings.HasSuffix(tabs[1], " "+old) {
		t.Errorf("tabs = %q", tabs)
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

// The commands and the board have one word for each thing: a session is resumed or fresh, only
// a limit is reset, and only a project is new.
func TestHelpHasOneWordForEachThing(t *testing.T) {
	wrong := regexp.MustCompile(`(?i)\b(reset|restart|reopen|start(s|ed)? over|new (one|session))\b`)
	for _, cmd := range []*cobra.Command{newCmd(), openCmd(), recordCmd(), boardCmd(), skillCmd()} {
		text := strings.Join([]string{cmd.Short, cmd.Long, cmd.Example, cmd.Flags().FlagUsages()}, "\n")
		if found := wrong.FindAllString(text, -1); found != nil {
			t.Errorf("the help of %q has %q:\n%s", cmd.Name(), found, text)
		}
	}
	help := openCmd().Long + openCmd().Flags().FlagUsages()
	for _, word := range []string{"resume", "fresh session", "checkpoint first"} {
		if !strings.Contains(help, word) {
			t.Errorf("the help of open has no %q:\n%s", word, help)
		}
	}
}

// One conversation gets one tab, whatever way leads to it while that tab still starts.
func TestOpenAgainByAnotherWay(t *testing.T) {
	for name, ways := range map[string]func(w *world) (first, second project.Project, fresh bool){
		"fresh, and then through a link": func(w *world) (project.Project, project.Project, bool) {
			link := filepath.Join(t.TempDir(), "link")
			if err := os.Symlink(filepath.Dir(w.p.Dir), link); err != nil {
				t.Fatal(err)
			}
			return w.p, w.load(filepath.Join(link, filepath.Base(w.p.Dir))), true
		},
		"from a second project of the session": func(w *world) (project.Project, project.Project, bool) {
			twin := filepath.Join(filepath.Dir(w.p.Dir), "P-009 twin")
			w.write(filepath.Join(twin, "README.md"), "---\nclaude_session: "+w.p.Session+"\n---\n")
			return w.p, w.load(twin), false
		},
		"after a fresh start from a checkpoint in it": func(w *world) (project.Project, project.Project, bool) {
			sub := filepath.Join(w.p.Dir, "2026-12-01")
			w.write(filepath.Join(sub, "README.md"), "# Checkpoint\n")
			return w.load(sub), w.p, true
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.write(filepath.Join(w.fake, "tab"), "/bin/sh")
			first, second, fresh := ways(w)
			if err := w.open(first, fresh); err != nil {
				t.Fatal(err)
			}
			if err := w.open(second, false); err != nil {
				t.Fatal(err)
			}
			if tabs := w.tabs(); len(tabs) != 1 {
				t.Errorf("tabs = %q, want one", tabs)
			}
		})
	}
}

// A claim that another run has leaves none behind, so that the project is not held for it.
func TestClaimsAreAllOrNone(t *testing.T) {
	newWorld(t)
	held, err := claim([]string{"b"})
	if err != nil {
		t.Fatal(err)
	}
	defer held.close()
	if _, err := claim([]string{"a", "b"}); err == nil {
		t.Fatal("b was claimed twice")
	}
	free, err := claim([]string{"a"})
	if err != nil {
		t.Fatalf("a is still claimed: %v", err)
	}
	free.close()
}

// A look can miss a tab that goes to another Rex session at that moment. A second Claude Code on
// its session would write the same transcript.
func TestOpenLooksAgainBeforeItResumes(t *testing.T) {
	w := newWorld(t)
	w.write(filepath.Join(w.fake, "panes", old), "")
	looks := 0
	missesOnce := func() (map[string]sessions.OpenSession, error) {
		if looks++; looks == 1 {
			return map[string]sessions.OpenSession{}, nil
		}
		return sessions.OpenSessions()
	}
	var out strings.Builder
	if err := open(&out, missesOnce, w.p, false); err != nil || len(w.tabs()) != 0 || !strings.Contains(out.String(), "is already open; switched to its tab") {
		t.Errorf("a session that one look missed: %v, tabs = %q, out = %q", err, w.tabs(), out.String())
	}
	// One that is not open has two looks, and then its tab.
	w = newWorld(t)
	looks = 0
	if err := open(&out, missesOnce, w.p, false); err != nil || len(w.tabs()) != 1 || looks != 2 {
		t.Errorf("a session that is not open: %v, tabs = %q, %d looks", err, w.tabs(), looks)
	}
}

// The board has no archived project, so its session shows there as one of no project.
func TestOpenSaysThatTheBoardLeavesOutAnArchivedProject(t *testing.T) {
	const says = "the board shows its session without the project"
	w := newWorld(t)
	w.write(filepath.Join(w.p.Dir, "notes", "README.md"), "# Notes\n")
	w.write(filepath.Join(w.fake, "panes", old), "")
	if out, _, err := ran(openCmd(), "1"); err != nil || !strings.Contains(out, "already open") || strings.Contains(out, says) {
		t.Errorf("a project on the board: %v, out = %q", err, out)
	}
	put := filepath.Join(os.Getenv("REXPROJ"), "x_Archived", w.p.Name)
	if err := errors.Join(os.Mkdir(filepath.Dir(put), 0o755), os.Rename(w.p.Dir, put)); err != nil {
		t.Fatal(err)
	}
	if out, _, err := ran(openCmd(), "1"); err != nil || !strings.Contains(out, "already open") || !strings.Contains(out, says) {
		t.Errorf("an open tab: %v, out = %q", err, out)
	}
	if out, _, err := ran(openCmd(), filepath.Join(put, "notes"), "--fresh"); err != nil || len(w.tabs()) != 1 || !strings.Contains(out, says) {
		t.Errorf("a new tab, from a folder in it: %v, out = %q", err, out)
	}
}

// A Claude Code that is there and does not start is named.
func TestACommandThatDoesNotStartIsNamed(t *testing.T) {
	damaged := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(damaged, []byte{0xcf, 0xfa, 0xed}, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := become(damaged, []string{"claude"}); err == nil || err.Error() != damaged+" did not start: exec format error" {
		t.Errorf("the error is %v", err)
	}
}
