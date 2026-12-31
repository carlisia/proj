// Package sessions finds the Claude Code sessions that are on panes in Rex, and types in them. It
// joins the packages claude and rex, which know nothing of each other.
package sessions

import (
	"cmp"
	"fmt"
	"regexp"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/integrations/terminal/rex"
)

// claudeCode is what Rex has of Claude Code.
var claudeCode = rex.Program{Name: "claude", Resume: "--resume", App: "claude-code"}

// OpenSession is a Claude Code session that is on a pane in Rex.
type OpenSession struct {
	Pane       string // the pane that it is on, by its ID
	Claude     string // the Claude Code session, by its ID, or empty when nothing gives it
	RexSession string // the Rex session that holds the pane
	Tab        string // the tab that holds the pane
	Here       bool   // whether that is the Rex session this process runs in
	Active     bool   // whether its tab is the one that is up in its Rex session
	Front      bool   // whether that tab is up in a Rex app that shows the Rex session, see rex.Pane
	Hidden     bool   // whether the pane does not show in that tab, see rex.Pane
	OnBoard    bool   // whether a board has the focus in that tab, and so gets the keys
	Label      string // the pane's label, or empty when it is one that Rex gives by itself, see rex.Pane
	Dir        string // where Claude Code says it runs, for a session without a Label
	PID        int    // the Claude Code process, or zero when Rex does not say

	// State is what Claude Code reports: idle, working, blocked, done or error. It is empty
	// when there is no report.
	State string

	// Kind says what a blocked session waits for, when Claude Code says: "permission",
	// "question" or "auth".
	Kind string

	// Message goes with the state. For a blocked session it is what Claude Code asks for,
	// such as "approve Bash: go test".
	Message string

	Since time.Time // when the state was reported

	// Beside is what else is in its tab: the other panes there, by their IDs. The pane of this
	// process is none of them, and neither is a floating board.
	Beside []string

	// WithBoard is whether the pane of this process is in its tab.
	WithBoard bool

	// Workers is what the session has running apart from its own turn, such as a server that it
	// started. They can outlast its turn.
	Workers []Worker
}

// Worker is something that a session started and that runs apart from the session's own turn.
type Worker struct {
	Name string

	// State is "working" for a worker that runs, "blocked" for one that waits for an answer,
	// and "idle" for one that is idle between two turns of its own.
	State string

	// Note goes with the state. For a blocked worker it is what the worker waits for, when it
	// says.
	Note string

	// Model is the model that the worker runs on, such as "Opus 5.6". It is empty when no
	// record says.
	Model string

	// Shell is whether the worker is a shell command, which no model runs.
	Shell bool

	// Since is when the worker began, as its record says. A worker that Claude Code reports to
	// Rex has the time of its last report there, which is all that Rex keeps of it. It is
	// zero when no record says.
	Since time.Time

	// Changed is when the worker came to its state. It is zero when no record says, as for a
	// worker that Claude Code reports to Rex.
	Changed time.Time
}

// RexPane returns the pane of the session, for what Rex does with one whatever runs there.
func (p OpenSession) RexPane() rex.Pane {
	return rex.Pane{ID: p.Pane, RexSession: p.RexSession, Tab: p.Tab, Here: p.Here, Active: p.Active, Front: p.Front, Hidden: p.Hidden, OnBoard: p.OnBoard, Label: p.Label, PID: p.PID, Beside: p.Beside, WithBoard: p.WithBoard}
}

// Count returns how many of the session's workers are in a state.
func (p OpenSession) Count(state string) int {
	n := 0
	for _, worker := range p.Workers {
		if worker.State == state {
			n++
		}
	}
	return n
}

// unnamed is the name of a worker that reports none.
const unnamed = "worker"

// shellTask is the form of the ID that Claude Code gives a shell command in the background, a
// monitor that runs one included. The ID of each of its tasks starts with a letter for the
// kind of the task, and b is a shell command.
var shellTask = regexp.MustCompile(`^b[0-9a-z]{8}$`)

