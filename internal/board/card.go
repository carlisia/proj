package board

import (
	"cmp"
	"errors"
	"fmt"
	"image/color"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/text"
)

const (
	answerButton  = " Answer "
	approveButton = " Approve "
	signInButton  = " Sign in "
	commitButton  = " Commit "
	openButton    = " Open "                    // of a session that failed, and in the detail of one that waits for nothing
	workerMark    = "& "                        // goes before a worker of a session
	minTitleWidth = 12                          // that the state leaves to the title of a card on the same line
	cardEdge      = 2                           // columns on each side of the text of a card or a line: its outline, and a space
	folderMark    = "/"                         // ends the name of a folder on a card, which tells it from a title
	branchMark    = "@ "                        // goes before the name of a branch on a card
	clearedNote   = "cleared"                   // goes beside the state of a session that the user cleared
	savesNote     = "closes after a checkpoint" // the same, of one whose tab does
	closesNote    = "closes"                    // savesNote on a card
	waitsNote     = " waits"                    // goes after the name of a worker that waits
)

// asked has the button of a card whose session asks, by what it waits for.
var asked = map[string]string{"permission": approveButton, "auth": signInButton}

var spinner = []string{"|", "/", "-", "\\"}

// renderCard draws a project in its column: a card for one whose session is open, and a line for
// any other. A line that is picked is on the ground of what is selected.
func (m model) renderCard(p project.Project, width int, picked bool) string {
	s, isOpen := m.session(p)
	if !isOpen {
		return m.renderClosed(p, width, picked)
	}
	lines, _ := m.drawCard(p, s, width, picked)
	return strings.Join(lines, "\n")
}

