package project

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Every writer changes a different property, so all of the changes must be there afterwards. A
// writer gives up after lock.Brief, which the flushes of two others on a slow disk can outlast, so
// nothing is flushed here.
func TestConcurrentWritesKeepEachOther(t *testing.T) {
	syncFile = func(*os.File) error { return nil }
	t.Cleanup(func() { syncFile = (*os.File).Sync })
	root := t.TempDir()
	dir := filepath.Join(root, "P-001 x")
	for range 50 {
		write(t, filepath.Join(dir, "README.md"), "---\nstatus: backlog\n---\n# X\n")
		var wg sync.WaitGroup
		for _, change := range []func() error{
			func() error { return (&Project{Dir: dir}).SetStatus(Done) },
			func() error { return (&Project{Dir: dir}).SetRank(7.5) },
			func() error { _, err := Record(root, dir, idA, "/w", never); return err },
		} {
			wg.Go(func() {
				if err := change(); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		p, err := Load(dir)
		if err != nil || p.Status != Done || p.Rank != 7.5 || p.Session != idA {
			t.Fatalf("a change was lost: %+v, %v", p, err)
		}
	}
}

func TestCurrentSkipsUnreadableProject(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "P-001 good", "README.md"), "---\nstatus: active\n---\n")
	bad := filepath.Join(root, "P-002 bad", "README.md")
	write(t, bad, "x")
	if err := os.Chmod(bad, 0); err != nil {
		t.Fatal(err)
	}
	got, err := Current(root)
	if len(got) != 1 || got[0].Name != "P-001 good" {
		t.Errorf("Current = %+v, want the good project", got)
	}
	if err == nil || !strings.Contains(err.Error(), "P-002 bad") {
		t.Errorf("err = %v, want one that names the bad project", err)
	}
}

// A project whose README.md cannot be read is found by its name like the others. Reading it
// gives the error, and so does writing to it, which leaves it as it is.
func TestFindKeepsAnUnreadableProject(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "P-001 good", "README.md"), "---\nstatus: active\n---\n")
	bad := filepath.Join(root, "P-002 bad", "README.md")
	write(t, bad, "---\nstatus: waiting\n---\n")
	if err := os.Chmod(bad, 0); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{"": "P-001 good, P-002 bad", "1": "P-001 good", "2": "P-002 bad", "bad": "P-002 bad"} {
		found, err := Find(root, strings.Fields(query))
		var names []string
		for _, p := range found {
			names = append(names, p.Name)
		}
		if got := strings.Join(names, ", "); err != nil || got != want {
			t.Errorf("Find(%q) = %s, err %v; want %s", query, got, err, want)
		}
	}
	found, err := Find(root, []string{"2"})
	if err != nil || len(found) != 1 {
		t.Fatalf("Find(2) = %+v, %v", found, err)
	}
	p := found[0]
	if p.Dir != filepath.Dir(bad) || p.Rank != 2 || p.Status != "" || !p.Numbered() {
		t.Errorf("the unreadable project is %+v", p)
	}
	if _, err := Load(p.Dir); err == nil || !strings.Contains(err.Error(), "P-002 bad") {
		t.Errorf("Load: %v, want an error that names the project", err)
	}
	if _, err := p.SetSession(idA, "/w", never); err == nil {
		t.Error("SetSession wrote to a README.md that it could not read")
	}
	if err := os.Chmod(bad, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := read(t, bad); got != "---\nstatus: waiting\n---\n" {
		t.Errorf("the unreadable README.md changed to %q", got)
	}
}

func TestWriteKeepsAnEditMadeMeanwhile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	write(t, path, "---\nstatus: active\n---\nold\n")
	first := true
	err := writeFields(path, func([]string, string) []field {
		if first {
			first = false
			write(t, path, "---\nstatus: active\n---\nedited\n")
		}
		return []field{{keyStatus, Done}}
	})
	if got := read(t, path); err != nil || got != "---\nstatus: done\n---\nedited\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestWriteKeepsWindowsLineEnds(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "README.md")
	for _, mark := range []string{"", "\ufeff"} {
		write(t, path, mark+"---\r\ntags: [a]\r\nstatus: waiting\r\n---\r\n# X\r\n")
		if err := (&Project{Dir: dir}).SetRank(3); err != nil {
			t.Fatal(err)
		}
		if got := read(t, path); got != mark+"---\r\ntags: [a]\r\nstatus: waiting\r\nrank: 3\r\n---\r\n# X\r\n" {
			t.Errorf("got %q", got)
		}
	}
}

