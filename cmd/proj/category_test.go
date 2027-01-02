package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// filed gives the world these folders in its workspace, which it returns, and has the board
// show a category last.
func (w *world) filed(last string, folders ...string) string {
	w.t.Helper()
	root := os.Getenv("REXPROJ")
	for _, folder := range folders {
		if err := os.MkdirAll(filepath.Join(root, folder), 0o755); err != nil {
			w.t.Fatal(err)
		}
	}
	w.showed(last)
	return root
}

// showed has the board show a category last.
func (w *world) showed(category string) {
	w.t.Helper()
	path, err := cacheFile("category")
	if err != nil {
		w.t.Fatal(err)
	}
	w.write(path, category)
}

// ran runs a command, and returns what it prints: its output, and then its notes.
func ran(cmd *cobra.Command, args ...string) (string, string, error) {
	var out, notes strings.Builder
	cmd.SetOut(&out)
	cmd.SetErr(&notes)
	cmd.SetIn(strings.NewReader(""))
	cmd.SetArgs(args)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	err := cmd.Execute()
	return out.String(), notes.String(), err
}

// One match in the whole workspace is the one, whatever the board showed last.
func TestABareNumberMeansTheOnlyProjectThatHasIt(t *testing.T) {
	for _, last := range []string{"work", "home", project.All, "gone"} {
		w := newWorld(t) // with P-001 x in no category
		root := w.filed(last, "home/P-032 shed", "home/P-007 only here", "work/P-032 api", "work/x_Archived/P-005 old", "All/P-009 named so")
		t.Chdir(t.TempDir())
		for arg, want := range map[string]string{
			"7":         "home/P-007 only here",
			"5":         "work/P-005 old",
			"1":         "P-001 x",
			"api":       "work/P-032 api",
			"home/32":   "home/P-032 shed",
			"Home/shed": "home/P-032 shed",
			"all/9":     "All/P-009 named so",
			filepath.Join(root, "home", "P-032 shed"): "home/P-032 shed",
		} {
			var notes strings.Builder
			if p, err := choose(strings.NewReader(""), &notes, []string{arg}); err != nil || p.FullName() != want || notes.Len() != 0 {
				t.Errorf("after %q, %q is %q, %v, with the notes %q; want %q", last, arg, p.FullName(), err, notes.String(), want)
			}
		}
		for arg, want := range map[string]string{"work/7": "no project matches", "other/7": `no category "other"`} {
			if p, err := choose(strings.NewReader(""), io.Discard, []string{arg}); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%q is %q, %v; want an error with %q", arg, p.FullName(), err, want)
			}
		}
	}
}

// Several that match are listed, those of the category that the board showed last first. Where nobody can
// answer, none of them is taken, and the error says what to add, which is then taken.
func TestSeveralMatchesInCategories(t *testing.T) {
	const career, research = "career/P-004 kiln", "research/P-004 clay"
	for last, order := range map[string][2]string{"career": {career, research}, "research": {research, career}, project.All: {career, research}} {
		w := newWorld(t)
		w.filed(last, career, research, "work")
		t.Chdir(t.TempDir())
		list := "2 projects match \"4\":\n  1) " + order[0] + "\n  2) " + order[1] + "\n"
		add, _, _ := strings.Cut(order[1], "/")
		want := "to pick one, add the category, as in '" + add + "/P-004', or a word from the title"
		for name, test := range map[string]struct {
			cmd  *cobra.Command
			args []string
			or   string
		}{
			"open":      {openCmd(), []string{"4"}, ""},
			"record":    {recordCmd(), []string{"4", "--session", old}, ""},
			"move":      {moveCmd(), []string{"4", "work"}, ", or --all for each of them"},
			"archive":   {archiveCmd(), []string{"4"}, ", or --all for each of them"},
			"unarchive": {unarchiveCmd(), []string{"4"}, ""},
		} {
			out, notes, err := ran(test.cmd, test.args...)
			if name == "unarchive" {
				if err != nil || notes != "" || strings.Count(out, "is not archived\n") != 2 {
					t.Errorf("unarchive: %q, %q, %v", out, notes, err)
				}
				continue
			}
			if err == nil || out != "" || notes != list || err.Error() != want+test.or {
				t.Errorf("after %s, %s: out = %q, notes = %q, %v; want\n%q, %s", last, name, out, notes, err, list, want+test.or)
			}
		}
		if p, err := choose(strings.NewReader(""), io.Discard, []string{add + "/P-004"}); err != nil || p.FullName() != order[1] {
			t.Errorf("what the error says to write is %q, %v", p.FullName(), err)
		}
	}
}

