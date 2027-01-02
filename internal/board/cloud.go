package board

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/text"
)

// foldersAway takes the folders whose list is off the disk out of an error of Options.Load, and returns the
// rest of it.
func foldersAway(err error) (folders []project.InCloud, rest error) {
	if all, joined := err.(interface{ Unwrap() []error }); joined {
		var others []error
		for _, one := range all.Unwrap() {
			in, other := foldersAway(one)
			folders, others = append(folders, in...), append(others, other)
		}
		return folders, errors.Join(others...)
	}
	if folder, is := errors.AsType[project.InCloud](err); is {
		return []project.InCloud{folder}, nil
	}
	return nil, err
}

// closedCategories takes the categories that cannot be read out of an error of Options.Load, and
// returns the rest of it. It says of them in one line which it is and why, or how many. That lasts
// for as long as the folder is closed, so it goes beside the selection, which the footer keeps naming.
// With none of them it says so of a project.OldArchive, which lasts as well.
func closedCategories(err error) (said string, rest error) {
	var closed []project.Unread
	var take func(error) error
	take = func(err error) error {
		if all, joined := err.(interface{ Unwrap() []error }); joined {
			var others []error
			for _, one := range all.Unwrap() {
				others = append(others, take(one))
			}
			return errors.Join(others...)
		}
		if category, is := errors.AsType[project.Unread](err); is {
			closed = append(closed, category)
			return nil
		}
		if old, is := errors.AsType[project.OldArchive](err); is {
			said = text.Shown(old.Error())
			return nil
		}
		return err
	}
	switch rest = take(err); len(closed) {
	case 0:
		return said, rest
	case 1:
		why := closed[0].Unwrap()
		// The error of the disk has the whole path of the folder, which the name stands for.
		if at, has := errors.AsType[*fs.PathError](why); has {
			why = at.Err
		}
		return text.Shown(closed[0].Category + " cannot be read: " + why.Error()), rest
	}
	return fmt.Sprintf("%d categories cannot be read", len(closed)), rest
}

// inCloud says in one line what is still on a cloud drive, or nothing when all is here.
func (m model) inCloud(projects []project.Project, folders []project.InCloud) string {
	if len(folders) > 0 {
		return text.Shown(filepath.Base(folders[0].Name)) + " is still on your cloud drive: open that folder in Finder"
	}
	var away []project.Project
	var all project.InCloud // what holds for one of them, and is said of them all
	for _, p := range projects {
		if in, is := errors.AsType[project.InCloud](p.Away); is {
			away = append(away, p)
			all.Why, all.Elsewhere = cmp.Or(all.Why, in.Why), all.Elsewhere || in.Elsewhere
		}
	}
	who, whose := fmt.Sprintf("%d projects are", len(away)), "each"
	switch len(away) {
	case 0:
		// shortcut: a project on a cloud drive has this line to itself; say both once that is met.
		unread := slices.DeleteFunc(slices.Clone(projects), func(p project.Project) bool { return !unmerged(p) })
		switch len(unread) {
		case 0:
			return ""
		case 1:
			return m.name(unread[0]) + " has a " + conflictNote + " in its README.md: resolve it first"
		}
		return fmt.Sprintf("%d projects have a %s in their README.md: resolve each first", len(unread), conflictNote)
	case 1:
		who, whose = m.name(away[0])+" is", "its"
	}
	said := who + " still " + all.Place()
	switch {
	case all.Why == "":
		return said
	case all.Elsewhere:
		return said + ": open " + whose + " README.md in Finder"
	}
	return said + "; no download yet, is this Mac online?"
}

// conflictNote stands where the status of a project does whose README.md has a git conflict.
const conflictNote = "git conflict"

// unmerged reports whether git left a conflict in the frontmatter of a project's README.md.
func unmerged(p project.Project) bool {
	_, is := errors.AsType[project.Conflict](p.Away)
	return is
}

// recalled returns the projects with what the board knows of those whose README.md has gone off
// the disk since it was read, so that their cards stay where they are.
func (m model) recalled(projects []project.Project) []project.Project {
	known := make(map[string]project.Project, len(m.all))
	for _, p := range m.all {
		known[key(p)] = p
	}
	for i, p := range projects {
		if was, is := known[key(p)]; is && p.Away != nil {
			was.Away = p.Away
			projects[i] = was
		}
	}
	return projects
}

// unlisted returns the known projects that a look with an error did not list, but for those whose folder
// is gone. The error can be about them or about their category, so nothing new is known of them. Their
// cards stay, and no other card is selected right before a key moves it.
func unlisted(known, listed []project.Project) []project.Project {
	return slices.DeleteFunc(slices.Clone(known), func(p project.Project) bool {
		// The disk of a Mac still finds a folder by the name that it had in another letter case.
		if slices.ContainsFunc(listed, func(l project.Project) bool { return strings.EqualFold(l.Dir, p.Dir) }) {
			return true
		}
		_, err := os.Lstat(p.Dir)
		return errors.Is(err, fs.ErrNotExist)
	})
}
