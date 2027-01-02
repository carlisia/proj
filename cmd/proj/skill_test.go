package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/skills"
)

// skill runs "proj skill" with these arguments and returns what it printed.
func skill(args ...string) (string, error) {
	var out strings.Builder
	cmd := skillCmd()
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetOut(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

// skillPlace gives Claude Code an empty config folder and returns where the skill goes in it.
func skillPlace(t *testing.T) (dir, file string) {
	t.Helper()
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	dir = filepath.Join(config, "skills", "rex-proj-checkpoint")
	return dir, filepath.Join(dir, "SKILL.md")
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tree returns every path below a folder with its kind, its time and its text or its target.
func tree(t *testing.T, root string) string {
	t.Helper()
	var all strings.Builder
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		text := ""
		if info.Mode()&fs.ModeSymlink != 0 {
			text, err = os.Readlink(path)
		} else if info.Mode().IsRegular() {
			var data []byte
			data, err = os.ReadFile(path)
			text = string(data)
		}
		all.WriteString(strings.Join([]string{path, info.Mode().String(), info.ModTime().String(), text, ""}, "\n"))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all.String()
}

func wantState(t *testing.T, state string) {
	t.Helper()
	if out, err := skill("status"); err != nil || !strings.HasPrefix(out, state+" ") {
		t.Errorf("status: %q, %v; want %s", out, err, state)
	}
}

func TestSkillShowPrintsTheFileOfTheRepository(t *testing.T) {
	want, err := os.ReadFile("../../skills/rex-proj-checkpoint/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := skill("show"); err != nil || got != string(want) {
		t.Errorf("show differs from skills/rex-proj-checkpoint/SKILL.md: %v\n%s", err, got)
	}
}

// What setup installs is the skill and one line more, under a frontmatter that is as it was.
func TestSkillCopyIsTheSkillWithItsMark(t *testing.T) {
	want, err := skill("show")
	if err != nil {
		t.Fatal(err)
	}
	front, rest, found := strings.Cut(skillCopy(), skillMark)
	_, guide, ended := strings.Cut(rest, " -->\n")
	if !found || !ended || front+guide != want {
		t.Errorf("without its mark, the copy is not the skill:\n%s", skillCopy())
	}
	if !strings.HasPrefix(front, "---\nname: rex-proj-checkpoint\n") || !strings.HasSuffix(front, "\n---\n") || strings.Count(front, "---\n") != 2 {
		t.Errorf("the mark is not right under the frontmatter:\n%s", front)
	}
}

func TestSkillSetupAndUninstall(t *testing.T) {
	dir, file := skillPlace(t)
	other := filepath.Join(filepath.Dir(dir), "other", "SKILL.md")
	put(t, other, "other")
	wantState(t, "missing")
	if out, err := skill("setup", "--dry-run"); err != nil || out != "would install: "+dir+"\n" {
		t.Errorf("setup --dry-run: %q, %v", out, err)
	}
	wantState(t, "missing")
	if out, err := skill("uninstall"); err != nil || out != "not installed: "+dir+"\n" {
		t.Errorf("uninstall with nothing there: %q, %v", out, err)
	}

	if out, err := skill("setup"); err != nil || out != "installed: "+dir+"\n" {
		t.Errorf("setup: %q, %v", out, err)
	}
	wantState(t, "current")
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("the folder of the skill has %v, %v; want SKILL.md alone", entries, err)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("the skill is %v, %v", info, err)
	}
	was := tree(t, dir)
	for _, args := range [][]string{{"setup"}, {"setup", "--force"}, {"uninstall", "--dry-run"}} {
		if out, err := skill(args...); err != nil || tree(t, dir) != was {
			t.Errorf("%v changed a current skill: %q, %v", args, out, err)
		}
	}

	if out, err := skill("uninstall"); err != nil || out != "uninstalled: "+dir+"\n" {
		t.Errorf("uninstall: %q, %v", out, err)
	}
	wantState(t, "missing")
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Errorf("the empty folder is still there: %v", err)
	}
	if text, err := os.ReadFile(other); err != nil || string(text) != "other" {
		t.Errorf("another skill is %q, %v", text, err)
	}
}

func TestSkillSetupUpdatesAnOutdatedCopy(t *testing.T) {
	_, file := skillPlace(t)
	for name, text := range map[string]string{
		"of another rex-proj": "---\nname: rex-proj-checkpoint\n---\n" + skillMark + " in other words. -->\nold guide\n",
		"edited since":        skillCopy() + "mine\n",
	} {
		put(t, file, text)
		wantState(t, "outdated")
		if out, err := skill("setup", "--dry-run"); err != nil || !strings.HasPrefix(out, "would update: ") {
			t.Errorf("%s: setup --dry-run: %q, %v", name, out, err)
		}
		wantState(t, "outdated")
		if out, err := skill("setup"); err != nil || !strings.Contains(out, "updated: ") {
			t.Errorf("%s: setup: %q, %v", name, out, err)
		}
		wantState(t, "current")
	}
}

// A text that was changed by hand is kept beside the new one, and once however often setup runs.
func TestSkillSetupKeepsWhatWasChanged(t *testing.T) {
	dir, file := skillPlace(t)
	mine := skillCopy() + "mine\n"
	put(t, file, mine)
	was := tree(t, dir)
	if out, err := skill("setup", "--dry-run"); err != nil || tree(t, dir) != was {
		t.Errorf("--dry-run: %q, %v", out, err)
	}
	for range 2 {
		put(t, file, mine)
		out, err := skill("setup")
		kept, _ := filepath.Glob(filepath.Join(dir, keptName+"*.md"))
		if err != nil || len(kept) != 1 || textOf(t, kept[0]) != mine || !strings.Contains(out, "it is kept in "+kept[0]+"\nupdated: "+dir) {
			t.Fatalf("%q, %v; kept %q", out, err, kept)
		}
		wantState(t, "current")
	}
	// One that cannot be kept is not replaced.
	kept, _ := filepath.Glob(filepath.Join(dir, keptName+"*.md"))
	put(t, file, mine+"more\n")
	flush = func(*os.File) error { return syscall.ENOSPC }
	t.Cleanup(func() { flush = project.Flush })
	if out, err := skill("setup"); !errors.Is(err, syscall.ENOSPC) || textOf(t, file) != mine+"more\n" {
		t.Errorf("on a full disk: %q, %v", out, err)
	}
	if now, _ := filepath.Glob(filepath.Join(dir, keptName+"*.md")); len(now) != len(kept) {
		t.Errorf("half a copy stays: %q", now)
	}
}

func TestSkillLeavesAForeignFile(t *testing.T) {
	dir, file := skillPlace(t)
	// The file as it is in the repository has no mark: someone put it there by hand.
	unmarked, err := skill("show")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"---\nname: rex-proj-checkpoint\n---\nmine\n", unmarked} {
		put(t, file, text)
		wantState(t, "foreign")
		was := tree(t, dir)
		if out, err := skill("setup"); err == nil || !strings.Contains(err.Error(), "--force") {
			t.Errorf("setup over a foreign skill: %q, %v", out, err)
		}
		if out, err := skill("setup", "--force", "--dry-run"); err != nil || !strings.HasPrefix(out, "would replace: ") {
			t.Errorf("setup --force --dry-run: %q, %v", out, err)
		}
		if out, err := skill("uninstall"); err != nil || !strings.HasPrefix(out, "left alone") {
			t.Errorf("uninstall of a foreign skill: %q, %v", out, err)
		}
		if tree(t, dir) != was {
			t.Errorf("a foreign skill was changed")
		}
		// The text that was there is someone's, and stays beside the new one.
		out, err := skill("setup", "--force")
		said, rest, _ := strings.Cut(out, "\n")
		kept, named := strings.CutPrefix(said, "the skill that was there is kept in ")
		if err != nil || !named || filepath.Dir(kept) != dir || !strings.HasPrefix(rest, "replaced: ") {
			t.Fatalf("setup --force: %q, %v", out, err)
		}
		if had, err := os.ReadFile(kept); err != nil || string(had) != text {
			t.Errorf("the kept file has %q, %v; want %q", had, err, text)
		}
		wantState(t, "current")
	}
}

