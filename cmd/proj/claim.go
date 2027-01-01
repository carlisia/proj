package main

import (
	"errors"
	"math"
	"os"
	"path/filepath"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/project"
)

// claimNames are what keeps a project, and the session that is opened for it, from being opened
// twice. The project goes by the folder that it is in, whatever link or folder inside it led there.
// The session has a claim of its own, since two projects can have the same one on record. session is
// empty when the project alone is meant.
func claimNames(p project.Project, session string) []string {
	var names []string
	if p.Dir != "" {
		dir := p.Dir
		if home, err := project.Containing(p); err == nil {
			dir = home.Dir
		}
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		names = append(names, "open "+dir)
	}
	if session != "" {
		names = append(names, "open "+session)
	}
	return names
}

// claims are those that a run has made, all or none.
type claims struct {
	names []string
	turns []*os.File
}

// claim makes the claims of these names. Each stands for as long as the run that made it waits for
// Rex, which can be longer than startup. The error is lock.Taken when another run has one of them.
func claim(names []string) (*claims, error) {
	c := &claims{}
	for _, name := range names {
		hold := startup
		turn, err := lock.Try("opening " + name)
		if err == nil {
			if turn == nil {
				hold = math.MaxInt64
			} else {
				c.turns = append(c.turns, turn)
			}
			err = lock.Claim(name, hold)
		}
		if err != nil {
			c.release()
			c.close()
			return nil, err
		}
		c.names = append(c.names, name)
	}
	return c, nil
}

// note adds a text to each claim, from which on it stands for startup once more.
func (c *claims) note(text string) error {
	var err error
	for _, name := range c.names {
		err = errors.Join(err, lock.Note(name, text))
	}
	return err
}

// release ends claims that have no note yet.
func (c *claims) release() {
	for _, name := range c.names {
		_ = lock.Release(name, "")
	}
}

// close ends the time in which the run itself keeps the claims.
func (c *claims) close() {
	for _, turn := range c.turns {
		turn.Close()
	}
}
