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
		"research/P-026 kiln", "research/x_Archived/P-002 old glaze", "side projects/P-021 Nvim plugins",
		"side projects/x_Archived/P-004 loom")
	w.write(filepath.Join(root, "research", "P-003 clay", "README.md"), "---\nstatus: waiting\n---\n")
	w.write(filepath.Join(root, "research", "x_Archived", "P-002 old glaze", "README.md"), "---\nstatus: done\n---\n")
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
	const archivedToo = "STATUS          PROJECT\n" +
		"active          P-001 x\n" +
		"\n" +
		"-               personal/P-026 shed\n" +
		"\n" +
		"waiting         research/P-003 clay\n" +
		"-               research/P-021 Nvim config\n" +
		"-               research/P-026 kiln\n" +
		"done, archived  research/P-002 old glaze\n" +
		"\n" +
		"-               side projects/P-021 Nvim plugins\n" +
		"archived        side projects/P-004 loom\n"
	for name, test := range map[string]struct {
		last string
		args []string
		want string
	}{
		"all, after one category":  {"research", nil, archivedToo},
		"all, after all of them":   {project.All, nil, archivedToo},
		"without the archived":     {"research", []string{"--no-archived"}, all},
		"the archived ones":        {"research", []string{"--archived"}, "STATUS          PROJECT\ndone, archived  research/P-002 old glaze\n\narchived        side projects/P-004 loom\n"},
		"the archived ones there":  {"research", []string{"--archived", "-c", "side projects"}, "STATUS    PROJECT\narchived  side projects/P-004 loom\n"},
		"a category by option":     {"personal", []string{"--category", "Side Projects"}, "STATUS    PROJECT\n-         side projects/P-021 Nvim plugins\narchived  side projects/P-004 loom\n"},
		"a number there":           {"personal", []string{"-c", "research", "21", "config"}, "STATUS  PROJECT\n-       research/P-021 Nvim config\n"},
		"it without the archived":  {"personal", []string{"Research/", "--no-archived"}, "STATUS   PROJECT\nwaiting  research/P-003 clay\n-        research/P-021 Nvim config\n-        research/P-026 kiln\n"},
		"a category with archived": {"personal", []string{"side projects/"}, "STATUS    PROJECT\n-         side projects/P-021 Nvim plugins\narchived  side projects/P-004 loom\n"},
		"two categories":           {"personal", []string{"-c", "side projects,personal", "--no-archived"}, "STATUS  PROJECT\n-       personal/P-026 shed\n\n-       side projects/P-021 Nvim plugins\n"},
		"a word in two":            {"personal", []string{"-c", "personal,research", "26"}, "STATUS  PROJECT\n-       personal/P-026 shed\n\n-       research/P-026 kiln\n"},
		"a number":                 {"research", []string{"26"}, "STATUS  PROJECT\n-       personal/P-026 shed\n\n-       research/P-026 kiln\n"},
		"a number, after all":      {project.All, []string{"P-026"}, "STATUS  PROJECT\n-       personal/P-026 shed\n\n-       research/P-026 kiln\n"},
		"a number and a word":      {"research", []string{"21", "config"}, "STATUS  PROJECT\n-       research/P-021 Nvim config\n"},
		"a number in one":          {"research", []string{"side projects/21"}, "STATUS  PROJECT\n-       side projects/P-021 Nvim plugins\n"},
		"a full name":              {"research", []string{"side projects/P-021 Nvim plugins"}, "STATUS  PROJECT\n-       side projects/P-021 Nvim plugins\n"},
		"only in another":          {"research", []string{"shed"}, "STATUS  PROJECT\n-       personal/P-026 shed\n"},
		"an archived one":          {"research", []string{"glaze"}, "STATUS          PROJECT\ndone, archived  research/P-002 old glaze\n"},
		"archived beside both":     {"research", []string{"research/", "l"}, "STATUS          PROJECT\nwaiting         research/P-003 clay\n-               research/P-026 kiln\ndone, archived  research/P-002 old glaze\n"},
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
	if out, notes, err := projList(t, "-c", "personal,nowhere"); err == nil || out != "" || !strings.Contains(notes, `there is no category "nowhere"`) {
		t.Errorf("one of two that is not there: %v, %q, %q", err, out, notes)
	}
	for _, arg := range []string{"--category=empty", "empty/", "Empty/"} {
		if out, notes, err := projList(t, arg); err != nil || out != "" || notes != "note: no projects in empty\n" {
			t.Errorf("an empty one, as %s: %v, %q, %q", arg, err, out, notes)
		}
	}
	if out, notes, err := projList(t, "-c", "empty,personal", "kiln"); err == nil || out != "" || !strings.Contains(notes, `no project matches "kiln" in empty, personal`) {
		t.Errorf("a word that none there has: %v, %q, %q", err, out, notes)
	}
	// The categories that Tab offers are the folders there at that moment.
	if err := os.Mkdir(filepath.Join(os.Getenv("REXPROJ"), "garden"), 0o755); err != nil {
		t.Fatal(err)
	}
	offers, err := projCmd(t, "__complete", "list", "--category", "").Output()
	if err != nil || !strings.HasPrefix(string(offers), "empty\ngarden\npersonal\nresearch\nside projects\n") {
		t.Errorf("%v\n%s", err, offers)
	}
	if out, notes, err := projList(t, "--no-archived", "glaze"); err != nil || out != "" || !strings.Contains(notes, "only archived projects match") {
		t.Errorf("an archived one with --no-archived: %v, %q, %q", err, out, notes)
	}
	if out, notes, err := projList(t, "--archived", "clay"); err != nil || out != "" || !strings.Contains(notes, "no project that matches is archived") {
		t.Errorf("one that is not with --archived: %v, %q, %q", err, out, notes)
	}
	if out, _, err := projList(t, "--archived", "--no-archived"); err == nil || out != "" {
		t.Errorf("both options: %v, %q", err, out)
	}
}