func TestSkillUninstallKeepsAFolderWithOtherFiles(t *testing.T) {
	dir, file := skillPlace(t)
	notes := filepath.Join(dir, "notes.md")
	put(t, notes, "mine")
	wantState(t, "missing")
	if _, err := skill("setup"); err != nil {
		t.Fatal(err)
	}
	if out, err := skill("uninstall"); err != nil || !strings.Contains(out, "other files") {
		t.Errorf("uninstall: %q, %v", out, err)
	}
	if _, err := os.Lstat(file); !os.IsNotExist(err) {
		t.Errorf("the skill is still there: %v", err)
	}
	if text, err := os.ReadFile(notes); err != nil || string(text) != "mine" {
		t.Errorf("the other file is %q, %v", text, err)
	}
}

// Nothing goes through a link, whatever it leads to: not even to a copy that rex-proj installed.
func TestSkillNeverGoesThroughALink(t *testing.T) {
	for name, text := range map[string]string{
		"a foreign skill":  "---\nname: rex-proj-checkpoint\n---\nmine\n",
		"a current copy":   skillCopy(),
		"an outdated copy": skillCopy() + "mine\n",
		"nothing":          "",
	} {
		for _, at := range []string{"folder", "file"} {
			t.Run(at+" to "+name, func(t *testing.T) {
				dir, file := skillPlace(t)
				away := filepath.Join(t.TempDir(), "proj")
				link, target := dir, away
				if at == "file" {
					link, target = file, filepath.Join(away, "SKILL.md")
				}
				if text != "" {
					put(t, filepath.Join(away, "SKILL.md"), text)
				}
				if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, link); err != nil {
					t.Fatal(err)
				}
				config, behind := os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Dir(away)
				was, wasBehind := tree(t, config), tree(t, behind)

				wantState(t, "foreign")
				if out, err := skill("status"); err != nil || !strings.Contains(out, link+" is a link to "+target) {
					t.Errorf("status does not say where the link leads: %q, %v", out, err)
				}
				for _, args := range [][]string{{"setup"}, {"setup", "--force"}, {"setup", "--force", "--dry-run"}} {
					if out, err := skill(args...); err == nil || !strings.Contains(err.Error(), "remove it by hand first") || !strings.Contains(err.Error(), target) {
						t.Errorf("%v: %q, %v", args, out, err)
					}
				}
				for _, args := range [][]string{{"uninstall"}, {"uninstall", "--dry-run"}} {
					if out, err := skill(args...); err != nil || !strings.HasPrefix(out, "left alone") || !strings.Contains(out, target) {
						t.Errorf("%v: %q, %v", args, out, err)
					}
				}
				if tree(t, config) != was {
					t.Error("the link was changed")
				}
				if tree(t, behind) != wasBehind {
					t.Error("what is behind the link was changed")
				}
			})
		}
	}
}

