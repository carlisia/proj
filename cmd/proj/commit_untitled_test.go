package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
)

// An offer with no title is taken by a commit that is made where it was offered. What comes from
// elsewhere, with a pull, a merge or another branch, leaves it open: git's log of HEAD tells the
// two apart. up is the repository that the one of the offer was cloned from.
func TestAnOfferWithNoTitleIsTakenByACommitMadeThere(t *testing.T) {
	const old = "2020-01-02T00:00:00Z"
	colleague := func(t *testing.T, up string) {
		gitIn(t, up, "commit", "-q", "--allow-empty", "-m", "feat: From a colleague")
	}
	for name, tt := range map[string]struct {
		then func(t *testing.T, up, repo string)
		made bool
	}{
		"nothing":  {func(*testing.T, string, string) {}, false},
		"a commit": {func(t *testing.T, _, repo string) { commitIn(t, repo, "") }, true},
		"the first commit of a repository": {func(t *testing.T, _, repo string) {
			gitIn(t, repo, "switch", "-q", "--orphan", "fresh")
			commitIn(t, repo, "")
		}, true},
		"a commit that is then amended": {func(t *testing.T, _, repo string) {
			commitIn(t, repo, "")
			gitIn(t, repo, "commit", "-q", "--amend", "--allow-empty", "-m", "fix: Another")
		}, true},
		"an older commit that is amended": {func(t *testing.T, _, repo string) {
			gitIn(t, repo, "commit", "-q", "--amend", "--allow-empty", "-m", "fix: Another")
		}, true},
		"a commit, and then a pull": {func(t *testing.T, up, repo string) {
			commitIn(t, repo, "")
			colleague(t, up)
			gitIn(t, repo, "pull", "-q", "--no-rebase", "--no-edit")
		}, true},
		"a commit, and then a branch without it": {func(t *testing.T, _, repo string) {
			commitIn(t, repo, "")
			gitIn(t, repo, "switch", "-q", "--detach", "HEAD~1")
		}, true},
		"a merge that is ended by hand": {func(t *testing.T, up, repo string) {
			colleague(t, up)
			gitIn(t, repo, "fetch", "-q")
			gitIn(t, repo, "merge", "-q", "--no-ff", "--no-commit", "FETCH_HEAD")
			gitIn(t, repo, "commit", "-q", "--no-edit")
		}, true},
		"a pull": {func(t *testing.T, up, repo string) {
			colleague(t, up)
			gitIn(t, repo, "pull", "-q")
		}, false},
		"a pull that merges": {func(t *testing.T, up, repo string) {
			commitIn(t, repo, old)
			colleague(t, up)
			gitIn(t, repo, "pull", "-q", "--no-rebase", "--no-edit")
		}, false},
		"a pull that rebases": {func(t *testing.T, up, repo string) {
			commitIn(t, repo, old)
			colleague(t, up)
			gitIn(t, repo, "pull", "-q", "--rebase")
		}, false},
		"a rebase": {func(t *testing.T, up, repo string) {
			commitIn(t, repo, old)
			colleague(t, up)
			gitIn(t, repo, "fetch", "-q")
			gitIn(t, repo, "rebase", "-q", "FETCH_HEAD")
		}, false},
		"a merge": {func(t *testing.T, up, repo string) {
			commitIn(t, repo, old)
			colleague(t, up)
			gitIn(t, repo, "fetch", "-q")
			gitIn(t, repo, "merge", "-q", "--no-edit", "FETCH_HEAD")
		}, false},
		"a cherry-pick": {func(t *testing.T, up, repo string) {
			colleague(t, up)
			gitIn(t, repo, "fetch", "-q")
			gitIn(t, repo, "cherry-pick", "--allow-empty", "FETCH_HEAD")
		}, false},
		"a revert": {func(t *testing.T, _, repo string) {
			if err := os.WriteFile(filepath.Join(repo, "file"), []byte("text\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			gitIn(t, repo, "add", "file")
			t.Setenv("GIT_COMMITTER_DATE", old)
			gitIn(t, repo, "commit", "-q", "-m", "feat: A file")
			t.Setenv("GIT_COMMITTER_DATE", "")
			gitIn(t, repo, "revert", "--no-edit", "HEAD")
		}, false},
		"a reset to what was fetched": {func(t *testing.T, up, repo string) {
			colleague(t, up)
			gitIn(t, repo, "fetch", "-q")
			gitIn(t, repo, "reset", "-q", "--hard", "FETCH_HEAD")
		}, false},
		"the branch of a worker, which is checked out": {func(t *testing.T, _, repo string) {
			tree := filepath.Join(t.TempDir(), "tree")
			gitIn(t, repo, "worktree", "add", "-q", "-b", "worker", tree)
			commitIn(t, tree, "")
			gitIn(t, repo, "switch", "-q", "--detach", "worker")
		}, false},
		"the branch of a worker, which is merged": {func(t *testing.T, _, repo string) {
			tree := filepath.Join(t.TempDir(), "tree")
			gitIn(t, repo, "worktree", "add", "-q", "-b", "worker", tree)
			commitIn(t, tree, "")
			gitIn(t, repo, "merge", "-q", "worker")
		}, false},
		// Without the log of HEAD, a commit that is checked out is all that git has to go by.
		"a commit where git keeps no log of HEAD": {func(t *testing.T, _, repo string) {
			gitIn(t, repo, "config", "core.logAllRefUpdates", "false")
			if err := os.RemoveAll(filepath.Join(repo, ".git", "logs")); err != nil {
				t.Fatal(err)
			}
			commitIn(t, repo, "")
		}, true},
		"a pull where git keeps no log of HEAD": {func(t *testing.T, up, repo string) {
			gitIn(t, repo, "config", "core.logAllRefUpdates", "false")
			if err := os.RemoveAll(filepath.Join(repo, ".git", "logs")); err != nil {
				t.Fatal(err)
			}
			colleague(t, up)
			gitIn(t, repo, "pull", "-q")
		}, true},
		"a commit, and git cannot read the log of HEAD": {func(t *testing.T, _, repo string) {
			commitIn(t, repo, "")
			git, err := exec.LookPath("git")
			if err != nil {
				t.Fatal(err)
			}
			brokenGit(t, `case "$*" in *walk-reflogs*) exit 128;; esac; exec '`+git+`' "$@"`)
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			up := plainGit(t)
			repo := filepath.Join(t.TempDir(), "repo")
			if out, err := exec.Command("git", "clone", "-q", up, repo).CombinedOutput(); err != nil {
				t.Fatalf("git clone: %v\n%s", err, out)
			}
			offer := offered(repo, claude.Untitled)
			if new(commits).committed(offer) {
				t.Fatal("taken before anything happened")
			}
			if tt.then(t, up, repo); new(commits).committed(offer) != tt.made {
				t.Errorf("taken = %v, want %v", !tt.made, tt.made)
			}
		})
	}
}

// An offer with a title is taken by a commit of that title, however it came there.
func TestAnOfferWithATitleIsTakenByWhatAPullBrings(t *testing.T) {
	up := plainGit(t)
	repo := filepath.Join(t.TempDir(), "repo")
	if out, err := exec.Command("git", "clone", "-q", up, repo).CombinedOutput(); err != nil {
		t.Fatalf("git clone: %v\n%s", err, out)
	}
	gitIn(t, up, "commit", "-q", "--allow-empty", "-m", theOne)
	gitIn(t, repo, "pull", "-q")
	if !new(commits).committed(offered(repo, theOne)) || new(commits).committed(offered(repo, "fix: Something else")) {
		t.Error("a pulled commit of the title of the offer has to take it, and no other offer")
	}
}
