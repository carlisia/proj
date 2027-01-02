package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/carlisia/rex-proj/internal/lock"
)

// filed makes a workspace with these folders in it, has REXPROJ name it, and returns its path.
func filed(t *testing.T, folders ...string) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("REXPROJ", root)
	for _, folder := range folders {
		if err := os.MkdirAll(filepath.Join(root, folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// fullNames returns the full names of projects, sorted, with a mark on the archived ones.
func fullNames(projects []Project) string {
	var names []string
	for _, p := range projects {
		name := p.FullName()
		if p.Archived() {
			name += " (archived)"
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

func TestCategoriesAreTheOtherFolders(t *testing.T) {
	root := filed(t, "work", "Personal", "side gigs", "2026", ".hidden", "_meta", "x_Archived", "P-001 a", "P-19-b", "p-3 c", "P-99999999999999999999 d")
	write(t, filepath.Join(root, "PROJECTS.base"), "")
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	got, err := Categories(root)
	if want := []string{"", "2026", "linked", "Personal", "side gigs", "work"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Categories = %q, %v; want %q", got, err, want)
	}
	// With no project beside them, there is no place for those in none.
	if got, err := Categories(filed(t, "work", "personal", "x_Archived/P-001 a")); err != nil || !slices.Equal(got, []string{"personal", "work"}) {
		t.Errorf("without projects beside them: %q, %v", got, err)
	}
	for _, flat := range [][]string{{"P-001 a", "x_Archived/P-002 b"}, {"x_Archived"}, {".trash"}, {"_meta/P-001 a"}} {
		if got, err := Categories(filed(t, flat...)); err != nil || len(got) != 0 {
			t.Errorf("%q has the categories %q, %v", flat, got, err)
		}
	}
}

// A category can be named as people name all of them. It is a category like any other, and
// none can have the name that the program has for all.
func TestNoCategoryIsAll(t *testing.T) {
	root := filed(t, "All/P-001 a", "work/P-001 b")
	if got, err := Categories(root); err != nil || !slices.Equal(got, []string{"All", "work"}) {
		t.Errorf("Categories = %q, %v", got, err)
	}
	if name, err := NewCategory(root, All); err == nil {
		t.Errorf("NewCategory makes %q", name)
	}
}

// half is a workspace that is half moved: some projects are filed, and some are not yet.
func half(t *testing.T) string {
	return filed(t, "P-001 a", "P-021 b", "P-021 c", "x_Archived/P-004 d",
		"personal/P-002 e", "personal/x_Archived/P-003 f", "personal/notes/P-009 no project", "work/P-001 g", "empty")
}

func TestAHalfMovedWorkspaceLosesNoProject(t *testing.T) {
	root := half(t)
	current, err := Current(root)
	if got := fullNames(current); err != nil || got != "P-001 a, P-021 b, P-021 c, personal/P-002 e, work/P-001 g" {
		t.Errorf("Current = %s, %v", got, err)
	}
	for query, want := range map[string]string{
		"":           "P-001 a, P-004 d (archived), P-021 b, P-021 c, personal/P-002 e, personal/P-003 f (archived), work/P-001 g",
		"1":          "P-001 a, work/P-001 g",
		"work/1":     "work/P-001 g",
		"Work/p-001": "work/P-001 g",
		"work/":      "work/P-001 g",
		"work/2":     "",
		"personal/f": "personal/P-003 f (archived)",
		"empty/":     "",
		"none/1":     "",
	} {
		found, err := Find(root, strings.Fields(query))
		if got := fullNames(found); err != nil || got != want {
			t.Errorf("Find(%q) = %s, %v; want %s", query, got, err, want)
		}
	}
	// Loading a project by its folder alone gives its category too.
	for dir, want := range map[string]string{"P-001 a": "", "personal/P-002 e": "personal", "personal/x_Archived/P-003 f": "personal", "x_Archived/P-004 d": "", "personal/notes/P-009 no project": "", "empty": ""} {
		if p, err := Load(filepath.Join(root, dir)); err != nil || p.Category != want {
			t.Errorf("Load(%q) is in %q, %v; want %q", dir, p.Category, err, want)
		}
	}
}

// A category that cannot be read is reported, and hides no other project.
func TestAnUnreadableCategoryHidesNoOther(t *testing.T) {
	root := filed(t, "P-001 a", "locked", "work/P-001 g")
	locked := filepath.Join(root, "locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	current, err := Current(root)
	if got := fullNames(current); got != "P-001 a, work/P-001 g" || err == nil || !strings.Contains(err.Error(), "locked") {
		t.Errorf("Current = %s, %v", got, err)
	}
	if found, err := Find(root, []string{"work/1"}); err != nil || len(found) != 1 {
		t.Errorf("Find = %+v, %v", found, err)
	}
	if found, err := Find(root, []string{"7"}); err == nil {
		t.Errorf("Find found %+v, and does not say what it could not read", found)
	}
}

func TestNumbersRunPerCategory(t *testing.T) {
	root := half(t)
	for in, want := range map[string]string{"": "P-022 t", "personal": "P-004 t", "work": "P-002 t", "empty": "P-001 t"} {
		if dir, err := Create(filepath.Join(root, in), "t"); err != nil || dir != filepath.Join(root, in, want) {
			t.Errorf("in %q: Create = %q, %v; want %s", in, dir, err, want)
		}
	}
	if twin, err := Titled(root, "G", ""); err != nil || twin != "work/P-001 g" {
		t.Errorf("Titled = %q, %v", twin, err)
	}
	if twin, err := Titled(root, "g", filepath.Join(root, "work", "P-001 g")); err != nil || twin != "" {
		t.Errorf("Titled but itself = %q, %v", twin, err)
	}
}

// The note about a same title knows a title after a dash, as Find and MoveTo do.
func TestTitledKnowsANameWithADash(t *testing.T) {
	root := filed(t, "personal/P-032-Garden shed", "work/P-001 Bread")
	for title, want := range map[string]string{"garden shed": "personal/P-032-Garden shed", " Bread ": "work/P-001 Bread", "shed": "", "1 Bread": ""} {
		if twin, err := Titled(root, title, ""); err != nil || twin != want {
			t.Errorf("Titled(%q) = %q, %v; want %q", title, twin, err, want)
		}
	}
}

func TestNewCategory(t *testing.T) {
	root := filed(t, "work")
	for _, name := range []string{" side gigs ", "work"} {
		if got, err := NewCategory(root, name); err != nil || got != strings.TrimSpace(name) || !isFolder(filepath.Join(root, got)) {
			t.Errorf("NewCategory(%q) = %q, %v", name, got, err)
		}
	}
	write(t, filepath.Join(root, "a file"), "")
	for _, name := range []string{"", " ", "a/b", "..", ".hidden", "_meta", "P-7", "p-7 x", "X_archived", "a\nb", "a file"} {
		if got, err := NewCategory(root, name); err == nil {
			t.Errorf("NewCategory(%q) = %q", name, got)
		}
	}
}

// A project takes the next free number of the category that it moves to, and keeps its title,
// all that is in it and whether it is active.
func TestMoveTo(t *testing.T) {
	root := filed(t, "personal/P-032-Garden shed", "personal/x_Archived/P-031 old", "work/P-004 x", "work/x_Archived/P-006 y", "empty")
	note := "---\nstatus: active\nclaude_session: " + idA + "\nclaude_cwd: " + filepath.Join(root, "personal", "P-032-Garden shed") + "\ncheckpoint: sub\n---\n# X\n"
	write(t, filepath.Join(root, "personal", "P-032-Garden shed", "README.md"), note)
	p, err := Load(filepath.Join(root, "personal", "P-032-Garden shed"))
	if err != nil {
		t.Fatal(err)
	}
	now, err := p.MoveTo("work")
	dir := filepath.Join(root, "work", "P-007 Garden shed")
	if err != nil || now.Dir != dir || now.FullName() != "work/P-007 Garden shed" {
		t.Fatalf("MoveTo = %+v, %v", now, err)
	}
	if now.Session != idA || now.Cwd != dir || now.Checkpoint != filepath.Join(dir, "sub", "README.md") || now.Status != Active {
		t.Errorf("it is now %+v", now)
	}
	if got := read(t, filepath.Join(dir, "README.md")); got != note {
		t.Errorf("its README.md became %q", got)
	}
	if found, ok := p.Renamed(); !ok || found.Dir != dir {
		t.Errorf("it is found again as %+v, %v", found, ok)
	}

	old, err := Load(filepath.Join(root, "personal", "x_Archived", "P-031 old"))
	if err != nil {
		t.Fatal(err)
	}
	if now, err := old.MoveTo("empty"); err != nil || now.Dir != filepath.Join(root, "empty", "x_Archived", "P-001 old") {
		t.Errorf("an archived one: %+v, %v", now, err)
	}
}

func TestArchive(t *testing.T) {
	root := filed(t, "P-001 a", "personal/P-004 b", "personal/notes", "work/P-001 g", "work/x_Archived/P-001 g")
	for dir, want := range map[string]string{"P-001 a": "x_Archived/P-001 a", "personal/P-004 b": "personal/x_Archived/P-004 b"} {
		p, err := Load(filepath.Join(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		if err := p.CanArchive(); err != nil {
			t.Errorf("%s: CanArchive = %v", dir, err)
		}
		now, err := p.Archive()
		if err != nil || now.Dir != filepath.Join(root, want) || !now.Archived() || now.Category != p.Category || isFolder(p.Dir) {
			t.Errorf("%s: %+v, %v", dir, now, err)
		}
		if again, err := now.Archive(); err == nil {
			t.Errorf("%s, again: %+v", dir, again)
		}
		back, err := now.Unarchive()
		if err != nil || back.Dir != p.Dir || back.Archived() || back.Category != p.Category || isFolder(now.Dir) {
			t.Errorf("%s, back: %+v, %v", dir, back, err)
		}
		if again, err := back.Unarchive(); err == nil {
			t.Errorf("%s, back again: %+v", dir, again)
		}
	}
	// It never goes over another folder, and is about projects alone.
	if p, err := Load(filepath.Join(root, "work", "x_Archived", "P-001 g")); err != nil {
		t.Fatal(err)
	} else if now, err := p.Unarchive(); err == nil || !isFolder(p.Dir) {
		t.Errorf("back over another: %+v, %v", now, err)
	}
	for _, dir := range []string{"work/P-001 g", "personal/notes"} {
		p, err := Load(filepath.Join(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		if now, err := p.Archive(); err == nil || !isFolder(p.Dir) {
			t.Errorf("%s: %+v, %v", dir, now, err)
		}
	}
	if dir, err := Create(filepath.Join(root, "personal"), "t"); err != nil || filepath.Base(dir) != "P-005 t" {
		t.Errorf("the next project is %q, %v", dir, err)
	}
}

// A project whose folder name is taken beside x_Archived stays where it is, and the error says so
// before anything else is said of the move.
func TestUnarchiveRefusesANameThatIsTaken(t *testing.T) {
	root := filed(t, "work/x_Archived/P-001 g", "work/P-001 G", "work/x_Archived/P-002 h")
	write(t, filepath.Join(root, "work", "P-002 h"), "a file")
	for _, name := range []string{"P-001 g", "P-002 h"} {
		p, err := Load(filepath.Join(root, "work", "x_Archived", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := p.CanUnarchive(); err == nil || !strings.Contains(err.Error(), "another work/"+name+" is in "+filepath.Join(root, "work")+" already") || !isFolder(p.Dir) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A README.md that is a link with a relative path finds another note, or none, from another parent.
func TestUnarchiveKeepsTheNoteOfALink(t *testing.T) {
	for name, test := range map[string]struct {
		target string
		moves  bool
	}{
		"to another note from there": {"../notes/old.md", false},
		"to none from there":         {"../mine/old.md", false},
		"in the project":             {"sub/old.md", true},
		"to none as it is":           {"../shared/old.md", true},
	} {
		t.Run(name, func(t *testing.T) {
			root := filed(t, "work/x_Archived/P-002 old")
			for _, note := range []string{"work/x_Archived/notes/old.md", "work/x_Archived/mine/old.md", "work/x_Archived/P-002 old/sub/old.md", "work/shared/old.md"} {
				write(t, filepath.Join(root, note), "---\nstatus: waiting\n---\n")
			}
			write(t, filepath.Join(root, "work", "notes", "old.md"), "---\nstatus: done\n---\n")
			dir := filepath.Join(root, "work", "x_Archived", "P-002 old")
			if err := os.Symlink(test.target, filepath.Join(dir, readmeName)); err != nil {
				t.Fatal(err)
			}
			now, err := Project{Name: "P-002 old", Dir: dir, Category: "work"}.Unarchive()
			switch {
			case test.moves && (err != nil || now.Status != Waiting || now.Archived()):
				t.Errorf("%+v, %v", now, err)
			case !test.moves && (err == nil || !strings.Contains(err.Error(), "the README.md of work/P-002 old is a link") || !isFolder(dir)):
				t.Errorf("%+v, %v", now, err)
			}
		})
	}
}

// The path of an archived project has the letter case that its folder was made or typed in.
func TestAnArchivedFolderInAnotherLetterCase(t *testing.T) {
	root := filed(t, "work/x_archived/P-002 old")
	p, err := Load(filepath.Join(root, "work", "x_archived", "P-002 old"))
	if err != nil || !p.Archived() || p.FullName() != "work/P-002 old" {
		t.Errorf("%+v, %v", p, err)
	}
	if now, err := p.Unarchive(); err != nil || now.Dir != filepath.Join(root, "work", "P-002 old") {
		t.Errorf("Unarchive = %+v, %v", now, err)
	}
}

// A link with a relative path leads elsewhere from another folder, so the user moves it.
func TestArchiveRefusesALink(t *testing.T) {
	root := filed(t, "work")
	shed := filepath.Join(root, "..", "code", "shed")
	write(t, filepath.Join(shed, "a.md"), "")
	link := filepath.Join(root, "work", "P-001 shed")
	if err := os.Symlink("../../code/shed", link); err != nil {
		t.Fatal(err)
	}
	p, err := Load(link)
	if err != nil {
		t.Fatal(err)
	}
	can := p.CanArchive()
	if now, err := p.Archive(); err == nil || !strings.Contains(err.Error(), "move it by hand") || can == nil || can.Error() != err.Error() {
		t.Errorf("Archive = %+v, %v, and CanArchive = %v", now, err, can)
	}
	if !Same(link, shed) {
		t.Error("the link does not lead to its folder any more")
	}
	if found, err := Find(root, []string{"1"}); err != nil || fullNames(found) != "work/P-001 shed" {
		t.Errorf("Find = %s, %v", fullNames(found), err)
	}
}

// A move keeps a link that leads to its folder from the new place too, and refuses any other.
func TestMoveToKeepsALinkWorking(t *testing.T) {
	for _, test := range []struct {
		is, at, target, to string
		moves              bool
	}{
		{"up and out", "personal/P-001 a", "../../code/shed", "work", true},
		{"an archived one", "personal/x_Archived/P-001 a", "../../../code/shed", "work", true},
		{"an archived one, to the first there", "personal/x_Archived/P-001 a", "./../../../code/shed", "work", true},
		{"an archived one in its category", "personal/x_Archived/P-001 a", "../shed", "work", false},
		{"an absolute path", "personal/P-001 a", "/", "work", true},
		{"in its category", "personal/P-001 a", "shed", "work", false},
		{"a namesake there", "personal/P-001 a", "both", "work", false},
		{"into a linked category", "personal/P-001 a", "../../code/shed", "linked", false},
	} {
		root := filed(t, "personal/x_Archived", "personal/shed", "personal/both", "work/both", "../code/shed", "../disk/deep/er")
		if err := os.Symlink("../disk/deep/er", filepath.Join(root, "linked")); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(root, test.at)
		if err := os.Symlink(test.target, link); err != nil {
			t.Fatal(err)
		}
		p, err := Load(link)
		if err != nil {
			t.Fatal(err)
		}
		can := p.CanMoveTo(test.to)
		now, err := p.MoveTo(test.to)
		if (can == nil) != (err == nil) || can != nil && can.Error() != err.Error() {
			t.Errorf("%s: CanMoveTo = %v, and MoveTo has %v", test.is, can, err)
		}
		if test.moves && (err != nil || now.Category != test.to || !os.SameFile(p.folder, now.folder)) {
			t.Errorf("%s: MoveTo = %+v, %v", test.is, now, err)
		}
		if !test.moves && (err == nil || !strings.Contains(err.Error(), "move it by hand") || !isFolder(link)) {
			t.Errorf("%s: MoveTo = %+v, %v; want a refusal", test.is, now, err)
		}
	}
}

// A README.md that cannot be read does not make a move that was done look like one that failed.
func TestAMoveOfAnUnreadableProject(t *testing.T) {
	root := filed(t, "work/P-004 x")
	readme := filepath.Join(root, "personal", "P-032 shed", "README.md")
	write(t, readme, "---\nstatus: active\n---\n")
	p, err := Load(filepath.Dir(readme))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(readme, 0); err != nil {
		t.Fatal(err)
	}
	now, err := p.MoveTo("work")
	if err != nil || now.FullName() != "work/P-005 shed" || now.Dir != filepath.Join(root, "work", "P-005 shed") || now.Rank != 5 {
		t.Fatalf("MoveTo = %+v, %v", now, err)
	}
	away, err := now.Archive()
	if err != nil || away.FullName() != "work/P-005 shed" || !away.Archived() || !isFolder(away.Dir) {
		t.Errorf("Archive = %+v, %v", away, err)
	}
}

// Two moves into one category at once get two numbers, because the second one waits until the
// first has its folder.
func TestMoveToHoldsTheCategoryWhileItPicksANumber(t *testing.T) {
	root := filed(t, "personal/P-001 a", "work/P-004 x")
	work := filepath.Join(root, "work")
	p, err := Load(filepath.Join(root, "personal", "P-001 a"))
	if err != nil {
		t.Fatal(err)
	}
	readings := 0
	afterReading = func(dir string) {
		if dir != work {
			return
		}
		readings++
		if held, err := lock.OnBriefly(work); err == nil {
			held.Close()
			t.Error("another caller has the lock on the category while the number is picked")
		} else if !strings.Contains(err.Error(), "locked by another proj") {
			t.Error(err)
		}
	}
	t.Cleanup(func() { afterReading = func(string) {} })
	if now, err := p.MoveTo("work"); err != nil || now.Name != "P-005 a" || readings == 0 {
		t.Errorf("MoveTo = %+v, %v, after %d readings", now, err, readings)
	}
}

func TestMoveToRefuses(t *testing.T) {
	root := filed(t, "P-001 a", "personal/P-001 b", "personal/notes", "work/sub")
	for _, test := range []struct{ dir, to, want string }{
		{"P-001 a", "work", "move its folder"},
		{"personal/P-001 b", "personal", "personal/P-001 b is in personal already"},
		{"personal/P-001 b", All, "no category"},
		{"personal/P-001 b", "none", "no category"},
		{"personal/P-001 b", "", "no category"},
		{"personal/P-001 b", "work/sub", "no category"},
		{"personal/P-001 b", "..", "no category"},
		{"personal/notes", "work", "not a numbered project"},
	} {
		p, err := Load(filepath.Join(root, test.dir))
		if err != nil {
			t.Fatal(err)
		}
		if now, err := p.MoveTo(test.to); err == nil || !strings.Contains(err.Error(), test.want) || !isFolder(p.Dir) {
			t.Errorf("%s to %q: %+v, %v", test.dir, test.to, now, err)
		}
	}
}

// A project that the user moves into a category is known there, though another one with its
// number stays behind.
func TestRenamedFollowsADraggedProject(t *testing.T) {
	root := half(t)
	p, err := Load(filepath.Join(root, "P-021 b"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "personal", "P-021 b")
	if err := os.Rename(p.Dir, dir); err != nil {
		t.Fatal(err)
	}
	if now, ok := p.Renamed(); !ok || now.Dir != dir || now.Category != "personal" {
		t.Errorf("Renamed = %+v, %v; want the one in %s", now, ok, dir)
	}
}

// A path inside a project of a category leads to that project.
func TestRecordInACategory(t *testing.T) {
	root := filed(t, "personal/P-002 e", "work/x_Archived/P-001 g")
	for _, dir := range []string{"personal/P-002 e", "work/x_Archived/P-001 g"} {
		dir = filepath.Join(root, dir)
		write(t, filepath.Join(dir, "sub", "README.md"), "# X\n")
		readme, err := Record(root, filepath.Join(dir, "sub"), idA, "/w", never)
		if err != nil || readme != filepath.Join(dir, "README.md") {
			t.Errorf("Record = %q, %v", readme, err)
		}
		if p, err := SetCheckpoint(root, dir); err != nil || p.Dir != dir {
			t.Errorf("SetCheckpoint = %+v, %v", p, err)
		}
	}
}

func TestTallies(t *testing.T) {
	root := half(t)
	// A README.md that cannot be read leaves its project a project.
	if err := os.MkdirAll(filepath.Join(root, "work", "P-001 g", "README.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Tallies(root)
	want := []Tally{{"", 3, 1}, {"empty", 0, 0}, {"personal", 1, 1}, {"work", 1, 0}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Tallies = %v, %v; want %v", got, err, want)
	}
	got, err = Tallies(filed(t, "x_Archived/P-001 a", "work"))
	if err != nil || !slices.Equal(got, []Tally{{"", 0, 1}, {"work", 0, 0}}) {
		t.Errorf("with archived ones alone in none: %v, %v", got, err)
	}
	if got, err := Tallies(filed(t, "P-001 a")); err != nil || got != nil {
		t.Errorf("of a flat workspace: %v, %v", got, err)
	}
	if err := os.Chmod(filepath.Join(root, "work"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "work"), 0o755) })
	want[3].Projects = 0
	if got, err := Tallies(root); err == nil || !slices.Equal(got, want) || !strings.Contains(err.Error(), "work") {
		t.Errorf("with one that cannot be read: %v, %v", got, err)
	}
}