// --force replaces a plain file, and nothing else that is in the way.
func TestSkillSetupReplacesNoFolder(t *testing.T) {
	for _, test := range []struct{ in, why string }{
		{"", "rex-proj-checkpoint is not a folder"},   // a file where the folder goes
		{"SKILL.md/inside", "SKILL.md is not a file"}, // a folder where the file goes
	} {
		dir, _ := skillPlace(t)
		put(t, filepath.Join(dir, test.in), "mine")
		wantState(t, "foreign")
		was := tree(t, dir)
		if out, err := skill("setup", "--force"); err == nil || !strings.Contains(err.Error(), test.why) {
			t.Errorf("setup --force: %q, %v; want %s", out, err, test.why)
		}
		if out, err := skill("uninstall"); err != nil || !strings.HasPrefix(out, "left alone") {
			t.Errorf("uninstall: %q, %v", out, err)
		}
		if tree(t, dir) != was {
			t.Errorf("what was in the way was changed: %s", test.why)
		}
	}
}

func TestSkillThatCannotBeRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	_, file := skillPlace(t)
	put(t, file, skillCopy())
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	wantState(t, "unreadable")
	for _, args := range [][]string{{"setup", "--force"}, {"uninstall"}} {
		if out, err := skill(args...); err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("%v: %q, %v", args, out, err)
		}
	}
	if info, err := os.Lstat(file); err != nil || info.Mode().Perm() != 0 {
		t.Errorf("the file is %v, %v", info, err)
	}
}

