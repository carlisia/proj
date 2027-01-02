package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// An empty workspace is no mistake: each command says what is so, and makes nothing.
func TestTheCommandsOnAnEmptyWorkspace(t *testing.T) {
	newWorld(t)
	workspace := t.TempDir()
	t.Setenv("REXPROJ", workspace)
	none := "no projects in " + workspace + `; "proj new TITLE" makes one`
	for name, test := range map[string]struct {
		cmd  *cobra.Command
		args []string
		want string
	}{
		"open":           {openCmd(), nil, none},
		"open 26":        {openCmd(), []string{"26"}, none},
		"record 26":      {recordCmd(), []string{"26", "--session", old}, none},
		"move 26 work":   {moveCmd(), []string{"26", "work"}, "there are no categories; a folder in " + workspace + " makes one, unless its name starts with a dot or an underscore"},
		"new -c work x":  {newCmd(), []string{"-c", "work", "x"}, `there is no category "work", and no other; a folder in ` + workspace + " makes one"},
		"open somewhere": {openCmd(), []string{"nowhere/26"}, `there is no file or folder "nowhere/26", and there are no categories; a folder in ` + workspace + " makes one"},
	} {
		if out, _, err := ran(test.cmd, test.args...); err == nil || out != "" || !strings.Contains(err.Error(), test.want) {
			t.Errorf("proj %s: out = %q, %v; want an error with %q", name, out, err, test.want)
		}
	}
	if offers, _ := completeProject(nil, nil, ""); len(offers) != 0 {
		t.Errorf("the completion offers %q", offers)
	}
	if entries, err := os.ReadDir(workspace); err != nil || len(entries) != 0 {
		t.Errorf("the workspace has %v, %v", entries, err)
	}
}

// A workspace that is not there can be a typing mistake or a disk that is away.
func TestNoCommandMakesTheWorkspace(t *testing.T) {
	newWorld(t)
	missing := filepath.Join(t.TempDir(), "typo")
	t.Setenv("REXPROJ", missing)
	for name, test := range map[string]struct {
		cmd  *cobra.Command
		args []string
	}{
		"board":       {boardCmd(), nil},
		"open":        {openCmd(), nil},
		"new x":       {newCmd(), []string{"x"}},
		"record 1":    {recordCmd(), []string{"1", "--session", old}},
		"categories":  {categoriesCmd(), nil},
		"move 1 a":    {moveCmd(), []string{"1", "a"}},
		"archive 1":   {archiveCmd(), []string{"1"}},
		"unarchive 1": {unarchiveCmd(), []string{"1"}},
	} {
		if _, _, err := ran(test.cmd, test.args...); err == nil || !strings.Contains(err.Error(), "is not there: "+missing+"; make it, or name another") {
			t.Errorf("proj %s: %v", name, err)
		}
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("the workspace was made")
	}
}

// A folder whose name starts with an underscore holds something else, such as attachments.
func TestAnUnderscoreMakesNoCategory(t *testing.T) {
	w := newWorld(t)
	root := w.filed("", "_meta")
	want := "there are no categories; a folder in " + root + " makes one, unless its name starts with a dot or an underscore\n"
	if out, notes, err := ran(categoriesCmd()); err != nil || out != "" || notes != want {
		t.Errorf("categories: out = %q, notes = %q, %v", out, notes, err)
	}
	if out, _, err := ran(newCmd(), "-c", "_meta", "y"); err == nil || out != "" || !strings.Contains(err.Error(), `there is no category "_meta"`) {
		t.Errorf("new in it: out = %q, %v", out, err)
	}
	// So it is not asked which category a project goes into.
	if out, _, err := ran(newCmd(), "y"); err != nil || out != filepath.Join(root, "P-002 y")+"\n" {
		t.Errorf("new: out = %q, %v", out, err)
	}
	if entries, err := os.ReadDir(filepath.Join(root, "_meta")); err != nil || len(entries) != 0 {
		t.Errorf("the folder has %v, %v", entries, err)
	}
}
