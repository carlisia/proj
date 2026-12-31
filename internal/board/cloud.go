package board

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/project"
)

// foldersAway takes the folders that are still in iCloud out of an error of Options.Load, and returns the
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

// inCloud says in one line what is still in iCloud, or nothing when all is here.
func (m model) inCloud(projects []project.Project, folders []project.InCloud) string {
	if len(folders) > 0 {
		return claude.Shown(filepath.Base(folders[0].Name)) + " is still in iCloud: open that folder in Finder"
	}
	var away []project.Project
	failed := false
	for _, p := range projects {
		if in, is := errors.AsType[project.InCloud](p.Away); is {
			away, failed = append(away, p), failed || in.Why != ""
		}
	}
	said := " still in iCloud"
	if failed {
		said += "; no download yet, is this Mac online?"
	}
	switch len(away) {
	case 0:
		return ""
	case 1:
		return m.name(away[0]) + " is" + said
	}
	return fmt.Sprintf("%d projects are", len(away)) + said
}

// recalled returns the projects with what the board knows of those whose README.md has gone to
// iCloud since it was read, so that their cards stay where they are.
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
