package project

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/macos/icloud"
)

// drive stands in for iCloud: the files that are away have their names on the disk, and reading one
// fails as it does on a Mac for a program that may not download it.
type drive struct {
	sync.Mutex
	away  map[string]bool
	asked []string
	err   error // what asking gives
	stays bool  // whether a file that is asked for does not arrive
}

func newDrive(t *testing.T, away ...string) *drive {
	t.Helper()
	d := &drive{away: map[string]bool{}}
	d.take(away...)
	was, limit, again := Cloud, cloudLimit, cloudAgain
	t.Cleanup(func() { Cloud, cloudLimit, cloudAgain = was, limit, again })
	Cloud = CloudDrive{Missing: d.missing, Ask: d.ask, Read: func(path string) ([]byte, error) {
		if d.missing(path) {
			return nil, &fs.PathError{Op: "read", Path: path, Err: syscall.EDEADLK}
		}
		return os.ReadFile(path)
	}}
	return d
}

func (d *drive) take(paths ...string) {
	d.Lock()
	defer d.Unlock()
	for _, path := range paths {
		d.away[path] = true
	}
}

func (d *drive) missing(path string) bool {
	d.Lock()
	defer d.Unlock()
	return d.away[path]
}

func (d *drive) ask(_ context.Context, path string) error {
	d.Lock()
	defer d.Unlock()
	d.asked = append(d.asked, path)
	if d.err == nil && !d.stays {
		delete(d.away, path)
	}
	return d.err
}

// all returns the files that were asked for, sorted, once no download is under way.
func (d *drive) all() []string {
	downloads.Lock()
	under := slices.Collect(maps.Values(downloads.of))
	downloads.Unlock()
	for _, one := range under {
		<-one.over
	}
	d.Lock()
	defer d.Unlock()
	return slices.Sorted(slices.Values(d.asked))
}

// settled waits until no download of a file is under way.
func settled(t *testing.T, path string) {
	t.Helper()
	downloads.Lock()
	d := downloads.of[path]
	downloads.Unlock()
	if d == nil {
		return
	}
	select {
	case <-d.over:
	case <-time.After(10 * time.Second):
		t.Fatal("the download does not end")
	}
}

// unwaiting is how the board reads.
func unwaiting(t *testing.T) {
	WaitForCloud(false)
	t.Cleanup(func() { WaitForCloud(true) })
}

// Of a workspace that is all in iCloud, the README.md of each project is downloaded and nothing else:
// no other file of a project, none beside the projects, and none of an archived one.
func TestOnlyTheNotesThatAreReadAreDownloaded(t *testing.T) {
	root := t.TempDir()
	var every []string
	for _, name := range []string{
		"README.md", "PROJECTS.md", "work/README.md", "_archive/P-009 z/README.md",
		"P-001 a/README.md", "P-001 a/plan.md", "P-001 a/data/README.md", "P-001 a/data/film.mov",
		"work/P-002 b/README.md", "work/P-002 b/README.txt", "work/P-003 c/README.md", "work/P-003 c/.git/config",
		"work/P-004 d/paper.pdf", // which has no README.md
		"work/x_Archived/P-005 e/README.md", "x_Archived/P-006 f/README.md",
	} {
		write(t, filepath.Join(root, name), "---\nstatus: waiting\ncheckpoint: data\n---\n# X\n")
		every = append(every, filepath.Join(root, name))
	}
	notes := func(names ...string) (paths []string) {
		for _, name := range names {
			paths = append(paths, filepath.Join(root, name, "README.md"))
		}
		return paths
	}

	d := newDrive(t, every...)
	found, err := Current(root)
	if want := notes("P-001 a", "work/P-002 b", "work/P-003 c"); err != nil || len(found) != 4 || !slices.Equal(d.all(), want) {
		t.Errorf("Current = %s, %v; it asked for\n%s\nwant\n%s", fullNames(found), err, strings.Join(d.all(), "\n"), strings.Join(want, "\n"))
	}

	d = newDrive(t, every...)
	if found, err := Find(root, []string{"work/3"}); err != nil || len(found) != 1 || found[0].Status != Waiting || !slices.Equal(d.all(), notes("work/P-003 c")) {
		t.Errorf("Find = %+v, %v; it asked for %q", found, err, d.all())
	}

	// A write needs what it changes, and no more.
	d = newDrive(t, every...)
	p := Project{Dir: filepath.Join(root, "P-001 a")}
	if err := p.SetStatus(Done); err != nil || !slices.Equal(d.all(), notes("P-001 a")) {
		t.Errorf("SetStatus: %v; it asked for %q", err, d.all())
	}
}