func TestInterruptedWriteLeavesNothingBehind(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".proj-tmp"), "half a no")
	if err := (&Project{Dir: dir}).SetStatus(Done); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".proj-tmp")); err == nil {
		t.Error("the interrupted write's file is still there")
	}
}

func TestRecordThroughLinkedWorkspace(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "P-001 x")
	write(t, filepath.Join(dir, "sub", "README.md"), "# X\n")
	readme, err := Record(link, filepath.Join(dir, "sub"), idA, "/w", never)
	if err != nil || readme != filepath.Join(dir, "README.md") {
		t.Errorf("Record = %q, %v", readme, err)
	}
}

func TestRecordNeedsTheCheckpointFile(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "P-001 x")
	write(t, filepath.Join(dir, "sub", "notes.md"), "")
	if _, err := Record(root, filepath.Join(dir, "sub"), idA, "/w", never); err == nil {
		t.Error("Record accepted a folder without a README.md")
	}
}

func TestCreateSkipsNumbersInUse(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "P-002 linked")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "P-99999999999999999999 x", "a.md"), "")
	dir, err := Create(root, "t")
	if err != nil || filepath.Base(dir) != "P-003 t" {
		t.Errorf("Create = %q, %v", dir, err)
	}
}

func TestRootIsAbsolute(t *testing.T) {
	workspace := t.TempDir()
	write(t, filepath.Join(workspace, "P-001 x", "a.md"), "")
	t.Chdir(workspace)
	t.Setenv("REXPROJ", ".")
	root, err := Root()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Current(root); err != nil || len(got) != 1 {
		t.Errorf("Current = %v, %v", got, err)
	}
}

// A write that was interrupted in a note that may not be written leaves a file of that mode.
func TestWriteReplacesALeftoverItMayNotWrite(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "README.md"), "---\nstatus: active\n---\n")
	write(t, filepath.Join(dir, ".proj-tmp"), "half a no")
	if err := os.Chmod(filepath.Join(dir, ".proj-tmp"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := (&Project{Dir: dir}).SetStatus(Waiting); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "README.md")); got != "---\nstatus: waiting\n---\n" {
		t.Errorf("got %q", got)
	}
}

// An editor that writes the note in place can do so after the last comparison, into the
// file that the write then replaces.
func TestWriteKeepsAnEditInPlaceAtTheLastMoment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	write(t, path, "---\nstatus: active\n---\nold\n")
	edits := 0
	beforeRename = func() {
		if edits++; edits > 1 {
			return
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString("edited\n"); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { beforeRename = func() {} })
	err := writeFields(path, only(field{keyStatus, Done}))
	if got := read(t, path); err != nil || got != "---\nstatus: done\n---\nold\nedited\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

// A project that is a link to a disk that is away now still has its number.
func TestCreateCountsALinkToNowhere(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "P-001 here", "a.md"), "")
	if err := os.Symlink(filepath.Join(t.TempDir(), "away"), filepath.Join(root, "P-002 away")); err != nil {
		t.Fatal(err)
	}
	if dir, err := Create(root, "t"); err != nil || filepath.Base(dir) != "P-003 t" {
		t.Errorf("Create = %q, %v", dir, err)
	}
}

// A project that stops being inactive while the next number is looked for keeps its own: it is
// in neither folder when each is read, the active one first.
func TestCreateCountsAProjectThatMovesMeanwhile(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "P-001 here", "a.md"), "")
	inactive, active := filepath.Join(root, "x_inActive", "P-007 back"), filepath.Join(root, "P-007 back")
	write(t, filepath.Join(inactive, "a.md"), "")
	moves := 0
	afterReading = func(dir string) {
		if dir != root || moves > 0 {
			return
		}
		moves++
		if err := os.Rename(inactive, active); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { afterReading = func(string) {} })
	if dir, err := Create(root, "t"); err != nil || filepath.Base(dir) != "P-008 t" || moves != 1 {
		t.Errorf("Create = %q, %v, after %d moves", dir, err, moves)
	}
}

