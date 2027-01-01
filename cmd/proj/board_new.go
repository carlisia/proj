package main

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/project"
)

// createFrom makes a project in root for a session, as "proj new" and "proj record" do, for
// board.Options.Create. Everything that can refuse the link is asked before the folder is made. A
// lock on the session keeps two boards from making a project each.
func createFrom(root string, n board.New) (project.Project, string, error) {
	none := project.Project{}
	held, err := lock.Named("project for " + n.Session)
	if err != nil {
		return none, "", err
	}
	defer held.Close()

	all, err := project.Find(root, nil)
	if err != nil {
		return none, "", err
	}
	if i := slices.IndexFunc(all, func(p project.Project) bool { return p.Session == n.Session }); i >= 0 {
		has := all[i]
		if has.Inactive() {
			return none, "", fmt.Errorf("%s has this session already and is inactive; drag its folder out of %s to have it on the board again",
				has.FullName(), filepath.Base(filepath.Dir(has.Dir)))
		}
		return none, "", fmt.Errorf("%s has this session already", has.FullName())
	}
	if i := slices.IndexFunc(all, func(p project.Project) bool { return p.Away != nil }); i >= 0 {
		// What to do about the project comes first: the board shows the start of a long line.
		return none, "", fmt.Errorf("%w; it can have this session already", all[i].Away)
	}
	cwd, err := claude.SessionDir(n.Session)
	if errors.Is(err, claude.ErrNoTranscript) {
		return none, "", fmt.Errorf("%w; Claude Code saves a session at its first message, so send it one and try again", err)
	}
	if err != nil {
		return none, "", err
	}
	dir, err := project.Create(filepath.Join(root, n.Category), n.Title)
	if err != nil {
		return none, "", briefly(err)
	}

	_, err = project.Record(root, dir, n.Session, cmp.Or(cwd, n.Dir), resumable)
	p, loadErr := project.Load(dir)
	if err = cmp.Or(err, loadErr); err != nil {
		p = project.Project{Name: filepath.Base(dir), Dir: dir, Category: n.Category}
		return p, fmt.Sprintf("%s is made, without its session: %v\nto link it, run this CLI command: proj record %s --session %s",
			p.FullName(), briefly(err), quoted(argument(root, p)), n.Session), err
	}
	said := p.FullName() + ": linked. Type /proj in the session to save a checkpoint."
	if twin, err := project.Titled(root, n.Title, dir); err == nil && twin != "" {
		said = "note: " + twin + " has the same title\n" + said
	}
	return p, said, nil
}

// briefly is an error without the path that it is about, which has the workspace in it and leaves no
// room for the reason in a line of the footer.
func briefly(err error) error {
	if at := new(fs.PathError); errors.As(err, &at) {
		return fmt.Errorf("%s %s: %w", at.Op, filepath.Base(at.Path), at.Err)
	}
	return err
}
