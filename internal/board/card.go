package board

import (
	"cmp"
	"fmt"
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
	failedButton  = " Open "
	workerMark    = "& " // goes before what a session runs in the background
	cardEdge      = 1    // columns left of a card's text
	folderMark    = "/"  // ends the name of a folder on a card, which tells it from a title
	branchMark    = "@ " // goes before the name of a branch on a card
	nextLabel     = "Next: "
	clearedNote   = "cleared" // stands where the button is on a card that needs the user
	waitsNote     = " waits"  // goes after the name of a worker that waits
)

// asked has the button of a card whose session is blocked, by what it waits for.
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

// renderCard draws a card, and an empty line below it. The picked one is inverted,
// except for its title bar, whose color tells the state of the session.
func (m model) renderCard(p project.Project, width int, picked bool) string {
	on := over(m.mix(m.ink(gray), 0.13))
	if picked {
		on = invert
	}
	line := func(left ...span) string {
		return paint(width, on, append([]span{{" ", normal}}, left...), nil)
	}

	number, title := "", p.Name
	if parts := namePattern.FindStringSubmatch(p.Name); parts != nil {
		number, title = parts[1], parts[2]
	}
	s, isOpen := m.session(p)
	folder := locationOf(p, s.did, title)
	inner := max(1, width-2*cardEdge)
	var lines []string
	// plain is the name of a card without a bar.
	plain := func() {
		for _, text := range wrap(strings.TrimSpace(number+" "+title), inner, maxTitleLines) {
			lines = append(lines, line(span{text, bold}))
		}
		if folder != "" {
			lines = append(lines, line(span{folder, dim}))
		}
	}
	if isOpen {
		if s.tab != "" {
			number = s.tab + "  " + number
		}
		badge := s.state.traits()
		if badge.fill == 0 {
			plain()
		} else {
			lines = append(lines, m.titleBar(s, number, title, folder, width)...)
		}
		status := []span{{badge.mark + " ", bold.Foreground(m.ink(badge.hue))}, {badge.word, normal}}
		if model := modelText(s.did.Model); model != "" {
			// The model's name is red text. On the picked card, whose colors are swapped,
			// a red background that is swapped as well keeps it text, not a block.
			named := m.modelInk()
			if picked {
				named = bold.Background(m.onPicked(brick)).Reverse(true)
			}
			status = append(status, span{"  " + model, named})
		}
		lines = append(lines, line(status...))
	} else {
		plain()
	}
	if isOpen {
		for _, spans := range m.sessionLines(s, inner) {
			lines = append(lines, line(spans...))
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
		lines = append(lines, line(span{note, dim}))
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

// locationOf is the line under a card's name: the folder that its session works in, unless the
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

// titleBar is the top of a card whose session is open: its name, on a bar of the color of
// what Claude Code is doing, and for how long. A folder, when there is one, has a line of
// its own on the bar, under the name.
func (m model) titleBar(s session, number, name, folder string, width int) []string {
	badge := s.state.traits()
	tint := m.ink(badge.hue)
	ground := m.mix(tint, badge.fill)
	// A bar has the color, so its text is plain, and dark or light on a bar of the color alone.
	title, note := bold, normal
	switch {
	case badge.fill == 1:
		ground, note = tint, normal.Foreground(m.ink(solid))
		title = note.Bold(true)
	case badge.hue == gray:
		note = dim
	}
	if ground == nil {
		// Without a bar, the text has the color.
		title = bold.Foreground(tint)
	}
	prefix := ""
	if number != "" {
		prefix = number + "  "
	}
	var right []span
	if !s.since.IsZero() {
		right = []span{{" " + age(time.Since(s.since)) + " ", note}}
	}
	room := width - cardEdge - lipgloss.Width(prefix) - spanWidth(right)
	indent := span{strings.Repeat(" ", cardEdge), normal}
	var lines []string
	for i, text := range wrap(name, max(1, room), maxTitleLines) {
		if i == 0 {
			lines = append(lines, row(width, ground, []span{indent, {prefix, title}, {text, title}}, right))
			continue
		}
		// A second line has the whole width, and starts under the first.
		lines = append(lines, row(width, ground, []span{indent, {strings.Repeat(" ", lipgloss.Width(prefix)), normal}, {text, title}}, nil))
	}
	if folder != "" {
		lines = append(lines, row(width, ground, []span{indent, {strings.Repeat(" ", lipgloss.Width(prefix)), normal}, {folder, note}}, nil))
	}
	return lines
}

// sessionLines is what a card tells about its open session: what Claude asks for, what it
// is doing, or what it said last.
func (m model) sessionLines(s session, width int) [][]span {
	did, tint := s.did, m.ink(s.state.traits().hue)
	var lines [][]span
	switch {
	case s.state.waits():
		for _, text := range wrap(s.asks(), width, maxAskLines) {
			lines = append(lines, []span{{text, bold.Foreground(tint)}})
		}
		lines = append(lines, m.workerLines(s, width)...)
		pressed := lipgloss.NewStyle().Bold(true).Foreground(m.ink(solid)).Background(tint)
		lines = append(lines, nil, []span{{s.button(), pressed}, {"  " + openKey, dim}})
	case s.cleared:
		// What a cleared session asks stays on its card, for the user to answer later.
		for _, text := range wrap(s.asks(), width, maxAskLines) {
			lines = append(lines, []span{{text, bold.Foreground(tint)}})
		}
		lines = append(lines, m.workerLines(s, width)...)
		lines = append(lines, nil, []span{{clearedNote, dim}, {"  " + openKey, dim}})
	case s.state == stateWorking:
		// What Claude said last comes first, in words, and under it what it does now.
		for _, text := range wrap(did.Text, width, maxSaidLines) {
			lines = append(lines, []span{{text, normal}})
		}
		var doing [][]span
		// The steps of a turn that is over are not what the session does now.
		for i := len(did.Steps) - 1; i >= 0 && len(doing) < maxDoingLines && s.busy(); i-- {
			step := did.Steps[i]
			if step.Said {
				continue
			}
			// A command shows as what it is for, when Claude said so, and else as it is.
			mark, text := doingMark, cmp.Or(step.Note, step.Text)
			if step.Command && step.Note == "" {
				mark = "$ "
			}
			text = ansi.Truncate(text, max(1, width-lipgloss.Width(mark)), "...")
			doing = append([][]span{{{mark, normal.Foreground(m.ink(cyan))}, {text, dim}}}, doing...)
		}
		lines = append(lines, doing...)
		lines = append(lines, m.workerLines(s, width)...)
		frame, note := spinner[m.frame%len(spinner)], "at work"
		if !s.busy() {
			note = "in the background"
		}
		lines = append(lines, []span{{frame + " ", bold.Foreground(m.ink(cyan))}, {note, dim}})
	case s.state.isOver() && did.About+did.Next != "":
		// What the session is about comes first, from its recap. Under it goes the next
		// step that the recap names, or else what Claude said last, which is newer then.
		if did.About != "" {
			for _, text := range wrap(did.About, width, maxAboutLines) {
				lines = append(lines, []span{{text, normal}})
			}
		}
		under := did.Text
		if did.Next != "" {
			under = nextLabel + did.Next
		}
		for i, text := range wrap(under, width, maxNextLines) {
			label, rest, cut := strings.Cut(text, " ")
			switch {
			case under == "":
			case i == 0 && cut && did.Next != "":
				lines = append(lines, []span{{label + " ", bold}, {rest, dim}})
			default:
				lines = append(lines, []span{{text, dim}})
			}
		}
	case did.Text != "":
		for _, text := range wrap(did.Text, width, maxSaidLines) {
			lines = append(lines, []span{{text, dim}})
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
	mark := span{workerMark, normal.Foreground(m.ink(cyan))}
	for i, name := range names {
		if rest := len(names) - i; i == maxWorkerLines-1 && rest > 1 {
			lines = append(lines, []span{mark, {fmt.Sprintf("%d more in the background", rest), dim}})
			break
		}
		lines = append(lines, []span{mark, {ansi.Truncate(name, max(1, width-lipgloss.Width(workerMark)), "..."), dim}})
	}
	return lines
}