// copyOfAnother is what a rex-proj of another version installs.
func copyOfAnother() string {
	was := skills.Proj
	defer func() { skills.Proj = was }()
	skills.Proj += "older\n"
	return skillCopy()
}

const ownSkill = "---\nname: rex-proj-checkpoint\n---\nmine\n"

// A SKILL.md that the user puts in the place of the skill while setup or uninstall runs is theirs,
// at whichever step it arrives.
func TestSkillKeepsAFileThatArrivesMeanwhile(t *testing.T) {
	outdated := copyOfAnother()
	for _, test := range []struct {
		name, before string
		args         []string
		at           int // the move that the file arrives before
	}{
		{"setup", "", []string{"setup"}, 1},
		{"update, before the old one goes", outdated, []string{"setup"}, 1},
		{"update, before the new one comes", outdated, []string{"setup"}, 2},
		{"setup --force", "---\nname: rex-proj-checkpoint\n---\nfirst\n", []string{"setup", "--force"}, 1},
		{"uninstall", skillCopy(), []string{"uninstall"}, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir, file := skillPlace(t)
			if test.before != "" {
				put(t, file, test.before)
			}
			moves := 0
			beforeSkillMove = func() {
				if moves++; moves == test.at {
					// An editor saves a file by a rename.
					put(t, file+".new", ownSkill)
					if err := os.Rename(file+".new", file); err != nil {
						t.Error(err)
					}
				}
			}
			t.Cleanup(func() { beforeSkillMove = func() {} })
			if out, err := skill(test.args...); err == nil || !strings.Contains(err.Error(), "left as it is") {
				t.Errorf("%v: %q, %v", test.args, out, err)
			}
			if text, err := os.ReadFile(file); err != nil || string(text) != ownSkill {
				t.Errorf("the file of the user is %q, %v", text, err)
			}
			// The text that --force was to replace is kept by then, and stays.
			want := 1
			if slices.Contains(test.args, "--force") {
				want = 2
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != want || want == 2 && !strings.HasPrefix(entries[0].Name(), keptName) {
				t.Errorf("the folder has %v, %v; want SKILL.md, and what --force kept", entries, err)
			}
		})
	}
}

func TestSkillSetupThatMeetsAnotherSaysToRunItAgain(t *testing.T) {
	t.Cleanup(func() { flush, beforeSkillMove = project.Flush, func() {} })
	again := func(name string, err error) {
		t.Helper()
		if err == nil || !strings.HasSuffix(err.Error(), "changed in the meantime and is left as it is; run the command again") {
			t.Errorf("%s: %v", name, err)
		}
	}

	_, file := skillPlace(t)
	put(t, file, skillCopy()+"mine\n")
	beforeSkillMove = func() { _ = os.Rename(file, file+".taken") }
	_, err := skill("setup")
	again("the other one has moved the skill", err)

	s, err := findSkill()
	if err != nil {
		t.Fatal(err)
	}
	flush = func(*os.File) error { return nil } // so that two of them fit in one millisecond
	for n := 0; n < 1000 && err == nil; n++ {
		s.text = strings.Repeat("x", n)
		_, err = s.keep()
	}
	again("both keep a text in the same millisecond", err)

	if err := os.RemoveAll(s.dir); err != nil {
		t.Fatal(err)
	}
	_, err = s.keep()
	again("the folder is gone", err)
}