// A folder that changes at every reading does not hold a new project up.
func TestCreateEndsWhileTheFolderKeepsChanging(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "x_inActive", "P-007 old", "a.md"), "")
	changes := 0
	afterReading = func(dir string) {
		changes++
		at := time.Now().Add(time.Duration(changes) * time.Second)
		if err := os.Chtimes(root, at, at); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { afterReading = func(string) {} })
	if dir, err := Create(root, "t"); err != nil || filepath.Base(dir) != "P-008 t" {
		t.Errorf("Create = %q, %v", dir, err)
	}
}

func TestCreateRefusesAfterTheLastNumber(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "P-9223372036854775807 last", "a.md"), "")
	dir, err := Create(root, "t")
	if err == nil || !strings.Contains(err.Error(), "P-9223372036854775807") {
		t.Errorf("Create = %q, %v", dir, err)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 1 {
		t.Errorf("%d folders are there, want the one", len(entries))
	}
}

// A path that is typed in another letter case still leads to its project.
func TestRecordFindsTheProjectInAnotherCase(t *testing.T) {
	root := t.TempDir()
	t.Setenv("REXPROJ", root)
	dir := filepath.Join(root, "P-001 Alpha")
	write(t, filepath.Join(dir, "README.md"), "---\nstatus: waiting\n---\n# X\n")
	write(t, filepath.Join(dir, "notes", "README.md"), "# Notes\n")
	typed := filepath.Join(root, "p-001 alpha", "notes")
	if _, err := os.Stat(typed); err != nil {
		t.Skip("this disk tells upper case from lower case")
	}
	readme, err := Record(root, typed, idA, "/w", never)
	if err != nil || readme != filepath.Join(dir, "README.md") {
		t.Fatalf("Record wrote %q, %v", readme, err)
	}
	if got := read(t, filepath.Join(dir, "notes", "README.md")); got != "# Notes\n" {
		t.Errorf("the note of the folder changed:\n%s", got)
	}
	p, err := Load(dir)
	if err != nil || p.Session != idA || p.Checkpoint != filepath.Join(dir, "notes", "README.md") {
		t.Errorf("Load = %+v, %v", p, err)
	}
	if home, err := Containing(Project{Dir: typed}); err != nil || home.Name != "P-001 Alpha" || home.Session != idA {
		t.Errorf("Containing = %+v, %v", home, err)
	}
	if _, err := Record(root, filepath.Join(root, "p-001 alpha"), idB, "/w", never); err != nil {
		t.Errorf("the project itself in another case: %v", err)
	}
}

// A README.md that is a link to a note on a disk that is away stays that link.
func TestWriteRefusesALinkToNowhere(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "P-001 x")
	readme := filepath.Join(dir, "README.md")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "away.md"), readme); err != nil {
		t.Fatal(err)
	}
	p := Project{Dir: dir}
	if err := p.SetStatus(Done); err == nil || !strings.Contains(err.Error(), "link to a note that is not there") {
		t.Errorf("SetStatus: %v", err)
	}
	if info, err := os.Lstat(readme); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is gone: %v", err)
	}
}

// A property whose name is in quotes, or has a space before its colon, is the same property.
func TestPropertyNamesInOtherShapes(t *testing.T) {
	for _, line := range []string{"status : waiting", `"status": waiting`, "'status': waiting", "status:\twaiting"} {
		root := t.TempDir()
		dir := filepath.Join(root, "P-001 x")
		write(t, filepath.Join(dir, "README.md"), "---\n"+line+"\nstatus_note: x\n---\n# X\n")
		if _, err := Record(root, dir, idA, "/w", never); err != nil {
			t.Fatal(err)
		}
		got := read(t, filepath.Join(dir, "README.md"))
		if strings.Count(got, "status") != 2 || !strings.Contains(got, line+"\n") {
			t.Errorf("%q became:\n%s", line, got)
		}
		p := Project{Dir: dir}
		if err := p.SetStatus(Done); err != nil {
			t.Fatal(err)
		}
		if got := read(t, filepath.Join(dir, "README.md")); !strings.HasPrefix(got, "---\nstatus: done\nstatus_note: x\n") {
			t.Errorf("%q after a move:\n%s", line, got)
		}
	}
}

