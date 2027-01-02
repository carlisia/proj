package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/project"
)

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
	for title, want := range map[string]string{"X": "note: P-001 x has the same title, so this one is \"X 2\"\n", "y": ""} {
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

func TestNewMakesTheFirstProjectOfAWorkspace(t *testing.T) {
	newWorld(t)
	workspace := t.TempDir()
	run := func() error {
		cmd := newCmd()
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		cmd.SetArgs([]string{"first"})
		return cmd.Execute()
	}
	t.Setenv("REXPROJ", workspace)
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(workspace); err != nil || len(entries) != 1 || entries[0].Name() != "P-001 first" {
		t.Errorf("the workspace has %v, %v; want the project alone", entries, err)
	}
	missing := filepath.Join(workspace, "typo")
	t.Setenv("REXPROJ", missing)
	if err := run(); err == nil || !strings.Contains(err.Error(), "the folder that REXPROJ names is not there: "+missing+"; make it") {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("made a workspace out of a typo")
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

// The project is there when it does not open, and the error says how to go on with that one.
func TestNewThatDoesNotOpenNamesTheProject(t *testing.T) {
	w := newWorld(t)
	w.write(filepath.Join(w.fake, "fail"), "window new")
	out, _, err := ran(newCmd(), "y", "--open")
	if err == nil || !strings.Contains(err.Error(), "the project is made, and did not open") || !strings.HasSuffix(err.Error(), `proj open 'P-002'`) {
		t.Errorf("err = %v, want one that names the project", err)
	}
	if !strings.Contains(out, "P-002 y\n") {
		t.Errorf("out = %q", out)
	}
}

// A title is numbered where its category has it, archived projects included. One in another category
// changes nothing, and the note names one of the same category first.
func TestNewNumbersATitleThatIsTaken(t *testing.T) {
	w := newWorld(t)
	root := w.filed("work", "home/P-001 nvim", "work/x_Archived/P-021 Nvim", "side")
	for _, step := range []struct{ in, want, notes string }{
		{"work", "work/P-022 nvim 2", "note: work/P-021 Nvim has the same title, so this one is \"nvim 2\"\n"},
		{"work", "work/P-023 nvim 3", "note: work/P-021 Nvim has the same title, so this one is \"nvim 3\"\n"},
		{"side", "side/P-001 nvim", "note: home/P-001 nvim has the same title\n"},
	} {
		if out, notes, err := ran(newCmd(), "-c", step.in, "nvim"); err != nil || out != filepath.Join(root, step.want)+"\n" || notes != step.notes {
			t.Errorf("%s: %q, %q, %v", step.want, out, notes, err)
		}
	}
}

func TestNewReusesAProject(t *testing.T) {
	w := newWorld(t)
	root := w.filed("work", "home/P-001 nvim", "work/x_Archived/P-002 kiln", "work/x_Archived/P-003 shed", "work/P-007 Shed", "work/P-008 shed")
	for _, step := range []struct{ title, want, notes string }{
		{"nvim", "work/P-009 nvim", "note: home/P-001 nvim has the same title\n"},
		{"Nvim", "work/P-009 nvim", "note: work/P-009 nvim is there already, so no project was made\n"},
		{"shed", "work/P-007 Shed", "note: work/P-007 Shed is there already, so no project was made\n"},
		{"kiln", "work/x_Archived/P-002 kiln", "note: work/P-002 kiln is there already and is archived, so no project was made\n"},
		{"--help fails", "work/P-010 --help fails", ""},
		{"--help fails", "work/P-010 --help fails", "note: work/P-010 --help fails is there already, so no project was made\n"},
	} {
		if out, notes, err := ran(newCmd(), "--reuse", "-c", "work", "--", step.title); err != nil || out != filepath.Join(root, step.want)+"\n" || notes != step.notes {
			t.Errorf("%s: %q, %q, %v", step.title, out, notes, err)
		}
	}
	if _, _, err := ran(newCmd(), "--reuse", "--open", "-c", "work", "shed"); err != nil || len(w.tabs()) != 1 || !strings.Contains(w.tabs()[0], "P-007 Shed") {
		t.Errorf("with --open: %v, tabs %q", err, w.tabs())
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
	if err := <-done; err != nil || notes.String() != "note: P-002 meanwhile has the same title, so this one is \"Meanwhile 2\"\n" || !strings.HasSuffix(out.String(), "P-003 Meanwhile 2\n") {
		t.Errorf("out = %q, notes = %q, %v", out.String(), notes.String(), err)
	}
}

// A title with a slash is refused before the question for the category. One that starts with a
// category, as "proj open" takes it, gets the command that files the project there.
func TestNewTakesNoCategoryInTheTitle(t *testing.T) {
	w := newWorld(t)
	root := w.filed("work", "side projects", "work")
	const refused = "the title must be one non-empty line without '/' or control characters"
	for title, want := range map[string]string{
		"side projects/It's on": `a title has no '/'; for a project in side projects: proj new --category 'side projects' 'It'"'"'s on'`,
		"Work/Foo":              "a title has no '/'; for a project in work: proj new --category 'work' 'Foo'",
		"and/or":                `"and/or": ` + refused,
		"work/":                 `"work/": ` + refused,
		"work/a/b":              `"work/a/b": ` + refused,
		"two\nlines":            `"two\nlines": ` + refused,
		"":                      `"": ` + refused,
	} {
		if out, _, err := ran(newCmd(), title); err == nil || err.Error() != want || out != "" {
			t.Errorf("%s: out = %q, %v; want %s", title, out, err, want)
		}
	}
	if made, _ := filepath.Glob(filepath.Join(root, "*", "P-*")); len(made) > 0 {
		t.Errorf("it made %q", made)
	}
}
