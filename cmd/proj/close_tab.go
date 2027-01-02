package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/integrations/terminal/rex"
	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// closeTab closes the tab of a session, and returns the command that resumes the session, or "" for
// one without a transcript. For a transcript that cannot be read, the command names no folder.
func closeTab(on sessions.OpenSession) (resume string, err error) {
	if dir, err := claude.SessionDir(on.Claude); on.Claude != "" && !errors.Is(err, claude.ErrNoTranscript) {
		resume = "claude --resume " + on.Claude
		if dir != "" {
			resume = "cd " + quoted(dir) + " && " + resume
		}
	}
	return resume, rex.CloseTab(on.RexPane())
}

// unsent returns the text in the prompt of a session that the user did not send.
func unsent(on sessions.OpenSession) (string, error) {
	prompt, err := sessions.Prompt(on)
	return prompt.Typed, err
}

// saver has a session save a checkpoint of its project, as the user does with /rex-proj-checkpoint. Nothing is
// typed where it could land in anything but an empty prompt, and no time limit counts as saved.
type saver struct {
	root string

	find   func() (map[string]sessions.OpenSession, error)
	prompt func(sessions.OpenSession) (claude.Prompt, error)
	send   func(sessions.OpenSession, string) error

	every  time.Duration // between two looks at the session
	begins time.Duration // that a session has to take up what was sent
	ends   time.Duration // that a transcript has to say how a turn ended
}

func newSaver(root string, find func() (map[string]sessions.OpenSession, error)) saver {
	return saver{root, find, sessions.Prompt, sessions.Type, time.Second, 15 * time.Second, 5 * time.Second}
}

// unsaved reports whether a session said more since it last saved a checkpoint of a project. The
// error is why the session cannot be sent /rex-proj-checkpoint now.
func (s saver) unsaved(on sessions.OpenSession, p project.Project) (bool, error) {
	if at, readme, err := claude.LastRecord(on.Claude); err == nil && readme != "" && p.Checkpoint != "" && project.Same(filepath.Dir(readme), p.Dir) {
		since, err := claude.WhatCameAfter(on.Claude, at)
		_, gone := os.Stat(p.Checkpoint)
		if err == nil && gone == nil && since.Ended && since.Sent == 0 && !since.More && !since.Interrupted {
			return false, nil
		}
	}
	return true, s.takes(context.Background(), on, p)
}

// takes returns why a session cannot be sent /rex-proj-checkpoint, or nil.
func (s saver) takes(ctx context.Context, on sessions.OpenSession, p project.Project) error {
	if !p.Numbered() {
		return errors.New("its project has no number")
	}
	prompt, err := until(ctx, func() (claude.Prompt, error) { return s.prompt(on) })
	if err != nil {
		return err
	}
	return prompt.Takes()
}

// isOver reports whether the turn of a session is over, with nothing that it started at work or
// waiting. The board offers a save by the same rule, see takesNothing there.
func isOver(on sessions.OpenSession) bool {
	return (on.State == "idle" || on.State == "done") && on.Count("working")+on.Count("blocked") == 0
}

// save sends a session /rex-proj-checkpoint, and returns nil once the checkpoint of the project is saved and the
// turn is over. Else the error says what came between: the session asks something or fails, the
// user writes in it, or its turn ends without a checkpoint.
//
// It returns as soon as the context ends, also while Rex does not answer, and the session can be sent
// another /rex-proj-checkpoint then. It waits for Rex only while it types, which nothing else may do meanwhile.
// Once it is sent, Rex may leave lostAfter looks in a row without an answer before the save ends.
func (s saver) save(ctx context.Context, was sessions.OpenSession, p project.Project) error {
	held, err := lock.Try("checkpoint " + was.Pane)
	if err != nil {
		return err
	}
	if held == nil {
		return errors.New("another board has it save a checkpoint already")
	}
	defer held.Close()

	on, err := s.look(ctx, was)
	if err != nil {
		return err
	}
	if !isOver(on) {
		return errors.New("it is at work or waits for you")
	}
	if err := s.takes(ctx, on, p); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	before, err := writtenIn(p)
	if err != nil {
		return fmt.Errorf("its checkpoint cannot be read: %w", err)
	}
	// began is as exact as the times of a transcript, and by the clock, which jumps when the Mac
	// sleeps. sent measures the time that the session has had since.
	sent := time.Now()
	began := sent.Truncate(time.Millisecond)
	if err := s.send(on, "/rex-proj-checkpoint "+argument(s.root, p)); err != nil {
		return err
	}
	over := time.Time{} // since when the turn is over by Rex, and not by the transcript
	unanswered := 0     // the looks in a row that Rex did not answer
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.every):
		}
		on, err := s.look(ctx, was)
		if errors.Is(err, errLeft) {
			return err
		}
		if err != nil {
			// Rex can fail to answer for a moment. When it does for good, the save says so.
			if unanswered++; unanswered >= lostAfter {
				return fmt.Errorf("no answer from Rex to %d looks in a row: %w", unanswered, err)
			}
			continue
		}
		unanswered = 0
		since, err := claude.WhatCameAfter(was.Claude, began)
		if err != nil && !errors.Is(err, claude.ErrNoTranscript) {
			continue
		}
		switch {
		case on.State == "blocked":
			return errors.New("it asks you something")
		case on.State == "error":
			return errors.New("its turn failed")
		case since.Interrupted:
			return errors.New("its turn was interrupted")
		case since.Sent > 1:
			return errors.New("it was sent something else meanwhile")
		case since.Sent == 0 && time.Since(sent) > s.begins:
			return errors.New("it did not take up /rex-proj-checkpoint")
		case since.Sent == 0 || !isOver(on):
			over = time.Time{}
			continue
		case !since.Ended:
			if over.IsZero() {
				over = time.Now()
			}
			if time.Since(over) > s.ends {
				return errors.New("its turn ended before the checkpoint was saved")
			}
			continue
		}
		return s.saved(ctx, on, p, since, before, began)
	}
}

