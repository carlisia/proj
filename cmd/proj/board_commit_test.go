package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
)

const theOne = "fix: The one"

// gitIn runs git in a directory.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// plainGit gives the test a git with no settings of the user, and returns a repository with one
// old commit on the branch main.
func plainGit(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git command")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "t")
		t.Setenv("GIT_"+who+"_EMAIL", "t@example.com")
	}
	repo := oldRepository(t, t.TempDir())
	gitIn(t, repo, "branch", "-M", "main")
	return repo
}

// brokenGit puts a script in the place of git.
func brokenGit(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
}

// To ask about a commit is to read a repository. Nothing that its settings name is started for it, also
// where they say how to get what is missing there.
func TestCommittedStartsNoProgramOfARepository(t *testing.T) {
	repo := plainGit(t)
	started := filepath.Join(t.TempDir(), "started")
	program := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n: >'"+started+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, set := range [][2]string{
		{"core.repositoryformatversion", "1"}, {"extensions.partialClone", "origin"}, {"remote.origin.promisor", "true"},
		{"remote.origin.url", repo}, {"remote.origin.uploadpack", program}, {"mailmap.blob", strings.Repeat("1", 40)},
	} {
		gitIn(t, repo, "config", set[0], set[1])
	}
	commitIn(t, repo, "")
	_, _ = committedIn(repo, offered(repo, theOne))
	if _, err := os.Stat(started); err == nil {
		t.Error("the program that the repository names was started")
	}
	if made, err := committedIn(repo, offered(repo, "docs: Write it down")); !made {
		t.Errorf("a commit there is not seen: %v", err)
	}
}

func offered(dir, title string) claude.Commit {
	return claude.Commit{Title: title, Dir: dir, At: time.Now().Add(-time.Minute)}
}

// Once the commit is made the offer is taken, wherever the commit goes from there, and also
// when git cannot be asked any more.
func TestATakenOfferStaysTaken(t *testing.T) {
	for name, tt := range map[string]struct {
		then  func(t *testing.T, repo, tree string)
		later bool // whether a board that starts afterwards can tell too
	}{
		"its branch is left": {func(t *testing.T, _, tree string) { gitIn(t, tree, "switch", "-q", "--detach", "main") }, true},
		"it is amended": {func(t *testing.T, _, tree string) {
			gitIn(t, tree, "commit", "-q", "--amend", "--allow-empty", "-m", "fix: Another")
		}, true},
		"its worktree is gone":  {func(t *testing.T, repo, tree string) { gitIn(t, repo, "worktree", "remove", tree) }, false},
		"git fails from now on": {func(t *testing.T, _, _ string) { brokenGit(t, "exit 128") }, false},
	} {
		t.Run(name, func(t *testing.T) {
			repo := plainGit(t)
			tree := filepath.Join(repo, "trees", "x")
			gitIn(t, repo, "worktree", "add", "-q", "-b", "x", tree)
			gitIn(t, tree, "commit", "-q", "--allow-empty", "-m", theOne)
			offer, k := offered(tree, theOne), &commits{}
			if !k.committed(offer) {
				t.Fatal("the commit is not seen")
			}
			tt.then(t, repo, tree)
			for asked, last := range k.known {
				last.when = last.when.Add(-keepAnswer)
				k.known[asked] = last
			}
			if !k.committed(offer) {
				t.Error("the offer stands again")
			}
			if tt.later && !new(commits).committed(offer) {
				t.Error("the offer stands on a board that starts now")
			}
		})
	}
}