// The board gets the projects at once, by their names, however long a download takes. It looks again
// every few seconds, which asks for no file twice, and has the rest once that is there.
func TestCurrentWaitsForNoDownload(t *testing.T) {
	unwaiting(t)
	root := t.TempDir()
	readme := filepath.Join(root, "P-003 naming", "README.md")
	write(t, readme, "---\nstatus: waiting\n---\n")
	write(t, filepath.Join(root, "P-004 here", "README.md"), "---\nstatus: active\n---\n")
	d := newDrive(t, readme)
	arrive := make(chan struct{})
	Cloud.Ask = func(ctx context.Context, path string) error {
		<-arrive
		return d.ask(ctx, path)
	}
	for range 20 {
		began := time.Now()
		found, err := Current(root)
		if err != nil || len(found) != 2 || time.Since(began) > time.Second {
			t.Fatalf("Current = %s, %v after %v", fullNames(found), err, time.Since(began))
		}
		in, is := errors.AsType[InCloud](found[0].Away)
		if !is || in.Name != "P-003 naming" || in.Why != "" || found[0].Rank != 3 || found[0].Status != "" {
			t.Fatalf("the project that is away is %+v", found[0])
		}
		if found[1].Away != nil || found[1].Status != Active {
			t.Fatalf("the one that is here is %+v", found[1])
		}
	}
	close(arrive)
	settled(t, readme)
	found, err := Current(root)
	if err != nil || len(found) != 2 || found[0].Away != nil || found[0].Status != Waiting || len(d.all()) != 1 {
		t.Errorf("Current = %+v, %v; it asked for %q", found, err, d.all())
	}
}

// A download that brings nothing says so, and the file is asked for again only after a while. What
// was wrong stays known during that next try.
func TestADownloadThatBringsNothing(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		says string
	}{
		"too slow": {nil, "P-003 a is still in iCloud: check that this Mac is online, then try again; its README.md did not arrive in 100ms"},
		"refused":  {errors.New("no network"), "P-003 a is still in iCloud: check that this Mac is online, then try again; macOS did not download its README.md (no network)"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "P-003 a")
			readme := filepath.Join(dir, "README.md")
			write(t, readme, "---\nstatus: active\n---\n")
			d := newDrive(t, readme)
			d.err, d.stays, cloudLimit = c.err, true, 100*time.Millisecond
			for range 5 {
				if _, err := Load(dir); err == nil || err.Error() != c.says {
					t.Fatalf("Load: %v, want %s", err, c.says)
				}
			}
			if asked := d.all(); len(asked) != 1 {
				t.Errorf("it asked %d times", len(asked))
			}
			cloudAgain = 0
			unwaiting(t)
			if _, err := Load(dir); err == nil || err.Error() != c.says {
				t.Errorf("during the next try: %v", err)
			}
			settled(t, readme)
			d.Lock()
			d.err, d.stays = nil, false
			d.Unlock()
			WaitForCloud(true)
			if p, err := Load(dir); err != nil || p.Status != Active || len(d.all()) != 3 {
				t.Errorf("Load = %+v, %v after asking %d times", p, err, len(d.all()))
			}
		})
	}
}

// macOS is asked for a few files at a time. One whose turn does not come within the limit says
// that macOS was not asked for it, and not that the file did not arrive.
func TestADownloadThatWaitsForItsTurn(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "P-003 a")
	readme := filepath.Join(dir, "README.md")
	write(t, readme, "---\nstatus: active\n---\n")
	d := newDrive(t, readme)
	d.stays, cloudLimit = true, 100*time.Millisecond
	for range cap(askers) {
		askers <- struct{}{}
	}
	var once sync.Once
	free := func() {
		once.Do(func() {
			for range cap(askers) {
				<-askers
			}
		})
	}
	t.Cleanup(free)
	const says = "P-003 a is still on your cloud drive: open README.md in its folder in Finder, then try again; macOS was not asked for its README.md yet"
	loaded := make(chan error, 1)
	go func() {
		_, err := Load(dir)
		loaded <- err
	}()
	select {
	case err := <-loaded:
		if err == nil || err.Error() != says || len(d.all()) != 0 {
			t.Errorf("Load: %v after asking %d times, want %s", err, len(d.all()), says)
		}
	case <-time.After(5 * time.Second):
		free()
		t.Fatalf("Load still waits for its turn after 50 limits: %v", <-loaded)
	}
}

