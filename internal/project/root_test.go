package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRootIsTheFolderThatREXPROJNames(t *testing.T) {
	above := t.TempDir()
	workspace, link, file := filepath.Join(above, "my notes"), filepath.Join(above, "link"), filepath.Join(above, "file")
	if err := os.Mkdir(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(workspace, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(above, "away"), filepath.Join(above, "lost")); err != nil {
		t.Fatal(err)
	}
	write(t, file, "")
	t.Chdir(above)
	for named, want := range map[string]string{
		workspace:       workspace,
		workspace + "/": workspace,
		link:            link,
		link + "/":      link,
	} {
		t.Setenv("REXPROJ", named)
		if got, err := Root(); err != nil || got != want {
			t.Errorf("REXPROJ=%q: %q, %v; want %q", named, got, err, want)
		}
	}
	t.Setenv("REXPROJ", "my notes")
	if got, err := Root(); err != nil || !filepath.IsAbs(got) || !Same(got, workspace) {
		t.Errorf("a relative path: %q, %v; want %q", got, err, workspace)
	}
	for named, want := range map[string]string{
		"":                              "REXPROJ is not set",
		"~/work":                        `write it as "$HOME/work"`,
		filepath.Join(above, "typo"):    "is not there: " + filepath.Join(above, "typo") + "; make it, or name another",
		filepath.Join(above, "lost"):    "a link to a folder that is not there: " + filepath.Join(above, "away"),
		filepath.Join(above, "lost/"):   "a link to a folder that is not there",
		file:                            "not a directory",
		filepath.Join(file, "projects"): "not a directory",
	} {
		t.Setenv("REXPROJ", named)
		if got, err := Root(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("REXPROJ=%q: %q, %v; want an error with %q", named, got, err, want)
		}
	}
	if entries, err := os.ReadDir(workspace); err != nil || len(entries) != 0 {
		t.Errorf("the workspace has %v, %v; want it left empty", entries, err)
	}
}

// No name of a folder in the workspace is special but those of the projects, the inactive ones,
// and what starts with a dot or an underscore.
func TestAFolderInTheWorkspaceIsACategoryWhateverItsName(t *testing.T) {
	root := filed(t, "01 Projects/P-001 a", "01 Projects/personal/P-002 b", "P-003 c")
	if got, err := Categories(root); err != nil || !slices.Equal(got, []string{"", "01 Projects"}) {
		t.Errorf("Categories = %q, %v", got, err)
	}
	if got, err := Current(root); err != nil || fullNames(got) != "01 Projects/P-001 a, P-003 c" {
		t.Errorf("Current = %s, %v", fullNames(got), err)
	}
	if p, err := Load(filepath.Join(root, "01 Projects", "P-001 a")); err != nil || p.FullName() != "01 Projects/P-001 a" {
		t.Errorf("Load = %s, %v", p.FullName(), err)
	}
}

// Of a folder with much else in it, only the projects in it and right in its folders count.
// The rest is left as it is, and what lies deeper is not opened.
func TestAWorkspaceWithMuchElseInIt(t *testing.T) {
	root := filed(t, "Areas/Health/P-009 deep", ".obsidian/P-008 hidden", ".git/P-007 hidden", ".trash/P-006 hidden", "_meta/P-005 kept", "Daily", "P-001 a")
	locked := filepath.Join(root, "Areas", "Health")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if got, err := Categories(root); err != nil || !slices.Equal(got, []string{"", "Areas", "Daily"}) {
		t.Errorf("Categories = %q, %v", got, err)
	}
	if got, err := Find(root, nil); err != nil || fullNames(got) != "P-001 a" {
		t.Errorf("Find = %s, %v", fullNames(got), err)
	}
	if got, err := Current(root); err != nil || len(got) != 1 {
		t.Errorf("Current = %s, %v", fullNames(got), err)
	}
	if dir, err := Create(root, "b"); err != nil || dir != filepath.Join(root, "P-002 b") {
		t.Errorf("Create = %q, %v", dir, err)
	}
	for _, category := range []string{"Areas", "Daily", ".obsidian", "_meta"} {
		if entries, err := os.ReadDir(filepath.Join(root, category)); err != nil || category == "Daily" && len(entries) != 0 || category != "Daily" && len(entries) != 1 {
			t.Errorf("%s has %v, %v", category, entries, err)
		}
	}
}