// saved returns nil when a session whose turn is over saved the checkpoint of a project since a
// time, and nothing more came after that. before is what writtenIn returned at that time.
func (s saver) saved(ctx context.Context, on sessions.OpenSession, p project.Project, since claude.After, before written, began time.Time) error {
	if now, ok := p.Renamed(); ok {
		p = now
	}
	if !since.Recorded || !project.Same(filepath.Dir(since.Readme), p.Dir) {
		return errors.New("its turn ended without a checkpoint of " + p.FullName())
	}
	p, err := project.Load(p.Dir)
	if err != nil {
		return err
	}
	info, err := os.Stat(p.Checkpoint)
	if err != nil {
		return fmt.Errorf("its checkpoint cannot be read: %w", err)
	}
	now, err := writtenIn(p)
	if err != nil {
		return fmt.Errorf("its checkpoint cannot be read: %w", err)
	}
	if info.ModTime().Before(began) || now == before {
		return errors.New("its turn ended, and the checkpoint is still the old one")
	}
	if since.More {
		return errors.New("it went on after the checkpoint")
	}
	prompt, err := until(ctx, func() (claude.Prompt, error) { return s.prompt(on) })
	if err != nil {
		return err
	}
	if prompt.Typed != "" {
		return errors.New("its prompt has text in it now")
	}
	return nil
}

// written is what the checkpoint of a project has: its path in the project, the text of its
// README.md, and when the newest of the other notes beside that was written.
type written struct {
	path, text string
	others     time.Time
}

// writtenIn reads the checkpoint of a project as it is now. Its text goes without the frontmatter,
// which "proj record" and the board write too, whether or not there is a new checkpoint. One that
// is not there is the zero value, and one that cannot be read an error.
func writtenIn(p project.Project) (written, error) {
	now, err := project.Load(p.Dir)
	if errors.Is(err, fs.ErrNotExist) || err == nil && now.Checkpoint == "" {
		return written{}, nil
	}
	if err != nil {
		return written{}, err
	}
	is := written{path: strings.TrimPrefix(now.Checkpoint, now.Dir)}
	text, err := project.ReadNote(now.Checkpoint)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return written{}, err
	}
	is.text = strings.TrimPrefix(string(text), "\ufeff") // a byte order mark, as some editors write
	if rest, has := strings.CutPrefix(is.text, "---"); has {
		if _, body, ends := strings.Cut(rest, "\n---"); ends {
			is.text = body
		}
	}
	notes, err := os.ReadDir(filepath.Dir(now.Checkpoint))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return written{}, err
	}
	for _, note := range notes {
		if info, err := note.Info(); err == nil && filepath.Ext(note.Name()) == ".md" && note.Name() != filepath.Base(now.Checkpoint) && info.ModTime().After(is.others) {
			is.others = info.ModTime()
		}
	}
	return is, nil
}

// lostAfter is how many looks in a row Rex may leave without an answer before a save ends.
const lostAfter = 10

// errLeft is the error for a session that is no longer in its pane.
var errLeft = errors.New("the session is not in it any more")

// look returns a session as it is now. An error that comes with the sessions is about the records
// of workers, and stops no save.
func (s saver) look(ctx context.Context, was sessions.OpenSession) (sessions.OpenSession, error) {
	found, err := until(ctx, s.find)
	if err != nil && found == nil {
		return sessions.OpenSession{}, err
	}
	for _, on := range found {
		if on.Pane == was.Pane && on.Claude == was.Claude {
			return on, nil
		}
	}
	return sessions.OpenSession{}, errLeft
}

// until returns what a function that only reads returns, or the error of the context when that ends
// first. The function goes on then, and nobody hears of its outcome.
func until[T any](ctx context.Context, read func() (T, error)) (T, error) {
	type outcome struct {
		found T
		err   error
	}
	over := make(chan outcome, 1)
	go func() {
		found, err := read()
		over <- outcome{found, err}
	}()
	select {
	case is := <-over:
		return is.found, is.err
	case <-ctx.Done():
		var none T
		return none, ctx.Err()
	}
}
