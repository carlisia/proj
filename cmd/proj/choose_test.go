package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
)

func TestPick(t *testing.T) {
	many := []project.Project{}
	for i := range 20 {
		many = append(many, project.Project{Name: fmt.Sprintf("P-%03d Note %d", i+5, i+5)})
	}
	two := []project.Project{{Name: "P-021 Nvim config"}, {Name: "P-021 Tmux setup"}}
	for _, test := range []struct {
		found  []project.Project
		answer string
		want   string // the names, joined
	}{
		{two, "2", "P-021 Tmux setup"},
		{two, "nvim", "P-021 Nvim config"},
		{two, "21", "P-021 Nvim config,P-021 Tmux setup"},
		{two, "21 tmux", "P-021 Tmux setup"},
		{two, "3", ""},
		{two, "0", ""},
		{two, "", ""},
		{many, "7", "P-007 Note 7"}, // a number that is a place too, among too many for places
	} {
		names := []string{}
		for _, p := range pick(test.found, strings.Fields(test.answer)) {
			names = append(names, p.Name)
		}
		if got := strings.Join(names, ","); got != test.want {
			t.Errorf("pick(%q) = %q, want %q", test.answer, got, test.want)
		}
	}
}

func TestOpenSaysHowToGoOn(t *testing.T) {
	w := newWorld(t)
	if _, err := choose(strings.NewReader(""), io.Discard, []string{"62"}); err == nil || !strings.Contains(err.Error(), `"proj list" lists them`) {
		t.Errorf("no match: %v", err)
	}
	if err := os.RemoveAll(w.p.Dir); err != nil {
		t.Fatal(err)
	}
	if _, err := choose(strings.NewReader(""), io.Discard, nil); err == nil || !strings.Contains(err.Error(), "proj new") {
		t.Errorf("empty workspace: %v", err)
	}
}

// A script passes an empty name for a variable that is not set. It matches every project, so with one
// in the category that the board showed last a command would act on a project that nobody named.
func TestAnEmptyNameIsNoProject(t *testing.T) {
	w := newWorld(t)
	root := w.filed("work", "work/P-027 parser", "personal/P-026 shed")
	if err := os.RemoveAll(w.p.Dir); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		cmd  *cobra.Command
		args []string
	}{
		"open":   {openCmd(), []string{""}},
		"move":   {moveCmd(), []string{"", "personal"}},
		"spaces": {moveCmd(), []string{" ", "", "personal"}},
		"record": {recordCmd(), []string{"", "--session", old}},
		"unlink": {recordCmd(), []string{"", "--session", "none"}},
	} {
		if _, _, err := ran(test.cmd, test.args...); err == nil || !strings.Contains(err.Error(), "the name of the project is empty") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "work", "P-027 parser")); err != nil {
		t.Error(err)
	}
	if len(w.tabs()) > 0 {
		t.Errorf("opened %q", w.tabs())
	}
}

func TestCompleteProject(t *testing.T) {
	w := newWorld(t)
	for _, name := range []string{"P-007 y", "P-007 z"} {
		if err := os.MkdirAll(filepath.Join(filepath.Dir(w.p.Dir), "x_Archived", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		args  []string
		typed string
		want  string
	}{
		{nil, "", "P-001 x"},
		{[]string{"1"}, "", ""},
		{[]string{"7"}, "", "y,z"},
		{[]string{"2"}, "", ""},
		{nil, "./", ""},
	} {
		if got, _ := completeProject(nil, test.args, test.typed); strings.Join(got, ",") != test.want {
			t.Errorf("completeProject(%q, %q) = %q, want %q", test.args, test.typed, got, test.want)
		}
	}
}

func TestCompleteProjectStartsWithTheNewest(t *testing.T) {
	w := newWorld(t)
	for _, name := range []string{"P-002 y", "P-010 z"} {
		if err := os.Mkdir(filepath.Join(filepath.Dir(w.p.Dir), name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got, directive := completeProject(nil, nil, "")
	if strings.Join(got, ",") != "P-010 z,P-002 y,P-001 x" || directive&cobra.ShellCompDirectiveKeepOrder == 0 {
		t.Errorf("offers = %q, directive = %v", got, directive)
	}
}

func TestCompleteProjectFindsAnArchivedOne(t *testing.T) {
	w := newWorld(t)
	if err := os.MkdirAll(filepath.Join(filepath.Dir(w.p.Dir), "x_Archived", "P-002 old thing"), 0o755); err != nil {
		t.Fatal(err)
	}
	for typed, want := range map[string]bool{"": false, "0": false, "X": false, "old": true} {
		if got, _ := completeProject(nil, nil, typed); slices.Contains(got, "P-002 old thing") != want || !slices.Contains(got, "P-001 x") {
			t.Errorf("%q offers %q", typed, got)
		}
	}
}

// A name in a command that the user pastes is one word, and no shell acts on what is in it.
func TestQuotedIsOneWordInAShell(t *testing.T) {
	for _, shell := range []string{"sh", "zsh", "fish"} {
		path, err := exec.LookPath(shell)
		if err != nil {
			continue
		}
		for _, name := range []string{"P-001 a b", "`echo RAN` $HOME $(echo RAN)", `it's "so"`, `back\slash\\ and an end\`, "*?[a]{b,c}~;&|#!"} {
			if out, err := exec.Command(path, "-c", "printf '<%s>' "+quoted(name)).Output(); err != nil || string(out) != "<"+name+">" {
				t.Errorf("%s has %q for %q, %v", shell, out, name, err)
			}
		}
	}
}

// Whatever a folder in the workspace is called, no command says anything that a terminal obeys: not in
// what it prints, not in its errors and not in what Tab offers.
func TestCommandsSayPlainText(t *testing.T) {
	w := newWorld(t)
	const odd = "\x1b]0;t\a\u009b31m\u202e"
	w.filed("work", "wo"+odd+"rk/P-003 ark"+odd, "home/P-003 b")
	for _, args := range [][]string{
		{"open", "3"}, {"open", "a"}, {"categories"}, {"move", "3", "none"}, {"new", "--category", "none", "x"},
		{"record", "a", "--session", "none"}, {"__complete", "open", ""}, {"__complete", "list", ""},
	} {
		said, _ := projCmd(t, args...).CombinedOutput()
		if strings.ContainsAny(string(said), "\x1b\a\u009b\u202e") || !strings.Contains(string(said), "rk") {
			t.Errorf("%q says %q", args, said)
		}
	}
	if out, err := projCmd(t, "categories").Output(); err != nil || strings.Count(string(out), "\n") != 3+1 {
		t.Errorf("the lines of a table: %q, %v", out, err)
	}
}