// The board shows all categories only where there are several.
func TestOneCategoryIsNotAll(t *testing.T) {
	for _, categories := range [][]string{nil, {"work"}} {
		w := newWorld(t)
		w.showed(project.All)
		if got, want := lastCategory(categories), strings.Join(categories, ""); got != want {
			t.Errorf("with %q the last one is %q, want %q", categories, got, want)
		}
	}
}

func TestOpenSaysWhichCategory(t *testing.T) {
	w := newWorld(t)
	root := w.filed(project.All, "career", "research/P-001 clay")
	p := w.load(filepath.Join(root, "research", "P-001 clay"))
	w.write(filepath.Join(p.Dir, "README.md"), "---\nclaude_session: "+old+"\nclaude_cwd: "+w.cwd+"\n---\n")
	for _, want := range []string{"opened research/P-001 clay in a new tab\n", "research/P-001 clay was just opened; switched to its tab\n"} {
		var out strings.Builder
		if err := open(&out, sessions.OpenSessions, p, false); err != nil || out.String() != want {
			t.Errorf("it says %q, %v; want %q", out.String(), err, want)
		}
		// The process that rex.FocusRunning looks for.
		w.write(filepath.Join(w.fake, "tab"), "/bin/sh")
	}
}

func TestAMistypedCategoryIsNamed(t *testing.T) {
	w := newWorld(t)
	w.filed("personal", "personal/P-026 shed", "work/P-027 parser")
	t.Chdir(t.TempDir())
	const none = `there is no file or folder "wrok/27", and no category "wrok"; there is personal, work`
	for name, test := range map[string]struct {
		cmd  *cobra.Command
		args []string
		want string
	}{
		"open":                    {openCmd(), []string{"wrok/27"}, none},
		"record":                  {recordCmd(), []string{"wrok/27", "--session", old}, none},
		"unlink":                  {recordCmd(), []string{"wrok/27", "--session", "none"}, none},
		"a checkpoint":            {recordCmd(), []string{"wrok/27", "--session", ""}, none},
		"a path with a dot":       {openCmd(), []string{"./wrok/27"}, "stat ./wrok/27: no such file or directory"},
		"a full path":             {openCmd(), []string{"/wrok/27"}, "stat /wrok/27: no such file or directory"},
		"a category as a word":    {openCmd(), []string{"Work", "27"}, `no project matches "Work 27"; "Work" is a category, so write "Work/27"`},
		"a category and no more":  {openCmd(), []string{"work"}, `no project matches "work"; "work" is a category, so write "work/"`},
		"a category after it":     {openCmd(), []string{"27", "work"}, `no project matches "27 work"; "work" is a category, so write "work/27"`},
		"a number that none has":  {openCmd(), []string{"work/99"}, `no project matches "work/99"; "proj list" lists them`},
		"no category of the name": {openCmd(), []string{"wrok", "27"}, `no project matches "wrok 27"; "proj list" lists them`},
	} {
		if _, _, err := ran(test.cmd, test.args...); err == nil || err.Error() != test.want {
			t.Errorf("%s: %v, want %q", name, err, test.want)
		}
	}
}

// Without arguments every project that is not archived can be picked, also after an empty category.
func TestOpenAloneListsTheWholeWorkspace(t *testing.T) {
	w := newWorld(t)
	w.filed("empty", "empty", "work/P-027 parser", "work/x_Archived/P-003 old thing")
	if _, notes, err := ran(openCmd()); err == nil || notes != "Projects:\n  1) P-001 x\n  2) work/P-027 parser\n" {
		t.Errorf("notes = %q, %v", notes, err)
	}
}