// An uninstall clears the files, or the empty folder, that a setup or an uninstall left when stopped,
// and leaves a file of the user that has such a name.
func TestSkillUninstallClearsWhatAStoppedRunLeft(t *testing.T) {
	for name, left := range map[string]map[string]string{
		"an empty folder":       {},
		"before the text":       {".setup-1": ""},
		"before the last step":  {".setup-1": skillCopy(), ".setup-old-2": skillCopy() + "older\n"},
		"with a file of theirs": {".setup-1": skillCopy(), ".setup-notes": "mine"},
	} {
		for _, installed := range []bool{false, true} {
			dir, file := skillPlace(t)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for f, text := range left {
				put(t, filepath.Join(dir, f), text)
			}
			if installed {
				put(t, file, skillCopy())
			}
			was := tree(t, dir)
			if out, err := skill("uninstall", "--dry-run"); err != nil || tree(t, dir) != was {
				t.Errorf("%s: uninstall --dry-run changed the folder: %q, %v", name, out, err)
			}
			if out, err := skill("uninstall"); err != nil {
				t.Errorf("%s: uninstall: %q, %v", name, out, err)
			}
			if text, theirs := left[".setup-notes"]; theirs {
				got, err := os.ReadFile(filepath.Join(dir, ".setup-notes"))
				if entries, _ := os.ReadDir(dir); err != nil || string(got) != text || len(entries) != 1 {
					t.Errorf("%s: the folder has %v, and their file %q, %v", name, entries, got, err)
				}
			} else if _, err := os.Lstat(dir); !os.IsNotExist(err) {
				t.Errorf("%s: the folder is still there: %v", name, err)
			}
		}
	}
}

// A power cut can keep the name of a file and lose its text, so the skill is on the disk before
// it takes its place. When the disk fails to take it, what was there stays.
func TestSkillIsOnTheDiskBeforeItTakesItsPlace(t *testing.T) {
	t.Cleanup(func() { flush, beforeSkillMove = project.Flush, func() {} })
	for name, before := range map[string]string{"setup": "", "update": copyOfAnother()} {
		dir, file := skillPlace(t)
		if before != "" {
			put(t, file, before)
		}
		flush = func(*os.File) error { return syscall.EIO }
		if out, err := skill("setup"); !errors.Is(err, syscall.EIO) {
			t.Errorf("%s, with a disk that fails: %q, %v", name, out, err)
		}
		if text, err := os.ReadFile(file); string(text) != before || (err == nil) != (before != "") {
			t.Errorf("%s, with a disk that fails: SKILL.md is %q, %v", name, text, err)
		}

		flushed, moves := "", 0
		flush = func(f *os.File) error {
			text, err := os.ReadFile(f.Name())
			flushed = string(text)
			return errors.Join(err, project.Flush(f))
		}
		beforeSkillMove = func() {
			if moves++; flushed != skillCopy() {
				t.Errorf("%s, move %d: on the disk is %q", name, moves, flushed)
			}
		}
		if out, err := skill("setup"); err != nil || moves == 0 {
			t.Errorf("%s: %q, %v, after %d moves", name, out, err, moves)
		}
		beforeSkillMove = func() {}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
			t.Errorf("%s: the folder has %v, %v; want SKILL.md alone", name, entries, err)
		}
	}
}

// By its checksum, each rex-proj knows a skill that another version installed from one that the
// user changed.
func TestUntouchedKnowsAChangedSkill(t *testing.T) {
	was := skills.Proj
	t.Cleanup(func() { skills.Proj = was })
	skills.Proj += "of another version\n"
	other := skillCopy()
	skills.Proj = was
	if !untouched(skillCopy()) || !untouched(other) {
		t.Error("a skill as it was installed counts as changed")
	}
	for name, text := range map[string]string{
		"a line more":        other + "mine\n",
		"in the frontmatter": strings.Replace(other, "name: rex-proj-checkpoint", "name: rex-proj-checkpoint2", 1),
		"in the mark":        strings.Replace(other, "replaces", "keeps", 1),
		"without a checksum": "---\nname: rex-proj-checkpoint\n---\n" + skillMark + " in other words. -->\nguide\n",
		"without its mark":   was,
		"empty":              "",
	} {
		if untouched(text) {
			t.Errorf("%s: it counts as untouched", name)
		}
	}
}