// A rank that is typed as "nan", "inf" or a number beyond any use counts as no rank.
func TestLoadTakesOnlyARankThatOrders(t *testing.T) {
	for value, want := range map[string]float64{"nan": 7, "inf": 7, "-Inf": 7, "1e308": 7, "0x1p99": 7, "12.5": 12.5, "-3": -3, "1e14": 1e14} {
		dir := filepath.Join(t.TempDir(), "P-007 x")
		write(t, filepath.Join(dir, "README.md"), "---\nrank: "+value+"\n---\n")
		if p, err := Load(dir); err != nil || p.Rank != want {
			t.Errorf("rank %s: Load gave %v, %v, want %v", value, p.Rank, err, want)
		}
	}
}

// While the inactive folder is a link to a disk that is away, nobody knows which numbers are
// taken there, so none is given out.
func TestNoNumberWhileTheInactiveFolderIsAway(t *testing.T) {
	root := filed(t, "personal/P-003 a", "work/P-001 b")
	away := filepath.Join(t.TempDir(), "archive")
	if err := os.Symlink(away, filepath.Join(root, "work", "x_inActive")); err != nil {
		t.Fatal(err)
	}
	p, err := Load(filepath.Join(root, "personal", "P-003 a"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "x_inActive is a link to a folder that is not there"
	if now, err := p.MoveTo("work"); err == nil || !strings.Contains(err.Error(), want) || !isFolder(p.Dir) {
		t.Errorf("MoveTo = %+v, %v", now, err)
	}
	if dir, err := Create(filepath.Join(root, "work"), "t"); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("Create = %q, %v", dir, err)
	}
	if err := os.MkdirAll(filepath.Join(away, "P-040 old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if now, err := p.MoveTo("work"); err != nil || now.Name != "P-041 a" {
		t.Errorf("with the disk back, MoveTo = %+v, %v", now, err)
	}
}

// An accent can be a part of its letter or a character after it, which look the same.
func TestTitledTakesAnAccentInEitherSpelling(t *testing.T) {
	one, two := "Caf\u00e9", "Cafe\u0301"
	for there, wanted := range map[string]string{one: two, two: one} {
		root := filed(t, "work/P-001 "+there, "work/P-002 Cafe")
		if !isFolder(filepath.Join(root, "work", "P-001 "+wanted)) {
			t.Skip("this disk tells the two spellings apart")
		}
		if got, err := Titled(root, wanted, ""); err != nil || got != "work/P-001 "+there {
			t.Errorf("Titled(%+q) = %+q, %v", wanted, got, err)
		}
	}
}

// Text that a program adds to the note is kept when some of it goes into the note that is
// replaced and the rest into the new one right after.
func TestWriteKeepsWhatIsAddedOnBothSidesOfTheRename(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	add := func(text string) {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		if _, err := f.WriteString(text); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { beforeRename = func() {} })
	for try := range 40 {
		write(t, path, "---\nstatus: active\n---\nold\n")
		var after sync.WaitGroup
		var once sync.Once
		beforeRename = func() {
			once.Do(func() {
				was, err := os.Stat(path)
				if err != nil {
					t.Error(err)
					return
				}
				add("before\n")
				after.Go(func() {
					for start := time.Now(); time.Since(start) < 5*time.Second; {
						if now, err := os.Stat(path); err == nil && !os.SameFile(was, now) {
							add("after\n")
							return
						}
					}
					t.Error("the note was never replaced")
				})
			})
		}
		err := writeFields(path, only(field{keyStatus, Done}))
		after.Wait()
		got := read(t, path)
		if err != nil || !strings.HasPrefix(got, "---\nstatus: done\n---\nold\n") || strings.Count(got, "before\n") != 1 || strings.Count(got, "after\n") != 1 {
			t.Fatalf("try %d: got %q, %v", try, got, err)
		}
	}
}

// Text that comes just before the rename is kept as well in a note that may not be written, by
// a program that opened it when it might.
func TestWriteKeepsWhatIsAddedToANoteThatMayNotBeWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	write(t, path, "---\nstatus: active\n---\nold\n")
	editor, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer editor.Close()
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { beforeRename = func() {} })
	var once sync.Once
	beforeRename = func() {
		once.Do(func() {
			if _, err := editor.WriteString("late\n"); err != nil {
				t.Error(err)
			}
		})
	}
	err = writeFields(path, only(field{keyStatus, Done}))
	if got := read(t, path); err != nil || got != "---\nstatus: done\n---\nold\nlate\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

// A power cut can keep a rename and lose the text of the file, so all of it is on the disk before
// it takes the place of the note. That holds for what an editor wrote at the last moment too.
func TestWriteIsOnTheDiskBeforeItTakesThePlaceOfTheNote(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	write(t, path, "---\nstatus: active\n---\nold\n")
	flushed, renames := "", 0
	syncFile = func(f *os.File) error {
		flushed = read(t, f.Name())
		return f.Sync()
	}
	beforeRename = func() {
		renames++
		if there := read(t, filepath.Join(filepath.Dir(path), ".proj-tmp")); there != flushed {
			t.Errorf("rename %d: the file has %q, and on the disk is %q", renames, there, flushed)
		}
		if renames == 1 {
			write(t, path, "---\nstatus: active\n---\nedited\n")
		}
	}
	t.Cleanup(func() { syncFile, beforeRename = (*os.File).Sync, func() {} })
	err := writeFields(path, only(field{keyStatus, Done}))
	if got := read(t, path); err != nil || got != "---\nstatus: done\n---\nedited\n" || got != flushed {
		t.Errorf("got %q, %v; on the disk is %q", got, err, flushed)
	}
}

// A disk that fails to take the text leaves the note as it was. One that offers no flush does not
// stand in the way of a save.
func TestWriteWhenTheDiskDoesNotFlush(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "README.md")
	t.Cleanup(func() { syncFile = (*os.File).Sync })
	for errno, refused := range map[syscall.Errno]bool{
		syscall.EIO: true, syscall.ENOSPC: true, syscall.EDQUOT: true,
		syscall.ENOTSUP: false, syscall.ENOTTY: false, syscall.EINVAL: false, syscall.ENODEV: false,
	} {
		write(t, path, "---\nstatus: active\n---\nold\n")
		syncFile = func(f *os.File) error { return &os.PathError{Op: "sync", Path: f.Name(), Err: errno} }
		want := "---\nstatus: done\n---\nold\n"
		if refused {
			want = "---\nstatus: active\n---\nold\n"
		}
		err := writeFields(path, only(field{keyStatus, Done}))
		if errors.Is(err, errno) != refused || !refused && err != nil {
			t.Errorf("%v: the save gave %v", errno, err)
		}
		if got := read(t, path); got != want {
			t.Errorf("%v: the note is %q, want %q", errno, got, want)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 1 {
			t.Errorf("%v: %d files are in the folder, want the note alone", errno, len(entries))
		}
	}
}

// A program that writes the note during every flush does not keep rex-proj from saving.
func TestWriteOfANoteThatChangesDuringEveryFlush(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	write(t, path, "---\nstatus: active\n---\n")
	added := ""
	syncFile = func(*os.File) error {
		added += "more\n"
		return appendTo(path, []byte("more\n"))
	}
	t.Cleanup(func() { syncFile = (*os.File).Sync })
	err := writeFields(path, only(field{keyStatus, Done}))
	if got := read(t, path); err != nil || added == "" || got != "---\nstatus: done\n---\n"+added {
		t.Errorf("got %q, %v; added was %q", got, err, added)
	}
}

// saveAs replaces the note as many editors do: with a new file that is renamed over it.
func saveAs(t *testing.T, path, text string) {
	t.Helper()
	write(t, path+".new", text)
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
}

// A save that replaces the note, or first makes it, is kept when it comes just before the write
// does, and so is a second one that comes while the first goes back.
func TestWriteKeepsASaveThatReplacesTheNote(t *testing.T) {
	const saved, later = "---\nstatus: active\n---\nsaved\n", "---\nstatus: active\n---\nlater\n"
	for name, tt := range map[string]struct {
		was  string // the note at first, or none
		more bool   // whether the editor saves again
		want string
	}{
		"replaced":       {"---\nstatus: active\n---\nold\n", false, "---\nstatus: done\n---\nsaved\n"},
		"replaced twice": {"---\nstatus: active\n---\nold\n", true, "---\nstatus: done\n---\nlater\n"},
		"made":           {"", false, "---\nstatus: done\n---\nsaved\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "README.md")
			if tt.was != "" {
				write(t, path, tt.was)
			}
			var before sync.Once
			beforeRename = func() { before.Do(func() { saveAs(t, path, saved) }) }
			swaps := 0
			swap = func(a, b string) error {
				if swaps++; swaps == 2 && tt.more {
					saveAs(t, path, later)
				}
				return swapFiles(a, b)
			}
			t.Cleanup(func() { beforeRename, swap = func() {}, swapFiles })
			err := writeFields(path, only(field{keyStatus, Done}))
			if got := read(t, path); err != nil || got != tt.want {
				t.Errorf("got %q, %v", got, err)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Errorf("%d files are in the folder, want the note alone", len(entries))
			}
		})
	}
}

