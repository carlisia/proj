package board

import (
	"cmp"
	"fmt"
	"image/color"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/project"
)

const (
	answerButton  = " Answer "
	approveButton = " Approve "
	signInButton  = " Sign in "
	commitButton  = " Commit "
	failedButton  = " Open "
	workerMark    = "& " // goes before what a session runs in the background
	cardEdge      = 2    // columns left of a card's text: the stripe of its state, and a space
	folderMark    = "/"  // ends the name of a folder on a card, which tells it from a title
	branchMark    = "@ " // goes before the name of a branch on a card
	nextLead      = "Next: "
	clearedNote   = "cleared" // goes after the state of a session that the user cleared
	waitsNote     = " waits"  // goes after the name of a worker that waits
)

// asked has the button of a card whose session asks, by what it waits for.
var asked = map[string]string{"permission": approveButton, "auth": signInButton}

var spinner = []string{"|", "/", "-", "\\"}

// pulse is the mark of a session that rests while what it started still works: a dot that
// goes up and comes down, before the count of its workers. Its ink is that of workerMark, faint.
// Each frame is one byte, as those of the spinner are, and lasts pulsePace turns of it.
var pulse = []string{".", ":", "'", ":"}

// pulsePace is no multiple of the spinner's frames, so that pulsePace turns on, both marks
// are other characters than they are now. That is how draw finds them on the board.
const pulsePace = 3

// beat returns the frame of the pulse at the model's turn of the spinner.
func (m model) beat() string { return pulse[m.frame/pulsePace%len(pulse)] }

// renderCard draws a card, and an empty line below it. One whose session is open has a ground of
// its own, and a stripe at its left when it needs the user or is unread. The picked one has
// another ground, and under its text the button of a session that needs the user.
func (m model) renderCard(p project.Project, width int, picked bool) string {
	s, isOpen := m.session(p)
	title, name, right := p.Name, normal, []span(nil)
	if parts := namePattern.FindStringSubmatch(p.Name); parts != nil && parts[2] != "" {
		title = parts[2]
	}
	var ground color.Color
	stripe, muted := normal, m.muted()
	if isOpen {
		name = bold
		if m.background != nil {
			ground = m.ink(body)
		}
		if s.state.needsYou() || s.state == stateUnread {
			stripe = normal.Background(m.strong(s.state.cardHue()))
		}
		if !s.since.IsZero() {
			right = []span{{" " + age(time.Since(s.since)), muted}}
		}
	}
	if picked {
		ground = m.deepGround()
	}
	var lines []string
	line := func(right []span, left ...span) {
		edge := []span{{" ", stripe}, {strings.Repeat(" ", cardEdge-1), normal}}
		lines = append(lines, row(width, ground, append(edge, left...), append(right, span{" ", normal})))
	}

	inner := max(1, width-cardEdge-1)
	for i, text := range wrap(title, max(1, inner-spanWidth(right)), maxTitleLines) {
		if i > 0 {
			right = nil
		}
		line(right, span{text, name})
	}
	place := locationOf(p, s.did, title)
	if isOpen {
		badge := s.state.traits()
		status := []span{{badge.mark + " " + badge.word, normal.Foreground(m.strong(s.state.wordHue()))}}
		if s.cleared {
			status = append(status, span{"  " + clearedNote, muted})
		}
		line(nil, status...)
		for _, spans := range m.sessionLines(s, inner) {
			line(nil, spans...)
		}
		if s.tab != "" {
			place = strings.TrimSpace(s.tab + "  " + place)
		}
	} else {
		note := noSession
		if p.Session != "" {
			note = "session saved"
		} else if p.Checkpoint != "" {
			note = "checkpoint only"
		}
		if p.Status != "" && columnOf(p.Status) == unsorted {
			note = p.Status + ", " + note
		}
		line(nil, span{note, muted})
	}
	if place != "" {
		line(nil, span{place, muted})
	}
	if label := s.button(); picked && isOpen && label != "" {
		line(nil)
		line(nil, span{label, normal.Foreground(m.ink(solid)).Background(m.ink(paper))}, span{"  " + openKey, muted})
	}
	return strings.Join(lines, "\n") + "\n"
}

