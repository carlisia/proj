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
	openButton    = " Open "  // of a session that failed, and in the detail of one that waits for nothing
	workerMark    = "& "      // goes before what a session runs in the background
	minTitleWidth = 12        // that the state leaves to the title of a card on the same line
	cardEdge      = 2         // columns on each side of the text of a card or a line: its outline, and a space
	folderMark    = "/"       // ends the name of a folder on a card, which tells it from a title
	branchMark    = "@ "      // goes before the name of a branch on a card
	clearedNote   = "cleared" // goes beside the state of a session that the user cleared
	waitsNote     = " waits"  // goes after the name of a worker that waits
)

// asked has the button of a card whose session asks, by what it waits for.
var asked = map[string]string{"permission": approveButton, "auth": signInButton}

var spinner = []string{"|", "/", "-", "\\"}

// renderCard draws a project in its column: a card for one whose session is open, and a line for
// any other. A card has its state at the right of the title, with the time that stateSince has,
// or under the title where that is too narrow for both. The picked one is on the ground of what is
// selected, which takes the place of the outline of a card. That has the button of a session that
// needs the user under its text. A card that needs the user or is unread has a stripe, picked or
// not: the left side of its outline, in the color of its state.
func (m model) renderCard(p project.Project, width int, picked bool) string {
	s, isOpen := m.session(p)
	if !isOpen {
		return m.renderClosed(p, width, picked)
	}
	title, muted := titleOf(p), m.muted()
	badge := s.state.traits()
	word := span{badge.mark + " " + badge.word, normal.Foreground(m.strong(s.state.wordHue()))}
	status := []span{word}
	if s.cleared { // before the state, which stays where it is on every card
		status = append([]span{{clearedNote + "  ", muted}}, status...)
	}
	if at := s.stateSince(); !at.IsZero() {
		status = append(status, span{" " + age(time.Since(at)), muted})
	}
	edge, ground := m.lineStyle(), color.Color(nil)
	top, end, bottom := "\u2500\u256e", "\u2502", "\u2500\u256f"
	outline := [3]string{"\u256d", "\u2502", "\u2570"} // above, beside and below the text
	side, left := edge, outline
	if picked {
		ground = m.deepGround()
		edge = normal.Foreground(ground)
		top, end, bottom = "\u2584\u2596", "\u258c", "\u2580\u2598"
		side, left = edge, [3]string{"\u2597", "\u2590", "\u259d"}
	}
	if s.state.needsYou() || s.state == stateUnread {
		side, left = normal.Foreground(m.strong(s.state.traits().hue)), outline
	}
	across := func(line string) string {
		ends := []rune(line)
		return edge.Render(strings.Repeat(string(ends[0]), max(0, width-2)) + string(ends[1]))
	}
	lines := []string{side.Render(left[0]) + across(top)}
	from, to := side.Render(left[1]), edge.Render(end) // the sides of every line of text
	line := func(right []span, text ...span) {
		text, right = append([]span{{" ", normal}}, text...), append(right, span{" ", normal})
		lines = append(lines, from+row(max(0, width-2), ground, text, right)+to)
	}

	inner := max(1, width-2*cardEdge)
	room, beside := inner-rowGap-spanWidth(status), status
	if room < minTitleWidth {
		room, beside = inner, nil
	}
	for i, text := range wrap(title, room, maxTitleLines) {
		if i > 0 {
			beside = nil
		}
		line(beside, span{text, bold})
	}
	if room == inner {
		if spanWidth(status) > inner { // the state alone, for which there is always a line
			status = []span{{ansi.Truncate(word.text, inner, cutMark), word.style}}
		}
		line(status)
	}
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
	return strings.Join(append(lines, side.Render(left[2])+across(bottom)), "\n")
}

