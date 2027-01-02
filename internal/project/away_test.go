package project

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// linkAway puts a link to a disk that is not connected at a path.
func linkAway(t *testing.T, path string) {
	t.Helper()
	if err := os.Symlink(filepath.Join(t.TempDir(), "away"), path); err != nil {
		t.Fatal(err)
	}
}

// saysAway reports whether an error names a link that leads nowhere.
func saysAway(err error, link string) bool {
	return err != nil && strings.Contains(err.Error(), link+" is a link to ") && strings.Contains(err.Error(), "which is not there")
}

// A category on a disk that is away stays a category, and what needs its projects says where it is.
func TestACategoryThatIsAway(t *testing.T) {
	root := filed(t, "work/P-001 a")
	link := filepath.Join(root, "home")
	linkAway(t, link)
	linkAway(t, filepath.Join(root, "notes.md"))
	if got, err := Categories(root); err != nil || !slices.Equal(got, []string{"home", "work"}) {
		t.Errorf("Categories = %q, %v", got, err)
	}
	if found, err := Current(root); !saysAway(err, link) || len(found) != 1 {
		t.Errorf("Current = %s, %v", fullNames(found), err)
	}
	if _, err := Tallies(root); !saysAway(err, link) {
		t.Errorf("Tallies: %v", err)
	}
	if found, err := Find(root, []string{"home/3"}); !saysAway(err, link) {
		t.Errorf("Find = %s, %v", fullNames(found), err)
	}
	if found, err := Find(root, []string{"work/9"}); err != nil || len(found) > 0 {
		t.Errorf("Find in another category = %s, %v", fullNames(found), err)
	}
	if _, err := Create(link, "t"); !saysAway(err, link) {
		t.Errorf("Create: %v", err)
	}
	p, err := Load(filepath.Join(root, "work", "P-001 a"))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.CanMoveTo("home"); !saysAway(err, link) {
		t.Errorf("CanMoveTo: %v", err)
	}
}

// A category on a disk that may not be read does not vanish either.
func TestACategoryThatMayNotBeRead(t *testing.T) {
	root, closed := filed(t, "work/P-001 a"), filepath.Join(t.TempDir(), "closed")
	write(t, filepath.Join(closed, "home", "P-001 b", "a.md"), "")
	link := filepath.Join(root, "home")
	if err := os.Symlink(filepath.Join(closed, "home"), link); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o755) })
	if got, err := Categories(root); err != nil || !slices.Equal(got, []string{"home", "work"}) {
		t.Errorf("Categories = %q, %v", got, err)
	}
	if found, err := Current(root); err == nil || !strings.Contains(err.Error(), link) || len(found) != 1 {
		t.Errorf("Current = %s, %v", fullNames(found), err)
	}
}

// A project on a disk that is away is listed by its name, and nothing takes it for an empty one or
// for another project that has its number.
func TestAProjectThatIsAway(t *testing.T) {
	root := filed(t, "work/P-001 a", "home/P-001 b")
	link := filepath.Join(root, "work", "P-003 c")
	linkAway(t, link)
	if found, err := Current(root); !saysAway(err, link) || len(found) != 2 {
		t.Errorf("Current = %s, %v", fullNames(found), err)
	}
	if found, err := Find(root, []string{"work/3"}); err != nil || fullNames(found) != "work/P-003 c" {
		t.Errorf("Find = %s, %v", fullNames(found), err)
	}
	if p, err := Load(link); !saysAway(err, link) {
		t.Errorf("Load = %+v, %v", p, err)
	}
	p := Project{Dir: link, Name: "P-003 c", Category: "work"}
	if err := p.CanMoveTo("home"); !saysAway(err, link) {
		t.Errorf("CanMoveTo: %v", err)
	}
	if err := p.SetStatus(Done); !saysAway(err, link) {
		t.Errorf("SetStatus: %v", err)
	}
	write(t, filepath.Join(root, "work", "P-003 twin", "a.md"), "")
	if now, ok := p.Renamed(); ok {
		t.Errorf("it is taken for %s", now.FullName())
	}
}

// What a README.md on a disk that is away says is not known, which is not that it says nothing.
func TestANoteThatIsAway(t *testing.T) {
	root := filed(t, "P-001 a")
	link := filepath.Join(root, "P-001 a", "README.md")
	linkAway(t, link)
	if p, err := Load(filepath.Dir(link)); !saysAway(err, link) {
		t.Errorf("Load = %+v, %v", p, err)
	}
}

// Archived projects on a disk that is away are missed where they count, and not on the board, which
// shows none.
func TestArchivedProjectsThatAreAway(t *testing.T) {
	root := filed(t, "work/P-001 a")
	link := filepath.Join(root, "work", "x_Archived")
	linkAway(t, link)
	found, err := Current(root)
	if err != nil || len(found) != 1 {
		t.Fatalf("Current = %s, %v", fullNames(found), err)
	}
	if _, err := Tallies(root); !saysAway(err, link) {
		t.Errorf("Tallies: %v", err)
	}
	if err := found[0].CanArchive(); !saysAway(err, link) {
		t.Errorf("CanArchive: %v", err)
	}
}

// In a workspace that cannot be listed, nothing tells which project a folder lies in, and a session
// is not recorded in the folder itself.
func TestRecordInAWorkspaceThatCannotBeListed(t *testing.T) {
	root := filed(t, "work/P-001 a")
	notes := filepath.Join(root, "work", "P-001 a", "notes")
	const text = "# Notes\n"
	write(t, filepath.Join(notes, "README.md"), text)
	if err := os.Chmod(root, 0o311); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o755) })
	if _, err := Record(root, notes, "s1", notes, func(string) bool { return false }); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Record: %v", err)
	}
	if got := read(t, filepath.Join(notes, "README.md")); got != text {
		t.Errorf("the notes are now %q", got)
	}
	if _, err := SetCheckpoint(root, notes); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("SetCheckpoint: %v", err)
	}
	// A folder elsewhere needs no workspace.
	if readme, err := Record(root, t.TempDir(), "s1", "/w", func(string) bool { return false }); err != nil || read(t, readme) == "" {
		t.Errorf("Record elsewhere: %q, %v", readme, err)
	}
}
