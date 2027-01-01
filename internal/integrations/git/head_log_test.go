package git

import (
	"io/fs"
	"os/exec"
	"path/filepath"
	"testing"
)

// tables returns a repository of the format reftable with one commit, and a linked worktree of it.
// git's own log is on or off there, as logged says.
func tables(t *testing.T, logged string) (repo, tree string) {
	t.Helper()
	repository(t) // for a git with no settings of the user
	repo = t.TempDir()
	if out, err := exec.Command("git", "init", "-q", "--ref-format=reftable", repo).CombinedOutput(); err != nil {
		t.Skipf("a git without the format reftable: %s", out)
	}
	run(t, repo, "config", "core.logAllRefUpdates", logged)
	run(t, repo, "commit", "-q", "--allow-empty", "-m", "the first")
	tree = filepath.Join(t.TempDir(), "tree")
	run(t, repo, "worktree", "add", "-q", tree)
	return repo, tree
}

// same reports whether two answers of HeadLog are of a history that stayed as it was, as the
// board compares them.
func same(a, b fs.FileInfo) bool {
	return a != nil && b != nil && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// Where git keeps its references in tables, there is a file too that changes with each commit,
// checkout and reset of what is checked out, and with nothing that only reads.
func TestHeadLogOfTables(t *testing.T) {
	for _, logged := range []string{"true", "false"} {
		repo, tree := tables(t, logged)
		for place, dir := range map[string]string{"the main folder": repo, "a linked worktree": tree} {
			for _, moves := range [][]string{
				{"commit", "-q", "--allow-empty", "-m", "the next"}, {"commit", "-q", "--amend", "--allow-empty", "-m", "again"},
				{"checkout", "-q", "-b", "other-" + filepath.Base(dir)}, {"reset", "-q", "--hard", "HEAD~1"},
			} {
				before := HeadLog(dir)
				if before == nil {
					t.Fatalf("log %s, %s: no file that shows when the history moves", logged, place)
				}
				run(t, dir, "status", "--short")
				run(t, dir, "log", "--oneline", "-1")
				if !same(before, HeadLog(dir)) {
					t.Errorf("log %s, %s: to read the repository changed the file", logged, place)
				}
				run(t, dir, moves...)
				if same(before, HeadLog(dir)) {
					t.Errorf("log %s, %s: the file is as it was after %v", logged, place, moves[:2])
				}
			}
		}
	}
}
