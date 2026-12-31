package board

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// state is what a session does, as the board tells it apart. A report of Claude Code has
// one of them as its own word, and any other word is a state that the board does not know.
// The workers that a session started have the same ones.
type state string

const (
	stateAsks    state = "blocked" // it waits for an answer, an approval or a sign-in
	stateFailed  state = "error"
	stateUnread  state = "done" // its turn is over, and the user has not looked at it since
	stateWorking state = "working"
	stateIdle    state = "idle"

	// stateCommit is the state of a session whose turn ended with a command that commits its
	// work, for the user to run. Rex has no such state: the board reads it from the transcript.
	stateCommit state = "commit"

	// stateUnknown is the state of a session that Rex has no report of. What it does is not
	// known: it can be at work, or need the user.
	stateUnknown state = ""
)

// group is a part of the list of sessions: those in one kind of state.
type group int

// The groups, from the top of the list.
const (
	groupNeedsYou group = iota
	groupWorking
	groupUnread
	groupIdle
	groupUnknown
)

// groups has what the board shows of each group.
var groups = []struct {
	title string // of its heading in the list
	name  string // in the counts of the header
	mark  string
	hue   hue
}{
	groupNeedsYou: {"NEEDS YOU", "needs you", "!", yellow},
	groupWorking:  {"WORKING", "working", "*", cyan},
	groupUnread:   {"UNREAD", "unread", "+", green},
	groupIdle:     {"IDLE", "idle", "o", slate},
	groupUnknown:  {"UNKNOWN", "unknown", "?", slate},
}

// traits are what the board shows of a state. The mark and the word are its badge.
type traits struct {
	mark, word string
	hue        hue
	group      group
	button     string // of its card, which opens the session; empty for a state that waits for nothing
}

// states has every state that the board knows. A state is told apart in no other table.
var states = map[state]traits{
	stateAsks:    {"!", "asks", yellow, groupNeedsYou, answerButton},
	stateCommit:  {"$", "commit ready", yellow, groupNeedsYou, commitButton},
	stateFailed:  {"x", "failed", red, groupNeedsYou, openButton},
	stateUnread:  {"+", "unread", green, groupUnread, ""},
	stateWorking: {"*", "working", cyan, groupWorking, ""},
	stateIdle:    {"o", "idle", slate, groupIdle, ""},
	stateUnknown: {"?", "no report", slate, groupUnknown, ""},
}

// traits returns what the board shows of a state. One that the board does not know has its
// own name on the badge, as in "? paused", since it may be one that needs the user.
func (s state) traits() traits {
	if known, ok := states[s]; ok {
		return known
	}
	unknown := states[stateUnknown]
	unknown.word = ansi.Truncate(strings.Join(strings.Fields(ansi.Strip(string(s))), " "), 16, "...")
	return unknown
}

// wordHue is the color of the mark and the word of a state, which for a failure is not that of its
// stripe.
func (s state) wordHue() hue {
	if s == stateFailed {
		return coral
	}
	return s.traits().hue
}

// clearable reports whether a state is a wait that the user can clear: for an answer, an
// approval or a commit to make, but not a failure.
func (s state) clearable() bool { return s == stateAsks || s == stateCommit }

// needsYou reports whether a state means that the session can go no further without the user.
func (s state) needsYou() bool { return s.traits().group == groupNeedsYou }

// isOver reports whether a state means that Claude's turn has ended.
func (s state) isOver() bool { return s == stateUnread || s == stateIdle || s == stateUnknown }

// kindQuestion is the sessions.OpenSession.Kind of a session that asks in plain text.
const kindQuestion = "question"