// A path that is there is a path, though a category has the name of its first folder. One outside of
// the workspace, such as in a git repo, can be no project, so there it means the category.
func TestAPathThatIsThereIsNoCategory(t *testing.T) {
	w := newWorld(t)
	root := w.filed("work", "work/P-003 api")
	for here, want := range map[string]string{root: "3", t.TempDir(): "P-003 api"} {
		t.Chdir(here)
		w.write(filepath.Join(here, "work", "3", "README.md"), "# X\n")
		if p, err := choose(strings.NewReader(""), io.Discard, []string{"work/3"}); err != nil || p.Name != want {
			t.Errorf("in %s it is %q, %v; want %q", here, p.Name, err, want)
		}
	}
}

// The category is before a name that alone could mean another project too, as for a command.
func TestCompleteProjectNamesTheCategory(t *testing.T) {
	w := newWorld(t)
	w.filed("work", "personal/P-032 shed", "work/P-033 api", "personal/P-007 twin", "work/P-007 twin")
	for typed, want := range map[string]string{
		"":      "P-033 api,P-032 shed,personal/P-007 twin,work/P-007 twin,P-001 x",
		"work/": "work/P-033 api,personal/P-032 shed,personal/P-007 twin,work/P-007 twin,P-001 x",
	} {
		if got, _ := completeProject(nil, nil, typed); strings.Join(got, ",") != want {
			t.Errorf("%q offers %q, want %q", typed, got, want)
		}
	}
}

func TestNewTakesACategory(t *testing.T) {
	w := newWorld(t)
	root := w.filed("work", "personal/P-032 shed", "work/P-004 api")
	out, notes, err := ran(newCmd(), "--category", "Personal", "Api")
	if want := filepath.Join(root, "personal", "P-033 Api") + "\n"; err != nil || out != want || notes != "note: work/P-004 api has the same title\n" {
		t.Errorf("out = %q, notes = %q, %v; want %q", out, notes, err, want)
	}
	// No terminal, as in a session: nobody can answer a question.
	if out, _, err := ran(newCmd(), "t"); err == nil || out != "" || !strings.Contains(err.Error(), "--category: personal, work") {
		t.Errorf("without a category: %q, %v", out, err)
	}
	if out, _, err := ran(newCmd(), "-c", "home", "t"); err == nil || out != "" || !strings.Contains(err.Error(), "there is personal, work") {
		t.Errorf("a category that is not there: %q, %v", out, err)
	}
}

func TestNewInAFlatWorkspaceHasNoCategory(t *testing.T) {
	w := newWorld(t)
	root := filepath.Dir(w.p.Dir)
	if out, _, err := ran(newCmd(), "t"); err != nil || out != filepath.Join(root, "P-002 t")+"\n" {
		t.Errorf("out = %q, %v", out, err)
	}
	if out, _, err := ran(newCmd(), "-c", "home", "t"); err == nil || out != "" || isFolder(filepath.Join(root, "home")) {
		t.Errorf("a category: %q, %v", out, err)
	}
}

func TestAskCategory(t *testing.T) {
	for answers, want := range map[string]string{
		"2\n":                       "work",
		"PERSONAL\n":                "personal",
		"9\nnone\n\n1\n":            "personal",
		"4\n":                       "4",
		"5\n side gigs \n":          "side gigs",
		"5\nP-7\n5\nx/y\n5\nnext\n": "next",
		"":                          "",
		"5\n":                       "",
	} {
		root := t.TempDir()
		categories := []string{"personal", "work", "2", "4"}
		var out strings.Builder
		got, err := askCategory(strings.NewReader(answers), &out, root, categories)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%q: %q, %v; want %q", answers, got, err, want)
		}
		if err != nil && err.Error() != "nothing was picked" {
			t.Errorf("%q: %v", answers, err)
		}
		if !strings.HasPrefix(out.String(), "Categories:\n  1) personal\n  2) work\n  3) 2\n  4) 4\n  5) a new category\nWhich one? ") {
			t.Errorf("%q: asks %q", answers, out.String())
		}
		if made := isFolder(filepath.Join(root, got)); want != "" && made == slices.Contains(categories, want) {
			t.Errorf("%q: made a folder is %v", answers, made)
		}
	}
}

