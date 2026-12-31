package git

import (
	"path/filepath"
	"testing"
)

func TestMainFolder(t *testing.T) {
	repo := repository(t)
	linked := filepath.Join(t.TempDir(), "linked")
	run(t, repo, "worktree", "add", "-q", "-b", "x", linked)
	bare := filepath.Join(t.TempDir(), "bare.git")
	run(t, repo, "clone", "-q", "--bare", repo, bare)
	ofBare := filepath.Join(t.TempDir(), "of-bare")
	run(t, bare, "worktree", "add", "-q", "-b", "y", ofBare)
	for name, tt := range map[string]struct{ repo, want string }{
		"a main folder":     {repo, repo},
		"a linked worktree": {linked, repo},
		"a worktree of a repository without a folder": {ofBare, ""},
		"no repository": {t.TempDir(), ""},
	} {
		t.Run(name, func(t *testing.T) {
			// git names the main folder by its real path, and a temporary folder is behind a link on a Mac.
			got, _ := filepath.EvalSymlinks(MainFolder(tt.repo))
			want, _ := filepath.EvalSymlinks(tt.want)
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}
