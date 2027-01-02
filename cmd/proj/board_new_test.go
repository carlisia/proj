package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/project"
)

// folders returns the names of the project folders in the root of the world and in a category.
func (w *world) folders(category string) string {
	entries, err := os.ReadDir(filepath.Join(filepath.Dir(w.p.Dir), category))
	if err != nil {
		w.t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, ", ")
}

// A project from a session is what "proj new" and "proj record" make of it: the next number, active,
// with the folder that the session was started in, and without a checkpoint.
func TestCreateFromASession(t *testing.T) {
	w := newWorld(t)
	w.session(other)
	root := filepath.Dir(w.p.Dir)
	p, said, err := createFrom(root, board.New{Title: "Tax: 2026 \u7a6f?", Session: other, Dir: "/elsewhere"})
	if err != nil {
		t.Fatal(err)
	}
	if now := w.load(p.Dir); now.Name != "P-002 Tax: 2026 \u7a6f?" || now.Session != other || now.Cwd != w.cwd || now.Status != project.Active || now.Checkpoint != "" || p.Session != other {
		t.Errorf("made %+v", now)
	}
	if want := "P-002 Tax: 2026 \u7a6f?: linked. Type /rex-proj-checkpoint in the session to save a checkpoint."; said != want {
		t.Errorf("said %q, want %q", said, want)
	}
	// In a category, and with a title that is taken.
	if err := os.Mkdir(filepath.Join(root, "home"), 0o755); err != nil {
		t.Fatal(err)
	}
	const third = "44444444-4444-4444-4444-444444444444"
	w.session(third)
	p, said, err = createFrom(root, board.New{Title: "X", Category: "home", Session: third})
	if err != nil || p.FullName() != "home/P-001 X" || !strings.HasPrefix(said, "note: P-001 x has the same title\n") {
		t.Errorf("made %s, said %q, %v", p.FullName(), said, err)
	}
	const fourth = "55555555-5555-5555-5555-555555555555"
	w.session(fourth)
	p, said, err = createFrom(root, board.New{Title: "x", Category: "home", Session: fourth})
	if err != nil || p.FullName() != "home/P-002 x 2" || !strings.HasPrefix(said, "note: home/P-001 X has the same title, so this one is \"x 2\"\n") {
		t.Errorf("made %s, said %q, %v", p.FullName(), said, err)
	}
}

// What is refused makes no folder.
func TestCreateFromRefuses(t *testing.T) {
	w := newWorld(t)
	w.session(other)
	root := filepath.Dir(w.p.Dir)
	for name, tt := range map[string]struct {
		n    board.New
		want string
	}{
		"a session that has a project":  {board.New{Title: "y", Session: old}, "P-001 x has this session already"},
		"a session without transcript":  {board.New{Title: "y", Session: "55555555-5555-5555-5555-555555555555"}, "send it one"},
		"a title with a slash":          {board.New{Title: "a/b", Session: other}, "without '/'"},
		"no title":                      {board.New{Title: " ", Session: other}, "non-empty"},
		"a title that is too long":      {board.New{Title: strings.Repeat("y", 300), Session: other}, "file name too long"},
		"a category that is gone":       {board.New{Title: "y", Category: "gone", Session: other}, "no such file"},
		"a disk that cannot be written": {board.New{Title: "y", Session: other}, "permission denied"},
		"a folder that cannot be read":  {board.New{Title: "y", Session: other}, "permission denied"},
	} {
		mode := os.FileMode(0o755)
		switch {
		case strings.HasPrefix(name, "a disk"):
			mode = 0o555
		case strings.HasPrefix(name, "a folder"):
			mode = 0o300
		}
		if err := os.Chmod(root, mode); err != nil {
			t.Fatal(err)
		}
		p, said, err := createFrom(root, tt.n)
		if err := os.Chmod(root, 0o755); err != nil {
			t.Fatal(err)
		}
		if p.Dir != "" || said != "" || err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %+v, %q, %v", name, p, said, err)
		}
		if got := w.folders(""); got != "P-001 x" {
			t.Fatalf("%s: there is %s", name, got)
		}
	}
}

// A folder that is made and then takes no note is named, with the command that links the session,
// and that command does.
func TestCreateFromWithoutTheLink(t *testing.T) {
	w := newWorld(t)
	w.session(other)
	root := filepath.Dir(w.p.Dir)
	// The lock on the session is there, in a folder that is made before the umask below.
	cache, err := os.UserCacheDir()
	if err == nil {
		err = os.MkdirAll(filepath.Join(cache, "proj"), 0o755)
	}
	if err != nil {
		t.Fatal(err)
	}
	was := syscall.Umask(0o222) // so that the new folder cannot be written
	p, said, err := createFrom(root, board.New{Title: "y", Session: other})
	syscall.Umask(was)
	if err == nil || p.Name != "P-002 y" || p.Session != "" {
		t.Fatalf("made %+v, %v", p, err)
	}
	lines := strings.Split(said, "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "P-002 y is made, without its session: ") || lines[1] != `to link it, run this CLI command: proj record 'P-002' --session `+other {
		t.Fatalf("said %q", said)
	}
	if err := os.Chmod(p.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := w.record("", "P-002", "--session", other); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	if now := w.load(p.Dir); now.Session != other || now.Status != project.Active {
		t.Errorf("the command leaves %+v", now)
	}
}

// Of several boards that make a project of one session at once, one does.
func TestCreateFromTwoBoards(t *testing.T) {
	w := newWorld(t)
	w.session(other)
	root := filepath.Dir(w.p.Dir)
	var all sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		all.Go(func() { _, _, errs[i] = createFrom(root, board.New{Title: "y", Session: other}) })
	}
	all.Wait()
	made := 0
	for _, err := range errs {
		if err == nil {
			made++
		} else if !strings.Contains(err.Error(), "P-002 y has this session already") {
			t.Error(err)
		}
	}
	if got := w.folders(""); made != 1 || got != "P-001 x, P-002 y" {
		t.Errorf("%d were made: %s", made, got)
	}
}

// The board leaves out an archived project, so the refusal says how to have it back.
func TestCreateFromNamesAnArchivedProject(t *testing.T) {
	w := newWorld(t)
	root := filepath.Dir(w.p.Dir)
	if _, err := w.p.Archive(); err != nil {
		t.Fatal(err)
	}
	const want = `P-001 x has this session already and is archived; move its folder out of x_Archived, or use the CLI command "proj unarchive NAME"`
	if _, said, err := createFrom(root, board.New{Title: "y", Session: old}); said != "" || err == nil || err.Error() != want {
		t.Errorf("%q, %v", said, err)
	}
}
