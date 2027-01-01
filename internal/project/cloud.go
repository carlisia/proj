package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/macos/icloud"
)

// iCloud can move a file off the disk that was not used for a while. Its name stays, and macOS brings
// back the rest when a program reads it. A program that a terminal such as Rex started can have no
// right to that: its read then fails with EDEADLK. So a README.md is asked for by name before it is
// read, which needs no such right, and gives none to the programs that proj starts.
//
// Other cloud drives, such as Dropbox and Google Drive, take files off the disk in the same way, and
// have no such request. There a file is read, and where that fails too, the user has to download it.

// InCloud is the error for what is in iCloud, or on another cloud drive, and not on the disk.
type InCloud struct {
	Name   string // the full name of the project, or a path outside of any
	Folder bool   // whether it is a folder, which is not asked for
	Why    string // why the last download brought nothing, empty while there is no such reason

	// Elsewhere is whether it can be on another cloud drive: iCloud did not say that it has it.
	Elsewhere bool

	// File is the path of the README.md in the project, such as "notes/README.md".
	File string
}

// Place says where it is, for a sentence, in words that are true whichever cloud drive has it.
func (e InCloud) Place() string {
	if e.Elsewhere {
		return "on your cloud drive"
	}
	return "in iCloud"
}

// Word is Place in short, to stand where the status of a project does.
func (e InCloud) Word() string {
	if e.Elsewhere {
		return "cloud drive"
	}
	return "in iCloud"
}

// Error says what to do before why the download brought nothing: the board shows the start of a
// line that is too long for it.
func (e InCloud) Error() string {
	switch {
	case e.Folder:
		return e.Name + " is still in iCloud, or on another cloud drive; open that folder in Finder, which brings back the list of what is in it"
	case e.Why != "" && e.Elsewhere:
		// The menus of Finder call a download by another name for each drive, and opening the file is one
		// on all of them.
		return fmt.Sprintf("%s is still %s: open %s in its folder in Finder, then try again; %s",
			e.Name, e.Place(), e.File, e.Why)
	case e.Why != "":
		return fmt.Sprintf("%s is still %s: check that this Mac is online, then try again; %s", e.Name, e.Place(), e.Why)
	}
	return fmt.Sprintf("%s is still %s; its README.md is being downloaded, so try again in a moment", e.Name, e.Place())
}

// CloudDrive is what macOS says and does about files in iCloud.
type CloudDrive struct {
	// Missing reports whether a file is there by its name alone. It downloads nothing.
	Missing func(path string) bool

	// Ask has macOS download one file. It can return before the file is there. Its error is
	// icloud.ErrNotInCloud for a file that iCloud does not have.
	Ask func(ctx context.Context, path string) error

	// Read reads one file, which downloads it where macOS lets this program do that.
	Read func(path string) ([]byte, error)
}

// Cloud is the drive of this Mac, for a test to have another.
var Cloud = CloudDrive{icloud.Missing, icloud.Download, os.ReadFile}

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
	foreign bool          // whether iCloud does not have the file and a direct read of it ends at once

	elsewhere bool // as in InCloud, at first that of the download before it
}

// away is the error for the file of a download that did not bring it. It needs the lock of downloads.
func (d *download) away(path string) InCloud {
	name, file := projectAt(path)
	return InCloud{Name: name, File: file, Why: d.why, Elsewhere: d.elsewhere}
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
	d := &download{over: make(chan struct{}), elsewhere: true}
	if last != nil {
		d.why, d.elsewhere = last.why, last.elsewhere
	}
	downloads.of[path] = d
	go d.run(path, Cloud, cloudLimit)
	return d
}

func (d *download) run(path string, from CloudDrive, limit time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	// The limit runs while the file waits for its turn, so that nothing waits longer than that.
	var err error
	asked := false
	select {
	case askers <- struct{}{}:
		asked = true
		err = from.Ask(ctx, path)
		<-askers
		downloads.Lock()
		d.elsewhere = errors.Is(err, icloud.ErrNotInCloud) || err != nil && ctx.Err() != nil
		downloads.Unlock()
	case <-ctx.Done():
		err = ctx.Err()
	}
	for err == nil && from.Missing(path) {
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	// Where macOS lets this program download by reading, that works for other cloud drives too. It
	// can take any time, and nothing can stop it.
	type outcome struct{ err error }
	var reading chan outcome
	var unread error
	if err != nil && ctx.Err() == nil {
		reading = make(chan outcome, 1)
		go func() {
			_, err := from.Read(path)
			reading <- outcome{err}
		}()
		select {
		case <-ctx.Done():
		case read := <-reading:
			reading = nil
			if unread = read.err; unread == nil && !from.Missing(path) {
				err = nil
			}
		}
	}
	downloads.Lock()
	switch {
	case err == nil:
		delete(downloads.of, path)
	case !asked:
		d.why = "macOS was not asked for its README.md yet"
	case ctx.Err() != nil:
		d.why = fmt.Sprintf("its README.md did not arrive in %v", limit)
	default:
		elsewhere := errors.Is(err, icloud.ErrNotInCloud)
		// A drive that timed out can take any time at the next read, so that one is made here too.
		d.foreign = elsewhere && !errors.Is(unread, syscall.ETIMEDOUT)
		d.why = "macOS did not download its README.md"
		if !elsewhere {
			d.why += " (" + err.Error() + ")"
		}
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
	return d.away(path)
}

// offDisk reports whether an error is that of a file or a folder which is off the disk. macOS gives
// EDEADLK to a program that may not download it, and ETIMEDOUT to one that may when the drive does not
// deliver, as without a network. A network folder gives the second one too, for a file that is there.
func offDisk(path string, err error) bool {
	return errors.Is(err, syscall.EDEADLK) || errors.Is(err, syscall.ETIMEDOUT) && Cloud.Missing(path)
}

// inCloud gives the error of a file that is off the disk its words, one that iCloud took after onDisk
// too. Any other error stays as it is.
func inCloud(path string, err error) error {
	if !offDisk(path, err) {
		return err
	}
	d := request(path)
	downloads.Lock()
	defer downloads.Unlock()
	return d.away(path)
}

// ReadNote reads a README.md, and has it downloaded when it is off the disk, see WaitForCloud.
func ReadNote(path string) ([]byte, error) {
	if err := onDisk(path); err != nil {
		return nil, err
	}
	text, err := Cloud.Read(path)
	return text, inCloud(path, err)
}

// readDir lists a folder. One whose list is off the disk is not downloaded.
func readDir(dir string) ([]fs.DirEntry, error) {
	entries, err := listFolder(dir)
	if offDisk(dir, err) {
		err = InCloud{Name: dir, Folder: true}
	}
	return entries, err
}

// What reads the disk, for a test to have a file that iCloud takes away.
var (
	listFolder = os.ReadDir
	readOpen   = io.ReadAll
)

// projectAt returns the full name of the project that a file lies in, with the path of the file there.
// For one in no project, that is its whole path and its name.
func projectAt(path string) (name, file string) {
	for dir := filepath.Dir(path); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if name := filepath.Base(dir); number(name) > 0 {
			return Project{Name: name, Category: categoryOf(dir)}.FullName(), strings.TrimPrefix(path, dir+"/")
		}
	}
	return path, filepath.Base(path)
}
