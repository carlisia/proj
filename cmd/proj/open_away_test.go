package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// linkAway makes a path a link to a disk that is not connected.
func linkAway(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "away"), path); err != nil {
		t.Fatal(err)
	}
}

// While a category is away, a bare number opens no project of another one.
func TestOpenTakesNoOtherCategoryForOneThatIsAway(t *testing.T) {
	w := newWorld(t)
	root := w.filed("home", "home/P-005 a", "work/P-005 b")
	linkAway(t, filepath.Join(root, "home"))
	if err := os.RemoveAll(w.p.Dir); err != nil { // the one in no category, to pick from
		t.Fatal(err)
	}
	if out, _, err := ran(openCmd(), "5"); err == nil || len(w.tabs()) != 0 || !strings.Contains(err.Error(), "home is a link to ") || !strings.HasSuffix(err.Error(), "; if you mean work/P-005 b, write 'work/P-005'") {
		t.Errorf("out = %q, %v; tabs %q", out, err, w.tabs())
	}
	if out, _, err := ran(openCmd(), "home/5"); err == nil || !strings.Contains(err.Error(), "home is a link to ") {
		t.Errorf("out = %q, %v", out, err)
	}
}

// While the only category is away, a new project does not land beside it.
func TestNewAsksForTheCategoryThatIsAway(t *testing.T) {
	w := newWorld(t)
	root := w.filed("work", "work/P-001 a")
	if err := os.RemoveAll(w.p.Dir); err != nil {
		t.Fatal(err)
	}
	linkAway(t, filepath.Join(root, "work"))
	if out, _, err := ran(newCmd(), "Next"); err == nil {
		t.Errorf("it makes %q", out)
	}
	if made, _ := filepath.Glob(filepath.Join(root, "P-*")); len(made) > 0 {
		t.Errorf("it made %q", made)
	}
}

// A fresh session names the way back to one whose transcript is on a disk that is away.
func TestFreshNamesTheWayBackWhileTranscriptsAreAway(t *testing.T) {
	w := newWorld(t)
	projects := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects")
	folders, err := os.ReadDir(projects)
	if err != nil || len(folders) == 0 {
		t.Fatalf("%v, %v", folders, err)
	}
	for _, folder := range folders {
		linkAway(t, filepath.Join(projects, folder.Name()))
	}
	var out bytes.Buffer
	if err := open(&out, sessions.OpenSessions, w.p, true); err != nil {
		t.Fatal(err)
	}
	if got := namedBack(t, out.String()); got[len(got)-1] != old {
		t.Errorf("it names %q", got)
	}
}

// While one category is away, the others are listed all the same.
func TestCategoriesGoOnWhileOneIsAway(t *testing.T) {
	w := newWorld(t)
	root := w.filed("home", "home/P-001 a", "work/P-001 b", "work/P-002 c")
	linkAway(t, filepath.Join(root, "home"))
	out, notes, err := ran(categoriesCmd())
	if err != nil || !strings.Contains(out, "work            2         0         -\n") || !strings.Contains(notes, "projects can be missing here: ") || !strings.Contains(notes, "home is a link to ") {
		t.Errorf("%v, notes = %q, out =\n%s", err, notes, out)
	}
}

// A project is taken by its number or by a word only when no category that these look in is away: the
// one that is meant can be there. Its whole name and its category say which one it is.
func TestNoCommandGuessesWhileACategoryIsAway(t *testing.T) {
	const only, untitled = "P-001 x", "P-003"
	for name, tt := range map[string]struct {
		last  string // the category that the board showed last
		away  string
		args  []string
		write string // what the error says to write, or empty for a project that is taken
	}{
		"a number, in no category":          {"home", "home", []string{"1"}, "'" + only + "'"},
		"a word, in no category":            {"home", "home", []string{"x"}, "'" + only + "'"},
		"a number and a word":               {"home", "home", []string{"1", "x"}, "'" + only + "'"},
		"one without a title":               {"home", "home", []string{"3"}, "/" + untitled + "'"},
		"one without a title, by that name": {"home", "home", []string{untitled}, "/" + untitled + "'"},
		"after all categories":              {project.All, "home", []string{"7"}, "'work/P-007'"},
		"its whole name":                    {"home", "home", []string{only}, ""},
		"its whole name, after all":         {project.All, "home", []string{"P-007 b"}, ""},
		"its category":                      {project.All, "home", []string{"work/7"}, ""},
		"after the category of the match":   {"work", "home", []string{"7"}, "'work/P-007'"},
		"in the category of the match":      {"work", "home", []string{"work/7"}, ""},
		"only the archived ones are away":   {"work", "work/x_Archived", []string{"7"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			root := w.filed(tt.last, "home/P-001 a", untitled, "work/P-007 b", "work/x_Archived")
			linkAway(t, filepath.Join(root, tt.away))
			p, err := choose(nil, io.Discard, tt.args)
			if tt.write == "" {
				if err != nil || p.Name != only && p.Name != "P-007 b" {
					t.Errorf("it takes %q, %v", p.FullName(), err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), `in "home", and that category cannot be read: `) || !strings.HasSuffix(err.Error(), tt.write) {
				t.Fatalf("it takes %q, %v; want the category and %s", p.FullName(), err, tt.write)
			}
			// What the error says to write is taken.
			_, said, _ := strings.Cut(err.Error(), ", write '")
			if p, err := choose(nil, io.Discard, []string{strings.TrimSuffix(said, "'")}); err != nil || p.Dir == "" {
				t.Errorf("%s: it takes %q, %v", said, p.FullName(), err)
			}
		})
	}
}

// The commands that change a project change none then.
func TestNoCommandChangesAProjectWhileACategoryIsAway(t *testing.T) {
	w := newWorld(t)
	root := w.filed("home", "home", "work")
	linkAway(t, filepath.Join(root, "home"))
	before := tree(t, root)
	for name, run := range map[string]func() (string, string, error){
		"open":        func() (string, string, error) { return ran(openCmd(), "1") },
		"open fresh":  func() (string, string, error) { return ran(openCmd(), "1", "--fresh") },
		"move":        func() (string, string, error) { return ran(moveCmd(), "1", "work") },
		"archive":     func() (string, string, error) { return ran(archiveCmd(), "1") },
		"record":      func() (string, string, error) { return ran(recordCmd(), "1", "--session", old) },
		"record none": func() (string, string, error) { return ran(recordCmd(), "1", "--session", "none") },
	} {
		if out, _, err := run(); err == nil || out != "" || !strings.Contains(err.Error(), `"home", and that category cannot be read`) {
			t.Errorf("%s: out = %q, %v", name, out, err)
		}
	}
	if tree(t, root) != before || len(w.tabs()) != 0 {
		t.Errorf("something changed, or a tab opened: %q", w.tabs())
	}
	if _, notes, err := ran(listCmd(), "1"); err != nil || !strings.Contains(notes, "projects can be missing here: ") {
		t.Errorf("list: %v, notes = %q", err, notes)
	}
}