// Many projects that do not arrive take one limit together, and not one each.
func TestFindWaitsForAllAtOnce(t *testing.T) {
	root := filed(t)
	var away []string
	for _, name := range []string{"P-001 a", "P-002 b", "P-003 c", "P-004 d", "P-005 e", "P-006 f"} {
		away = append(away, filepath.Join(root, name, "README.md"))
		write(t, away[len(away)-1], "x")
	}
	d := newDrive(t, away...)
	d.stays, cloudLimit = true, 500*time.Millisecond
	began := time.Now()
	found, err := Find(root, nil)
	if took := time.Since(began); err != nil || len(found) != len(away) || found[5].Away == nil || took > 3*cloudLimit {
		t.Errorf("Find = %s, %v after %v", fullNames(found), err, took)
	}
}

// Nothing is written over a README.md that is away, whichever way it is written.
func TestNoWriteOverANoteInICloud(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "P-003 a")
	readme := filepath.Join(dir, "README.md")
	const text = "---\nstatus: active\n---\n# Mine\n"
	write(t, readme, text)
	d := newDrive(t, readme)
	d.stays, cloudLimit = true, 50*time.Millisecond
	p := Project{Dir: dir, Name: "P-003 a"}
	for name, change := range map[string]func() error{
		"SetStatus":     func() error { return p.SetStatus(Done) },
		"SetRank":       func() error { return p.SetRank(9) },
		"ClearSession":  func() error { return p.ClearSession() },
		"SetSession":    func() error { _, err := p.SetSession(idA, "/w", never); return err },
		"Record":        func() error { _, err := Record(root, dir, idA, "/w", never); return err },
		"SetCheckpoint": func() error { _, err := SetCheckpoint(root, dir); return err },
	} {
		if err := change(); err == nil || !strings.HasPrefix(err.Error(), "P-003 a is still in iCloud") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if entries, _ := os.ReadDir(dir); read(t, readme) != text || len(entries) != 1 {
		t.Errorf("the folder has %v, and the README.md %q", entries, read(t, readme))
	}
}

// A README.md that goes to iCloud during a write stays as it is, with what another computer saved in
// it, from whichever step on it cannot be read.
func TestNoWriteOverANoteThatGoesToICloudMeanwhile(t *testing.T) {
	const saved = "---\nstatus: active\n---\n# Saved elsewhere\n"
	gone := &fs.PathError{Op: "read", Path: "README.md", Err: syscall.EDEADLK}
	for name, take := range map[string]func(t *testing.T, d *drive, readme string){
		"before the first read": func(t *testing.T, d *drive, readme string) {
			readOpen = func(io.Reader) ([]byte, error) { return nil, gone }
			write(t, readme, saved)
		},
		"before the comparison": func(t *testing.T, d *drive, readme string) {
			Cloud.Read = func(string) ([]byte, error) { return nil, gone }
			write(t, readme, saved)
		},
		"before the swap": func(t *testing.T, d *drive, readme string) {
			beforeRename = func() { write(t, readme, saved) }
			swap = func(string, string) error { return syscall.EDEADLK }
		},
		"after the swap": func(t *testing.T, d *drive, readme string) {
			beforeRename = func() {
				write(t, readme, saved)
				readOpen = func(io.Reader) ([]byte, error) { return nil, gone }
			}
		},
	} {
		for _, text := range []string{saved, "---\nstatus: active\n---\n# Old\n", ""} {
			t.Run(name, func(t *testing.T) {
				dir := filepath.Join(t.TempDir(), "P-003 a")
				readme := filepath.Join(dir, "README.md")
				write(t, readme, text)
				d := newDrive(t)
				open, before, swaps := readOpen, beforeRename, swap
				t.Cleanup(func() { readOpen, beforeRename, swap = open, before, swaps })
				take(t, d, readme)
				p := Project{Dir: dir, Name: "P-003 a"}
				err := p.SetStatus(Done)
				if _, is := errors.AsType[InCloud](err); !is {
					t.Errorf("SetStatus: %v", err)
				}
				if entries, _ := os.ReadDir(dir); read(t, readme) != saved || len(entries) != 1 {
					t.Errorf("the folder has %v, and the README.md %q", entries, read(t, readme))
				}
				settled(t, readme)
			})
		}
	}
}