// --category names a category whatever lies in the current folder, as the workspace itself does.
func TestListOfACategoryInAnyFolder(t *testing.T) {
	const want = "STATUS    PROJECT\n-         side projects/P-021 Nvim plugins\narchived  side projects/P-004 loom\n"
	_, root := shelves(t, "research")
	for _, dir := range []string{root, filepath.Join(t.TempDir(), "here")} {
		if err := os.MkdirAll(filepath.Join(dir, "side projects", "loom"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
		if out, notes, err := projList(t, "--category", "side projects"); err != nil || out != want || notes != "" {
			t.Errorf("in %s: %v, %q\n%s", dir, err, notes, out)
		}
		if out, notes, err := projList(t, "-c", "side projects", "loom"); err != nil || !strings.Contains(out, "P-004 loom") || notes != "" {
			t.Errorf("a word in %s: %v, %q\n%s", dir, err, notes, out)
		}
	}
}

// A name that the list shows has the category, and can be given beside the option too.
func TestListOfACategoryThatIsNamedTwice(t *testing.T) {
	shelves(t, "personal")
	const want = "STATUS  PROJECT\n-       research/P-026 kiln\n"
	for _, name := range []string{"research/26", "Research/kiln", "research/P-026 kiln"} {
		if out, notes, err := projList(t, "-c", "research", name); err != nil || out != want || notes != "" {
			t.Errorf("%q: %v, %q\n%s", name, err, notes, out)
		}
	}
	if out, notes, err := projList(t, "-c", "research", "personal/26"); err == nil || out != "" {
		t.Errorf("another category: %v, %q, %q", err, out, notes)
	}
}

// Tab offers no project and no category that the options leave out of the list.
func TestListOffersWhatItsOptionsLeave(t *testing.T) {
	_, root := shelves(t, "personal")
	const all = "empty/,personal/,research/,side projects/,"
	for _, dir := range []string{t.TempDir(), root} {
		t.Chdir(dir)
		for _, test := range []struct{ typed, want string }{
			{"--category personal |", "P-026 shed"},
			{"-c Personal/ |P", "P-026 shed"},
			{"-c research |old", "P-026 kiln,P-021 Nvim config,P-003 clay,P-002 old glaze"},
			{"-c personal |personal/", "personal/P-026 shed"},
			{"-c research l |", "clay,kiln,old,glaze"},
			{"-c research --no-archived l |", "clay,kiln"},
			{"-c gone |", ""},
			{"-c empty |", ""},
			{"--archived |", all + "P-004 loom,P-002 old glaze"},
			{"--archived |side projects/P", "side projects/P-004 loom,research/P-002 old glaze"},
			{"--archived -c research |", "P-002 old glaze"},
			{"--status waiting,done |", all + "P-003 clay"},
			{"--status |", "unsorted,backlog,active,waiting,done"},
			{"--no-archived |old", all + "P-026 shed,P-026 kiln,P-021 Nvim plugins,P-021 Nvim config,P-003 clay,P-001 x"},
		} {
			before, last, _ := strings.Cut(test.typed, "|")
			out, err := projCmd(t, append(append([]string{"__complete", "list"}, strings.Fields(before)...), last)...).Output()
			offers, _, _ := strings.Cut(string(out), ":")
			if got := strings.ReplaceAll(strings.TrimSpace(offers), "\n", ","); err != nil || got != test.want {
				t.Errorf("%s in %s: %v\n got %q\nwant %q", test.typed, dir, err, got, test.want)
			}
		}
	}
}

// In the workspace "research/" is the path of a folder, so the advice there is another than elsewhere,
// and works as it is written.
func TestTheNameOfACategoryBesideItsFolder(t *testing.T) {
	_, root := shelves(t, "personal")
	for _, test := range []struct{ dir, command, arg, want string }{
		{root, "list", "research", "proj list --category 'research'"},
		{root, "list", "research/", "proj list --category 'research'"},
		{root, "list", "side projects/", "proj list --category 'side projects'"},
		{filepath.Join(root, "research"), "list", ".", "proj list --category 'research'"},
		{root, "open", "research", `"research" is a category, so write "research/" and a number or a word from the title`},
	} {
		t.Chdir(test.dir)
		if out, err := projCmd(t, test.command, test.arg).CombinedOutput(); err == nil || !strings.HasSuffix(string(out), test.want+"\n") {
			t.Errorf("%s %s in %s: %v, %s; want %s", test.command, test.arg, test.dir, err, out, test.want)
		}
	}
}

// A disk that is away is no answer about a category that is there.
func TestListBesideACategoryThatIsAway(t *testing.T) {
	_, root := shelves(t, "research")
	if err := os.Symlink(filepath.Join(root, "..", "no disk"), filepath.Join(root, "away")); err != nil {
		t.Fatal(err)
	}
	if out, notes, err := projList(t, "-c", "research"); err != nil || !strings.Contains(out, "P-026 kiln") || notes != "" {
		t.Errorf("a category: %v, %q, %q", err, out, notes)
	}
	for args, want := range map[string]string{
		"list research/99": `no project matches "research/99"`,
		"open research/99": `no project matches "research/99"`,
		"list 99":          "away is a link to ",
		"list away/99":     "away is a link to ",
	} {
		if out, err := projCmd(t, strings.Fields(args)...).CombinedOutput(); err == nil || !strings.Contains(string(out), want) {
			t.Errorf("%s: %v, %s; want %s", args, err, out, want)
		}
	}
}

// Nothing says that all projects are archived, or none, while some could not be looked at.
func TestListOfOneKindSaysWhatItCannotRead(t *testing.T) {
	for option, test := range map[string]struct{ project, away string }{
		"--archived":    {"work/P-002 a", "work/x_Archived"},
		"--no-archived": {"work/x_Archived/P-002 a", "home"},
	} {
		w := newWorld(t)
		root := w.filed("work", test.project)
		if err := os.RemoveAll(w.p.Dir); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(root, "..", "no disk"), filepath.Join(root, test.away)); err != nil {
			t.Fatal(err)
		}
		if out, notes, err := projList(t, option); err != nil || out != "" || !strings.HasPrefix(notes, "note: projects can be missing here: "+filepath.Join(root, test.away)+" is a link to ") {
			t.Errorf("%s: %v, %q, %q", option, err, out, notes)
		}
	}
}

// The list has what "proj open" takes or asks about, whatever the arguments are.
func TestListHasWhatOpenFinds(t *testing.T) {
	for _, last := range []string{"research", project.All, "gone"} {
		_, root := shelves(t, last)
		for _, args := range [][]string{{"1"}, {"26"}, {"21"}, {"nvim"}, {"21", "nvim"}, {"21", "plug"}, {"personal/26"}, {"2"}, {"old"}, {"nvim", "old"}, {filepath.Join(root, "research", "P-003 clay")}} {
			var question strings.Builder
			p, opens := choose(strings.NewReader(""), &question, args)
			out, _, err := projList(t, append([]string{"--paths"}, args...)...)
			asked := max(0, strings.Count(question.String(), "\n")-1)
			switch {
			case opens == nil && out != p.Dir+"\n":
				t.Errorf("%q after %q: open takes %q, list has %q, %v", args, last, p.Dir, out, err)
			case opens != nil && asked != strings.Count(out, "\n"):
				t.Errorf("%q after %q: open asks %q, list has %q", args, last, question.String(), out)
			case opens != nil && asked == 0 && err == nil:
				t.Errorf("%q after %q: open fails with %v, and list does not", args, last, opens)
			}
		}
	}
}

// The values of --status are the columns of the board, and each project is in the one where that has it.
func TestListOfAStatus(t *testing.T) {
	w, root := shelves(t, "research")
	w.write(filepath.Join(root, "personal", "P-026 shed", "README.md"), "---\nstatus: someday\n---\n")
	w.write(filepath.Join(root, "research", "P-026 kiln", "README.md"), "---\nstatus: Active\n---\n")
	for want, args := range map[string][]string{
		"P-001 x,research/P-026 kiln":                                                     {"--status", "ACTIVE"},
		"P-001 x,research/P-003 clay,research/P-026 kiln":                                 {"--status", "active,waiting"},
		"personal/P-026 shed,research/P-021 Nvim config,side projects/P-021 Nvim plugins": {"--status", "unsorted", "--no-archived"},
		"side projects/P-004 loom":                                                        {"--status", "unsorted", "--archived"},
		"research/P-002 old glaze":                                                        {"--status", "done", "old"},
		"research/P-003 clay,research/P-026 kiln":                                         {"--status", "active,waiting", "-c", "research,personal"},
	} {
		out, notes, err := projList(t, args...)
		var got []string
		for line := range strings.Lines(out) {
			if _, name, is := strings.Cut(line, "  "); is && !strings.HasPrefix(line, "STATUS") {
				got = append(got, strings.TrimSpace(name))
			}
		}
		if err != nil || notes != "" || strings.Join(got, ",") != want {
			t.Errorf("%q: %v, %q\n got %q\nwant %q", args, err, notes, got, want)
		}
	}
	if out, notes, err := projList(t, "--status", "backlog"); err != nil || out != "" || notes != "note: no project that matches has the status backlog\n" {
		t.Errorf("one that none has: %v, %q, %q", err, out, notes)
	}
	if out, notes, err := projList(t, "--status", "active,doing"); err == nil || out != "" || !strings.Contains(notes, `there is no status "doing"; there is unsorted, backlog, active, waiting, done`) {
		t.Errorf("one that is none: %v, %q, %q", err, out, notes)
	}
	// What cannot be read has no status that anybody knows, and is in no column without a word.
	w.write(filepath.Join(root, "research", "P-003 clay", "README.md"), "<<<<<<< HEAD\n---\nstatus: waiting\n---\n=======\n>>>>>>> x\n")
	if os.Geteuid() != 0 {
		if err := os.Chmod(filepath.Join(root, "research", "P-026 kiln", "README.md"), 0); err != nil {
			t.Fatal(err)
		}
	}
	out, notes, err := projList(t, "--status", "unsorted,active", "-c", "research", "--no-archived", "--paths", "-0")
	if err != nil || out != filepath.Join(root, "research", "P-021 Nvim config")+"\x00" ||
		!strings.Contains(notes, "note: research/P-003 clay is left out, because its status is not known: ") ||
		os.Geteuid() != 0 && !strings.Contains(notes, "note: research/P-026 kiln is left out, because its status is not known: ") {
		t.Errorf("with two that cannot be read: %v, %q, %q", err, out, notes)
	}
}

// An archived folder with the name of v0.2.0 is no category. What lies in it is not listed, and the list,
// and a command that finds nothing, say what to do, in a line.
func TestAnOldArchiveIsNamed(t *testing.T) {
	w := newWorld(t)
	root := w.filed("work", "x_inActive/P-007 old", "work/x_inActive/P-009 older", "work/P-001 api")
	t.Chdir(t.TempDir())
	const say = "rex-proj does not read x_inActive: rename it to x_Archived (1 more like it)\n"
	if out, notes, err := projList(t); err != nil || strings.Contains(out, "old") || !strings.Contains(out, "work/P-001 api") || notes != "note: projects can be missing here: "+say {
		t.Errorf("list: %v, %q, %q", err, out, notes)
	}
	for _, args := range [][]string{{"open", "7"}, {"unarchive", "7"}, {"list", "old"}} {
		if out, err := projCmd(t, args...).CombinedOutput(); err == nil || !strings.HasSuffix(string(out), ": "+say) || strings.Count(string(out), "\n") != 1 {
			t.Errorf("%q: %v, %q", args, err, out)
		}
	}
	// It keeps nobody from a project that matches, and its numbers are taken.
	if p, err := choose(strings.NewReader(""), io.Discard, []string{"api"}); err != nil || p.FullName() != "work/P-001 api" {
		t.Errorf("open: %q, %v", p.FullName(), err)
	}
	if out, _, err := ran(newCmd(), "-c", "work", "next"); err != nil || out != filepath.Join(root, "work", "P-010 next")+"\n" {
		t.Errorf("new: %q, %v", out, err)
	}
	// A rename is no help beside a folder that has the new name.
	w.filed("work", "x_Archived")
	if _, notes, err := projList(t); err != nil || !strings.Contains(notes, "does not read x_inActive: move its projects into x_Archived (") {
		t.Errorf("with both: %v, %q", err, notes)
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
	if out, notes, err := projList(t, "--paths", "side projects/"); err != nil || out != in("side projects/P-021 Nvim plugins", "side projects/x_Archived/P-004 loom") || notes != "" {
		t.Errorf("a category: %q, %q, %v", out, notes, err)
	}
	if out, notes, err := projList(t, "--paths", "26"); err != nil || out != in("personal/P-026 shed", "research/P-026 kiln") || notes != "" {
		t.Errorf("a number: %q, %q, %v", out, notes, err)
	}
	for _, option := range []string{"-0", "--null"} {
		if out, notes, err := projList(t, "--paths", option, "26"); err != nil || out != strings.ReplaceAll(in("personal/P-026 shed", "research/P-026 kiln"), "\n", "\x00") || notes != "" {
			t.Errorf("%s: %q, %q, %v", option, out, notes, err)
		}
		if out, notes, err := projList(t, option); err == nil || out != "" || !strings.Contains(notes, "write --paths too") {
			t.Errorf("%s alone: %q, %q, %v", option, out, notes, err)
		}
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
		"./none":      "no such file or directory",
	} {
		if out, notes, err := projList(t, arg); err == nil || out != "" || !strings.Contains(notes, want) {
			t.Errorf("%q: %v, %q, %q; want an error with %q", arg, err, out, notes, want)
		}
	}
	// As for "proj open", what is there by a path is a path, also with the name of a category, but for
	// one outside of the workspace.
	if err := os.Mkdir("research", 0o755); err != nil {
		t.Fatal(err)
	}
	if out, notes, err := projList(t, "research/"); err != nil || !strings.Contains(out, "research/P-") {
		t.Errorf("the name of a category, which is a folder outside of the workspace too: %v, %q, %q", err, out, notes)
	}
	t.Chdir(os.Getenv("REXPROJ"))
	if out, notes, err := projList(t, "research/"); err == nil || out != "" || !strings.Contains(notes, `"research/" is a folder here`) {
		t.Errorf("a folder with the name of a category: %v, %q, %q", err, out, notes)
	}
}

func TestListOfNothing(t *testing.T) {
	w := newWorld(t)
	root := filepath.Dir(w.p.Dir)
	if err := os.MkdirAll(filepath.Join(root, "x_Archived"), 0o755); err != nil {
		t.Fatal(err)
	}
	was := filepath.Join(root, "x_Archived", "P-001 x")
	if err := os.Rename(w.p.Dir, was); err != nil {
		t.Fatal(err)
	}
	if out, notes, err := projList(t); err != nil || out != "STATUS            PROJECT\nactive, archived  P-001 x\n" || notes != "" {
		t.Errorf("with an archived one: %v, %q, %q", err, out, notes)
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
	for _, args := range [][]string{nil, {"26"}, {"--paths", "--no-archived"}} {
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
