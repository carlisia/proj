package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/carlisia/rex-proj/internal/project"
)

// projList runs "proj list" as a process, and returns its output and what it says beside that.
func projList(t *testing.T, args ...string) (out, notes string, err error) {
	t.Helper()
	cmd := projCmd(t, append([]string{"list"}, args...)...)
	var said strings.Builder
	cmd.Stderr = &said
	printed, err := cmd.Output()
	return string(printed), said.String(), err
}

// shelves is a workspace with P-001 x in no category, three categories with projects, and an
// empty one.
func shelves(t *testing.T, last string) (w *world, root string) {
	t.Helper()
	w = newWorld(t)
	root = w.filed(last, "empty", "personal/P-026 shed", "research/P-003 clay", "research/P-021 Nvim config",
		"research/P-026 kiln", "research/x_inActive/P-002 old glaze", "side projects/P-021 Nvim plugins",
		"side projects/x_inActive/P-004 loom")
	w.write(filepath.Join(root, "research", "P-003 clay", "README.md"), "---\nstatus: waiting\n---\n")
	w.write(filepath.Join(root, "research", "x_inActive", "P-002 old glaze", "README.md"), "---\nstatus: done\n---\n")
	t.Chdir(t.TempDir())
	return w, root
}

func TestList(t *testing.T) {
	const all = "STATUS   PROJECT\n" +
		"active   P-001 x\n" +
		"\n" +
		"-        personal/P-026 shed\n" +
		"\n" +
		"waiting  research/P-003 clay\n" +
		"-        research/P-021 Nvim config\n" +
		"-        research/P-026 kiln\n" +
		"\n" +
		"-        side projects/P-021 Nvim plugins\n"
	const inactiveToo = "STATUS          PROJECT\n" +
		"active          P-001 x\n" +
		"\n" +
		"-               personal/P-026 shed\n" +
		"\n" +
		"waiting         research/P-003 clay\n" +
		"-               research/P-021 Nvim config\n" +
		"-               research/P-026 kiln\n" +
		"done, inactive  research/P-002 old glaze\n" +
		"\n" +
		"-               side projects/P-021 Nvim plugins\n" +
		"inactive        side projects/P-004 loom\n"
	for name, test := range map[string]struct {
		last string
		args []string
		want string
	}{
		"all, after one category":  {"research", nil, inactiveToo},
		"all, after all of them":   {project.All, nil, inactiveToo},
		"the active ones":          {"research", []string{"--active"}, all},
		"the inactive ones":        {"research", []string{"--inactive"}, "STATUS          PROJECT\ndone, inactive  research/P-002 old glaze\n\ninactive        side projects/P-004 loom\n"},
		"the inactive ones there":  {"research", []string{"--inactive", "-c", "side projects"}, "STATUS    PROJECT\ninactive  side projects/P-004 loom\n"},
		"a category by option":     {"personal", []string{"--category", "Side Projects"}, "STATUS    PROJECT\n-         side projects/P-021 Nvim plugins\ninactive  side projects/P-004 loom\n"},
		"a number there":           {"personal", []string{"-c", "research", "21", "config"}, "STATUS  PROJECT\n-       research/P-021 Nvim config\n"},
		"its active ones":          {"personal", []string{"Research/", "--active"}, "STATUS   PROJECT\nwaiting  research/P-003 clay\n-        research/P-021 Nvim config\n-        research/P-026 kiln\n"},
		"a category with inactive": {"personal", []string{"side projects/"}, "STATUS    PROJECT\n-         side projects/P-021 Nvim plugins\ninactive  side projects/P-004 loom\n"},
		"a number": {"research", []string{"26"}, "STATUS  PROJECT\n-       research/P-026 kiln\n" +
			"\nSTATUS  IN ANOTHER CATEGORY\n-       personal/P-026 shed\n"},
		"a number, after all":  {project.All, []string{"P-026"}, "STATUS  PROJECT\n-       personal/P-026 shed\n\n-       research/P-026 kiln\n"},
		"a number and a word":  {"research", []string{"21", "config"}, "STATUS  PROJECT\n-       research/P-021 Nvim config\n"},
		"a number in one":      {"research", []string{"side projects/21"}, "STATUS  PROJECT\n-       side projects/P-021 Nvim plugins\n"},
		"a full name":          {"research", []string{"side projects/P-021 Nvim plugins"}, "STATUS  PROJECT\n-       side projects/P-021 Nvim plugins\n"},
		"only in another":      {"research", []string{"shed"}, "STATUS  IN ANOTHER CATEGORY\n-       personal/P-026 shed\n"},
		"an inactive one":      {"research", []string{"glaze"}, "STATUS          PROJECT\ndone, inactive  research/P-002 old glaze\n"},
		"inactive beside both": {"research", []string{"research/", "l"}, "STATUS          PROJECT\nwaiting         research/P-003 clay\n-               research/P-026 kiln\ndone, inactive  research/P-002 old glaze\n"},
	} {
		t.Run(name, func(t *testing.T) {
			shelves(t, test.last)
			if out, notes, err := projList(t, test.args...); err != nil || out != test.want || notes != "" {
				t.Errorf("%v, notes = %q, out =\n%s\nwant\n%s", err, notes, out, test.want)
			}
		})
	}
}