// OpenSessions returns the sessions that are open in Rex, keyed by Claude Code session ID. It
// fails when it cannot look into every pane, because a session that is left out looks like
// one that is not open.
//
// Rex names the session of a pane that it can resume. For a pane where Claude Code only
// reports a status, Claude Code names the session of its process, and a pane that neither
// names a session for is keyed by its own ID.
//
// A session that is open in several panes is the key of the first of them, and each other
// one is keyed by its own ID.
func OpenSessions() (map[string]OpenSession, error) { return onPanes(rex.Panes(claudeCode)) }

// Watcher answers OpenSessions again and again through one rex command that stays up. NewWatcher
// makes one, and its Close ends that command.
type Watcher struct{ rex.Watcher }

// NewWatcher returns a Watcher that is ready to use.
func NewWatcher() *Watcher { return &Watcher{rex.Watcher{Program: claudeCode}} }

// OpenSessions is OpenSessions of the package.
func (w *Watcher) OpenSessions() (map[string]OpenSession, error) { return onPanes(w.Panes()) }

// onPanes returns the sessions on the panes that a look found, or its error.
func onPanes(panes []rex.Pane, err error) (map[string]OpenSession, error) {
	if err != nil {
		return nil, err
	}
	sessions := map[string]OpenSession{}
	for _, p := range panes {
		open := OpenSession{Pane: p.ID, RexSession: p.RexSession, Tab: p.Tab, Here: p.Here, Active: p.Active, Front: p.Front, Hidden: p.Hidden, OnBoard: p.OnBoard, Label: p.Label, PID: p.PID, Beside: p.Beside, WithBoard: p.WithBoard}
		if open.Label == "" {
			open.Dir = claude.DirOf(p.PID)
		}
		// The report without an ID is the session's own. One with an ID is of something that
		// the session started.
		own := false
		for _, r := range p.Reports {
			switch {
			case r.ID != "":
				switch r.State {
				case "working":
					open.Workers = append(open.Workers, Worker{Name: cmp.Or(r.Title, r.Message, unnamed), State: r.State, Shell: shellTask.MatchString(r.ID), Since: r.Updated})
				case "blocked":
					// The message of a worker that waits is what it waits for, and so not its name.
					open.Workers = append(open.Workers, Worker{Name: cmp.Or(r.Title, unnamed), State: r.State, Note: r.Message, Shell: shellTask.MatchString(r.ID), Since: r.Updated})
				}
			case !own:
				own = true
				open.State, open.Since, open.Message = r.State, r.Updated, r.Message
				if r.State == "blocked" {
					open.Kind = r.Kind
				}
			}
		}
		if open.Claude = p.Resumes; open.Claude == "" {
			open.Claude = claude.SessionOf(p.PID)
		}
		session := cmp.Or(open.Claude, p.ID)
		// Another pane is under the session already, and this one must not take its place.
		if _, taken := sessions[session]; taken {
			session = p.ID
		}
		sessions[session] = open
	}
	return sessions, nil
}

// Switch brings the pane of a Claude Code session that a look finds to the front, as rex.Switch does.
// It reports false when the look does not find that session. look is OpenSessions, or that of a Watcher.
func Switch(look func() (map[string]OpenSession, error), session string) (open bool, err error) {
	return rex.Switch(func() (rex.Pane, bool, error) {
		all, err := look()
		if err != nil {
			err = fmt.Errorf("cannot tell whether the session is open: %w", err)
		}
		p, open := all[session]
		return p.RexPane(), open, err
	})
}

// Prompt returns the prompt of a session as its pane shows it.
func Prompt(p OpenSession) (prompt claude.Prompt, err error) {
	err = rex.Prompt(p.RexPane(), func(screen string) (found bool) {
		prompt, found = claude.PromptOn(screen)
		return found
	})
	return prompt, err
}

// Type sends a session a message, as the user does who types it in the prompt and presses enter. It
// does so only where that is safe, see rex.Type.
func Type(p OpenSession, message string) error {
	return rex.Type(p.RexPane(), message, func(screen string) (typed string, takes func() error, found bool) {
		prompt, found := claude.PromptOn(screen)
		return prompt.Typed, prompt.Takes, found
	})
}
