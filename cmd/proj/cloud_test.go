package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/integrations/macos/icloud"
	"github.com/carlisia/rex-proj/internal/project"
)

// inCloud makes files ones that are in iCloud alone. One that is asked for arrives, or when it stays
// fails at once. The result returns what was asked for so far.
func inCloud(t *testing.T, stays bool, paths ...string) (asked func() []string) {
	t.Helper()
	var one sync.Mutex
	var all []string
	was := project.Cloud
	t.Cleanup(func() { project.Cloud = was })
	project.Cloud = project.CloudDrive{
		Missing: func(path string) bool {
			one.Lock()
			defer one.Unlock()
			return slices.Contains(paths, path)
		},
		Ask: func(_ context.Context, path string) error {
			one.Lock()
			defer one.Unlock()
			all = append(all, path)
			if stays {
				return os.ErrDeadlineExceeded
			}
			paths = slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return p == path })
			return nil
		},
		Read: os.ReadFile,
	}
	return func() []string {
		one.Lock()
		defer one.Unlock()
		return slices.Clone(all)
	}
}

// onAnotherDrive is inCloud with files that stay and that iCloud does not have. Reading one fails as it
// does where macOS lets a program download nothing.
func onAnotherDrive(t *testing.T, paths ...string) {
	t.Helper()
	inCloud(t, true, paths...)
	project.Cloud.Ask = func(context.Context, string) error { return icloud.ErrNotInCloud }
	project.Cloud.Read = func(path string) ([]byte, error) {
		if slices.ContainsFunc(paths, func(p string) bool { return project.Same(p, path) }) {
			return nil, &fs.PathError{Op: "read", Path: path, Err: syscall.EDEADLK}
		}
		return os.ReadFile(path)
	}
}

// A command waits for the README.md that it needs, and then does what it always does.
func TestOpenWaitsForTheProjectInICloud(t *testing.T) {
	w := newWorld(t)
	readme, other := filepath.Join(w.p.Dir, "README.md"), filepath.Join(filepath.Dir(w.p.Dir), "P-002 y", "README.md")
	w.write(other, "---\nstatus: active\n---\n")
	asked := inCloud(t, false, readme, other)
	if _, _, err := ran(openCmd(), "1"); err != nil || len(w.tabs()) != 1 {
		t.Errorf("open: %v, tabs %q", err, w.tabs())
	}
	if got := asked(); !slices.Equal(got, []string{readme}) {
		t.Errorf("it asked for %q", got)
	}
}

// When the README.md does not arrive, a command stops with the name of the project and what to do,
// and changes nothing.
func TestCommandsStopAtAProjectOffTheDisk(t *testing.T) {
	for name, tt := range map[string]struct {
		take      func(t *testing.T, readme string)
		place, do string
	}{
		"in iCloud": {
			func(t *testing.T, readme string) { inCloud(t, true, readme) },
			"in iCloud", "check that this Mac is online, then try again; ",
		},
		"on another drive": {
			func(t *testing.T, readme string) { onAnotherDrive(t, readme) },
			"on your cloud drive", "open README.md in its folder in Finder, then try again; ",
		},
	} {
		t.Run(name, func(t *testing.T) { commandsStop(t, tt.take, tt.place, tt.do) })
	}
}