// fullDisk takes nothing that is written to it.
type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, syscall.ENOSPC }

// A program that reads the list has to know when it is not whole.
func TestListThatCannotBeWritten(t *testing.T) {
	shelves(t, "research")
	for _, args := range [][]string{{}, {"--paths"}} {
		cmd := listCmd()
		cmd.SetArgs(args)
		cmd.SetOut(fullDisk{})
		cmd.SetErr(io.Discard)
		if err := cmd.Execute(); !errors.Is(err, syscall.ENOSPC) {
			t.Errorf("%q: %v", args, err)
		}
	}
}

func TestListOfACategory(t *testing.T) {
	shelves(t, "research")
	if out, notes, err := projList(t, "-c", "nowhere"); err == nil || out != "" || !strings.Contains(notes, `there is no category "nowhere"; there is empty, personal, research, side projects`) {
		t.Errorf("one that is not there: %v, %q, %q", err, out, notes)
	}
	if out, _, err := projList(t, "-c", "empty"); err == nil || out != "" {
		t.Errorf("an empty one: %v\n%s", err, out)
	}
	// The categories that Tab offers are the folders there at that moment.
	if err := os.Mkdir(filepath.Join(os.Getenv("REXPROJ"), "garden"), 0o755); err != nil {
		t.Fatal(err)
	}
	offers, err := projCmd(t, "__complete", "list", "--category", "").Output()
	if err != nil || !strings.HasPrefix(string(offers), "empty\ngarden\npersonal\nresearch\nside projects\n") {
		t.Errorf("%v\n%s", err, offers)
	}
	if out, notes, err := projList(t, "--active", "glaze"); err != nil || out != "" || !strings.Contains(notes, "only inactive projects match") {
		t.Errorf("an inactive one with --active: %v, %q, %q", err, out, notes)
	}
	if out, notes, err := projList(t, "--inactive", "clay"); err != nil || out != "" || !strings.Contains(notes, "only active projects match") {
		t.Errorf("an active one with --inactive: %v, %q, %q", err, out, notes)
	}
	if out, _, err := projList(t, "--inactive", "--active"); err == nil || out != "" {
		t.Errorf("both options: %v, %q", err, out)
	}
}

// What comes first is what "proj open" takes, whatever the arguments are.
func TestListPutsFirstWhatOpenTakes(t *testing.T) {
	for _, last := range []string{"research", "personal", "side projects", project.All, "gone"} {
		_, root := shelves(t, last)
		for _, args := range [][]string{{"1"}, {"26"}, {"21"}, {"nvim"}, {"21", "nvim"}, {"21", "plug"}, {"personal/26"}, {"2"}, {"old"}, {"nvim", "old"}, {filepath.Join(root, "research", "P-003 clay")}} {
			var question strings.Builder
			p, opens := choose(strings.NewReader(""), &question, args)
			out, _, err := projList(t, append([]string{"--paths"}, args...)...)
			switch {
			case opens == nil && out != p.Dir+"\n":
				t.Errorf("%q after %q: open takes %q, list has %q, %v", args, last, p.Dir, out, err)
			case opens != nil && strings.Contains(question.String(), "  2) ") != (strings.Count(out, "\n") > 1):
				t.Errorf("%q after %q: open asks %q, list has %q", args, last, question.String(), out)
			case opens != nil && question.Len() == 0 && (err == nil || out != ""):
				t.Errorf("%q after %q: open fails with %v, list has %q, %v", args, last, opens, out, err)
			}
		}
	}
}

