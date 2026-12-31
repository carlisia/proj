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

// A title with a slash is refused before the question for the category. One that starts with a
// category, as "proj open" takes it, gets the command that files the project there.
func TestNewTakesNoCategoryInTheTitle(t *testing.T) {
	w := newWorld(t)
	root := w.filed("work", "side projects", "work")
	for title, want := range map[string]string{
		"side projects/It's on": `a title has no '/'; for a project in side projects: proj new --category 'side projects' 'It'"'"'s on'`,
		"Work/Foo":              "a title has no '/'; for a project in work: proj new --category 'work' 'Foo'",
		"and/or":                "the title must be one non-empty line without '/' or control characters",
		"work/":                 "the title must be one non-empty line without '/' or control characters",
		"work/a/b":              "the title must be one non-empty line without '/' or control characters",
	} {
		if out, _, err := ran(newCmd(), title); err == nil || err.Error() != want || out != "" {
			t.Errorf("%s: out = %q, %v; want %s", title, out, err, want)
		}
	}
	if made, _ := filepath.Glob(filepath.Join(root, "*", "P-*")); len(made) > 0 {
		t.Errorf("it made %q", made)
	}
}
