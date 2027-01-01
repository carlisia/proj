// Package git reads what a repository has, with the git command and from the files that git keeps.
package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/carlisia/rex-proj/internal/process"
)

// Repository returns the closest directory with a .git, from dir up, and is empty when there
// is none. It finds the main folder from inside a worktree there that has been removed.
func Repository(dir string) string {
	for filepath.IsAbs(dir) {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	return ""
}

// IsMainFolder reports whether a repository is a main folder, as a submodule is too. The git
// folder of a linked worktree names the one that it shares.
func IsMainFolder(repo string) bool {
	git := folder(repo)
	if git == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(git, "commondir"))
	return errors.Is(err, fs.ErrNotExist)
}

// MainFolder returns the main folder of a repository: the repository itself, and for a linked
// worktree the folder whose git folder it shares. It is empty when that cannot be told, as for
// a worktree of a repository that has no folder of its own.
func MainFolder(repo string) string {
	git := folder(repo)
	if git == "" || !filepath.IsAbs(repo) {
		return ""
	}
	common, err := shared(git)
	if errors.Is(err, fs.ErrNotExist) {
		return repo
	}
	if err != nil || filepath.Base(common) != ".git" {
		return ""
	}
	return filepath.Dir(common)
}

// shared returns the git folder that a linked worktree shares with its repository, by the git
// folder of the worktree. The error is that of reading the file which names it, commondir.
func shared(git string) (string, error) {
	named, err := os.ReadFile(filepath.Join(git, "commondir"))
	common := strings.TrimSpace(string(named))
	if !filepath.IsAbs(common) {
		common = filepath.Join(git, common)
	}
	return common, err
}

// folder returns the folder where git keeps what is checked out in a repository, and is
// empty when there is none. In a worktree and in a submodule, .git is a file that names it.
func folder(repo string) string {
	git := filepath.Join(repo, ".git")
	if link, err := os.ReadFile(git); err == nil {
		dir, ok := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir: ")
		if !ok {
			return ""
		}
		if git = dir; !filepath.IsAbs(git) {
			git = filepath.Join(repo, git)
		}
	}
	if info, err := os.Stat(git); err != nil || !info.IsDir() {
		return ""
	}
	return git
}

// HeadLog returns the file where git notes every commit, checkout and reset of what is checked
// out in a repository, or nil when there is none.
//
// A repository of the format reftable keeps its references and their log in tables, and writes
// the list of them again at each change. There it is that list. The branch of a linked worktree
// is in the tables of the repository that it shares, so of the two lists it is the newer one.
func HeadLog(repo string) fs.FileInfo {
	git := folder(repo)
	if git == "" {
		return nil
	}
	if info, err := os.Stat(filepath.Join(git, "logs", "HEAD")); err == nil {
		return info
	}
	tables := filepath.Join("reftable", "tables.list")
	list, err := os.Stat(filepath.Join(git, tables))
	if err != nil {
		return nil
	}
	if common, err := shared(git); err == nil {
		if of, err := os.Stat(filepath.Join(common, tables)); err == nil && of.ModTime().After(list.ModTime()) {
			list = of
		}
	}
	return list
}

// Titles returns the titles of the commits since a time that what is checked out in a repository has,
// each on a line of its own.
func Titles(ctx context.Context, repo string, since time.Time) (string, error) {
	return log(ctx, repo, since, "--format=%s")
}

// Moves returns what git's log of HEAD in a repository says since a time, each on a line of its own,
// such as "commit: TITLE", "commit (amend): TITLE" and "checkout: moving from main to x".
func Moves(ctx context.Context, repo string, since time.Time) (string, error) {
	return log(ctx, repo, since, "--walk-reflogs", "--format=%gs")
}

func log(ctx context.Context, repo string, since time.Time, form ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo, "log", "--since=" + since.Format(time.RFC3339),
		"--no-show-signature", "--encoding=UTF-8"}, form...)...)
	process.EndsWhole(cmd)
	// A git command that runs the board can name its own repository, which -C does not undo.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "GIT_DIR=") })
	// A repository can name a program for git to get what it lacks. This only reads what is there.
	cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1")
	said, err := cmd.Output()
	return string(said), err
}
