package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"uuid"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/rex"
)

func openCmd() *cobra.Command {
	var fresh bool
	cmd := &cobra.Command{
		Use:   "open [NUMBER|WORDS|PATH]",
		Short: "Reopen a project's Claude Code session, or start a new one from its checkpoint",
		Example: "  proj open 26\n" +
			"  proj open 21 nvim       # number plus part of the title\n" +
			"  proj open work/26       # in a category that the board did not show last\n" +
			"  proj open 26 --fresh    # new session that reads the checkpoint\n" +
			"  proj open               # pick from the list",
		ValidArgsFunction: completeProject,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := choose(cmd.InOrStdin(), cmd.ErrOrStderr(), args)
			if err != nil {
				return err
			}
			// A folder inside a project is a checkpoint to start from, and has no session to resume.
			if !fresh {
				if p, err = project.Containing(p); err != nil {
					return err
				}
			}
			if err := open(cmd.OutOrStdout(), p, fresh); err != nil {
				return err
			}
			// Opening it twice can switch to the session that the first time started.
			if now, err := project.Load(p.Dir); err != nil || !fresh || p.Session == "" || now.Session == p.Session {
				return nil
			}
			if _, err := claude.SessionDir(p.Session); err == nil {
				fmt.Fprintf(cmd.OutOrStdout(), "to go back to the session before it: proj record %q --session %s\n", p.FullName(), p.Session)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&fresh, "fresh", false, "start a new session from the checkpoint")
	return cmd
}

func open(out io.Writer, p project.Project, fresh bool) error {
	if p.Dir != "" {
		// The board can hold a project as it was some seconds ago.
		if now, ok := p.Renamed(); ok {
			p = now
		}
		if _, err := os.Stat(p.Dir); err != nil {
			return err
		}
		var err error
		if p, err = project.Load(p.Dir); err != nil {
			return err
		}
	}
	if rex.Available() {
		if switched, err := switchToStarting(out, p, fresh); switched || err != nil {
			return err
		}
	}
	if fresh {
		return startFresh(out, p, "")
	}
	return resume(out, p)
}

// switchToStarting switches to the tab that a project was opened in a moment ago, if Claude
// Code still runs there, and reports whether it did. Rex may not list that session yet. When
// Claude Code ended there, or a fresh session is wanted beside a resumed one, the way is clear
// for another tab.
func switchToStarting(out io.Writer, p project.Project, fresh bool) (bool, error) {
	note, err := lock.Claimed(claimName(p), startup)
	if err != nil || note == "" {
		return false, err
	}
	pane, wasFresh := strings.CutPrefix(note, freshNote)
	if !fresh || wasFresh {
		if switched, err := rex.FocusRunning(pane); err != nil {
			return false, fmt.Errorf("%s was just opened, but its tab could not be shown: %w", p.FullName(), err)
		} else if switched {
			fmt.Fprintf(out, "%s was just opened; switched to its tab\n", p.FullName())
			return true, nil
		}
	}
	return false, lock.Release(claimName(p), note)
}

// freshNote marks the pane of a fresh session in the note of a claim.
const freshNote = "fresh "

// claimName is what keeps a project, or a session without one, from being opened twice.
func claimName(p project.Project) string { return "open " + cmp.Or(p.Dir, p.Session) }

func resume(out io.Writer, p project.Project) error {
	if p.Session == "" {
		// Any other folder, such as a repository, gets no session and no frontmatter unasked.
		if !p.Numbered() {
			return fmt.Errorf("%s is not a numbered project and has no recorded session", p.FullName())
		}
		if err := startFresh(out, p, ""); err != nil {
			return err
		}
		fmt.Fprintln(out, "(its first recorded session)")
		return nil
	}
	err := resumeSession(out, p, p.Session, "")
	if errors.Is(err, claude.ErrNoTranscript) && p.Previous != "" {
		err = resumeSession(out, p, p.Previous,
			fmt.Sprintf("This is the session before %s, which has no transcript.", p.Session))
	}
	if errors.Is(err, claude.ErrNoTranscript) && p.Numbered() {
		err = startFresh(out, p, fmt.Sprintf("This is a new session, because session %s has no transcript.", p.Session))
	}
	if errors.Is(err, claude.ErrNoTranscript) {
		return fmt.Errorf("%s: the transcript of session %s is gone; %s",
			p.FullName(), p.Session, freshAdvice(p))
	}
	return err
}

// resumeSession switches to a session's tab, or resumes the session when it has none. The note
// is for launch.
func resumeSession(out io.Writer, p project.Project, session, note string) error {
	if rex.Available() {
		sessions, err := rex.OpenSessions()
		if err != nil {
			return fmt.Errorf("cannot tell whether the session is open: %w", err)
		}
		if on, open := sessions[session]; open {
			err := rex.Focus(on)
			if err == nil {
				fmt.Fprintf(out, "%s is already open; switched to its tab\n", p.FullName())
				if note != "" {
					fmt.Fprintln(out, note)
				}
				return nil
			}
			// A tab that closed since Rex listed it leaves the session as one that is not open.
			if !errors.Is(err, rex.ErrClosed) {
				return err
			}
		}
	}
	cwd, err := claude.SessionDir(session)
	if err != nil {
		return err
	}
	if cwd = p.Where(cwd); cwd == "" {
		cwd = p.Cwd
	}
	return launch(out, p, cwd, note, []string{"claude", "--resume", session}, nil)
}

// freshAdvice says how to go on without the recorded session.
func freshAdvice(p project.Project) string {
	return fmt.Sprintf("proj open %q --fresh starts a new one", p.FullName())
}

// startFresh records a new session as the one to resume, and starts it from the project's
// checkpoint if there is one. Recording comes first, so that no session runs without it. When the
// start then fails, "proj open" goes back to the session before it.
func startFresh(out io.Writer, p project.Project, note string) error {
	if p.Checkpoint == "" && !p.Numbered() {
		return fmt.Errorf("%s is not a numbered project and has no checkpoint to start from", p.FullName())
	}
	if p.Checkpoint != "" {
		if _, err := os.Stat(p.Checkpoint); err != nil {
			return fmt.Errorf("the checkpoint is not usable: %w; set another with \"proj record PATH\"", err)
		}
	}
	cwd := p.Cwd
	if cwd == "" && p.Session != "" {
		// Without a transcript the project folder is the best place left to start in.
		cwd, _ = claude.SessionDir(p.Session)
		cwd = p.Where(cwd)
	}
	if info, err := os.Stat(cwd); err != nil || !info.IsDir() {
		if cwd != "" {
			note = strings.TrimSpace(fmt.Sprintf("%s\n%s is gone, so this starts in the project folder.", note, cwd))
		}
		cwd = p.Dir
	}
	root, err := project.Root()
	if err != nil {
		return err
	}
	session := uuid.New().String()
	command, start := []string{"claude", "--session-id", session}, p.Dir
	if p.Checkpoint != "" {
		start = filepath.Dir(p.Checkpoint)
		command = append(command, fmt.Sprintf("Continue the work checkpointed in %q. Read that file first, "+
			"then the files it points to as you need them.", p.Checkpoint))
	}
	return launch(out, p, cwd, note, command, func() error {
		_, err := project.Record(root, start, session, cwd, resumable)
		return err
	})
}

// startup is how long a new tab gets to show up in Rex as a Claude Code session. Until then,
// opening the project again would start a second one.
const startup = 15 * time.Second

// launch runs a command for a project in a new Rex tab, or in this terminal outside Rex. It
// first calls before, which records a fresh session, unless it is nil.
func launch(out io.Writer, p project.Project, cwd, note string, command []string, before func() error) error {
	if info, err := os.Stat(cwd); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("its session ran in a folder that is gone; %s (%s)", freshAdvice(p), cwd)
		}
		return fmt.Errorf("the session's directory is not usable: %w; %s", err, freshAdvice(p))
	} else if !info.IsDir() {
		return fmt.Errorf("the session's directory is not a directory: %s", cwd)
	}
	if rex.Available() {
		err := lock.Claim(claimName(p), startup)
		if taken, ok := errors.AsType[lock.Taken](err); ok {
			return fmt.Errorf("%s was opened %.0f seconds ago and its tab may still be starting; try again in %.0f seconds",
				p.FullName(), taken.Ago.Seconds(), math.Ceil(taken.Left.Seconds()))
		}
		if err != nil {
			return err
		}
		if before != nil {
			if err := before(); err != nil {
				_ = lock.Release(claimName(p), "")
				return err
			}
		}
		pane, err := rex.OpenTab(p.Name, cwd, note, command)
		if err != nil {
			// The claim stays, because Rex can fail to answer after it made the tab.
			return fmt.Errorf("%w; if no tab appeared, try again in %.0f seconds", err, startup.Seconds())
		}
		claim := pane
		if before != nil {
			claim = freshNote + pane
		}
		// Without the note, opening the project again has to wait until the claim ends.
		_ = lock.Note(claimName(p), claim)
		if err := rex.Show(pane); err != nil {
			return fmt.Errorf("opened %s in a new tab; %w", p.FullName(), err)
		}
		fmt.Fprintf(out, "opened %s in a new tab\n", p.FullName())
		if note != "" {
			fmt.Fprintln(out, note)
		}
		return nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("run this in a Rex tab or an interactive terminal")
	}
	path, err := exec.LookPath(command[0])
	if err != nil {
		return fmt.Errorf("opening a project needs Claude Code: %w", err)
	}
	if err := os.Chdir(cwd); err != nil {
		return err
	}
	if before != nil {
		if err := before(); err != nil {
			return err
		}
	}
	if note != "" {
		fmt.Fprintf(out, "%s\n\n", note)
	}
	return syscall.Exec(path, command, os.Environ())
}
