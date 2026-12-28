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

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/rex"
)

const (
	answerButton  = " Answer "
	approveButton = " Approve "
	signInButton  = " Sign in "
	commitButton  = " Commit "
	failedButton  = " Open "
	taskMark      = "& " // goes before what a session runs in the background
	cardEdge      = 1    // columns left of a card's text
	folderMark    = "/"  // ends the name of a folder on a card, which tells it from a title
	branchMark    = "@ " // goes before the name of a branch on a card
	nextLabel     = "Next: "
	clearedNote   = "cleared" // stands where the button is on a card that needs the user
	waitsNote     = " waits"  // goes after the name of a background task that waits
)

// buttons has the button of a card, by the state of its session. A press opens the session.
var buttons = map[string]string{"blocked": answerButton, commitReady: commitButton, "error": failedButton}

// asked has the button of a card whose session is blocked, by what it waits for.
var asked = map[string]string{"permission": approveButton, "auth": signInButton}

// buttonOf returns the button of a pane's card, or nothing for a session that does not wait.
func buttonOf(pane rex.Pane) string {
	if label, known := asked[pane.Kind]; known && pane.State == "blocked" {
		return label
	}
	return buttons[pane.State]
}

var spinner = []string{"|", "/", "-", "\\"}

// pulse is the mark of a session that rests while what it started still works: a dot that
// goes up and comes down, before the count of its tasks. Its ink is that of taskMark, faint.
// Each frame is one byte, as those of the spinner are, and lasts pulsePace turns of it.
var pulse = []string{".", ":", "'", ":"}

// pulsePace is no multiple of the spinner's frames, so that pulsePace turns on, both marks
// are other characters than they are now. That is how draw finds them on the board.
const pulsePace = 3

// beat returns the frame of the pulse at the model's turn of the spinner.
func (m model) beat() string { return pulse[m.frame/pulsePace%len(pulse)] }

// rests reports whether a session has the pulse: its own turn is over, or waits, and at
// least one of the tasks that it started is at work.
func rests(pane rex.Pane) bool {
	return pane.Count("working") > 0 && (pane.State != "working" || pane.Kind == background)
}

// span is a piece of text in one style.
type span struct {
	text  string
	style lipgloss.Style
}

func spanWidth(spans []span) int {
	width := 0
	for _, s := range spans {
		width += lipgloss.Width(s.text)
	}
	return width
}

// row lays out one line of a width: text on the left, cut off to leave room for the text on
// the right. The ground, when there is one, fills the whole line.
func row(width int, ground color.Color, left, right []span) string {
	return paint(width, over(ground), left, right)
}

// over puts styles that have no background on a ground.
func over(ground color.Color) func(lipgloss.Style) lipgloss.Style {
	return func(s lipgloss.Style) lipgloss.Style {
		if ground != nil && !hasBackground(s) {
			return s.Background(ground)
		}
		return s
	}
}

// invert swaps the colors of text and background, so that plain text gets the terminal's own
// two, which contrast in any theme, and colored text becomes a block of its color. What has
// a background already, such as a button, stays as it is.
func invert(s lipgloss.Style) lipgloss.Style {
	if hasBackground(s) {
		return s
	}
	return s.Faint(false).Reverse(true)
}

func hasBackground(s lipgloss.Style) bool {
	_, none := s.GetBackground().(lipgloss.NoColor)
	return !none
}

// paint lays out a line like row, and passes every style in it through on.
func paint(width int, on func(lipgloss.Style) lipgloss.Style, left, right []span) string {
	draw := func(spans []span) string {
		var b strings.Builder
		for _, s := range spans {
			b.WriteString(on(s.style).Render(s.text))
		}
		return b.String()
	}
	end := ansi.Truncate(draw(right), width, "")
	room := width - lipgloss.Width(end)
	start := ansi.Truncate(draw(left), room, "...")
	gap := on(normal).Render(strings.Repeat(" ", max(0, room-lipgloss.Width(start))))
	return start + gap + end
}

