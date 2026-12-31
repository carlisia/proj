package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// repository gives the test a git with no settings of the user, and returns a repository with one
// old commit.
func repository(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git command")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "t")
		t.Setenv("GIT_"+who+"_EMAIL", "t@example.com")
	}
	repo := t.TempDir()
	run(t, repo, "init", "-q")
	t.Setenv("GIT_COMMITTER_DATE", "2020-01-02T00:00:00Z")
	run(t, repo, "commit", "-q", "--allow-empty", "-m", "the first")
	t.Setenv("GIT_COMMITTER_DATE", "") // git takes the time that it is
	return repo
}

// To ask about a commit is to read a repository. Nothing that its settings name is started for it, also
// where they say how to get what is missing there.
func TestStartsNoProgramOfARepository(t *testing.T) {
	repo := repository(t)
	started := filepath.Join(t.TempDir(), "started")
	program := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n: >'"+started+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, set := range [][2]string{
		{"core.repositoryformatversion", "1"}, {"extensions.partialClone", "origin"}, {"remote.origin.promisor", "true"},
		{"remote.origin.url", repo}, {"remote.origin.uploadpack", program}, {"mailmap.blob", strings.Repeat("1", 40)},
	} {
		run(t, repo, "config", set[0], set[1])
	}
	run(t, repo, "commit", "-q", "--allow-empty", "-m", "docs: Write it down")
	since := time.Now().Add(-time.Minute)
	titles, _ := Titles(t.Context(), repo, since)
	moves, _ := Moves(t.Context(), repo, since)
	if _, err := os.Stat(started); err == nil {
		t.Error("the program that the repository names was started")
	}
	if titles != "docs: Write it down\n" || moves != "commit: docs: Write it down\n" {
		t.Errorf("git says %q and %q", titles, moves)
	}
}
