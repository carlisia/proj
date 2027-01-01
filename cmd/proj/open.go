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
	"slices"
	"strings"
	"syscall"
	"time"
	"uuid"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/integrations/git"
	"github.com/carlisia/rex-proj/internal/integrations/terminal/rex"
	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

func openCmd() *cobra.Command {
	var fresh bool
	cmd := &cobra.Command{
		Use:   "open [NUMBER|WORDS|PATH]",
		Short: "Resume a project's Claude Code session, or start a fresh one",
		Long: "Resume a project's Claude Code session, or start a fresh one.\n\n" +
			"To resume goes on with the same conversation, in its tab when it is open. A\n" +
			"fresh session is another conversation for the same project, which reads the\n" +
			"project's checkpoint first if there is one: the notes that the /proj skill\n" +
			"writes about where the work stands. When the transcript of the session is gone,\n" +
			"the session before it is resumed. A numbered project that has neither starts\n" +
			"fresh by itself.",
		Example: "  proj open 26\n\n" +
			"  # number plus part of the title\n" +
			"  proj open 21 nvim\n\n" +
			"  # in a category that the board did not show last\n" +
			"  proj open work/26\n\n" +
			"  # fresh session that reads the checkpoint first\n" +
			"  proj open 26 --fresh\n\n" +
			"  # pick from the list\n" +
			"  proj open",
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
			if err := open(cmd.OutOrStdout(), sessions.OpenSessions, p, fresh); err != nil {
				return err
			}
			// Outside Rex this is never reached, and the board has no such session.
			if home, err := project.Containing(p); err == nil && home.Inactive() {
				fmt.Fprintf(cmd.OutOrStdout(), "It is inactive, so the board shows its session without the project. To have it on the board, move its folder out of x_inActive, or run: proj activate %s\n", quoted(home.FullName()))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&fresh, "fresh", false, "start a fresh session, which reads the checkpoint first if there is one")
	return cmd
}

// look returns the sessions that are open in Rex, as sessions.OpenSessions does.
type look func() (map[string]sessions.OpenSession, error)

func open(out io.Writer, look look, p project.Project, fresh bool) error {
	if p.Dir != "" {
		// The board can hold a project as it was some seconds ago.
		if now, ok := p.Renamed(); ok {
			p = now
		}
		now, err := project.Load(p.Dir)
		if err != nil {
			// The tab of a session that is open comes to the front whatever the note holds now: that
			// reads and writes none of it. The session is the one that the caller knew of.
			if !fresh && p.Session != "" && rex.Available() {
				if shown, _ := sessions.Switch(look, p.Session); shown {
					fmt.Fprintf(out, "%s is already open; switched to its tab\n", p.FullName())
					return nil
				}
			}
			return err
		}
		p = now
		if _, err := os.Stat(p.Dir); err != nil {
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
	return resume(out, look, p)
}

// switchToStarting switches to the tab that a project was opened in a moment ago, if Claude
// Code still runs there, and reports whether it did. Rex may not list that session yet. When
// Claude Code ended there, or a fresh session is wanted beside a resumed one, the way is clear
// for another tab.
func switchToStarting(out io.Writer, p project.Project, fresh bool) (bool, error) {
	session := p.Session
	if fresh {
		session = "" // the tab of the last one stays
	}
	for _, name := range claimNames(p, session) {
		note, err := lock.Claimed(name, startup)
		if err != nil {
			return false, err
		}
		if note == "" {
			continue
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
		if err := lock.Release(name, note); err != nil {
			return false, err
		}
	}
	return false, nil
}

// freshNote marks the pane of a fresh session in the note of a claim.
const freshNote = "fresh "

func resume(out io.Writer, look look, p project.Project) error {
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
	err := resumeSession(out, look, p, p.Session, "")
	if errors.Is(err, claude.ErrNoTranscript) && p.Previous != "" {
		err = resumeSession(out, look, p, p.Previous, "Resuming the session before the last one: "+noConversation(p))
	}
	if errors.Is(err, claude.ErrNoTranscript) && p.Numbered() {
		err = startFresh(out, p, "Starting fresh: "+noConversation(p))
	}
	if errors.Is(err, claude.ErrNoTranscript) {
		// The ID goes last: it is of no use on the board, which shows the start of a long error.
		return lostError{p, fmt.Errorf("%s: the transcript of its session is gone", p.FullName()), " (session " + p.Session + ")"}
	}
	return err
}

// noConversation is why a project opens with another session than the one on record. The transcript
// of that one can be on another computer that has the same workspace, and Claude Code deletes a
// transcript after as many days as its settings say where the project's sessions run.
func noConversation(p project.Project) string {
	dir := cmp.Or(p.Cwd, p.Dir)
	return "the last session has no conversation on this computer. Either it was never used, it's on another computer, " +
		"or Claude Code deleted it. " + deletes(claude.RetentionIn(dir, git.MainFolder(git.Repository(dir))))
}

// deletes says after how many days Claude Code deletes a conversation, and where that is set. It
// names no file to change where the settings of an organization come first.
func deletes(kept claude.Retention) string {
	file := kept.File
	if home, err := os.UserHomeDir(); err == nil {
		if rest, under := strings.CutPrefix(file, home+string(filepath.Separator)); under {
			file = "~/" + rest
		}
	}
	usual := fmt.Sprintf("Claude Code deletes conversations after %d days by default", claude.DefaultRetention)
	longer := fmt.Sprintf(" To keep them longer, set cleanupPeriodDays in %s.", file)
	switch {
	case kept.Org != "":
		return fmt.Sprintf("%s. Your organization's settings may say otherwise (see %s).", usual, kept.Org)
	case kept.Days == 1:
		return fmt.Sprintf("%s; yours is set to 1 day (cleanupPeriodDays in %s).", usual, file)
	case kept.Days > 0:
		return fmt.Sprintf("%s; yours is set to %d days (cleanupPeriodDays in %s).", usual, kept.Days, file)
	case kept.Unset:
		return usual + ", and you have not changed that." + longer
	}
	return usual + "." + longer
}

// resumeSession switches to a session's tab, or resumes the session when it has none and no
// process of Claude Code has it open. The note is for launch.
func resumeSession(out io.Writer, look look, p project.Project, session, note string) error {
	if rex.Available() {
		open, err := sessions.Switch(look, session)
		if !open && err == nil {
			// A look misses a tab that goes to another Rex session at that moment, and the next has it.
			open, err = sessions.Switch(look, session)
		}
		if open && err == nil {
			fmt.Fprintf(out, "%s is already open; switched to its tab\n", p.FullName())
			sayNote(out, note)
			return nil
		}
		// A tab that closed since Rex listed it leaves the session as one that is not open.
		if err != nil && !errors.Is(err, rex.ErrClosed) {
			return err
		}
	}
	// A second Claude Code on a session writes the same transcript as the first.
	if holder, held := claude.HolderOf(session); held {
		return showHolder(out, look, p, session, note, holder)
	}
	cwd, err := claude.SessionDir(session)
	if err != nil {
		return err
	}
	if cwd = p.Where(cwd); cwd == "" {
		cwd = p.Cwd
	}
	return launch(out, p, cwd, note, session, []string{"claude", "--resume", session}, nil)
}

// showHolder is for a session that a live Claude Code has open while no look lists it as open.
// It switches to the tab of that process where Rex tells which one that is: the tab of a listed
// session whose process is the holder or has its terminal, as after ctrl+z and another "claude" in
// one pane, or the tab that "proj open" made for the session, while its command runs and Rex
// lists no session there. Otherwise the error says what to do, and then where the holder runs:
// the board shows the start of an error that is too long for it.
func showHolder(out io.Writer, look look, p project.Project, session, note string, holder claude.Holder) error {
	said := func(line string) error {
		fmt.Fprintln(out, line)
		sayNote(out, note)
		return nil
	}
	tab := ""
	if rex.Available() {
		tab = ", and Rex lists no tab for it"
		all, err := look()
		if err != nil {
			tab = ", and Rex did not answer, so one of your tabs may have it"
		}
		listed := func() (map[string]sessions.OpenSession, error) { return all, nil }
		made, _ := lock.Claimed("open "+session, math.MaxInt64)
		made = strings.TrimPrefix(made, freshNote)
		for id, open := range all {
			if open.Pane == made {
				made = "" // what runs there by now is another session
			}
			if open.PID <= 0 || open.PID != holder.PID && !holder.SharesTerminal(open.PID) {
				continue
			}
			if shown, err := sessions.Switch(listed, id); !shown || err != nil {
				continue
			}
			if open.PID == holder.PID {
				return said(p.FullName() + " is already open; switched to its tab")
			}
			return said(fmt.Sprintf("%s runs behind another session; switched to that tab\n"+
				"Its process is %d: \"fg\" in that tab brings it back when it is stopped, and \"kill %d\" ends it.",
				p.FullName(), holder.PID, holder.PID))
		}
		if made != "" {
			if shown, err := rex.FocusRunning(made); shown && err == nil {
				return said(p.FullName() + " is already open; switched to its tab")
			}
		}
	}
	how := fmt.Sprintf("go to the terminal of process %d, or end it with \"kill %d\" and open the project again", holder.PID, holder.PID)
	switch {
	case holder.SharesTerminal(os.Getpid()):
		return fmt.Errorf("%s is already running: process %d has its session open in this terminal; "+
			"\"fg\" brings it back when it is stopped, as after ctrl+z", p.FullName(), holder.PID)
	case !holder.HasTerminal():
		how = fmt.Sprintf("process %d has no terminal, as one that an editor or an app started, so end it there, "+
			"or with \"kill %d\", and open the project again", holder.PID, holder.PID)
	}
	return fmt.Errorf("%s is already running%s: %s. Its session is open in %s", p.FullName(), tab, how, holder.Dir)
}

// sayNote prints the note of an open, if there is one. On a terminal its sentences break between
// words, where the terminal itself would break them inside one. A line that is a command to
// paste stays whole.
func sayNote(out io.Writer, note string) {
	if note == "" {
		return
	}
	width := termWidth(out)
	for line := range strings.SplitSeq(note, "\n") {
		if width > 0 && !strings.HasPrefix(line, "proj ") {
			line = betweenWords(line, width)
		}
		fmt.Fprintln(out, line)
	}
}

// betweenWords breaks a line at its spaces, so that no part is wider than width unless one word is.
func betweenWords(line string, width int) string {
	var parts []string
	part := ""
	for word := range strings.FieldsSeq(line) {
		switch {
		case part == "":
			part = word
		case ansi.StringWidth(part)+1+ansi.StringWidth(word) > width:
			parts, part = append(parts, part), word
		default:
			part += " " + word
		}
	}
	return strings.Join(append(parts, part), "\n")
}

// termWidth returns how many columns a terminal has that out writes to, and 0 for anything else.
var termWidth = func(out io.Writer) int {
	if file, is := out.(*os.File); is {
		if width, _, err := term.GetSize(int(file.Fd())); err == nil {
			return width
		}
	}
	return 0
}

// lostError is the error for a recorded session that cannot be resumed. How to go on without it is a
// command in a shell and a key on the board, so each adds its own advice to why.
type lostError struct {
	project project.Project
	why     error
	note    string // goes after the advice
}

func (e lostError) Error() string {
	return e.advise(fmt.Sprintf("proj open %s --fresh", quoted(e.project.FullName())))
}

func (e lostError) Unwrap() error { return e.why }

func (e lostError) advise(how string) string {
	return fmt.Sprintf("%v; %s starts a fresh one%s", e.why, how, e.note)
}

// startFresh records a fresh session as the one to resume, and starts it from the project's
// checkpoint if there is one. Recording comes first, so that no session runs without it. When the
// start then fails, "proj open" goes back to the session before it.
func startFresh(out io.Writer, p project.Project, note string) error {
	if p.Checkpoint == "" && !p.Numbered() {
		return fmt.Errorf("%s is not a numbered project and has no checkpoint to start from", p.FullName())
	}
	if p.Checkpoint != "" {
		if _, err := os.Stat(p.Checkpoint); err != nil {
			// The path goes last: the board shows the start of an error that is too long for it.
			return fmt.Errorf("the checkpoint is not usable; set another with the CLI command \"proj record PATH\": %w", err)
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
	if back := wayBack(root, p); back != "" {
		note = strings.TrimSpace(note + "\n" + back)
	}
	session := uuid.New().String()
	command, start := []string{"claude", "--session-id", session}, p.Dir
	if p.Checkpoint != "" {
		start = filepath.Dir(p.Checkpoint)
		command = append(command, fmt.Sprintf("Continue the work checkpointed in %q. Read that file first, "+
			"then the files it points to as you need them.", p.Checkpoint))
	}
	return launch(out, p, cwd, note, session, command, func() error {
		_, err := project.Record(root, start, session, cwd, resumable)
		return err
	})
}

// wayBack says how to go back to the session that a fresh one replaces on a project, or on the
// one that a folder lies in. It is empty when there is no such session, or none to resume. The
// command is on a line of its own, for the board to show whole.
func wayBack(root string, p project.Project) string {
	p, err := project.Containing(p)
	if err != nil || p.Session == "" || !resumable(p.Session) {
		return ""
	}
	return fmt.Sprintf("to go back to the session before it:\nproj record %s --session %s", quoted(argument(root, p)), p.Session)
}

// argument returns what names a project to a command: its number, with its category, where no
// other project has that, or else its full name. A folder outside the workspace goes by its path, and
// so does a project without a title while its number can mean one in a category that cannot be read.
func argument(root string, p project.Project) string {
	number, _, _ := strings.Cut(p.Name, " ")
	number = project.Project{Category: p.Category, Name: number}.FullName()
	found, elsewhere, unread, _ := find(root, []string{number})
	all := append(found, elsewhere...)
	switch {
	case !slices.ContainsFunc(all, func(o project.Project) bool { return project.Same(o.Dir, p.Dir) }):
		return p.Dir
	case unread != nil && !p.Named(p.Name):
		return p.Dir
	case unread == nil && len(all) == 1:
		return number
	}
	return p.FullName()
}

// startup is how long a new tab gets to show up in Rex as a Claude Code session. Until then,
// opening the project again would start a second one.
const startup = 15 * time.Second

// launch runs a command for a project in a new Rex tab, or in this terminal outside Rex. It
// first calls before, which records a fresh session, unless it is nil. session is the one that
// the command resumes or starts.
func launch(out io.Writer, p project.Project, cwd, note, session string, command []string, before func() error) error {
	if info, err := os.Stat(cwd); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return lostError{p, errors.New("its session ran in a folder that is gone"), " (" + cwd + ")"}
		}
		return lostError{p, errors.New("the session's directory is not usable"), ": " + err.Error()}
	} else if !info.IsDir() {
		return fmt.Errorf("the session's directory is not a directory: %s", cwd)
	}
	if rex.Available() {
		claims, err := claim(claimNames(p, session))
		if taken, ok := errors.AsType[lock.Taken](err); ok {
			return fmt.Errorf("%s was opened %.0f seconds ago and its tab may still be starting; try again in %.0f seconds",
				p.FullName(), taken.Ago.Seconds(), math.Ceil(min(taken.Left, startup).Seconds()))
		}
		if err != nil {
			return err
		}
		defer claims.close()
		if before != nil {
			if err := before(); err != nil {
				claims.release()
				return err
			}
		}
		pane, err := rex.OpenTab(p.Name, cwd, note, command)
		if err != nil {
			// The claims start anew, because Rex can fail to answer after it made the tab.
			_ = claims.note("")
			return fmt.Errorf("%w; if no tab appeared, try again in %.0f seconds", err, startup.Seconds())
		}
		tab := pane
		if before != nil {
			tab = freshNote + pane
		}
		// Without the note, opening the project again has to wait until the claims end.
		_ = claims.note(tab)
		if err := rex.Show(pane); err != nil {
			return fmt.Errorf("opened %s in a new tab; %w", p.FullName(), err)
		}
		fmt.Fprintf(out, "opened %s in a new tab\n", p.FullName())
		sayNote(out, note)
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
		sayNote(out, note+"\n")
	}
	return become(path, command)
}

// become puts a command in the place of this process. It returns only when that fails.
func become(path string, command []string) error {
	return fmt.Errorf("%s did not start: %w", path, syscall.Exec(path, command, os.Environ()))
}