// renderClosed draws a project whose session is not open: its title, and at the right what there
// is of a session, with a dash for nothing, or in its place a status that no column has. A long
// title is cut to leave room for that. Only a column too narrow for it and the start of the title
// has the title alone. The footer has what is left out, see withClosedNote.
func (m model) renderClosed(p project.Project, width int, picked bool) string {
	var ground color.Color
	if picked {
		ground = m.deepGround()
	}
	edge, inner := strings.Repeat(" ", cardEdge), max(1, width-2*cardEdge)
	title := titleOf(p)
	room := inner - rowGap - min(lipgloss.Width(title), len("Tid"+cutMark))
	note := "-"
	switch {
	case hasOddStatus(p):
		note = ansi.Truncate(p.Status, max(0, room), cutMark)
	case p.Session != "":
		note = "closed"
	case p.Checkpoint != "":
		note = "checkpoint"
	}
	if taken := lipgloss.Width(note); taken == 0 || taken > room {
		note = ""
	} else {
		inner -= rowGap + taken
	}
	title = ansi.Truncate(title, inner, cutMark)
	return row(width, ground, []span{{edge + title, normal}}, []span{{note, m.muted()}, {edge, normal}})
}

// withClosedNote adds to the name of what is selected, in the footer, what there is to say about a
// project whose session is not open: what there is of a session and what openKey does with it, a
// status that no column has, and the folder. In a room too small for that, what there is of a
// session goes first, which the project's line has too, and then the name is cut, to no less than
// minNameWidth. The line has a dash for noSession, so that goes only after the name is cut.
func (m model) withClosedNote(name string, room int) string {
	p := m.selected()
	if p == nil || m.view != projectsView {
		return name
	}
	if _, isOpen := m.session(*p); isOpen {
		return name
	}
	is, does := noSession+", ", openKey+" starts one"
	if p.Session != "" {
		is, does = "session closed, ", openKey+" resumes it"
	} else if p.Checkpoint != "" {
		is, does = "checkpoint only, ", openKey+" starts a session from it"
	}
	if lipgloss.Width(name+keyGap+is+does) > room {
		if p.Session != "" || p.Checkpoint != "" || room-len(keyGap+is+does) < minNameWidth {
			is = ""
		}
	}
	if left := room - len(keyGap+is+does); left >= minNameWidth {
		name = ansi.Truncate(name, left, cutMark)
	}
	told := []string{"", is + does}
	if hasOddStatus(*p) {
		told = append(told, p.Status)
	}
	if place := locationOf(*p, claude.Activity{}, titleOf(*p)); place != "" {
		told = append(told, place)
	}
	return name + dim.Render(strings.Join(told, keyGap))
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
// A session that has left the folder where it started shows no branch: the one it has is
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

// sessionLines is what a card shows about its open session: what Claude asks for, or what it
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
	case s.state.isOver() && did.Goal+did.Next+did.StaleNext != "":
		// The goal of the session comes first, from its recap. Under it goes the next
		// step that the recap names, or else what Claude said last.
		if did.Goal != "" {
			lines = append(lines, recapLines(goalLabel, goal(did.Goal), normal, width, maxGoalLines)...)
		}
		next := did.Next
		if did.StaleNext != "" {
			next = staleNext + " " + did.StaleNext
		}
		if next != "" {
			return append(lines, recapLines(nextLabel, next, m.muted(), width, maxNextLines)...)
		}
		if did.Text != "" {
			for _, text := range wrap(did.Text, width, maxNextLines) {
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

// recapLines is what a recap says under a label, as lines of a card: the label in bold before the
// text, which has a style of its own.
func recapLines(label, text string, style lipgloss.Style, width, most int) [][]span {
	label += ":"
	var lines [][]span
	for i, line := range wrap(label+" "+text, width, most) {
		if rest, found := strings.CutPrefix(line, label); i == 0 && found {
			lines = append(lines, []span{{label, bold}, {rest, style}})
			continue
		}
		lines = append(lines, []span{{line, style}})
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
