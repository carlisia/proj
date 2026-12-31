package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlisia/rex-proj/internal/rex"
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

// While the category that the board showed last is away, a bare number opens no project of another
// one.
func TestOpenTakesNoOtherCategoryForOneThatIsAway(t *testing.T) {
	w := newWorld(t)
	root := w.filed("home", "home/P-005 a", "work/P-005 b")
	linkAway(t, filepath.Join(root, "home"))
	if err := os.RemoveAll(w.p.Dir); err != nil { // the one in no category, to pick from
		t.Fatal(err)
	}
	for _, args := range [][]string{{"5"}, {}} {
		if out, _, err := ran(openCmd(), args...); err == nil || len(w.tabs()) != 0 || !strings.Contains(err.Error(), "home is a link to ") || !strings.HasSuffix(err.Error(), "; in another category there is work/P-005 b") {
			t.Errorf("%q: out = %q, %v; tabs %q", args, out, err, w.tabs())
		}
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
	if err := open(&out, rex.OpenSessions, w.p, true); err != nil {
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