// folderOf names the directory that a card's session works in: the one it was started in, or
// else the one of its latest step. It is empty when that is unknown, and when it is the
// project's own folder, which the card names already.
func folderOf(p project.Project, did claude.Activity) string {
	dir := cmp.Or(p.Cwd, did.Dir)
	if dir == "" || filepath.Clean(dir) == p.Dir {
		return ""
	}
	if name := filepath.Base(dir); name != "." && name != string(filepath.Separator) {
		return claude.Shown(name)
	}
	return ""
}

// locationOf is where a card's session is: the folder that its session works in, unless the
// title names that folder already, and the branch that the folder is on, as in "proj/ @ main".
// A session that has left the folder where it started tells no branch: the one it tells is
// that of where it is now. The line is empty when the card has no folder to name.
func locationOf(p project.Project, did claude.Activity, title string) string {
	folder := folderOf(p, did)
	if folder == "" {
		return ""
	}
	var parts []string
	if !strings.EqualFold(folder, title) {
		parts = append(parts, folder+folderMark)
	}
	if did.Branch != "" && (p.Cwd == "" || filepath.Clean(p.Cwd) == filepath.Clean(did.Dir)) {
		parts = append(parts, branchMark+did.Branch)
	}
	return strings.Join(parts, " ")
}

// sessionLines is what a card tells about its open session: what Claude asks for, or what it
// said last, and what runs in the background.
func (m model) sessionLines(s session, width int) [][]span {
	did := s.did
	var lines [][]span
	switch {
	case s.state.needsYou(), s.cleared:
		// What a cleared session asks stays on its card, for the user to answer later.
		for _, text := range wrap(s.asks(), width, maxAskLines) {
			lines = append(lines, []span{{text, normal}})
		}
		lines = append(lines, m.workerLines(s, width)...)
	case s.state == stateWorking:
		for _, text := range wrap(did.Text, width, maxSaidLines) {
			lines = append(lines, []span{{text, normal}})
		}
		lines = append(lines, m.workerLines(s, width)...)
	case s.state.isOver() && did.Goal+did.Next != "":
		// The goal of the session comes first, from its recap. Under it goes the next
		// step that the recap names, or else what Claude said last, which is newer then.
		if did.Goal != "" {
			for _, text := range wrap(did.Goal, width, maxGoalLines) {
				lines = append(lines, []span{{text, normal}})
			}
		}
		under := did.Text
		if did.Next != "" {
			under = nextLead + did.Next
		}
		for i, text := range wrap(under, width, maxNextLines) {
			label, rest, cut := strings.Cut(text, " ")
			switch {
			case under == "":
			case i == 0 && cut && did.Next != "":
				lines = append(lines, []span{{label + " ", bold}, {rest, m.muted()}})
			default:
				lines = append(lines, []span{{text, m.muted()}})
			}
		}
	case did.Text != "":
		for _, text := range wrap(did.Text, width, maxSaidLines) {
			lines = append(lines, []span{{text, normal}})
		}
	}
	return lines
}

// workerLines names what a session runs in the background, one to a line, and counts those
// that it has no line for. A worker that waits comes first and says so, and one that rests
// has no line.
func (m model) workerLines(s session, width int) [][]span {
	var names []string
	for _, worker := range s.workers {
		switch {
		case state(worker.State) != stateAsks:
		case worker.Note == "":
			names = append(names, worker.Name+waitsNote)
		default:
			names = append(names, worker.Name+waitsNote+": "+worker.Note)
		}
	}
	for _, worker := range s.workers {
		if state(worker.State) == stateWorking {
			names = append(names, worker.Name)
		}
	}
	var lines [][]span
	for i, name := range names {
		if rest := len(names) - i; i == maxWorkerLines-1 && rest > 1 {
			lines = append(lines, []span{{fmt.Sprintf("%s%d more in the background", workerMark, rest), m.muted()}})
			break
		}
		lines = append(lines, []span{{ansi.Truncate(workerMark+name, width, "..."), m.muted()}})
	}
	return lines
}