func commandsStop(t *testing.T, take func(t *testing.T, readme string), place, do string) {
	w := newWorld(t)
	root := w.filed("work", "work/P-002 y", "home/P-001 z")
	readme := filepath.Join(root, "work", "P-002 y", "README.md")
	const text = "---\nstatus: waiting\n---\n# Y\n"
	w.write(readme, text)
	take(t, readme)
	for name, run := range map[string]func() error{
		"open":         func() error { _, _, err := ran(openCmd(), "work/2"); return err },
		"open --fresh": func() error { _, _, err := ran(openCmd(), "work/2", "--fresh"); return err },
		"open PATH":    func() error { _, _, err := ran(openCmd(), filepath.Dir(readme)); return err },
		"move":         func() error { _, _, err := ran(moveCmd(), "work/2", "home"); return err },
		"record":       func() error { _, _, err := ran(recordCmd(), "work/2", "--session", old); return err },
		"record none":  func() error { _, _, err := ran(recordCmd(), "work/2", "--session", "none"); return err },
		"record PATH":  func() error { _, _, err := ran(recordCmd(), filepath.Dir(readme), "--session", old); return err },
		"list PATH":    func() error { _, _, err := ran(listCmd(), filepath.Dir(readme)); return err },
		"a checkpoint": func() error { _, _, err := ran(recordCmd(), filepath.Dir(readme), "--session", ""); return err },
		"a new one of it": func() error {
			_, _, err := createFrom(root, board.New{Title: "t", Category: "home", Session: old})
			return err
		},
	} {
		if name == "a new one of it" {
			w.write(filepath.Join(w.p.Dir, "README.md"), "") // no project is known to have the session
		}
		err := run()
		// What to do is said first, where the board shows it, also for a project that could not be made.
		if err == nil || !strings.HasPrefix(err.Error(), "work/P-002 y is still "+place+": "+do) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got, err := os.ReadFile(readme); err != nil || string(got) != text || len(w.tabs()) > 0 {
		t.Errorf("the README.md is %q, %v; tabs %q", got, err, w.tabs())
	}
	if made, _ := filepath.Glob(filepath.Join(root, "home", "P-*")); len(made) != 1 {
		t.Errorf("home has %q", made)
	}
}

// The list has a project that is away like the others, and says so.
func TestListSaysWhatIsInICloud(t *testing.T) {
	w := newWorld(t)
	root := filepath.Dir(w.p.Dir)
	var away []string
	for _, name := range []string{"P-002 y", "P-003 z"} {
		away = append(away, filepath.Join(root, name, "README.md"))
		w.write(away[len(away)-1], "---\nstatus: waiting\n---\n")
	}
	inCloud(t, true, away[0])
	out, notes, err := ran(listCmd())
	if want := "STATUS     PROJECT\nactive     P-001 x\nin iCloud  P-002 y\nwaiting    P-003 z\n"; err != nil || out != want {
		t.Errorf("list = %q, %v; want %q", out, err, want)
	}
	if !strings.HasPrefix(notes, "note: P-002 y is still in iCloud: ") {
		t.Errorf("notes = %q", notes)
	}
	inCloud(t, true, away...)
	if _, notes, err = ran(listCmd()); err != nil || !strings.HasPrefix(notes, "note: 2 projects are still in iCloud: P-002 y, P-003 z; ") {
		t.Errorf("notes = %q, %v", notes, err)
	}
}

// One on another cloud drive has a word that is true of it, and the note says what to do.
func TestListSaysWhatIsOnAnotherCloudDrive(t *testing.T) {
	w := newWorld(t)
	root := filepath.Dir(w.p.Dir)
	var away []string
	for _, name := range []string{"P-002 y", "P-003 z"} {
		away = append(away, filepath.Join(root, name, "README.md"))
		w.write(away[len(away)-1], "---\nstatus: waiting\n---\n")
	}
	onAnotherDrive(t, away[0])
	out, notes, err := ran(listCmd())
	if want := "STATUS       PROJECT\nactive       P-001 x\ncloud drive  P-002 y\nwaiting      P-003 z\n"; err != nil || out != want {
		t.Errorf("list = %q, %v; want %q", out, err, want)
	}
	if !strings.HasPrefix(notes, "note: P-002 y is still on your cloud drive: ") {
		t.Errorf("notes = %q", notes)
	}
	onAnotherDrive(t, away...)
	want := "note: 2 projects are still on your cloud drive: P-002 y, P-003 z; open each README.md in Finder, which downloads it, then try again\n"
	if _, notes, err = ran(listCmd()); err != nil || notes != want {
		t.Errorf("notes = %q, %v; want %q", notes, err, want)
	}
}

// The board, what Tab offers and the look for another name wait for no download. A command that runs
// after them does.
func TestWhatDoesNotWaitForICloud(t *testing.T) {
	w := newWorld(t)
	readme := filepath.Join(w.p.Dir, "README.md")
	runs := runBoard
	t.Cleanup(func() { runBoard = runs })
	var found []project.Project
	runBoard = func(opts board.Options) (*board.Choice, error) {
		var err error
		found, err = opts.Load()
		return nil, err
	}
	for name, run := range map[string]func(){
		"the board": func() {
			cmd := boardCmd()
			cmd.SetArgs([]string{})
			if err := cmd.Execute(); err != nil || len(found) != 1 || found[0].Away == nil {
				t.Errorf("the board has %+v, %v", found, err)
			}
		},
		"tab": func() {
			if offers, _ := completeProject(nil, nil, ""); !slices.Equal(offers, []string{"P-001 x"}) {
				t.Errorf("tab offers %q", offers)
			}
		},
		"list --paths": func() {
			if out, notes, err := ran(listCmd(), "--paths"); err != nil || notes != "" || out != w.p.Dir+"\n" {
				t.Errorf("list = %q, %q, %v", out, notes, err)
			}
		},
		"no match": func() {
			if _, _, err := ran(openCmd(), "nope"); err == nil || !strings.Contains(err.Error(), "no project matches") {
				t.Errorf("open: %v", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			inCloud(t, false, readme)
			free := make(chan struct{})
			ask := project.Cloud.Ask
			project.Cloud.Ask = func(ctx context.Context, path string) error {
				<-free
				return ask(ctx, path)
			}
			ended := make(chan struct{})
			go func() { defer close(ended); run() }()
			select {
			case <-ended:
			case <-time.After(5 * time.Second):
				t.Error("it waits")
			}
			close(free)
			<-ended
			if p, err := project.Load(w.p.Dir); err != nil || p.Session != old {
				t.Errorf("Load = %+v, %v", p, err)
			}
		})
	}
}

// A board that ends with a project to open waits for it as "proj open" does.
func TestTheChoiceOfAClosedBoardWaitsForICloud(t *testing.T) {
	w := newWorld(t)
	runs := runBoard
	t.Cleanup(func() { runBoard = runs })
	runBoard = func(board.Options) (*board.Choice, error) { return &board.Choice{Project: w.p}, nil }
	inCloud(t, false, filepath.Join(w.p.Dir, "README.md"))
	cmd := boardCmd()
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != nil || len(w.tabs()) != 1 {
		t.Errorf("%v, tabs %q", err, w.tabs())
	}
}

// A checkpoint in a folder of its own is a README.md that a save reads, so it is downloaded too.
func TestACheckpointInICloud(t *testing.T) {
	w := newWorld(t)
	checkpoint := filepath.Join(w.p.Dir, "notes", "README.md")
	w.write(checkpoint, "# Where it stands\n")
	w.write(filepath.Join(w.p.Dir, "README.md"), "---\ncheckpoint: notes\n---\n")
	asked := inCloud(t, false, checkpoint, filepath.Join(w.p.Dir, "notes", "more.md"))
	if is, err := writtenIn(w.p); err != nil || is.text != "# Where it stands\n" || !slices.Equal(asked(), []string{checkpoint}) {
		t.Errorf("writtenIn = %+v, %v; it asked for %q", is, err, asked())
	}
	inCloud(t, true, checkpoint)
	if _, err := writtenIn(w.p); err == nil || !strings.HasPrefix(err.Error(), "P-001 x is still in iCloud") {
		t.Errorf("writtenIn: %v", err)
	}
}