// A commit is seen whatever its title is made of, and whatever git is set to.
func TestACommitIsSeen(t *testing.T) {
	const coder = "feat \U0001F9D1\u200D\U0001F4BB: Ease the setup"
	for name, tt := range map[string]struct {
		title  string // as the board has it
		commit func(t *testing.T, repo string)
	}{
		"under one with an old date": {theOne, func(t *testing.T, repo string) {
			gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", theOne)
			commitIn(t, repo, "2020-01-02T00:00:00Z")
		}},
		"an emoji of two joined ones": {claude.Plain(coder), func(t *testing.T, repo string) {
			gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", coder)
		}},
		"no empty line after the title": {theOne, func(t *testing.T, repo string) {
			gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", theOne+"\nand more")
		}},
		"another encoding": {"fix: F\u00fcr alle", func(t *testing.T, repo string) {
			gitIn(t, repo, "config", "i18n.logOutputEncoding", "ISO-8859-1")
			gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "fix: F\u00fcr alle")
		}},
		"git's own variable names another repository": {theOne, func(t *testing.T, repo string) {
			gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", theOne)
			t.Setenv("GIT_DIR", filepath.Join(oldRepository(t, t.TempDir()), ".git"))
		}},
		"signatures are shown, and checking one hangs": {theOne, func(t *testing.T, repo string) {
			gpg := filepath.Join(t.TempDir(), "gpg")
			script := "#!/bin/sh\ncase \"$*\" in *--verify*) exec sleep 5;; esac\ncat >/dev/null\n" +
				"printf '\\n[GNUPG:] SIG_CREATED \\n' >&2\nprintf -- '-----BEGIN PGP SIGNATURE-----\\n\\n-----END PGP SIGNATURE-----\\n'\n"
			if err := os.WriteFile(gpg, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			gitIn(t, repo, "config", "gpg.program", gpg)
			gitIn(t, repo, "config", "log.showSignature", "true")
			gitIn(t, repo, "commit", "-q", "-S", "--allow-empty", "-m", theOne)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := plainGit(t)
			offer := offered(repo, tt.title)
			if new(commits).committed(offer) {
				t.Fatal("committed before the commit")
			}
			if tt.commit(t, repo); !new(commits).committed(offer) {
				t.Error("the commit is not seen")
			}
		})
	}
}

// A submodule has a file for .git, as a linked worktree does, and is a main folder all the same.
func TestAnOfferIsTakenInASubmodule(t *testing.T) {
	repo := plainGit(t)
	gitIn(t, repo, "-c", "protocol.file.allow=always", "submodule", "add", "-q", oldRepository(t, t.TempDir()), "theme")
	if gone := t.TempDir(); os.WriteFile(filepath.Join(gone, ".git"), []byte("gitdir: "+gone+"/pruned\n"), 0o644) != nil || isMainFolder(gone) {
		t.Error("a worktree whose git folder is gone counts as a main folder")
	}
	theme, work := filepath.Join(repo, "theme"), oldRepository(t, t.TempDir())
	offer := offered(work, claude.Untitled)
	offer.Named = []string{theme}
	if commitIn(t, work, ""); new(commits).committed(offer) {
		t.Error("a commit takes the offer where its block does not name it")
	}
	if commitIn(t, theme, ""); !new(commits).committed(offer) {
		t.Error("the commit in the submodule does not take the offer")
	}
}

// A look has its answer within a few seconds, whatever hangs, and what is known stays known.
func TestALookGoesOnWithoutAnAnswer(t *testing.T) {
	repo := plainGit(t)
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", theOne)
	k, taken := &commits{}, offered(repo, theOne)
	if !k.committed(taken) {
		t.Fatal("the commit is not seen")
	}
	// Opening a pipe that nobody writes to waits for ever, as a disk does that is away.
	away := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(away, ".git"), 0o600); err != nil {
		t.Fatal(err)
	}
	within := func(what string, k *commits, offer claude.Commit) {
		t.Helper()
		answer := make(chan bool, 1)
		go func() { answer <- k.committed(offer) }()
		select {
		case made := <-answer:
			if made {
				t.Errorf("%s: a commit that nobody made", what)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%s: the look still waits", what)
		}
	}
	within("a disk that is away", k, offered(away, theOne))
	within("another offer meanwhile", k, offered(repo, "fix: Not yet"))
	if !k.committed(taken) {
		t.Error("the offer that was taken stands again")
	}
	brokenGit(t, "sleep 8; true") // the child has git's output, and outlives it
	within("git", &commits{}, offered(repo, "fix: Not yet"))
}