// A note that is taken away while a save goes back does not take that save with it.
func TestSwapBackWithoutANote(t *testing.T) {
	dir := t.TempDir()
	path, tmp := filepath.Join(dir, "README.md"), filepath.Join(dir, ".proj-tmp")
	write(t, path, "ours")
	ours, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	write(t, tmp, "saved")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := swapBack(tmp, path, ours); err != nil || read(t, path) != "saved" {
		t.Errorf("the path has %q, %v", read(t, path), err)
	}
}

// A save of another program that cannot go back to the note is kept in a file, which the error names.
func TestWriteKeepsASaveThatTheNoteCannotTake(t *testing.T) {
	const old, saved = "---\nstatus: active\n---\nold\n", "---\nstatus: active\n---\nsaved\n"
	lock := func(t *testing.T, path string, flags int) {
		if err := syscall.Chflags(path, flags); err != nil {
			t.Fatal(err)
		}
	}
	const immutable = 0x2 // UF_IMMUTABLE: nothing can replace the file
	for name, tt := range map[string]struct {
		fail func(t *testing.T, dir, path string)
		kept string // the file, as a pattern
	}{
		"it goes back over a locked note": {func(t *testing.T, _, path string) {
			beforeRename = func() { saveAs(t, path, saved) }
			swap = func(a, b string) error {
				defer lock(t, path, immutable)
				return swapFiles(a, b)
			}
		}, "README.kept-*.md"},
		"in a locked folder": {func(t *testing.T, dir, path string) {
			beforeRename = func() { saveAs(t, path, saved) }
			swap = func(a, b string) error {
				defer lock(t, dir, immutable)
				return swapFiles(a, b)
			}
		}, ".proj-tmp"},
		"without a swap, over a locked note": {func(t *testing.T, _, path string) {
			swap = func(string, string) error { return syscall.ENOTSUP }
			beforeRename = func() { write(t, path, saved) }
			awaitLate = func() { lock(t, path, immutable) }
		}, "README.kept-*.md"},
		"without a swap, on a disk that fails": {func(t *testing.T, _, path string) {
			swap = func(string, string) error { return syscall.ENOTSUP }
			beforeRename = func() { write(t, path, saved) }
			syncs := 0
			syncFile = func(*os.File) error {
				if syncs++; syncs > 1 {
					return syscall.ENOSPC
				}
				return nil
			}
		}, "README.kept-*.md"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "README.md")
			write(t, path, old)
			wait := awaitLate
			t.Cleanup(func() {
				beforeRename, swap, awaitLate, syncFile = func() {}, swapFiles, wait, (*os.File).Sync
				lock(t, dir, 0)
				lock(t, path, 0)
			})
			tt.fail(t, dir, path)
			err = writeFields(path, only(field{keyStatus, Done}))
			kept, _ := filepath.Glob(filepath.Join(dir, tt.kept))
			if err == nil || len(kept) != 1 || read(t, kept[0]) != saved || !strings.Contains(err.Error(), " is in "+kept[0]) {
				t.Errorf("%v, and the save is in %q", err, kept)
			}
		})
	}
}

