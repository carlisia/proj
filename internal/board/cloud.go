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
		return ""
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