// mix puts a share of a color into the terminal's background. It is nil while that is
// unknown, which leaves a fill out.
func (m model) mix(with color.RGBA, share float64) color.Color {
	if m.background == nil {
		return nil
	}
	r, g, b, _ := m.background.RGBA()
	part := func(from uint32, to uint8) uint8 {
		return uint8(float64(from>>8)*(1-share) + float64(to)*share)
	}
	return color.RGBA{part(r, with.R), part(g, with.G), part(b, with.B), 0xff}
}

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
	folder := m.location(p, title)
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
	pane, isOpen := m.pane(p)
	if isOpen {
		if parts := labelPattern.FindStringSubmatch(pane.Label); parts != nil {
			number = parts[1] + "  " + number
		}
		badge := badgeOf(pane.State)
		if badge.fill == 0 {
			plain()
		} else {
			lines = append(lines, m.titleBar(pane, number, title, folder, width)...)
		}
		sign, state, _ := strings.Cut(badge.text, " ")
		status := []span{{sign + " ", bold.Foreground(m.ink(badge.hue))}, {state, normal}}
		if model := modelText(m.did[p.Session].Model); model != "" {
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
		for _, spans := range m.sessionLines(p, pane, inner) {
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

// folder names the directory that a card's session works in: the one it was started in, or
// else the one of its latest step. It is empty when that is unknown, and when it is the
// project's own folder, which the card names already.
func (m model) folder(p project.Project) string {
	dir := cmp.Or(p.Cwd, m.did[p.Session].Dir)
	if dir == "" || filepath.Clean(dir) == p.Dir {
		return ""
	}
	if name := filepath.Base(dir); name != "." && name != string(filepath.Separator) {
		return name
	}
	return ""
}

// location is the line under a card's name: the folder that its session works in, unless the
// title names that folder already, and the branch that the folder is on, as in "proj/ @ main".
// A session that has left the folder where it started tells no branch: the one it tells is
// that of where it is now. The line is empty when the card has no folder to name.
func (m model) location(p project.Project, title string) string {
	folder := m.folder(p)
	if folder == "" {
		return ""
	}
	var parts []string
	if !strings.EqualFold(folder, title) {
		parts = append(parts, folder+folderMark)
	}
	did := m.did[p.Session]
	if did.Branch != "" && (p.Cwd == "" || filepath.Clean(p.Cwd) == filepath.Clean(did.Dir)) {
		parts = append(parts, branchMark+did.Branch)
	}
	return strings.Join(parts, " ")
}

// titleBar is the top of a card whose session is open: its name, on a bar of the color of
// what Claude Code is doing, and for how long. A folder, when there is one, has a line of
// its own on the bar, under the name.
func (m model) titleBar(pane rex.Pane, number, name, folder string, width int) []string {
	badge := badgeOf(pane.State)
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
	if !pane.Since.IsZero() {
		right = []span{{" " + age(time.Since(pane.Since)) + " ", note}}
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
func (m model) sessionLines(p project.Project, pane rex.Pane, width int) [][]span {
	did := m.did[p.Session]
	var lines [][]span
	switch {
	case waits(pane.State):
		tint := m.ink(badges[pane.State].hue)
		for _, text := range wrap(cmp.Or(strings.TrimPrefix(pane.Message, "answer: "), did.Text), width, maxAskLines) {
			lines = append(lines, []span{{text, bold.Foreground(tint)}})
		}
		lines = append(lines, m.taskLines(pane, width)...)
		pressed := lipgloss.NewStyle().Bold(true).Foreground(m.ink(solid)).Background(tint)
		lines = append(lines, nil, []span{{buttonOf(pane), pressed}, {"  enter", dim}})
	case m.set[p.Session]:
		// What a cleared session asks stays on its card, for the user to answer later.
		tint := m.ink(badgeOf(pane.State).hue)
		for _, text := range wrap(cmp.Or(strings.TrimPrefix(pane.Message, "answer: "), did.Text), width, maxAskLines) {
			lines = append(lines, []span{{text, bold.Foreground(tint)}})
		}
		lines = append(lines, m.taskLines(pane, width)...)
		lines = append(lines, nil, []span{{clearedNote, dim}, {"  enter", dim}})
	case pane.State == "working":
		// What Claude said last comes first, in words, and under it what it does now.
		for _, text := range wrap(did.Text, width, maxSaidLines) {
			lines = append(lines, []span{{text, normal}})
		}
		var doing [][]span
		// The steps of a turn that is over are not what the session does now.
		for i := len(did.Steps) - 1; i >= 0 && len(doing) < maxDoingLines && pane.Kind != background; i-- {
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
		lines = append(lines, m.taskLines(pane, width)...)
		frame, note := spinner[m.frame%len(spinner)], "at work"
		if pane.Kind == background {
			note = "in the background"
		}
		lines = append(lines, []span{{frame + " ", bold.Foreground(m.ink(cyan))}, {note, dim}})
	case isOver(pane.State) && did.About+did.Next != "":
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

// taskLines names what a session runs in the background, one to a line, and counts those
// that it has no line for. A task that waits comes first and says so, and one that rests
// has no line.
func (m model) taskLines(pane rex.Pane, width int) [][]span {
	var names []string
	for _, task := range pane.Tasks {
		switch {
		case task.State != "blocked":
		case task.Note == "":
			names = append(names, task.Name+waitsNote)
		default:
			names = append(names, task.Name+waitsNote+": "+task.Note)
		}
	}
	for _, task := range pane.Tasks {
		if task.State == "working" {
			names = append(names, task.Name)
		}
	}
	var lines [][]span
	mark := span{taskMark, normal.Foreground(m.ink(cyan))}
	for i, name := range names {
		if rest := len(names) - i; i == maxTaskLines-1 && rest > 1 {
			lines = append(lines, []span{mark, {fmt.Sprintf("%d more in the background", rest), dim}})
			break
		}
		lines = append(lines, []span{mark, {ansi.Truncate(name, max(1, width-lipgloss.Width(taskMark)), "..."), dim}})
	}
	return lines
}

// age is a duration in its largest unit.
func age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", max(0, int(d.Seconds())))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}