// Ten offers are asked about side by side, and two sessions with the same one, as a copy of a
// session has it, share one question. A disk that is away keeps no other offer from its answer.
func TestOffersAreAskedAboutSideBySide(t *testing.T) {
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	away := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(away, ".git"), 0o600); err != nil {
		t.Fatal(err)
	}
	const offers = 10
	var asked atomic.Int32
	all := make(chan struct{})
	k := &commits{ask: func(string, claude.Commit) (bool, error) {
		if asked.Add(1) == offers {
			close(all)
		}
		select {
		case <-all:
			return true, nil
		case <-time.After(gitLimit / 2):
			return false, nil
		}
	}}
	go k.committed(offered(away, theOne))
	var looks sync.WaitGroup
	at := time.Now().Add(-time.Minute)
	for n := range 2 * offers {
		looks.Go(func() {
			if !k.committed(claude.Commit{Title: fmt.Sprint("fix: ", n%offers), Dir: repo, At: at}) {
				t.Errorf("no answer about offer %d", n%offers)
			}
		})
	}
	looks.Wait()
	if got := asked.Load(); got != offers {
		t.Errorf("git was asked %d times about %d offers", got, offers)
	}
}

// The answers for many sessions, each of which worked in many repositories, are all kept.
func TestAnswersAreKeptForManyOffers(t *testing.T) {
	var repos []string
	for range 30 {
		repo := t.TempDir()
		if err := os.MkdirAll(filepath.Join(repo, ".git", "logs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, ".git", "logs", "HEAD"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		repos = append(repos, repo)
	}
	asked := 0
	k := &commits{ask: func(string, claude.Commit) (bool, error) { asked++; return false, nil }}
	at := time.Now().Add(-time.Minute) // before the histories, so that git is asked
	for range 3 {
		for n := range 10 {
			k.committed(claude.Commit{Title: fmt.Sprint("fix: ", n), Dir: repos[0], Worked: repos, At: at})
		}
	}
	if asked != 300 {
		t.Errorf("git was asked %d times in 3 looks, want 300", asked)
	}
}

// A command that leaves something running has given its notice, and is not run again for it.
func TestNotifyLeavesWhatRunsOn(t *testing.T) {
	if err := runNotify("sleep 3 &", board.Notice{}); err != nil {
		t.Errorf("a command that goes on in the background: %v", err)
	}
}

// TestBoardThatQuits is the board of TestNotifyAfterTheBoardQuit: it ends while its command runs.
func TestBoardThatQuits(t *testing.T) {
	command := os.Getenv("PROJ_TEST_QUITS")
	if command == "" {
		t.Skip("only for TestNotifyAfterTheBoardQuit")
	}
	go func() { _ = notifyWithin(time.Second, command, board.Notice{}) }()
	time.Sleep(300 * time.Millisecond)
	os.Exit(0)
}

// A command that runs when the board quits still gives its notice, and ends at its limit.
func TestNotifyAfterTheBoardQuit(t *testing.T) {
	for name, command := range map[string]string{
		"it says something first": "sleep 0.6; echo sending; echo $$ > \"$OUT\"",
		"it hangs":                "echo $$ > \"$OUT\"; sleep 20; true",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out := filepath.Join(t.TempDir(), "out")
			quits := exec.Command(os.Args[0], "-test.run=^TestBoardThatQuits$")
			quits.Env = append(os.Environ(), "PROJ_TEST_QUITS="+command, "OUT="+out)
			if err := quits.Run(); err != nil {
				t.Fatal(err)
			}
			var given string
			gone := false
			for end := time.Now().Add(5 * time.Second); !gone && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
				text, _ := os.ReadFile(out)
				given = strings.TrimSpace(string(text))
				pid, err := strconv.Atoi(given)
				gone = err == nil && errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
			}
			if given == "" {
				t.Fatal("the notice was not given")
			}
			if !gone {
				t.Error("the command still runs")
				pid, _ := strconv.Atoi(given)
				if group, err := syscall.Getpgid(pid); err == nil && group != syscall.Getpgrp() {
					_ = syscall.Kill(-group, syscall.SIGKILL)
				}
			}
		})
	}
}
