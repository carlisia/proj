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
	// work, for the user to run. Rex has no such state: the board tells it from the transcript.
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
	groupUnread
	groupWorking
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
	groupUnread:   {"UNREAD", "unread", "+", green},
	groupWorking:  {"WORKING", "working", "*", cyan},
	groupIdle:     {"IDLE", "idle", "o", gray},
	groupUnknown:  {"UNKNOWN", "unknown", "?", gray},
}

// traits are what the board shows of a state. The mark and the word are its badge.
//
// The fill is the share of the hue in the title bar of a card: the more a state calls for the
// user, the more. A card whose fill is 0 has no bar.
type traits struct {
	mark, word string
	hue        hue
	fill       float64
	group      group
	button     string // of its card, which opens the session; empty for a state that waits for nothing
	label      string // in the detail, of what it has for the user; empty for the same
}

// states has every state that the board knows. A state is told apart in no other table.
var states = map[state]traits{
	stateAsks:    {"!", "asks", yellow, 1, groupNeedsYou, answerButton, "Asks"},
	stateCommit:  {"$", "commit ready", purple, 1, groupNeedsYou, commitButton, "Commit"},
	stateFailed:  {"x", "failed", red, 1, groupNeedsYou, failedButton, "Failed"},
	stateUnread:  {"+", "unread", green, 0.42, groupUnread, "", ""},
	stateWorking: {"*", "working", cyan, 0.42, groupWorking, "", ""},
	stateIdle:    {"o", "idle", gray, 0.3, groupIdle, "", ""},
	stateUnknown: {"?", "no report", gray, 0, groupUnknown, "", ""},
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

// clearable reports whether a state is a wait that the user can clear: for an answer or an
// approval, but not a commit to make or a failure.
func (s state) clearable() bool { return s == stateAsks }

// needsYou reports whether a state means that the session can go no further without the user.
func (s state) needsYou() bool { return s.traits().group == groupNeedsYou }

// isOver reports whether a state means that Claude's turn has ended.
func (s state) isOver() bool { return s == stateUnread || s == stateIdle || s == stateUnknown }