// A disk that offers no swap still takes a save, with the text that came in place at the end.
func TestWriteWithoutASwap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	write(t, path, "---\nstatus: active\n---\nold\n")
	swap = func(string, string) error { return syscall.ENOTSUP }
	var once sync.Once
	beforeRename = func() { once.Do(func() { write(t, path, "---\nstatus: active\n---\nedited\n") }) }
	t.Cleanup(func() { beforeRename, swap = func() {}, swapFiles })
	err := writeFields(path, only(field{keyStatus, Done}))
	if got := read(t, path); err != nil || got != "---\nstatus: done\n---\nedited\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

// An editor can empty the note, and write it only after rex-proj has read it or replaced it. One
// that is slow can leave it empty for longer than rex-proj waits.
func TestWriteWaitsForAnEmptiedNote(t *testing.T) {
	const text = "---\nstatus: active\n---\n"
	for name, swaps := range map[string]func(a, b string) error{
		"with a swap":    swapFiles,
		"without a swap": func(string, string) error { return syscall.ENOTSUP },
	} {
		for _, when := range []string{"before it is read", "just before it is replaced", "slowly"} {
			path := filepath.Join(t.TempDir(), "README.md")
			write(t, path, text+"old\n")
			saved := make(chan error, 1)
			save := func() {
				f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
				if err != nil {
					t.Fatal(err)
				}
				time.AfterFunc(20*time.Millisecond, func() {
					_, err := f.WriteString(text + "saved\n")
					saved <- errors.Join(err, f.Close())
				})
			}
			var once sync.Once
			swap, beforeRename = swaps, func() { once.Do(save) }
			t.Cleanup(func() { swap, beforeRename = swapFiles, func() {} })
			switch when {
			case "before it is read":
				once.Do(save)
			case "slowly":
				write(t, path, "")
				beforeRename = func() { once.Do(func() { write(t, path, text+"saved\n"); saved <- nil }) }
			}
			err := writeFields(path, only(field{keyStatus, Done}))
			if err := <-saved; err != nil {
				t.Fatal(err)
			}
			if got := read(t, path); err != nil || got != "---\nstatus: done\n---\nsaved\n" {
				t.Errorf("%s, %s: got %q, %v", name, when, got, err)
			}
		}
	}
}