// drawCard draws the card of a project with its session, and returns its text beside it, a row for
// each line, to copy from. A card has its state at the right of the title, with the time that
// stateSince has, or under the title where that is too narrow for both. The left side of its outline
// is a stripe in the color of its state. That of the picked one is heavier, its other sides are
// bright, and what is inside is on deepGround. The outline is not: a line runs through the middle
// of its cells, so a ground there would show outside it and touch the card above or below. Under its
// text it has its cardActions, see hasButton.
func (m model) drawCard(p project.Project, s session, width int, picked bool) (lines []string, texts [][]span) {
	title, muted := titleOf(p), m.muted()
	badge := s.state.traits()
	word := span{badge.mark + " " + badge.word, normal.Foreground(m.strong(s.state.wordHue()))}
	status := []span{word}
	if m.saves(s) {
		status = append([]span{{closesNote + "  ", muted}}, status...)
	} else if s.cleared { // before the state, which stays where it is on every card
		status = append([]span{{clearedNote + "  ", muted}}, status...)
	}
	if at := s.stateSince(); !at.IsZero() {
		status = append(status, span{" " + age(m.sinceShown(at)), muted})
	}
	side, edge := normal.Foreground(m.strong(badge.hue)), m.lineStyle()
	top, stripe, bottom := "\u256d", "\u2502", "\u2570"
	topEnd, bottomEnd := "\u256e", "\u256f"
	var ground color.Color
	if picked {
		ground = m.deepGround()
		edge = m.brightStyle()
		top, stripe, bottom = "\u250e", "\u2503", "\u2516"
		topEnd, bottomEnd = "\u2510", "\u2518" // square, as no heavy corner is round
	}
	across := strings.Repeat("\u2500", max(0, width-2))
	lines = []string{paint(side, top) + paint(edge, across+topEnd)}
	from, to := paint(side, stripe), paint(edge, "\u2502") // the sides of every line of text
	inner := max(1, width-2*cardEdge)
	line := func(right []span, text ...span) {
		texts = append(texts, asideOf(inner, text, right))
		text, right = append([]span{{" ", normal}}, text...), append(right, span{" ", normal})
		lines = append(lines, from+row(max(0, width-2), ground, text, right)+to)
	}

	room, beside := inner-rowGap-spanWidth(status), status
	if room < minTitleWidth {
		room, beside = inner, nil
	}
	for i, text := range wrapOn(title, room, maxTitleLines) {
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
	for _, spans := range m.sessionLines(s, inner, picked) {
		line(nil, spans...)
	}
	place := locationOf(p, s.did, title)
	if s.tab != "" {
		place = strings.TrimSpace(s.tab + "  " + place)
	}
	if place != "" {
		line(nil, span{place, muted})
	}
	said := len(texts)
	if on := m.cardActions(p, s, inner); m.hasButton(p, picked) && len(on) > 0 {
		line(nil)
		line(nil, on.line()...)
	}
	texts = texts[:said] // the actions are no text
	if m.copying != nil && m.copying.card != nil && picked {
		m.showSelected(detailDrawing{lines: lines[1:], over: texts}, cardEdge)
	}
	return append(lines, paint(side, bottom)+paint(edge, across+bottomEnd)), texts
}

// cardActions are the actions of the selected card, in a line of a width: the button of a session that
// needs the user, and the key that leads to the detail of the session.
func (m model) cardActions(p project.Project, s session, width int) actions {
	var on actions
	if label := s.button(); label != "" {
		on = actions{m.openAction(label)}
	}
	if m.leadsToDetail(p) {
		on = m.withLast(on, viewKey, "Details", width)
	}
	return on
}

// cardKey returns the key of the action of a card under the pointer, or "" beside them. isLine says
// whether the pointer is on their line.
func (m model) cardKey(x, y int) (key string, isLine bool) {
	l, i, top := m.cardAt(x, y)
	if i < 0 {
		return "", false
	}
	p, width := m.cards[l.column][i], l.width-columnGap
	s, isOpen := m.session(p)
	if !isOpen {
		return "", false
	}
	lines, texts := m.drawCard(p, s, width, l.column == m.column && i == m.index())
	if at := top + len(lines) - 2; y != at || at == top+len(texts) {
		return "", false
	}
	return m.cardActions(p, s, max(1, width-2*cardEdge)).at(x - l.x - cardEdge), true
}

// hasButton reports whether the card of a project has its cardActions: the picked one has, and
// while the user selects text on a card, the one that was picked before the press.
func (m model) hasButton(p project.Project, picked bool) bool {
	if m.copying != nil && m.copying.card != nil {
		return key(p) == m.copying.card.before
	}
	return picked
}

// asideOf is a line of a card in the form that readRow reads: its text, and at the right end of the
// width what is aside.
func asideOf(width int, text, right []span) []span {
	if len(right) == 0 {
		return text
	}
	gap := strings.Repeat(" ", max(0, width-spanWidth(text)-spanWidth(right)))
	return slices.Concat(text, []span{{gap + asideMark, normal}}, right)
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
	away, isAway := errors.AsType[project.InCloud](p.Away)
	switch {
	case isAway:
		note = away.Word()
	case unmerged(p):
		note = conflictNote
	case hasOddStatus(p):
		note = ansi.Truncate(text.Shown(p.Status), max(0, room), cutMark)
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
	if away, isAway := errors.AsType[project.InCloud](p.Away); isAway {
		is, does = "", "still "+away.Place()
	} else if unmerged(*p) {
		is, does = "", conflictNote
	} else if p.Session != "" {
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
		told = append(told, text.Shown(p.Status))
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
	name := text.Shown(p.Name)
	if parts := namePattern.FindStringSubmatch(name); parts != nil && parts[2] != "" {
		return parts[2]
	}
	return name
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
		return text.Shown(name)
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
// said last, and the workers that it has now. The labels of a recap are in bold on the picked card,
// and muted on any other.
func (m model) sessionLines(s session, width int, picked bool) [][]span {
	did, label := s.did, m.muted()
	if picked {
		label = bold
	}
	var lines [][]span
	switch {
	case s.state.needsYou(), s.cleared:
		// What a cleared session asks stays on its card, for the user to answer later.
		for _, text := range wrapOn(s.preview(), width, maxAskLines) {
			lines = append(lines, []span{{text, normal}})
		}
		lines = append(lines, m.workerLines(s, width)...)
	case s.state == stateWorking:
		for _, text := range wrapOn(did.Text, width, maxSaidLines) {
			lines = append(lines, []span{{text, normal}})
		}
		lines = append(lines, m.workerLines(s, width)...)
	case s.state.isOver() && did.Goal+did.Next+did.StaleNext != "":
		// The goal of the session comes first, from its recap. Under it goes the next
		// step that the recap names, or else what Claude said last.
		if did.Goal != "" {
			lines = append(lines, recapLines(goalLabel, goal(did.Goal), label, normal, width, maxGoalLines)...)
		}
		next := did.Next
		if did.StaleNext != "" {
			next = staleNext + " " + did.StaleNext
		}
		if next != "" {
			return append(lines, recapLines(nextLabel, next, label, m.muted(), width, maxNextLines)...)
		}
		if did.Text != "" {
			for _, text := range wrapOn(did.Text, width, maxNextLines) {
				lines = append(lines, []span{{text, m.muted()}})
			}
		}
	case did.Text != "":
		for _, text := range wrapOn(did.Text, width, maxSaidLines) {
			lines = append(lines, []span{{text, normal}})
		}
	}
	return lines
}

// recapLines is what a recap says under a label, as lines of a card: the label before the text, each
// in a style of its own.
func recapLines(label, text string, labelStyle, style lipgloss.Style, width, most int) [][]span {
	label += ":"
	var lines [][]span
	for i, line := range wrapOn(label+" "+text, width, most) {
		if rest, found := strings.CutPrefix(line, label); i == 0 && found {
			lines = append(lines, []span{{label, labelStyle}, {labelMark + rest, style}})
			continue
		}
		lines = append(lines, []span{{line, style}})
	}
	return lines
}

// workerLines names the workers of a session, one to a line, and counts those
// that it has no line for. A worker that waits comes first and says so, and an idle one is in the
// count alone. There is none for a session whose workers do not show, see showsWorkers.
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
		if i == maxWorkerLines-1 && len(names)-i > 1 {
			lines = append(lines, []span{{fmt.Sprintf("%s%d more workers", workerMark, len(s.workers)-i), m.muted()}})
			break
		}
		lines = append(lines, []span{{ansi.Truncate(workerMark+name, width, "..."), m.muted()}})
	}
	return lines
}
