package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestACategoryIsFoundHoweverItsAccentIsSpelled has a category as Finder names its folder, with a
// letter and its accent as two characters, and names it as a keyboard types it, with one.
func TestACategoryIsFoundHoweverItsAccentIsSpelled(t *testing.T) {
	const folder, typed = "Cafe\u0301", "Caf\u00e9"
	w := newWorld(t)
	root := w.filed("work", folder+"/P-001 menu", "work/P-027 parser")
	if _, err := os.Stat(filepath.Join(root, typed)); err != nil {
		t.Skip("this disk tells the two spellings of an accent apart:", err)
	}
	t.Chdir(t.TempDir())
	out, _, err := ran(listCmd(), typed+"/")
	if want := "STATUS  PROJECT\n-       " + folder + "/P-001 menu\n"; err != nil || out != want {
		t.Errorf("list: %q, %v; want %q", out, err, want)
	}
	if out, _, err := ran(listCmd(), "--paths", typed+"/1"); err != nil || out != filepath.Join(root, folder, "P-001 menu")+"\n" {
		t.Errorf("list of a project in it: %q, %v", out, err)
	}
	if got, _ := completeProject(nil, nil, typed+"/"); !slices.Contains(got, typed+"/P-001 menu") {
		t.Errorf("Tab after the category offers %q", got)
	}
	out, _, err = ran(moveCmd(), "27", typed)
	if want := "work/P-027 parser is now " + folder + "/P-002 parser, in "; err != nil || !strings.HasPrefix(out, want) {
		t.Errorf("move: %q, %v; want %q", out, err, want)
	}
	out, _, err = ran(newCmd(), "--category", typed, "Prices")
	if want := filepath.Join(root, folder, "P-003 Prices") + "\n"; err != nil || out != want {
		t.Errorf("new: %q, %v; want %q", out, err, want)
	}
	if _, _, err := ran(moveCmd(), folder+"/3", "Caf\u00e8"); err == nil || !strings.Contains(err.Error(), "there is no category") {
		t.Errorf("a category with another accent: %v", err)
	}
}

func TestColumnsAreAsWideAsTheyAreOnTheScreen(t *testing.T) {
	w := newWorld(t) // with P-001 x in no category
	w.filed("work", "Cafe\u0301/P-001 menu", "work/P-027 parser", "\u5de5\u4f5c/P-001 report", "\U0001f98a den/P-001 burrow")
	want := "CATEGORY        PROJECTS  ARCHIVED  SEEN\n" +
		"in no category  1         0         -\n" +
		"Cafe\u0301            1         0         -\n" +
		"work            1         0         last\n" +
		"\u5de5\u4f5c            1         0         -\n" +
		"\U0001f98a den          1         0         -\n"
	if out, _, err := ran(categoriesCmd()); err != nil || out != want {
		t.Errorf("%v, out =\n%s\nwant\n%s", err, out, want)
	}
}

func TestWorkersWithAChineseTitleStayInColumns(t *testing.T) {
	workersOf(t, "s1")
	for id, title := range map[string]string{"a": "\u62a5\u544a", "b": "report"} {
		if out, err := projWorker("start", id, "--title", title, "--note", "x"); err != nil {
			t.Fatal(err, out)
		}
	}
	out, err := projWorker("list")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if err != nil || len(lines) != 3 {
		t.Fatalf("the list is %q, %v", out, err)
	}
	// The note of each row starts under the heading, by the places on the screen.
	at := strings.Index(lines[0], "NOTE")
	for _, line := range lines[1:] {
		if before, _, found := strings.Cut(line, "  x  "); !found || ansi.StringWidth(before)+2 != at {
			t.Errorf("NOTE is at %d, and the note of this row is not:\n%s", at, out)
		}
	}
}
