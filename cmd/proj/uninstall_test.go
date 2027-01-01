package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/agents/amp"
	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/integrations/agents/codex"
	"github.com/carlisia/rex-proj/internal/integrations/agents/copilot"
	"github.com/carlisia/rex-proj/internal/integrations/agents/grok"
	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/worker"
)

// installed is a computer with rex-proj on it.
type installed struct {
	t                                 *testing.T
	home, workspace                   string
	program, skillDir, cache, session string
}

// uninstallWorld has a rex-proj with its skill, a file of every kind that rex-proj keeps,
// a workspace and the transcript of a session. No board is open, and nobody is there to ask.
func uninstallWorld(t *testing.T) *installed {
	t.Helper()
	store := workersOf(t, "")
	home, err := filepath.EvalSymlinks(os.Getenv("HOME"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", filepath.Join(home, "bin"))
	config := filepath.Join(home, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	userCache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	w := &installed{
		t: t, home: home, workspace: filepath.Join(home, "work"), program: filepath.Join(home, "bin", "proj"),
		skillDir: filepath.Join(config, "skills", "proj"), cache: filepath.Join(userCache, "proj"),
		session: filepath.Join(config, "projects", "-w", old+".jsonl"),
	}
	t.Setenv("REXPROJ", w.workspace)
	put(t, filepath.Join(w.workspace, "P-001 x", "README.md"), "---\nstatus: active\n---\n# X\n")
	put(t, filepath.Join(w.workspace, "home", "P-001 y", "seen.json"), "{}")
	put(t, w.session, "{}\n")
	put(t, filepath.Join(userCache, "other", "seen.json"), "{}")
	put(t, w.program, "program")
	if _, err := skill("setup"); err != nil {
		t.Fatal(err)
	}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(lock.Claim("open x", time.Minute))
	notices{"n": {At: time.Now()}}.keep()
	bin := t.TempDir() // without the command of a provider in it, so each keeps why it has no limits
	t.Setenv("PATH", bin)
	for _, refresh := range []func(context.Context) error{
		claude.RefreshLimits, codex.RefreshLimits, amp.RefreshLimits, copilot.RefreshLimits, grok.RefreshLimits,
	} {
		_ = refresh(t.Context())
	}
	t.Setenv("PATH", filepath.Dir(w.program))
	must(store.Put(worker.Worker{ID: "over", Until: time.Now().Add(-time.Hour)}))
	for _, name := range []string{
		"seen.json", "seen.json.tmp", "notices.json.tmp", "claude.json", "claude.json.tmp", "codex.json", "amp.json", "copilot.json", "copilot.json.tmp", "grok.json",
		"claude-0123456789abcdef.json", "claude-fedcba9876543210.json.tmp",
		"provider", "category", "view", "from", ".provider-123", ".category-4567", ".view-89", "workers/.put-89", "tasks/" + strings.Repeat("0a", 16) + ".json",
	} {
		if _, err := os.Stat(filepath.Join(w.cache, name)); err != nil {
			put(t, filepath.Join(w.cache, name), "x")
		}
	}

	wasExecutable, wasVersion, wasBoards, wasTerminal := executable, version, boards, onTerminal
	t.Cleanup(func() { executable, version, boards, onTerminal = wasExecutable, wasVersion, wasBoards, wasTerminal })
	executable = func() (string, error) { return w.program, nil }
	version = func() string { return "v0.3.0" }
	boards = func() ([]int, error) { return nil, nil }
	onTerminal = func() bool { return false }
	return w
}

// run runs "proj uninstall" with these arguments, and someone who types this answer.
func (w *installed) run(answer string, args ...string) (string, error) {
	var out strings.Builder
	cmd := uninstallCmd()
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetIn(strings.NewReader(answer))
	cmd.SetOut(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func onDisk(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

// left returns which of the three things that uninstall removes are there.
func (w *installed) left() (all []string) {
	for name, path := range map[string]string{"skill": w.skillDir, "cache": w.cache, "program": w.program} {
		if onDisk(w.t, path) {
			all = append(all, name)
		}
	}
	slices.Sort(all)
	return all
}

func (w *installed) wantLeft(want ...string) {
	w.t.Helper()
	if got := w.left(); !slices.Equal(got, want) {
		w.t.Errorf("left are %v, want %v", got, want)
	}
}

// The workspace, the sessions and the files of others are byte for byte what they were.
func TestUninstallRemovesWhatProjPutThereAndNothingElse(t *testing.T) {
	w := uninstallWorld(t)
	put(t, filepath.Join(w.home, ".zshrc"), "export REXPROJ=x\n")
	others := []string{w.workspace, filepath.Dir(w.session), filepath.Join(filepath.Dir(w.cache), "other"), filepath.Join(w.home, ".zshrc")}
	var was []string
	for _, path := range others {
		was = append(was, tree(t, path))
	}
	out, err := w.run("", "--yes")
	if err != nil {
		t.Fatalf("%q, %v", out, err)
	}
	w.wantLeft()
	for i, path := range others {
		if tree(t, path) != was[i] {
			t.Errorf("%s was changed", path)
		}
	}
	for _, says := range []string{
		w.skillDir + ", the /proj skill\n", w.cache + ", where rex-proj keeps", w.program + ", the program, v0.3.0\n", "your projects",
		"removed: " + w.program, "startup file", "\n    set -eU REXPROJ PROJ_NOTIFY\n", filepath.Dir(w.program) + " in PATH", "fish_user_paths", "completion", "init.lua", "another config directory",
	} {
		if !strings.Contains(out, says) {
			t.Errorf("it does not say %q:\n%s", says, out)
		}
	}
	if strings.Index(out, "removed: "+w.program) < strings.Index(out, "uninstalled: "+w.skillDir) {
		t.Error("the program did not go last")
	}
}

func TestUninstallAsksFirst(t *testing.T) {
	w := uninstallWorld(t)
	was := tree(t, w.home)
	same := func(what string) {
		t.Helper()
		if tree(t, w.home) != was {
			t.Errorf("%s: something was changed", what)
		}
	}
	list, err := w.run("", "--dry-run", "--yes")
	if err != nil || !strings.HasSuffix(list, "\nnothing was uninstalled\n") {
		t.Errorf("--dry-run: %q, %v", list, err)
	}
	same("--dry-run")
	list = strings.TrimSuffix(list, "\nnothing was uninstalled\n")

	out, err := w.run("yes\n")
	if err == nil || !strings.Contains(err.Error(), "no terminal to ask on") || !strings.Contains(err.Error(), "--yes") || out != list {
		t.Errorf("without a terminal: %q, %v", out, err)
	}
	same("without a terminal")

	onTerminal = func() bool { return true }
	for _, answer := range []string{"", "\n", "n\n", "no\n", "yep\n"} {
		if out, err := w.run(answer); err != nil || !strings.HasPrefix(out, list) || !strings.HasSuffix(out, "nothing was uninstalled\n") {
			t.Errorf("the answer %q: %q, %v", answer, out, err)
		}
		same("the answer " + answer)
	}
	if out, err := w.run("Yes\n"); err != nil {
		t.Errorf("the answer yes: %q, %v", out, err)
	}
	w.wantLeft()
}

// A board writes its files again, so none may be open: not before, and not while it goes.
func TestUninstallWaitsForTheBoards(t *testing.T) {
	w := uninstallWorld(t)
	was := tree(t, w.home)
	onTerminal = func() bool { return true }
	for opens := range 2 {
		asked := 0
		boards = func() ([]int, error) {
			if asked++; asked > opens {
				return []int{12, 34}, nil
			}
			return nil, nil
		}
		out, err := w.run("y\n")
		if err == nil || !strings.Contains(err.Error(), "nothing was uninstalled: a board is open") || !strings.Contains(err.Error(), "kill 12 34") {
			t.Errorf("a board that opens after %d looks: %q, %v", opens, out, err)
		}
		if tree(t, w.home) != was {
			t.Error("something was changed")
		}
	}
	if out, err := w.run("", "--yes"); err == nil || !strings.Contains(err.Error(), "nothing was uninstalled: a board is open") || tree(t, w.home) != was {
		t.Errorf("--yes: %q, %v", out, err)
	}
	if out, err := w.run("", "--dry-run"); err != nil || !strings.Contains(out, "a board is open") {
		t.Errorf("--dry-run: %q, %v", out, err)
	}
	boards = func() ([]int, error) { return nil, errors.New("no list") }
	if out, err := w.run("", "--yes"); err == nil || !strings.Contains(err.Error(), "cannot tell whether a board is open") {
		t.Errorf("without a list of processes: %q, %v", out, err)
	}

	looks := 0
	boards = func() ([]int, error) {
		if looks++; looks == 2 {
			return []int{12}, nil
		}
		return nil, nil
	}
	if out, err := w.run("", "--yes"); err == nil || !strings.Contains(err.Error(), "run proj uninstall again") {
		t.Errorf("a board that opens meanwhile: %q, %v", out, err)
	}
	w.wantLeft("program")
}

func TestOpenBoardsFindsTheProcess(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	start := func(name string, args ...string) int {
		file := filepath.Join(folder, name)
		if !onDisk(t, file) {
			if err := os.Symlink(self, file); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command(file, args...)
		cmd.Env = append(os.Environ(), asSleeper+"=1")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
		return cmd.Process.Pid
	}
	open := []int{start("proj", "board"), start("proj", "board", "--once", "--floating")}
	closed := []int{start("proj", "open", "board"), start("proj"), start("proj", "board", "--help"), start("other", "board")}
	found, err := openBoards()
	if err != nil {
		t.Fatal(err)
	}
	for _, pid := range open {
		if !slices.Contains(found, pid) {
			t.Errorf("the board %d is not in %v", pid, found)
		}
	}
	for _, pid := range closed {
		if slices.Contains(found, pid) {
			t.Errorf("%d is no board, and is in %v", pid, found)
		}
	}
}

// A worker is a process of its own, which goes on. The list says that it loses its record.
func TestUninstallNamesTheWorkersThatRun(t *testing.T) {
	runs := sleeper(t)
	w := uninstallWorld(t)
	store, err := worker.Open()
	if err != nil {
		t.Fatal(err)
	}
	bound, err := worker.Worker{ID: "fm/api", Title: "api tests", State: worker.Working, Since: time.Now()}.Bound(runs.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Put(bound); err != nil {
		t.Fatal(err)
	}
	out, err := w.run("", "--yes")
	if err != nil || !strings.Contains(out, "These workers still run") || !strings.Contains(out, "fm/api  api tests\n") || strings.Contains(out, "over") {
		t.Errorf("%q, %v", out, err)
	}
	w.wantLeft()
	if err := runs.Process.Signal(syscall.Signal(0)); err != nil {
		t.Errorf("the worker was ended: %v", err)
	}
}

// The list of the workers that run says when it can lack some.
func TestUninstallSaysThatAWorkerCannotBeRead(t *testing.T) {
	w := uninstallWorld(t)
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(cache, "proj", "workers", strings.Repeat("a", 32)+".json")
	put(t, record, "{}")
	if err := os.Chmod(record, 0); err != nil {
		t.Fatal(err)
	}
	if out, err := w.run("", "--dry-run"); err != nil || !strings.Contains(out, "more workers can still run") {
		t.Errorf("%q, %v", out, err)
	}
}

func TestUninstallLeavesWhatProjDidNotMake(t *testing.T) {
	w := uninstallWorld(t)
	file := filepath.Join(w.skillDir, "SKILL.md")
	put(t, file, ownSkill)
	mine := []string{filepath.Join(w.cache, "mine.json"), filepath.Join(w.cache, "workers", "mine"), filepath.Join(w.cache, "category.d", "x")}
	mine = append(mine, filepath.Join(w.cache, "claude-work.json"), filepath.Join(w.cache, "claude-0123456789abcde.json"))
	for _, path := range mine {
		put(t, path, "mine")
	}
	link := filepath.Join(w.home, "link")
	if err := os.Symlink(w.program, link); err != nil {
		t.Fatal(err)
	}
	executable = func() (string, error) { return link, nil }
	another := filepath.Join(w.home, "another", "proj")
	put(t, another, "another")
	t.Setenv("PATH", filepath.Dir(w.program)+":"+filepath.Dir(another)+":"+filepath.Dir(another))

	out, err := w.run("", "--yes")
	if err != nil {
		t.Fatalf("%q, %v", out, err)
	}
	w.wantLeft("cache", "skill")
	for _, path := range mine {
		if textOf(t, path) != "mine" {
			t.Errorf("%s was changed", path)
		}
	}
	if textOf(t, another) != "another" {
		t.Errorf("%s was changed", another)
	}
	for _, says := range []string{
		"a skill that rex-proj did not install: " + w.skillDir, mine[0] + ", which rex-proj did not make", mine[1] + ", which rex-proj did not make",
		filepath.Dir(mine[2]) + ", which rex-proj did not make", link + ", a link to the program", another + ", another command of that name",
	} {
		if strings.Count(out, says) != 1 {
			t.Errorf("it does not say %q once:\n%s", says, out)
		}
	}
	if textOf(t, file) != ownSkill || !onDisk(t, link) {
		t.Error("the skill or the link was changed")
	}
	k, err := findKept()
	if err != nil || len(k.files) > 0 {
		t.Errorf("files of rex-proj are left: %v, %v", k.files, err)
	}
}

// What is among the projects stays, though rex-proj made it or was built there.
func TestUninstallRemovesNothingAmongTheProjects(t *testing.T) {
	w := uninstallWorld(t)
	built := filepath.Join(w.workspace, "P-001 x", "rex-proj", "proj")
	put(t, built, "program")
	executable = func() (string, error) { return built, nil }
	config := filepath.Join(w.workspace, "P-001 x", "claude")
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	if _, err := skill("setup"); err != nil {
		t.Fatal(err)
	}
	was := tree(t, w.workspace)
	out, err := w.run("", "--yes")
	if err != nil || strings.Count(out, "among your projects") != 2 {
		t.Errorf("%q, %v", out, err)
	}
	if tree(t, w.workspace) != was {
		t.Error("the workspace was changed")
	}
	w.wantLeft("program", "skill")
	if out, err := w.run("", "--yes"); err != nil || !strings.Contains(out, "there is nothing to uninstall") {
		t.Errorf("again: %q, %v", out, err)
	}
}

func TestUninstallSaysThatChangesOfTheSkillGo(t *testing.T) {
	w := uninstallWorld(t)
	put(t, filepath.Join(w.skillDir, "SKILL.md"), skillCopy()+"mine\n")
	kept := filepath.Join(w.skillDir, "SKILL.kept-1.md")
	put(t, kept, "older")
	out, err := w.run("", "--yes")
	if err != nil || !strings.Contains(out, "with any changes that you made to it") || !strings.Contains(out, kept+", in the folder of the skill") {
		t.Errorf("%q, %v", out, err)
	}
	if textOf(t, kept) != "older" || onDisk(t, filepath.Join(w.skillDir, "SKILL.md")) {
		t.Error("the skill is there, or the file beside it was changed")
	}
}

func TestUninstallLeavesTheProgramOfAPackageManager(t *testing.T) {
	w := uninstallWorld(t)
	brewed := filepath.Join(w.home, "Cellar", "proj", "bin", "proj")
	put(t, brewed, "program")
	executable = func() (string, error) { return brewed, nil }
	out, err := w.run("", "--yes")
	if err != nil || !strings.Contains(out, "it belongs to Homebrew") || !onDisk(t, brewed) || onDisk(t, w.cache) {
		t.Errorf("%q, %v", out, err)
	}
}

// A run that cannot finish keeps the program, which the next run finishes with.
func TestUninstallIsFinishedByAnotherRun(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root removes everything")
	}
	w := uninstallWorld(t)
	put(t, filepath.Join(filepath.Dir(w.program), newName+"1"), "half")
	workers := filepath.Join(w.cache, "workers")
	if err := os.Chmod(workers, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(workers, 0o700) })
	out, err := w.run("", "--yes")
	if err == nil || !strings.Contains(err.Error(), "permission denied") || !strings.Contains(err.Error(), w.program+" is still there") {
		t.Errorf("%q, %v", out, err)
	}
	w.wantLeft("cache", "program")
	if err := os.Chmod(workers, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := w.run("", "--yes"); err != nil {
		t.Errorf("again: %q, %v", out, err)
	}
	w.wantLeft()
	if entries, err := os.ReadDir(filepath.Dir(w.program)); err != nil || len(entries) > 0 {
		t.Errorf("beside the program is %v, %v", entries, err)
	}
}

// The folder can be a link that the user made, to a disk with more room.
func TestUninstallKeepsALinkInThePlaceOfItsFolder(t *testing.T) {
	w := uninstallWorld(t)
	away := filepath.Join(w.home, "away")
	if err := errors.Join(os.Rename(w.cache, away), os.Symlink(away, w.cache)); err != nil {
		t.Fatal(err)
	}
	if out, err := w.run("", "--yes"); err != nil {
		t.Errorf("%q, %v", out, err)
	}
	if entries, err := os.ReadDir(w.cache); err != nil || len(entries) > 0 {
		t.Errorf("behind the link is %v, %v", entries, err)
	}
}

// The list says that such a skill stays, and the user says yes to that.
func TestUninstallLeavesASkillThatItCannotRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	w := uninstallWorld(t)
	back := unreadable(t, filepath.Join(w.skillDir, "SKILL.md"))
	out, err := w.run("", "--yes")
	if err != nil || !strings.Contains(out, "a skill that cannot be read: ") || !strings.Contains(out, "left alone, since it cannot be read: ") {
		t.Errorf("%q, %v", out, err)
	}
	w.wantLeft("skill")
	back()
	if textOf(t, filepath.Join(w.skillDir, "SKILL.md")) != skillCopy() {
		t.Error("the skill was changed")
	}
}

// What rex-proj keeps cannot be told from the rest then, so it removes nothing and says what to do.
func TestUninstallOfACacheThatItCannotRead(t *testing.T) {
	for _, folder := range []string{".", "workers"} {
		w := uninstallWorld(t)
		before := w.left()
		back := unreadable(t, filepath.Join(w.cache, folder))
		_, err := w.run("", "--yes")
		back()
		if err == nil || !strings.HasPrefix(err.Error(), "nothing was uninstalled: cannot tell what rex-proj keeps in its cache folder: ") || !strings.HasSuffix(err.Error(), "; make that folder readable, and run proj uninstall again") {
			t.Errorf("%s: %v", folder, err)
		}
		w.wantLeft(before...)
	}
}

func TestUninstallLeavesAFileInThePlaceOfAFolder(t *testing.T) {
	w := uninstallWorld(t)
	file := filepath.Join(w.cache, "workers")
	if err := os.RemoveAll(file); err != nil {
		t.Fatal(err)
	}
	put(t, file, "mine")
	out, err := w.run("", "--yes")
	if err != nil || strings.Count(out, file+", which rex-proj did not make") != 1 {
		t.Errorf("%q, %v", out, err)
	}
	w.wantLeft("cache")
	if textOf(t, file) != "mine" {
		t.Error("the file was changed")
	}
}

// "proj skill uninstall" leaves the texts that a setup kept, and so does an uninstall that is stopped
// after the skill went.
func TestUninstallNamesATextThatWasKeptOfASkillThatIsGone(t *testing.T) {
	w := uninstallWorld(t)
	kept := filepath.Join(w.skillDir, keptName+"1.md")
	put(t, kept, "mine")
	if out, err := skill("uninstall"); err != nil {
		t.Fatalf("%q, %v", out, err)
	}
	out, err := w.run("", "--yes")
	if _, stays, _ := strings.Cut(out, "This stays:\n"); err != nil || !strings.Contains(stays, kept+", in the folder of the skill\n") {
		t.Errorf("%q, %v", out, err)
	}
	w.wantLeft("skill")
	if textOf(t, kept) != "mine" {
		t.Error("the text that was kept was changed")
	}
}

// Once the program is gone, its help no longer says where the completion went.
func TestUninstallNamesTheFilesOfTheCompletion(t *testing.T) {
	w := uninstallWorld(t)
	out, err := w.run("", "--yes")
	if err != nil {
		t.Fatalf("%q, %v", out, err)
	}
	for _, shell := range []string{"fish", "zsh", "bash"} {
		help, err := projCmd(t, "completion", shell, "--help").CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, help)
		}
		_, rest, _ := strings.Cut(string(help), "proj completion "+shell+" > ")
		file, _, _ := strings.Cut(rest, "\n")
		if file == "" || !strings.Contains(out, "\n    "+file+"\n") {
			t.Errorf("%s: the help writes to %q, and it does not say so:\n%s", shell, file, out)
		}
	}
}
