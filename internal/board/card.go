package board

import (
	"cmp"
	"fmt"
	"image/color"
	"path/filepath"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/project"
)

const (
	answerButton  = " Answer "
	approveButton = " Approve "
	signInButton  = " Sign in "
	commitButton  = " Commit "
	openButton    = " Open " // of a session that failed, and in the detail of one that waits for nothing
	workerMark    = "& "     // goes before what a session runs in the background
	cardEdge      = 2        // columns on each side of the text of a card or a line: its outline, and a space
	folderMark    = "/"      // ends the name of a folder on a card, which tells it from a title
	branchMark    = "@ "     // goes before the name of a branch on a card
	nextLead      = "Next: "
	clearedNote   = "cleared" // goes after the state of a session that the user cleared
	waitsNote     = " waits"  // goes after the name of a worker that waits
)

// asked has the button of a card whose session asks, by what it waits for.
var asked = map[string]string{"permission": approveButton, "auth": signInButton}

var spinner = []string{"|", "/", "-", "\\"}

// renderCard draws a project in its column: a card for one whose session is open, and a line for
// any other. The picked one is on the ground of what is selected, which takes the place of the
// outline of a card. That has the button of a session that needs the user under its text. A card
// that needs the user or is unread has a stripe for its left side, picked or not.
func (m model) renderCard(p project.Project, width int, picked bool) string {
	s, isOpen := m.session(p)
	if !isOpen {
		return m.renderClosed(p, width, picked)
	}
	title, muted := titleOf(p), m.muted()
	var right []span
	if !s.since.IsZero() {
		right = []span{{" " + age(time.Since(s.since)), muted}}
	}
	edge, ground := m.lineStyle(), color.Color(nil)
	top, end, bottom := "\u2500\u256e", "\u2502", "\u2500\u256f"
	left := [3]string{"\u256d", "\u2502", "\u2570"} // above, beside and below the text
	if picked {
		ground = m.deepGround()
		edge = normal.Foreground(ground)
		top, end, bottom = "\u2584\u2596", "\u258c", "\u2580\u2598"
		left = [3]string{"\u2597", "\u2590", "\u259d"}
	}
	for i := range left {
		left[i] = edge.Render(left[i])
	}
	if s.state.needsYou() || s.state == stateUnread {
		// It starts and ends in the middle of a cell, as the outline and the ground do, which
		// keeps it from the stripe of the next card.
		hue := m.strong(s.state.traits().hue)
		ink := normal.Foreground(hue)
		left = [3]string{ink.Render("\u2584"), normal.Background(hue).Render(" "), ink.Render("\u2580")}
	}
	across := func(line string) string {
		ends := []rune(line)
		return edge.Render(strings.Repeat(string(ends[0]), max(0, width-2)) + string(ends[1]))
	}
	lines := []string{left[0] + across(top)}
	line := func(right []span, text ...span) {
		text, right = append([]span{{" ", normal}}, text...), append(right, span{" ", normal})
		lines = append(lines, left[1]+row(max(0, width-2), ground, text, right)+edge.Render(end))
	}

	inner := max(1, width-2*cardEdge)
	for i, text := range wrap(title, max(1, inner-spanWidth(right)), maxTitleLines) {
		if i > 0 {
			right = nil
		}
		line(right, span{text, bold})
	}
	badge := s.state.traits()
	status := []span{{badge.mark + " " + badge.word, normal.Foreground(m.strong(s.state.wordHue()))}}
	if s.cleared {
		status = append(status, span{"  " + clearedNote, muted})
	}
	line(nil, status...)
	for _, spans := range m.sessionLines(s, inner) {
		line(nil, spans...)
	}
	place := locationOf(p, s.did, title)
	if s.tab != "" {
		place = strings.TrimSpace(s.tab + "  " + place)
	}
	if place != "" {
		line(nil, span{place, muted})
	}
	if label := s.button(); picked && label != "" {
		line(nil)
		line(nil, span{label, normal.Foreground(m.ink(solid)).Background(m.ink(paper))}, span{"  " + openKey, muted})
	}
	return strings.Join(append(lines, left[2]+across(bottom)), "\n")
}

// renderClosed draws a project whose session is not open: its title, and at the right what there
// is of a session, or in its place a status that no column has. The title goes first in a narrow
// column. The footer has what is left out, see closedNote.
func (m model) renderClosed(p project.Project, width int, picked bool) string {
	var ground color.Color
	if picked {
		ground = m.deepGround()
	}
	note := ""
	switch {
	case hasOddStatus(p):
		note = p.Status
	case p.Session != "":
		note = "saved"
	case p.Checkpoint != "":
		note = "checkpoint"
	}
	edge, inner := strings.Repeat(" ", cardEdge), max(1, width-2*cardEdge)
	title := ansi.Truncate(titleOf(p), inner, cutMark)
	if lipgloss.Width(title)+2+lipgloss.Width(note) > inner {
		note = ""
	}
	return row(width, ground, []span{{edge + title, normal}}, []span{{note, m.muted()}, {edge, normal}})
}

// closedNote is what the footer tells of a selected project whose session is not open: what there
// is of a session, a status that no column has, and the folder. It is empty for any other.
func (m model) closedNote() string {
	p := m.selected()
	if p == nil || m.view != projectsView {
		return ""
	}
	if _, isOpen := m.session(*p); isOpen {
		return ""
	}
	told := []string{"", noSession}
	if p.Session != "" {
		told[1] = "session saved"
	} else if p.Checkpoint != "" {
		told[1] = "checkpoint only"
	}
	if hasOddStatus(*p) {
		told = append(told, p.Status)
	}
	if place := locationOf(*p, claude.Activity{}, titleOf(*p)); place != "" {
		told = append(told, place)
	}
	return strings.Join(told, keyGap)
}

// hasOddStatus reports whether a project has a status that is not that of a column.
func hasOddStatus(p project.Project) bool { return p.Status != "" && columnOf(p.Status) == unsorted }

// titleOf is the name of a project without its number, or the number where it has nothing else.
func titleOf(p project.Project) string {
	if parts := namePattern.FindStringSubmatch(p.Name); parts != nil && parts[2] != "" {
		return parts[2]
	}
	return p.Name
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
		for _, text := range wrap(s.preview(), width, maxAskLines) {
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
// has no line. There is none for a session whose workers do not show, see showsWorkers.
func (m model) workerLines(s session, width int) [][]span {
	if !s.showsWorkers() {
		return nil
	}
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