func TestListPaths(t *testing.T) {
	w, root := shelves(t, "research")
	in := func(names ...string) (lines string) {
		for _, name := range names {
			lines += filepath.Join(root, name) + "\n"
		}
		return lines
	}
	if out, notes, err := projList(t, "--paths", "side projects/"); err != nil || out != in("side projects/P-021 Nvim plugins", "side projects/x_inActive/P-004 loom") || notes != "" {
		t.Errorf("a category: %q, %q, %v", out, notes, err)
	}
	// Only what "proj open" takes is there for a program, and the rest is a note.
	if out, notes, err := projList(t, "--paths", "26"); err != nil || out != in("research/P-026 kiln") || notes != "note: personal/P-026 shed matches too\n" {
		t.Errorf("a number: %q, %q, %v", out, notes, err)
	}
	if out, notes, err := projList(t, "--paths", "shed"); err == nil || out != "" || !strings.Contains(notes, "there is personal/P-026 shed") {
		t.Errorf("only in another category: %q, %q, %v", out, notes, err)
	}
	// A folder inside a project is that project, as for "proj open".
	w.write(filepath.Join(root, "research", "P-003 clay", "later", "README.md"), "# X\n")
	if out, _, err := projList(t, "--paths", filepath.Join(root, "research", "P-003 clay", "later")); err != nil || out != in("research/P-003 clay") {
		t.Errorf("a path: %q, %v", out, err)
	}
	// A name with a line break would be two lines, and neither is a folder.
	w.filed("research", "research/P-030 a\nb")
	if out, notes, err := projList(t, "--paths", "30"); err != nil || out != "" || !strings.Contains(notes, "research/P-030 a b") {
		t.Errorf("a line break: %q, %q, %v", out, notes, err)
	}
}

func TestListNamesAreSafeToShow(t *testing.T) {
	w := newWorld(t)
	root := w.filed("work", "work/P-002 a\x1b[31mred\u202e", "home/P-003 b\x1b]0;t\a")
	w.write(filepath.Join(root, "work", "P-002 a\x1b[31mred\u202e", "README.md"), "---\nstatus: a\x1b[2Jb\n---\n")
	for _, args := range [][]string{nil, {"2"}, {"3"}, {"--paths"}, {"--paths", "2"}, {"--paths", "3"}} {
		out, notes, _ := projList(t, args...)
		if strings.ContainsAny(out+notes, "\x1b\a\u202e") || !strings.Contains(out+notes, "P-00") {
			t.Errorf("%q: %q, %q", args, out, notes)
		}
	}
}

