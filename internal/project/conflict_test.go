package project

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// unmergedNote has git merge two sides of the README.md of a project in a workspace that is a
// repository, and returns the workspace, the project and what git left in the note. An empty base is
// a note that both sides added. style is git's merge.conflictStyle, and with " wide" after it git's
// lines around the sides are 12 characters wide, as an attribute of the file can ask.
func unmergedNote(t *testing.T, style, base, ours, theirs string) (root, dir, left string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git command")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "t")
		t.Setenv("GIT_"+who+"_EMAIL", "t@example.com")
	}
	root = t.TempDir()
	dir = filepath.Join(root, "P-001 Alpha")
	readme := filepath.Join(dir, readmeName)
	git := func(args ...string) ([]byte, error) {
		all := append([]string{"-C", root, "-c", "core.autocrlf=false", "-c", "merge.conflictStyle=" + style}, args...)
		return exec.Command("git", all...).CombinedOutput()
	}
	commit := func(text string) {
		t.Helper()
		write(t, readme, text)
		for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "a side"}} {
			if out, err := git(args...); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
	}
	style, wide := strings.CutSuffix(style, " wide")
	if wide {
		write(t, filepath.Join(root, ".gitattributes"), "README.md conflict-marker-size=12\n")
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "--allow-empty", "-m", "the first"}} {
		if out, err := git(args...); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if base != "" {
		commit(base)
	}
	if out, err := git("checkout", "-q", "-b", "theirs"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	commit(theirs)
	if out, err := git("checkout", "-q", "main"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	commit(ours)
	if out, err := git("merge", "theirs"); err == nil || !strings.Contains(string(out), "CONFLICT") {
		t.Fatalf("git merged the two sides: %v\n%s", err, out)
	}
	return root, dir, read(t, readme)
}

// noteOf is a note as rex-proj writes it, with a session of its own.
func noteOf(session string) string {
	return "---\nstatus: active\nclaude_session: " + session + "\nclaude_cwd: /w/" + session + "\ncheckpoint: .\n---\n# Alpha\n\nWhy: the parser drops empty lines.\n"
}

// every write of the package to the README.md of the project in dir, by its name.
func writes(root, dir string) map[string]func() error {
	p := &Project{Name: filepath.Base(dir), Dir: dir}
	never := func(string) bool { return false }
	return map[string]func() error{
		"Record":        func() error { _, err := Record(root, dir, "new", dir, never); return err },
		"SetCheckpoint": func() error { _, err := SetCheckpoint(root, filepath.Join(dir, "notes")); return err },
		"SetSession":    func() error { _, err := p.SetSession("new", dir, never); return err },
		"ClearSession":  p.ClearSession,
		"SetRank":       func() error { return p.SetRank(3) },
		"SetStatus":     func() error { return p.SetStatus(Done) },
	}
}

// A README.md in which git left a conflict where the frontmatter stands is read as the note of no
// side, and no write changes a byte of it. The project is still listed, with the reason.
func TestAConflictInTheFrontmatterIsSeenAndNotWrittenInto(t *testing.T) {
	crlf := func(text string) string { return strings.ReplaceAll(text, "\n", "\r\n") }
	title := "# Alpha\n\nWhy: the parser drops empty lines.\n"
	for name, c := range map[string]struct{ style, base, ours, theirs string }{
		"between the two ---":           {"merge", noteOf("base"), noteOf("ours"), noteOf("theirs")},
		"in the form of diff3":          {"diff3", noteOf("base"), noteOf("ours"), noteOf("theirs")},
		"in the form of zdiff3":         {"zdiff3", noteOf("base"), noteOf("ours"), noteOf("theirs")},
		"with wider lines of git":       {"merge wide", noteOf("base"), noteOf("ours"), noteOf("theirs")},
		"both added it, wider lines":    {"diff3 wide", "", noteOf("ours"), noteOf("theirs")},
		"with Windows line ends":        {"merge", crlf(noteOf("base")), crlf(noteOf("ours")), crlf(noteOf("theirs"))},
		"with a byte order mark":        {"merge", byteOrderMark + noteOf("base"), byteOrderMark + noteOf("ours"), byteOrderMark + noteOf("theirs")},
		"both sides added the note":     {"merge", "", noteOf("ours"), noteOf("theirs")},
		"both added it, diff3":          {"diff3", "", noteOf("ours"), noteOf("theirs")},
		"both added it, diff3, marked":  {"diff3", "", byteOrderMark + noteOf("ours"), byteOrderMark + noteOf("theirs")},
		"both added it, diff3, Windows": {"diff3", "", crlf(noteOf("ours")), crlf(noteOf("theirs"))},
		"one side added the frontmatter": {"merge", title, "---\nstatus: active\nclaude_session: ours\n---\n" + title,
			"# Alpha, as they call it\n\nWhy: the parser drops empty lines.\n"},
		"the other side added it": {"merge", title, "# Alpha, as we call it\n\nWhy: the parser drops empty lines.\n",
			"---\nstatus: active\nclaude_session: theirs\n---\n" + title},
		"over the end of the frontmatter": {"merge", "---\nstatus: active\ncheckpoint: .\n---\n# Alpha\n",
			"---\nstatus: active\ncheckpoint: ours\n---\n# Alpha of ours\n", "---\nstatus: active\ncheckpoint: theirs\n---\n# Alpha of theirs\n"},
	} {
		t.Run(name, func(t *testing.T) {
			root, dir, left := unmergedNote(t, c.style, c.base, c.ours, c.theirs)
			readme := filepath.Join(dir, readmeName)
			write(t, filepath.Join(dir, "notes", readmeName), "# A checkpoint\n")
			if _, err := Load(dir); !isConflict(err) {
				t.Errorf("Load of\n%s\nreturns %v", left, err)
			}
			all, err := Current(root)
			if err != nil || len(all) != 1 || !isConflict(all[0].Away) || all[0].Session != "" {
				t.Errorf("Current returns %+v, %v", all, err)
			}
			for name, do := range writes(root, dir) {
				if err := do(); !isConflict(err) {
					t.Errorf("%s returns %v", name, err)
				}
				if now := read(t, readme); now != left {
					t.Fatalf("%s changed the note from\n%s\nto\n%s", name, left, now)
				}
			}
			if _, err := os.Lstat(filepath.Join(dir, ".proj-tmp")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("a write left its file behind: %v", err)
			}
		})
	}
}

// isConflict reports whether an error says what to do about a conflict.
func isConflict(err error) bool {
	return err != nil && strings.Contains(err.Error(), "has a git conflict: resolve it first")
}

// A conflict that git left in the body alone, lines of a conflict that the body only shows, and a
// conflict in a note that has no frontmatter on either side, keep nothing from being read or written:
// the frontmatter is whole, or there is none to choose a side of.
func TestAConflictInTheBodyAloneIsReadAndWritten(t *testing.T) {
	front := "---\nstatus: waiting\nclaude_session: one\n---\n"
	body := "# Alpha\n\n1\n2\n3\n4\n\nWhy: %s.\n"
	_, inBody, left := unmergedNote(t, "diff3", front+strings.ReplaceAll(body, "%s", "base"), front+strings.ReplaceAll(body, "%s", "ours"), front+strings.ReplaceAll(body, "%s", "theirs"))
	if !strings.HasPrefix(left, front) || !strings.Contains(left, "\n<<<<<<< ") {
		t.Fatalf("git left\n%s", left)
	}
	shown := filepath.Join(t.TempDir(), "P-002 Shown")
	write(t, filepath.Join(shown, readmeName), front+"# How git marks a conflict\n\n```\n<<<<<<< HEAD\n---\nours\n=======\n---\ntheirs\n>>>>>>> theirs\n```\n")
	for _, dir := range []string{inBody, shown} {
		was := read(t, filepath.Join(dir, readmeName))
		p, err := Load(dir)
		if err != nil || p.Status != Waiting || p.Session != "one" {
			t.Errorf("Load of %s returns %+v, %v", dir, p, err)
		}
		if err := p.SetStatus(Active); err != nil {
			t.Errorf("SetStatus in %s returns %v", dir, err)
		}
		if now, want := read(t, filepath.Join(dir, readmeName)), strings.Replace(was, "status: waiting", "status: active", 1); now != want {
			t.Errorf("the note in %s is\n%s\nwant\n%s", dir, now, want)
		}
	}

	_, bare, left := unmergedNote(t, "merge", "", "# Alpha\n\nOurs.\n", "# Alpha, as they call it\n\nTheirs.\n")
	if !strings.HasPrefix(left, "<<<<<<< ") {
		t.Fatalf("git left\n%s", left)
	}
	p, err := Load(bare)
	if err != nil || p.Status != "" {
		t.Errorf("Load returns %+v, %v", p, err)
	}
	if err := p.SetStatus(Active); err != nil {
		t.Error(err)
	}
	if now := read(t, filepath.Join(bare, readmeName)); now != "---\nstatus: active\n---\n\n"+left {
		t.Errorf("the note is\n%s", now)
	}
}

// A pull that ends in a conflict while a write is under way leaves the note as git wrote it, whether
// git put another file in its place or wrote into it.
func TestAConflictThatComesDuringAWriteIsKept(t *testing.T) {
	unmerged := "---\nstatus: active\n<<<<<<< HEAD\nclaude_session: ours\n=======\nclaude_session: theirs\n>>>>>>> theirs\n---\n# Alpha\n"
	t.Cleanup(func() { beforeRename = func() {} })
	for name, pull := range map[string]func(path string) error{
		"in its place": func(path string) error {
			if err := os.WriteFile(path+".new", []byte(unmerged), 0o644); err != nil {
				return err
			}
			return os.Rename(path+".new", path)
		},
		"into it": func(path string) error { return os.WriteFile(path, []byte(unmerged), 0o644) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "P-001 Alpha")
			readme := filepath.Join(dir, readmeName)
			write(t, readme, "---\nstatus: active\nclaude_session: ours\n---\n# Alpha\n")
			pulls := 0
			beforeRename = func() {
				if pulls++; pulls == 1 {
					if err := pull(readme); err != nil {
						t.Error(err)
					}
				}
			}
			p := Project{Name: filepath.Base(dir), Dir: dir}
			if err := p.SetStatus(Done); !isConflict(err) || pulls == 0 {
				t.Errorf("SetStatus returns %v after %d pulls", err, pulls)
			}
			if now := read(t, readme); now != unmerged {
				t.Errorf("the note is\n%s", now)
			}
		})
	}
}