// A file that iCloud does not have is read as any other. When macOS does not download it for that, the
// error says so and what to do, nothing is written over it, and it is read once it is back.
func TestAFileOfAnotherCloudDrive(t *testing.T) {
	const (
		says = "P-003 a is still on your cloud drive: open README.md in its folder in Finder, then try again; macOS did not download its README.md"
		text = "---\nstatus: active\n---\n# Mine\n"
	)
	dir := filepath.Join(t.TempDir(), "P-003 a")
	readme := filepath.Join(dir, "README.md")
	write(t, readme, text)
	d := newDrive(t, readme)
	d.err, cloudAgain = icloud.ErrNotInCloud, 0
	open := readOpen
	t.Cleanup(func() { readOpen = open })
	readOpen = func(from io.Reader) ([]byte, error) {
		if d.missing(readme) {
			return nil, &fs.PathError{Op: "read", Path: readme, Err: syscall.EDEADLK}
		}
		return open(from)
	}
	p := &Project{Dir: dir}
	for range 3 {
		if _, err := Load(dir); err == nil || err.Error() != says {
			t.Errorf("Load: %v", err)
		}
		if err := p.SetStatus(Done); err == nil || err.Error() != says {
			t.Errorf("SetStatus: %v", err)
		}
	}
	if entries, _ := os.ReadDir(dir); read(t, readme) != text || len(entries) != 1 {
		t.Errorf("the folder has %v, and the README.md %q", entries, read(t, readme))
	}
	if asked := d.all(); len(asked) != 1 {
		t.Errorf("it asked %d times", len(asked))
	}
	d.Lock()
	delete(d.away, readme)
	d.Unlock()
	if p, err := Load(dir); err != nil || p.Status != Active {
		t.Errorf("once it is back, Load = %+v, %v", p, err)
	}
	if err := p.SetStatus(Done); err != nil {
		t.Errorf("once it is back, SetStatus: %v", err)
	}
}

// Any other error of such a file keeps the text of the system.
func TestAFileOfAnotherCloudDriveWithAnotherError(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "P-003 a")
	readme := filepath.Join(dir, "README.md")
	write(t, readme, "x")
	newDrive(t, readme).err = icloud.ErrNotInCloud
	denied := &fs.PathError{Op: "read", Path: readme, Err: syscall.EACCES}
	Cloud.Read = func(string) ([]byte, error) { return nil, denied }
	if _, err := Load(dir); !errors.Is(err, denied) || err.Error() != denied.Error() {
		t.Errorf("Load: %v", err)
	}
}

// The README.md to open is named by its place in the project.
func TestACheckpointOnAnotherCloudDrive(t *testing.T) {
	checkpoint := filepath.Join(t.TempDir(), "P-003 a", "notes", "README.md")
	write(t, checkpoint, "x")
	newDrive(t, checkpoint).err = icloud.ErrNotInCloud
	if _, err := ReadNote(checkpoint); err == nil || !strings.HasPrefix(err.Error(), "P-003 a is still on your") || !strings.Contains(err.Error(), ": open notes/README.md in its folder in Finder") {
		t.Errorf("ReadNote: %v", err)
	}
}

