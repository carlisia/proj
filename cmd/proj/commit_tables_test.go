package main

import (
	"os/exec"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
)

// In a repository of the format reftable too, git is asked about an offer once, and again when
// the history has moved: such a repository has no log of HEAD in a file of its own.
func TestCommitsAsksGitOnceWhereReferencesAreInTables(t *testing.T) {
	plainGit(t)
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", "--ref-format=reftable", repo).CombinedOutput(); err != nil {
		t.Skipf("a git without the format reftable: %s", out)
	}
	commitIn(t, repo, "2020-01-01T00:00:00Z")
	asked := 0
	k := &commits{ask: func(repo string, c claude.Commit) (bool, error) { asked++; return committedIn(repo, c) }}
	offered := claude.Commit{Title: "fix: The one", Dir: repo, At: time.Now().Add(-time.Minute)}
	for range 3 {
		if k.committed(offered) {
			t.Fatal("committed before the commit")
		}
	}
	if asked != 1 {
		t.Errorf("git was asked %d times about a repository that stayed as it was", asked)
	}
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "fix: The one")
	for range 3 {
		if !k.committed(offered) {
			t.Fatal("not committed after the commit")
		}
	}
	if asked != 2 {
		t.Errorf("git was asked %d times in all, and the history moved once", asked)
	}
}
