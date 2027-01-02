package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// A session that is open can have made the old folder again. The refusal says nothing of the session,
// whose folder stays what it is.
func TestARefusedUnarchiveSaysNothingOfTheSession(t *testing.T) {
	w := newWorld(t)
	t.Setenv("REX_BLOCK", "here")
	root := w.filed("work", "work/P-002 old")
	was := filepath.Join(root, "work", "x_Archived", "P-002 old")
	w.write(filepath.Join(was, "README.md"), "---\nclaude_session: "+old+"\n---\n")
	w.write(filepath.Join(w.fake, "panes", old), "")
	out, notes, err := ran(unarchiveCmd(), was)
	if err == nil || !strings.Contains(err.Error(), "another work/P-002 old is in ") || out != "" || notes != "" || !isFolder(was) {
		t.Errorf("%q, %q, %v", out, notes, err)
	}
}

func TestArchiveCommands(t *testing.T) {
	w := newWorld(t)
	root := w.filed("work", "work/P-001 api", "work/x_Archived/P-002 old api", "home/x_Archived/P-003 shed", "x_Archived/P-009 loose")
	const text = "---\nstatus: waiting\n---\n# Old\n"
	w.write(filepath.Join(root, "work", "x_Archived", "P-002 old api", "README.md"), text)
	for name, test := range map[string]struct {
		cmd  *cobra.Command
		want string
	}{
		"archive":   {archiveCmd(), "P-001 x,P-001 api"},
		"unarchive": {unarchiveCmd(), "P-009 loose,P-003 shed,P-002 old api"},
	} {
		if got, _ := test.cmd.ValidArgsFunction(test.cmd, nil, ""); strings.Join(got, ",") != test.want {
			t.Errorf("%s offers %q, want %q", name, got, test.want)
		}
		for want, args := range map[string][]string{
			"no project matches": {"77"},
			name + " PROJECT":    nil,
			"is empty":           {"", "--all"},
		} {
			if out, _, err := ran(test.cmd, args...); err == nil || out != "" || !strings.Contains(err.Error(), want) {
				t.Errorf("%s %q: %q, %v; want an error with %q", name, args, out, err, want)
			}
		}
	}
	for at, arg := range map[string]string{
		"work/P-002 old api": "2",
		"home/P-003 shed":    "home/3",
		"P-009 loose":        filepath.Join(root, "x_Archived", "P-009 loose"),
	} {
		dir, in := filepath.Join(root, at), filepath.Join(filepath.Dir(filepath.Join(root, at)), "x_Archived", filepath.Base(at))
		if out, notes, err := ran(unarchiveCmd(), arg); err != nil || out != at+" is unarchived now, in "+dir+"\n" || notes != "" || !isFolder(dir) {
			t.Errorf("unarchive %q: %q, %q, %v", arg, out, notes, err)
		}
		if out, notes, err := ran(archiveCmd(), strings.Fields(at)[0]); err != nil || out != at+" is archived now, in "+in+"\n" || notes != "" || !isFolder(in) {
			t.Errorf("archive %q: %q, %q, %v", at, out, notes, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(root, "work", "x_Archived", "P-002 old api", "README.md")); err != nil || string(got) != text {
		t.Errorf("its README.md is %q, %v", got, err)
	}
}

// What is there already is left as it is, which is no error, and a project that is not goes first.
func TestArchiveOfWhatIsArchivedAlready(t *testing.T) {
	w := newWorld(t)
	root := w.filed("home", "work/x_Archived/P-021 nvim", "home/P-021 nvim keys", "home/x_Archived/P-004 shed", "work/x_Archived/P-004 kiln")
	for _, step := range []struct {
		cmd        *cobra.Command
		args       []string
		out, notes string
	}{
		{archiveCmd(), []string{"work/21"}, "work/P-021 nvim is archived already\n", ""},
		{archiveCmd(), []string{"4"}, "home/P-004 shed is archived already\nwork/P-004 kiln is archived already\n", ""},
		{archiveCmd(), []string{"--all", "4"}, "home/P-004 shed is archived already\nwork/P-004 kiln is archived already\n", ""},
		{archiveCmd(), []string{"21"}, "home/P-021 nvim keys is archived now, in " + filepath.Join(root, "home", "x_Archived", "P-021 nvim keys") + "\n", "note: work/P-021 nvim is archived already\n"},
		{unarchiveCmd(), []string{"home/21"}, "home/P-021 nvim keys is unarchived now, in " + filepath.Join(root, "home", "P-021 nvim keys") + "\n", ""},
		{unarchiveCmd(), []string{"home/21"}, "home/P-021 nvim keys is not archived\n", ""},
		{unarchiveCmd(), []string{"21"}, "work/P-021 nvim is unarchived now, in " + filepath.Join(root, "work", "P-021 nvim") + "\n", "note: home/P-021 nvim keys is not archived\n"},
	} {
		if out, notes, err := ran(step.cmd, step.args...); err != nil || out != step.out || notes != step.notes {
			t.Errorf("%s %q: %v\n%q, %q; want\n%q, %q", step.cmd.Name(), step.args, err, out, notes, step.out, step.notes)
		}
	}
	// While a category is away, one that is archived already can be another than the one that is meant.
	linkAway(t, filepath.Join(root, "garden"))
	if out, _, err := ran(archiveCmd(), "4", "shed"); err == nil || out != "" || !strings.Contains(err.Error(), `in "garden", and that category cannot be read`) {
		t.Errorf("with a category away: %q, %v", out, err)
	}
}

// With --all every project that matches is taken in turn. One that fails is named, and the others go on.
func TestAllOfThem(t *testing.T) {
	w := newWorld(t)
	root := w.filed("home", "home/P-001 kiln a", "home/P-002 kiln b", "work/P-003 kiln c", "work/x_Archived/P-004 kiln d", "work/P-005 shed")
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "home", "P-003 kiln link")); err != nil {
		t.Fatal(err)
	}
	if out, notes, err := ran(archiveCmd(), "kiln"); err == nil || out != "" || !strings.Contains(notes, "4 projects match") || !strings.HasSuffix(err.Error(), ", or --all for each of them") {
		t.Errorf("without it: %q, %q, %v", out, notes, err)
	}
	at := func(name string) string { return filepath.Join(root, name) + "\n" }
	out, notes, err := ran(archiveCmd(), "--all", "kiln")
	want := "home/P-001 kiln a is archived now, in " + at("home/x_Archived/P-001 kiln a") +
		"home/P-002 kiln b is archived now, in " + at("home/x_Archived/P-002 kiln b") +
		"work/P-003 kiln c is archived now, in " + at("work/x_Archived/P-003 kiln c")
	if err == nil || err.Error() != "home/P-003 kiln link is a link; move it by hand" || out != want || notes != "note: work/P-004 kiln d is archived already\n" {
		t.Errorf("archive: %v\n%s\n%s", err, out, notes)
	}
	out, notes, err = ran(moveCmd(), "--all", "kiln", "work")
	want = "home/P-001 kiln a is now work/P-006 kiln a, in " + at("work/x_Archived/P-006 kiln a") +
		"home/P-002 kiln b is now work/P-007 kiln b, in " + at("work/x_Archived/P-007 kiln b")
	if out != want && !strings.HasPrefix(out, "home/P-003 kiln link is now work/P-006") || !strings.Contains(notes, "note: work/P-003 kiln c is in work already\nnote: work/P-004 kiln d is in work already\n") {
		t.Errorf("move: %v\n%s\n%s", err, out, notes)
	}
	if out, _, err := ran(unarchiveCmd(), "--all", "work/"); err != nil || strings.Count(out, " is unarchived now, in ") != 4 {
		t.Errorf("unarchive: %v\n%s", err, out)
	}
	for name, cmd := range map[string]*cobra.Command{"archive": archiveCmd(), "unarchive": unarchiveCmd()} {
		if out, _, err := ran(cmd, "--all", "nothing"); err == nil || out != "" || !strings.Contains(err.Error(), "no project matches") {
			t.Errorf("%s without a match: %q, %v", name, out, err)
		}
	}
	// What a category that is away holds was not taken, which is an error at the end.
	linkAway(t, filepath.Join(root, "garden"))
	if out, _, err := ran(archiveCmd(), "--all", "shed"); err == nil || !strings.HasPrefix(out, "work/P-005 shed is archived now") || !strings.Contains(err.Error(), "garden is a link to ") {
		t.Errorf("with a category away: %q, %v", out, err)
	}
}