// A file is said to be in iCloud only once iCloud took the request for it. Until then, and while the
// read of another drive goes on, the words hold for every drive.
func TestOnlyWhatICloudHasIsSaidToBeThere(t *testing.T) {
	unwaiting(t)
	for name, answer := range map[string]error{"iCloud": nil, "another drive": icloud.ErrNotInCloud} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "P-003 a")
			readme := filepath.Join(dir, "README.md")
			write(t, readme, "x")
			d := newDrive(t, readme)
			answers, comes := make(chan struct{}), make(chan struct{})
			Cloud.Ask = func(context.Context, string) error { <-answers; return answer }
			Cloud.Read = func(string) ([]byte, error) {
				<-comes
				d.Lock()
				defer d.Unlock()
				delete(d.away, readme)
				return nil, nil
			}
			says := func() string { _, err := Load(dir); return err.Error() }
			const there, here = "P-003 a is still on your cloud drive; its", "P-003 a is still in iCloud; its"
			if got := says(); !strings.HasPrefix(got, there) {
				t.Errorf("before the answer: %s", got)
			}
			close(answers)
			want := there
			if answer == nil {
				want = here
			}
			for end := time.Now().Add(5 * time.Second); !strings.HasPrefix(says(), want) && time.Now().Before(end); {
				time.Sleep(time.Millisecond)
			}
			for range 20 { // it stays so
				if got := says(); !strings.HasPrefix(got, want) {
					t.Fatalf("after the answer: %s", got)
				}
				time.Sleep(time.Millisecond)
			}
			d.Lock()
			if answer == nil {
				delete(d.away, readme)
			}
			d.Unlock()
			close(comes)
			settled(t, readme)
		})
	}
}

// Where a program may download a file by reading it, that is done when macOS does not take the
// request. A read that hangs keeps a command no longer than the limit, and is the only one.
func TestADownloadByReading(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "P-003 a")
	readme := filepath.Join(dir, "README.md")
	write(t, readme, "---\nstatus: active\n---\n")
	for _, refused := range []error{icloud.ErrNotInCloud, errors.New("a sandboxed process")} {
		d := newDrive(t, readme)
		d.err, cloudLimit, cloudAgain = refused, 300*time.Millisecond, 0
		var reads atomic.Int32
		hang := make(chan struct{})
		Cloud.Read = func(path string) ([]byte, error) {
			if d.missing(path) {
				reads.Add(1)
				<-hang
				d.Lock()
				delete(d.away, path)
				d.Unlock()
			}
			return os.ReadFile(path)
		}
		for range 3 {
			began := time.Now()
			if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "did not arrive in 300ms") || time.Since(began) > 5*time.Second {
				t.Errorf("%v: Load: %v after %v", refused, err, time.Since(began))
			}
		}
		if n := reads.Load(); n != 1 {
			t.Errorf("%v: %d reads hang", refused, n)
		}
		close(hang)
		for end := time.Now().Add(5 * time.Second); d.missing(readme) && time.Now().Before(end); {
			time.Sleep(time.Millisecond)
		}
		if p, err := Load(dir); err != nil || p.Status != Active {
			t.Errorf("%v: Load = %+v, %v", refused, p, err)
		}
		d.take(readme)
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
			downloads.Lock()
			last := downloads.of[readme]
			ended := last == nil || !last.ended.IsZero()
			downloads.Unlock()
			if ended {
				break
			}
		}
		if p, err := Load(dir); err != nil || p.Status != Active || reads.Load() != 2 {
			t.Errorf("%v: when it reads at once, Load = %+v, %v after %d reads", refused, p, err, reads.Load())
		}
	}
}

// A folder whose list is in iCloud is not downloaded. What it holds is missed with an error that says
// what to do, and no number is given out there.
func TestAFolderInICloud(t *testing.T) {
	root := filed(t, "work/P-001 a", "home/P-001 b")
	d := newDrive(t)
	work := filepath.Join(root, "work")
	lists := listFolder
	t.Cleanup(func() { listFolder = lists })
	listFolder = func(dir string) ([]fs.DirEntry, error) {
		if strings.HasPrefix(dir, work) {
			return nil, &fs.PathError{Op: "open", Path: dir, Err: syscall.EDEADLK}
		}
		return os.ReadDir(dir)
	}
	d.take(filepath.Join(work, "x_Archived"))
	want := work + " is still in iCloud, or on another cloud drive; open that folder in Finder, which brings back the list of what is in it"
	found, err := Current(root)
	if fullNames(found) != "home/P-001 b" || err == nil || err.Error() != want {
		t.Errorf("Current = %s, %v; want %s", fullNames(found), err, want)
	}
	if _, err := Create(work, "next"); err == nil || err.Error() != want {
		t.Errorf("Create: %v", err)
	}
	if asked := d.all(); len(asked) > 0 {
		t.Errorf("it asked for %q", asked)
	}
}
