package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// iCloud can move a file off the disk that was not used for a while. Its name stays, and macOS brings
// back the rest when a program reads it. A program that a terminal such as Rex started can have no
// right to that: its read then fails with EDEADLK. So a README.md is asked for by name before it is
// read, which needs no such right, and gives none to the programs that proj starts.

// InCloud is the error for what is in iCloud and not on the disk.
type InCloud struct {
	Name   string // the full name of the project, or a path outside of any
	Folder bool   // whether it is a folder, which is not asked for
	Why    string // why the last download brought nothing, empty while there is no such reason
}

func (e InCloud) Error() string {
	switch {
	case e.Folder:
		return e.Name + " is still in iCloud, or on another cloud drive; open that folder in Finder, which brings back the list of what is in it"
	case e.Why != "":
		return fmt.Sprintf("%s is still in iCloud: %s; check that this Mac is online, and try again", e.Name, e.Why)
	}
	return e.Name + " is still in iCloud; its README.md is being downloaded, so try again in a moment"
}

// ErrNotInCloud is what CloudDrive.Ask returns for a file that iCloud does not have.
var ErrNotInCloud = errors.New("not in iCloud")

// CloudDrive is what macOS says and does about files in iCloud.
type CloudDrive struct {
	// Missing reports whether a file is there by its name alone. It downloads nothing.
	Missing func(path string) bool

	// Ask has macOS download one file. It can return before the file is there.
	Ask func(ctx context.Context, path string) error
}

// Cloud is the drive of this Mac, for a test to have another.
var Cloud = CloudDrive{missing, ask}

var (
	// cloudLimit is how long a download may take. A README.md takes about two seconds.
	cloudLimit = 15 * time.Second

	// cloudAgain is how long after a download that brought nothing the file is asked for again.
	cloudAgain = 30 * time.Second
)

// askers is how many files macOS is asked for at a time, since each takes a process.
var askers = make(chan struct{}, 8)

// download is the way of one file back to the disk. There is one at a time for a file.
type download struct {
	over    chan struct{} // closed when nothing more is to be waited for
	ended   time.Time     // zero until the last of it is done, which a stuck read can put off
	why     string        // as in InCloud, at first that of the download before it
	foreign bool          // whether iCloud does not have the file, which is then read as any other
}

var downloads = struct {
	sync.Mutex
	of map[string]*download // by path, without those that brought their file
}{of: map[string]*download{}}

// noWait is set while nothing waits for a download.
var noWait atomic.Bool

// WaitForCloud says whether what reads a README.md waits until it is downloaded, for cloudLimit at
// most. It does at first. Without that, the error is InCloud at once, and the download goes on.
func WaitForCloud(wait bool) { noWait.Store(!wait) }

// request starts the download of a file, unless one is under way or failed a moment ago.
func request(path string) *download {
	downloads.Lock()
	defer downloads.Unlock()
	last := downloads.of[path]
	if last != nil && (last.foreign || last.ended.IsZero() || time.Since(last.ended) < cloudAgain) {
		return last
	}
	d := &download{over: make(chan struct{})}
	if last != nil {
		d.why = last.why
	}
	downloads.of[path] = d
	go d.run(path, Cloud, readFile, cloudLimit)
	return d
}

func (d *download) run(path string, from CloudDrive, read func(string) ([]byte, error), limit time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	askers <- struct{}{}
	err := from.Ask(ctx, path)
	<-askers
	for err == nil && from.Missing(path) {
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	// Where macOS lets this program download by reading, that works for other cloud drives too. It
	// can take any time, and nothing can stop it.
	var reading chan bool
	if err != nil && ctx.Err() == nil {
		reading = make(chan bool, 1)
		go func() {
			_, err := read(path)
			reading <- err == nil && !from.Missing(path)
		}()
		select {
		case <-ctx.Done():
		case came := <-reading:
			reading = nil
			if came {
				err = nil
			}
		}
	}
	downloads.Lock()
	switch {
	case err == nil:
		delete(downloads.of, path)
	case ctx.Err() != nil:
		d.why = fmt.Sprintf("its README.md did not arrive in %v", limit)
	default:
		d.foreign = errors.Is(err, ErrNotInCloud)
		d.why = "macOS did not download its README.md (" + err.Error() + ")"
	}
	close(d.over)
	downloads.Unlock()
	if reading != nil {
		<-reading
	}
	downloads.Lock()
	d.ended = time.Now()
	downloads.Unlock()
}

// onDisk returns nil for a file that can be read, and has any other downloaded. A file that is not
// there at all, or that another cloud drive has, is left to the read.
func onDisk(path string) error {
	if !Cloud.Missing(path) {
		return nil
	}
	d := request(path)
	if !noWait.Load() {
		<-d.over
		if !Cloud.Missing(path) {
			return nil
		}
	}
	downloads.Lock()
	defer downloads.Unlock()
	if d.foreign {
		return nil
	}
	return InCloud{Name: projectAt(path), Why: d.why}
}

// inCloud gives the error of a file that iCloud took off the disk after onDisk its words. Any other
// error stays as it is.
func inCloud(path string, err error) error {
	if !errors.Is(err, syscall.EDEADLK) {
		return err
	}
	d := request(path)
	downloads.Lock()
	defer downloads.Unlock()
	if d.foreign {
		return err
	}
	return InCloud{Name: projectAt(path), Why: d.why}
}

// ReadNote reads a README.md, and has it downloaded when it is in iCloud alone, see WaitForCloud.
func ReadNote(path string) ([]byte, error) {
	if err := onDisk(path); err != nil {
		return nil, err
	}
	text, err := readFile(path)
	return text, inCloud(path, err)
}

// readDir lists a folder. One that is in iCloud alone is not downloaded.
func readDir(dir string) ([]fs.DirEntry, error) {
	entries, err := listFolder(dir)
	if errors.Is(err, syscall.EDEADLK) {
		err = InCloud{Name: dir, Folder: true}
	}
	return entries, err
}

// What reads the disk, for a test to have a file that iCloud takes away.
var (
	readFile   = os.ReadFile
	listFolder = os.ReadDir
	readOpen   = io.ReadAll
)

// projectAt returns the full name of the project that a file lies in, or its path when it is in none.
func projectAt(path string) string {
	for dir := filepath.Dir(path); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if name := filepath.Base(dir); number(name) > 0 {
			return Project{Name: name, Category: categoryOf(dir)}.FullName()
		}
	}
	return path
}