// Letters that take two columns, and accents that take none, leave the names in line.
func TestListIsAlignedForAnyStatus(t *testing.T) {
	w := newWorld(t)
	root := w.filed("", "P-002 y")
	w.write(filepath.Join(root, "P-002 y", "README.md"), "---\nstatus: 待機e\u0301\n---\n")
	if out, _, err := projList(t); err != nil || out != "STATUS  PROJECT\nactive  P-001 x\n待機e\u0301   P-002 y\n" {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestListWithoutAMatchSaysHowToGoOn(t *testing.T) {
	shelves(t, "research")
	for arg, want := range map[string]string{
		"reserch/":    `no category "reserch"; there is empty, personal, research, side projects`,
		"reserch/3":   `no category "reserch"; there is empty, personal, research, side projects`,
		"read/unread": `no category "read"; there is`,
		"research":    `"research" is a category, so write "research/"`,
		"99":          `no project matches "99"; "proj list" lists them`,
		"empty/":      `the category "empty" has no projects`,
		"./none":      "no such file or directory",
	} {
		if out, notes, err := projList(t, arg); err == nil || out != "" || !strings.Contains(notes, want) {
			t.Errorf("%q: %v, %q, %q; want an error with %q", arg, err, out, notes, want)
		}
	}
	// As for "proj open", what is there by a path is a path, also with the name of a category.
	if err := os.Mkdir("research", 0o755); err != nil {
		t.Fatal(err)
	}
	if out, notes, err := projList(t, "research/"); err == nil || out != "" || !strings.Contains(notes, `"research/" is a folder here`) {
		t.Errorf("a folder with the name of a category: %v, %q, %q", err, out, notes)
	}
}

func TestListOfNothing(t *testing.T) {
	w := newWorld(t)
	root := filepath.Dir(w.p.Dir)
	if err := os.MkdirAll(filepath.Join(root, "x_inActive"), 0o755); err != nil {
		t.Fatal(err)
	}
	was := filepath.Join(root, "x_inActive", "P-001 x")
	if err := os.Rename(w.p.Dir, was); err != nil {
		t.Fatal(err)
	}
	if out, notes, err := projList(t); err != nil || out != "STATUS            PROJECT\nactive, inactive  P-001 x\n" || notes != "" {
		t.Errorf("with an inactive one: %v, %q, %q", err, out, notes)
	}
	if err := os.RemoveAll(was); err != nil {
		t.Fatal(err)
	}
	if out, notes, err := projList(t); err != nil || out != "" || !strings.Contains(notes, "proj new TITLE") {
		t.Errorf("with none: %v, %q, %q", err, out, notes)
	}
	if out, notes, err := projList(t, "1"); err == nil || out != "" || !strings.Contains(notes, "proj new TITLE") {
		t.Errorf("a number with none: %v, %q, %q", err, out, notes)
	}
}

func TestListKeepsWhatItCannotRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	_, root := shelves(t, "research")
	closed := func(name string) {
		path := filepath.Join(root, name)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
	}
	closed("research/P-003 clay/README.md")
	if out, notes, err := projList(t, "clay"); err != nil || out != "STATUS  PROJECT\n-       research/P-003 clay\n" || notes != "" {
		t.Errorf("a README.md: %v, %q, %q", err, out, notes)
	}
	// A category that cannot be read has projects that nobody sees here.
	closed("personal")
	if out, notes, err := projList(t); err != nil || !strings.Contains(out, "research/P-003 clay") || !strings.Contains(notes, "note: projects can be missing here: ") {
		t.Errorf("a category: %v, %q, %q", err, out, notes)
	}
}

func TestListOnlyReads(t *testing.T) {
	_, root := shelves(t, "research")
	state := func() (all string) {
		for _, top := range []string{root, os.Getenv("HOME")} {
			_ = filepath.WalkDir(top, func(path string, d os.DirEntry, _ error) error {
				info, err := d.Info()
				if err != nil {
					return err
				}
				all += path + info.ModTime().String() + "\n"
				return nil
			})
		}
		return all
	}
	was := state()
	for _, args := range [][]string{nil, {"26"}, {"--paths", "--active"}} {
		if out, notes, err := projList(t, args...); err != nil {
			t.Errorf("%q: %v, %q, %q", args, err, out, notes)
		}
	}
	if now := state(); now != was {
		t.Errorf("it was\n%s\nand is\n%s", was, now)
	}
}

// The categories come first where one can be typed: the list alone takes one by itself.
func TestListCompletesCategoriesAndThenAsOpenDoes(t *testing.T) {
	shelves(t, "research")
	const categories = "empty/\npersonal/\nresearch/\nside projects/\n"
	for _, test := range []struct {
		typed []string
		first string
	}{{[]string{""}, categories}, {[]string{"re"}, categories}, {[]string{"side projects/"}, ""}, {[]string{"21", ""}, ""}, {[]string{"./"}, ""}} {
		typed := test.typed
		var offers [2]string
		for i, command := range []string{"open", "list"} {
			out, err := projCmd(t, append([]string{"__complete", command}, typed...)...).Output()
			if err != nil {
				t.Fatal(err)
			}
			offers[i] = string(out)
		}
		if test.first+offers[0] != offers[1] {
			t.Errorf("%q: open offers\n%s\nlist offers\n%s", typed, offers[0], offers[1])
		}
	}
}

// On the first day there is no category yet, and the system's words do not say what one is.
func TestListOfACategoryWhereThereIsNone(t *testing.T) {
	newWorld(t)
	t.Chdir(t.TempDir())
	if out, notes, err := projList(t, "work/"); err == nil || out != "" || !strings.Contains(notes, `there is no file or folder "work/", and there are no categories; a folder in `) {
		t.Errorf("a category: %v, %q, %q", err, out, notes)
	}
	for _, path := range []string{"./work/", "/work/"} {
		if _, notes, err := projList(t, path); err == nil || !strings.Contains(notes, "no such file or directory") {
			t.Errorf("the path %s: %v, %q", path, err, notes)
		}
	}
}