// A folder of inactive projects that cannot be read hides those alone.
func TestAnUnreadableFolderHidesNoOther(t *testing.T) {
	root := filed(t, "P-001 a", "x_inActive/P-002 b", "work/P-001 c")
	closed := filepath.Join(root, "x_inActive")
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o755) })
	if found, err := Current(root); err == nil || fullNames(found) != fullNames([]Project{{Name: "P-001 a"}, {Name: "P-001 c", Category: "work"}}) {
		t.Errorf("found %s, %v", fullNames(found), err)
	}
}

// A save writes the note to a file of its own beside it, which then takes the note's place. Where
// something else puts a file or a link there in the meantime, the save fails, and what it writes
// goes nowhere else.
func TestWriteMakesItsOwnFileBesideTheNote(t *testing.T) {
	syncFile = func(*os.File) error { return nil }
	t.Cleanup(func() { syncFile = (*os.File).Sync })
	dir, elsewhere := t.TempDir(), filepath.Join(t.TempDir(), "elsewhere")
	path := filepath.Join(dir, "README.md")
	write(t, path, "---\nstatus: active\n---\n# X\n")
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
				_ = os.Symlink(elsewhere, filepath.Join(dir, ".proj-tmp"))
			}
		}
	}()
	defer func() {
		close(stop)
		<-stopped
	}()
	for save := range 200 {
		status := []string{Waiting, Active}[save%2]
		if err := writeFields(path, only(field{keyStatus, status})); err != nil && !errors.Is(err, os.ErrExist) {
			t.Fatalf("save %d: %v", save, err)
		}
		if _, err := os.Lstat(elsewhere); err == nil {
			t.Fatalf("save %d wrote %q to another file than its own", save, read(t, elsewhere))
		}
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		t.Errorf("the note is not the file that it was: %v", err)
	}
}
