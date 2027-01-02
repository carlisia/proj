package project

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A README.md that is a link is a note that lives elsewhere, and is written where the link leads
// when that is a file whose name ends in .md, in any letter case. Any other file is left as it
// is, whichever way the note is written, and the error names the link and where it leads.
func TestALinkIsWrittenThroughOnlyToANote(t *testing.T) {
	const text = "{\"permissions\": {\"deny\": [\"Bash\"]}}\n"
	for name, tt := range map[string]struct {
		target  string // the name of the file that the link leads to
		through string // the name of a link between the two, or ""
		written bool
	}{
		"a note":                        {"note.md", "", true},
		"a note in capitals":            {"NOTE.MD", "", true},
		"a note behind a second link":   {"note.md", "alias", true},
		"a settings file":               {"settings.json", "", false},
		"a file without an ending":      {"config", "", false},
		"a file that only has md in it": {"note.md.txt", "", false},
		"a settings file behind a link": {"settings.json", "alias.md", false},
	} {
		for way, change := range map[string]func(root string, p Project) error{
			"SetStatus":     func(_ string, p Project) error { return p.SetStatus(Done) },
			"SetRank":       func(_ string, p Project) error { return p.SetRank(9) },
			"ClearSession":  func(_ string, p Project) error { return p.ClearSession() },
			"SetSession":    func(_ string, p Project) error { _, err := p.SetSession(idA, "/w", never); return err },
			"Record":        func(root string, p Project) error { _, err := Record(root, p.Dir, idA, "/w", never); return err },
			"SetCheckpoint": func(root string, p Project) error { _, err := SetCheckpoint(root, p.Dir); return err },
		} {
			root, elsewhere := t.TempDir(), t.TempDir()
			dir := filepath.Join(root, "P-003 a")
			target := filepath.Join(elsewhere, tt.target)
			write(t, target, text)
			leads := target
			if tt.through != "" {
				leads = filepath.Join(elsewhere, tt.through)
				if err := os.Symlink(target, leads); err != nil {
					t.Fatal(err)
				}
			}
			readme := filepath.Join(dir, readmeName)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(leads, readme); err != nil {
				t.Fatal(err)
			}
			resolved, err := filepath.EvalSymlinks(target)
			if err != nil {
				t.Fatal(err)
			}
			err = change(root, Project{Dir: dir, Name: "P-003 a"})
			now := read(t, target)
			switch {
			case tt.written && (err != nil || now == text || !strings.HasSuffix(now, text)):
				t.Errorf("%s, %s: %v, and the file has %q", name, way, err, now)
			case !tt.written && (err == nil || now != text):
				t.Errorf("%s, %s: %v, and the file has %q", name, way, err, now)
			case !tt.written && !strings.HasPrefix(err.Error(), readme+" is a link to "+resolved+", and a link is written through only to a file whose name ends in .md"):
				t.Errorf("%s, %s: the error is %v", name, way, err)
			}
			if entries, _ := os.ReadDir(elsewhere); len(entries) != len(strings.Fields(tt.target+" "+tt.through)) {
				t.Errorf("%s, %s: the folder of the file has %v", name, way, entries)
			}
			if info, err := os.Lstat(readme); err != nil || info.Mode()&fs.ModeSymlink == 0 {
				t.Errorf("%s, %s: README.md is no link any more: %v", name, way, err)
			}
		}
	}
}

// A program can put a file in the place of the link while a note is written. What the link led to
// stays as it is then too.
func TestALinkThatGoesAwayIsNotWrittenThrough(t *testing.T) {
	const text = "{\"permissions\": {\"deny\": [\"Bash\"]}}\n"
	dir, settings := filepath.Join(t.TempDir(), "P-003 a"), filepath.Join(t.TempDir(), "settings.json")
	readme, next := filepath.Join(dir, readmeName), filepath.Join(dir, "next")
	write(t, settings, text)
	write(t, readme, "# Mine\n")
	wait := awaitLate
	awaitLate = func() {}
	stop, stopped := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() {
		close(stop)
		<-stopped
		awaitLate = wait
	})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = os.Symlink(settings, next)
			_ = os.Rename(next, readme)
			_ = os.WriteFile(next, []byte("# Mine\n"), 0o644)
			_ = os.Rename(next, readme)
		}
	}()
	p := Project{Name: "P-003 a", Dir: dir}
	for start := time.Now(); time.Since(start) < 2*time.Second; {
		_ = p.SetRank(9) // an error is right when the link stands
		if now := read(t, settings); now != text {
			t.Fatalf("after %v the file has %q", time.Since(start), now)
		}
	}
}

// Reading follows a link wherever it leads.
func TestALinkIsReadWhereverItLeads(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "P-003 a")
	target := filepath.Join(t.TempDir(), "note.txt")
	write(t, target, "---\nstatus: waiting\n---\n# Mine\n")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, readmeName)); err != nil {
		t.Fatal(err)
	}
	if p, err := Load(dir); err != nil || p.Status != Waiting {
		t.Errorf("Load = %+v, %v", p, err)
	}
}