func TestMoveCommand(t *testing.T) {
	w := newWorld(t)
	root := w.filed("personal", "personal/P-032 garden shed", "work/P-004 api")
	out, _, err := ran(moveCmd(), "32", "Work")
	dir := filepath.Join(root, "work", "P-005 garden shed")
	if want := "personal/P-032 garden shed is now work/P-005 garden shed, in " + dir + "\n"; err != nil || out != want || !isFolder(dir) {
		t.Errorf("out = %q, %v; want %q", out, err, want)
	}
	for want, args := range map[string][]string{
		"no category":                     {"work/5", "home"},
		"already":                         {"work/5", "work/"},
		"move its folder":                 {"1", "work"},
		"no project mat":                  {"32", "work"},
		`"wrok"; there is personal, work`: {"wrok/5", "personal"},
		"move PROJECT CATEGORY":           {"work/5"},
	} {
		if out, _, err := ran(moveCmd(), args...); err == nil || out != "" || !strings.Contains(err.Error(), want) {
			t.Errorf("move %q: %q, %v; want an error with %q", args, out, err, want)
		}
	}
	if got, _ := completeMove(nil, []string{"x"}, ""); !slices.Equal(got, []string{"personal", "work"}) {
		t.Errorf("offers %q", got)
	}
	all, err := project.Find(root, nil)
	if err != nil || len(all) != 3 {
		t.Errorf("there are now %d projects, %v", len(all), err)
	}
}

// A title that the category has already stays as it is, and a note says so. One of another category is no
// twin there.
func TestMoveToATwin(t *testing.T) {
	w := newWorld(t)
	w.filed("home", "home/P-001 nvim", "home/P-002 kiln", "work/P-004 Nvim", "side/P-001 kiln")
	for arg, want := range map[string]string{"home/1": "note: work/P-004 Nvim has the same title\n", "home/2": ""} {
		if out, notes, err := ran(moveCmd(), arg, "work"); err != nil || notes != want || !strings.HasPrefix(out, arg[:5]+"P-00") {
			t.Errorf("%s: %q, %q, %v; want the notes %q", arg, out, notes, err, want)
		}
	}
}

// firstWrite calls then before the first write to it, and keeps what is written.
type firstWrite struct {
	strings.Builder
	then func()
}

func (f *firstWrite) Write(text []byte) (int, error) {
	if f.Len() == 0 {
		f.then()
	}
	return f.Builder.Write(text)
}

func TestMoveSaysFirstThatTheSessionIsOpen(t *testing.T) {
	const warning = "Its session is open and keeps the old folder: tell it the new one.\n"
	for name, test := range map[string]struct {
		pane, fail, block string
		want              string
	}{
		"open":        {pane: old, block: "here", want: warning},
		"not open":    {pane: "another", block: "here"},
		"no answer":   {pane: old, fail: "do --json", block: "here", want: "note: cannot tell whether its session is open: "},
		"outside Rex": {pane: old},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			root := w.filed("personal", "work")
			was := filepath.Join(root, "personal", "P-032 shed")
			w.write(filepath.Join(was, "README.md"), "---\nclaude_session: "+old+"\n---\n")
			w.write(filepath.Join(w.fake, "panes", test.pane), "")
			if test.fail != "" {
				w.write(filepath.Join(w.fake, "fail"), test.fail)
			}
			t.Setenv("REX_BLOCK", test.block)
			notes := &firstWrite{then: func() {
				if !isFolder(was) {
					t.Error("the project had moved before the first word of it")
				}
			}}
			var out strings.Builder
			cmd := moveCmd()
			cmd.SetOut(&out)
			cmd.SetErr(notes)
			cmd.SetArgs([]string{"32", "work"})
			if err := cmd.Execute(); err != nil || !isFolder(filepath.Join(root, "work", "P-001 shed")) {
				t.Errorf("it did not move: %v", err)
			}
			if got := notes.String(); !strings.HasPrefix(got, test.want) || (got == "") != (test.want == "") {
				t.Errorf("notes = %q, want %q", got, test.want)
			}
			if !strings.HasPrefix(out.String(), "personal/P-032 shed is now work/P-001 shed") {
				t.Errorf("out = %q", out.String())
			}
		})
	}
}

// A move that is refused says why and no more, though the session of the project is open.
func TestARefusedMoveSaysNothingOfTheSession(t *testing.T) {
	for name, test := range map[string]struct{ at, target, to, want string }{
		"in that category already": {at: "personal/P-032 shed", to: "personal", want: "already"},
		"in no category":           {at: "P-032 shed", to: "work", want: "move its folder"},
		"a link that would break":  {at: "personal/P-032 shed", target: "real", to: "work", want: "move it by hand"},
		"an archived one, to a category without the folder for those": {
			at: "personal/x_Archived/P-032 shed", target: "../real", to: "work", want: "move it by hand",
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			root := w.filed("personal", "personal/x_Archived", "work")
			at := filepath.Join(root, test.at)
			if test.target != "" {
				w.write(filepath.Join(root, "personal", "real", "README.md"), "")
				if err := os.Symlink(test.target, at); err != nil {
					t.Fatal(err)
				}
			}
			w.write(filepath.Join(at, "README.md"), "---\nclaude_session: "+old+"\n---\n")
			w.write(filepath.Join(w.fake, "panes", old), "")
			out, notes, err := ran(moveCmd(), at, test.to)
			if err == nil || !strings.Contains(err.Error(), test.want) || out != "" || !isFolder(at) {
				t.Errorf("out = %q, %v; want an error with %q", out, err, test.want)
			}
			if notes != "" {
				t.Errorf("before the refusal it says %q", notes)
			}
			if isFolder(filepath.Join(root, "work", "x_Archived")) {
				t.Error("it made a folder for a project that did not move")
			}
		})
	}
}

func TestMoveNeedsCategories(t *testing.T) {
	newWorld(t)
	if out, _, err := ran(moveCmd(), "1", "work"); err == nil || out != "" || !strings.Contains(err.Error(), "no categories") {
		t.Errorf("out = %q, %v", out, err)
	}
}

func TestCategoriesCommand(t *testing.T) {
	w := newWorld(t) // with P-001 x in no category
	w.filed("side projects", "career/P-001 a", "career/P-002 b", "career/x_Archived/P-003 c", "empty", "side projects/P-001 d")
	want := "CATEGORY        PROJECTS  ARCHIVED  SEEN\n" +
		"in no category  1         0         -\n" +
		"career          2         1         -\n" +
		"empty           0         0         -\n" +
		"side projects   1         0         last\n"
	if out, notes, err := ran(categoriesCmd()); err != nil || out != want || notes != "" {
		t.Errorf("notes = %q, %v, out =\n%s\nwant\n%s", notes, err, out, want)
	}
	// After all of them, each has the mark.
	w.showed(project.All)
	if out, _, err := ran(categoriesCmd()); err != nil || strings.Count(out, "last\n") != 4 {
		t.Errorf("after all of them: %v\n%s", err, out)
	}
	// With the last one gone, the mark is on the first.
	w.showed("gone")
	if out, _, err := ran(categoriesCmd()); err != nil || !strings.Contains(out, "in no category  1         0         last\n") || strings.Count(out, "last") != 1 {
		t.Errorf("with the last one gone: %v\n%s", err, out)
	}
}

func TestCategoriesCountsArchivedProjectsInNone(t *testing.T) {
	w := newWorld(t)
	root := w.filed("", "x_Archived", "work/P-001 a")
	if err := os.Rename(w.p.Dir, filepath.Join(root, "x_Archived", "P-001 x")); err != nil {
		t.Fatal(err)
	}
	want := "CATEGORY        PROJECTS  ARCHIVED  SEEN\nin no category  0         1         -\nwork            1         0         last\n"
	if out, _, err := ran(categoriesCmd()); err != nil || out != want {
		t.Errorf("%v, out =\n%s\nwant\n%s", err, out, want)
	}
}

func TestCategoriesOfAFlatWorkspace(t *testing.T) {
	newWorld(t)
	want := "there are no categories; a folder in " + os.Getenv("REXPROJ") + " makes one, unless its name starts with a dot or an underscore\n"
	if out, notes, err := ran(categoriesCmd()); err != nil || out != "" || notes != want {
		t.Errorf("out = %q, notes = %q, %v", out, notes, err)
	}
}
