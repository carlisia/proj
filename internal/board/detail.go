package board

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/proj/internal/claude"
	"github.com/carlisia/proj/internal/project"
	"github.com/carlisia/proj/internal/rex"
)

const (
	// minDetailWidth is the least that the detail of the selected session takes beside the
	// list, with the rule between the two. A board too narrow for both has the list alone.
	minDetailWidth = 50

	// The list beside the detail takes listShare of the board's width, within these two.
	listShare                  = 0.52
	minListWidth, maxListWidth = 68, 96

	// maxDetailText is how wide the text of the detail runs on a wide board.
	maxDetailText = 100

	maxDetailTasks = 6 // of what it runs in the background
	minDetailSaid  = 3 // lines that the latest message takes at least, or it is left out

	saidHeading    = "Its last message"
	clearedHeading = "Asked, and cleared"
	restsNote      = " rests" // goes after the name of a background task that rests

	// The labels of what a recap tells of a session: what its work is, the step to take
	// next, and what it waits on. Their texts start labelGap past the longest of them.
	goalLabel, stepLabel, waitLabel = "Goal", "Next", "Waiting on"
	labelGap                        = 2

	// minHeadingRule is how short the rule of a section's heading gets before the heading
	// gives up its age for it.
	minHeadingRule = 3
)

// asksHeadings name what a session that waits has for the user, by its state.
var asksHeadings = map[string]string{"blocked": "Asks", commitReady: "Commit ready", "error": "Failed"}

// detailWidth is how wide the detail of the selected session is, with the rule before it.
// It is 0 when the list has no session, and on a board too narrow for the detail.
func (m model) detailWidth() int {
	list := min(max(int(float64(m.width)*listShare), minListWidth), maxListWidth)
	if len(m.rows) == 0 || m.width-list < minDetailWidth {
		return 0
	}
	return m.width - list
}

// lasting is a duration in words, in its largest unit, as in "9 minutes".
func lasting(d time.Duration) string {
	count := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit
		}
		return fmt.Sprintf("%d %ss", n, unit)
	}
	switch {
	case d < time.Minute:
		return count(max(0, int(d.Seconds())), "second")
	case d < time.Hour:
		return count(int(d.Minutes()), "minute")
	case d < 24*time.Hour:
		return count(int(d.Hours()), "hour")
	}
	return count(int(d.Hours()/24), "day")
}

// flow puts items on lines of a width, as many on each as there is room for.
func flow(items []string, width int) []string {
	var lines []string
	for _, item := range items {
		if n := len(lines); n > 0 && lipgloss.Width(lines[n-1]+keyGap+item) <= width {
			lines[n-1] += keyGap + item
			continue
		}
		lines = append(lines, item)
	}
	return lines
}

// goal is what a session is about without the label that its recap may give it, which the
// detail has its own for.
func goal(about string) string {
	lead := goalLabel + ":"
	if len(about) <= len(lead) || !strings.EqualFold(about[:len(lead)], lead) {
		return about
	}
	about = strings.TrimSpace(about[len(lead):])
	first, size := utf8.DecodeRuneInString(about)
	return string(unicode.ToUpper(first)) + about[size:]
}

// labelled lays texts out beside their labels: the labels in bold, in a column of their
// own, and each text wrapped past it, however many lines that takes. A label with no text
// is left out.
func labelled(items [][2]string, width int) [][]span {
	column := 0
	for _, item := range items {
		if item[1] != "" {
			column = max(column, lipgloss.Width(item[0])+labelGap)
		}
	}
	var lines [][]span
	for _, item := range items {
		if item[1] == "" {
			continue
		}
		label := item[0]
		for part := range strings.SplitSeq(ansi.Wrap(item[1], max(1, width-column), ""), "\n") {
			lines = append(lines, []span{{fmt.Sprintf("%-*s", column, label), bold}, {part, normal}})
			label = ""
		}
	}
	return lines
}

// heading is the line that a section of the detail starts with: its name in bold, a rule
// as far as the text goes, and after it how long ago the section's text came, where that
// is known and there is room.
func heading(name string, at time.Time, width int) []span {
	ago := ""
	if !at.IsZero() {
		ago = " " + lasting(time.Since(at)) + " ago"
	}
	fill := width - lipgloss.Width(name) - 1 - lipgloss.Width(ago)
	if fill < minHeadingRule {
		ago, fill = "", width-lipgloss.Width(name)-1
	}
	spans := []span{{name, bold}}
	if fill > 0 {
		spans = append(spans, span{" " + strings.Repeat(floor, fill), dim})
	}
	return append(spans, span{ago, dim})
}

// lastLines returns the end of a message that is laid out in lines, as much of it as fits
// in a height. Where lines are left out, the first line says how many come earlier, which
// counts those that the message has before the ones laid out.
func lastLines(lines [][]span, earlier, height int) [][]span {
	if len(lines) <= height && earlier == 0 {
		return lines
	}
	from := max(0, len(lines)-height+1)
	// An empty line under the count would only take the place of a line of text.
	for from < len(lines) && len(lines[from]) == 0 {
		from++
	}
	count := "1 earlier line"
	if n := earlier + from; n != 1 {
		count = fmt.Sprintf("%d earlier lines", n)
	}
	return append([][]span{{{"... " + count, dim}}}, lines[from:]...)
}

// detailButton returns where the button of the detail is on screen: the first cell of it,
// and how wide it is. The width is 0 when the detail has no button, as for a session that
// does not wait.
func (m model) detailButton() (x, y, width int) {
	p := m.selected()
	if p == nil || m.detailWidth() == 0 {
		return 0, 0, 0
	}
	pane, _ := m.pane(*p)
	if !waits(pane.State) {
		return 0, 0, 0
	}
	return m.listWidth() + ruleWidth + 1, m.headerHeight() + m.bodyHeight() - 1, lipgloss.Width(buttonOf(pane))
}

// clickDetail opens the selected session on a click on the button of its detail, and
// reports whether the click was on that button.
func (m model) clickDetail(x, y int) (model, tea.Cmd, bool) {
	at, line, width := m.detailButton()
	if width == 0 || y != line || x < at || x >= at+width {
		return m, nil, false
	}
	next, cmd := m.open(false)
	return next, cmd, true
}

// detailKeys is the last line of the detail: the keys that act on its session. A session
// that waits has the button of its card first, which enter presses.
func (m model) detailKeys(p project.Project, pane rex.Pane) []span {
	var keys []span
	if waits(pane.State) {
		pressed := lipgloss.NewStyle().Bold(true).Foreground(m.ink(solid)).Background(m.ink(badgeOf(pane.State).hue))
		keys = []span{{buttonOf(pane), pressed}, {"  enter", dim}}
	} else {
		keys = []span{{"enter", normal}, {" open", dim}}
	}
	// A session of a project can start over from the checkpoint. One of no project cannot.
	if !isLoose(p) {
		keys = append(keys, span{keyGap + freshKey, normal}, span{" fresh", dim})
	}
	switch {
	case m.set[p.Session]:
		keys = append(keys, span{keyGap + clearKey, normal}, span{" needs you again", dim})
	case clearable(pane.State):
		keys = append(keys, span{keyGap + clearKey, normal}, span{" clear", dim})
	}
	return keys
}

// taskRank orders what a session started in its detail: what waits, what works, what rests.
func taskRank(state string) int {
	switch state {
	case "blocked":
		return 0
	case "working":
		return 1
	}
	return 2
}

// taskDetail has what a session started and that runs apart from its own turn, as the lines
// of its detail: the counts that its row has, with the tasks that rest counted after them,
// and then each task by name with its note. Those that wait come first and say what for.
func (m model) taskDetail(pane rex.Pane) [][]span {
	if len(pane.Tasks) == 0 {
		return nil
	}
	count := m.beside(pane, true)
	if resting := len(pane.Tasks) - pane.Count("working") - pane.Count("blocked"); resting > 0 {
		if count == nil {
			count = []span{{taskMark, normal.Foreground(m.ink(cyan))}}
		} else {
			count = append(count, span{", ", dim})
		}
		rests := "1" + restsNote
		if resting > 1 {
			rests = strconv.Itoa(resting) + strings.TrimSuffix(restsNote, "s")
		}
		count = append(count, span{rests, dim})
	}
	tasks := slices.Clone(pane.Tasks)
	slices.SortStableFunc(tasks, func(a, b rex.Task) int { return taskRank(a.State) - taskRank(b.State) })
	lines := [][]span{count}
	for i, task := range tasks {
		if rest := len(tasks) - i; i == maxDetailTasks-1 && rest > 1 {
			lines = append(lines, []span{{fmt.Sprintf("  %d more", rest), dim}})
			break
		}
		spans, ink := []span{{"  " + task.Name, dim}}, dim
		switch taskRank(task.State) {
		case 0:
			ink = normal.Foreground(m.ink(yellow))
			spans = []span{{"  " + task.Name, normal}, {" " + waitsNote, bold.Foreground(m.ink(yellow))}}
		case 2:
			spans = append(spans, span{" " + restsNote, dim})
		}
		if task.Note != "" {
			spans = append(spans, span{": " + task.Note, ink})
		}
		lines = append(lines, spans)
	}
	return lines
}

// renderDetail draws the detail of the selected session in a width, as lines of a height.
// From the top it has the session's name and state, where it is, what its work is, what it
// runs in the background, what it asks, and the end of its latest message, in the rows that
// the rest leaves to it. On the last line of all it has the keys that act on the session.
func (m model) renderDetail(width, height int) []string {
	p := m.selected()
	if p == nil || height <= 0 {
		return nil
	}
	pane, _ := m.pane(*p)
	did := m.did[p.Session]
	badge := badgeOf(pane.State)
	tint := m.ink(badge.hue)
	text := max(1, min(width-2, maxDetailText))
	line := func(left, right []span) string {
		return " " + row(width-1, nil, append([]span{}, left...), right)
	}

	// Its name, and what state it is in for how long: beside the name where both fit.
	tab, name, _ := m.naming(*p, pane)
	state := []span{{badge.text, bold.Foreground(tint)}}
	if !pane.Since.IsZero() {
		state = append(state, span{" for " + lasting(time.Since(pane.Since)), dim})
	}
	var top []string
	if lipgloss.Width(name)+2+spanWidth(state) <= text {
		top = append(top, row(text+1, nil, []span{{" " + name, bold}}, state))
	} else {
		for _, part := range wrap(name, text, maxTitleLines) {
			top = append(top, line([]span{{part, bold}}, nil))
		}
		top = append(top, line(state, nil))
	}
	var where []string
	if tab != "" {
		where = append(where, "tab "+tab)
	}
	if at := m.location(*p, ""); at != "" {
		where = append(where, at)
	}
	if did.Model != "" {
		where = append(where, did.Model)
	}
	for _, items := range flow(where, text) {
		// The model is the last of them, in the ink that it has in the list.
		spans := []span{{items, dim}}
		if rest, named := strings.CutSuffix(items, did.Model); named && did.Model != "" {
			spans = []span{{rest, dim}, {did.Model, normal.Foreground(m.ink(brick))}}
		}
		top = append(top, line(spans, nil))
	}
	top = append(top, "")

	// What its work is, what it does now, and what it runs beside that.
	var work []string
	step, wait := claude.SplitNext(did.Next)
	for _, spans := range labelled([][2]string{{goalLabel, goal(did.About)}, {stepLabel, step}, {waitLabel, wait}}, text) {
		work = append(work, line(spans, nil))
	}
	if pane.State == "working" && pane.Kind != background {
		var doing []string
		for i := len(did.Steps) - 1; i >= 0 && len(doing) < maxDoingLines; i-- {
			if step := did.Steps[i]; !step.Said {
				mark := []span{{doingMark, normal.Foreground(m.ink(cyan))}, {cmp.Or(step.Note, step.Text), dim}}
				doing = append([]string{line(mark, nil)}, doing...)
			}
		}
		work = append(work, doing...)
	}
	for _, task := range m.taskDetail(pane) {
		work = append(work, line(task, nil))
	}

	// What it asks comes under that, and the keys are on the last line of all.
	var asked []string
	asks := ""
	if waits(pane.State) || m.set[p.Session] {
		asks = cmp.Or(strings.TrimPrefix(pane.Message, "answer: "), did.Text)
	}
	// The pane says nothing twice. Where the message ends with what the session asks, and
	// that fits here whole, it is here as the message has it, and the message ends before it.
	message := did.Said
	if asks != "" {
		ink := bold.Foreground(tint)
		var rows [][]span
		for _, part := range wrap(asks, text, maxAskLines) {
			rows = append(rows, []span{{part, ink}})
		}
		closing, lines := claude.Closing(did.Said, asks)
		if whole := wrapSpans(dressed(closing, ink, m.mix(m.ink(gray), codeShare)), text); lines > 0 && len(whole) <= maxAskLines {
			rows, message = whole, did.Said[:len(did.Said)-lines]
			for len(message) > 0 && strings.TrimSpace(message[len(message)-1]) == "" {
				message = message[:len(message)-1]
			}
		}
		asked = append(asked, line(heading(cmp.Or(asksHeadings[pane.State], clearedHeading), pane.Since, text), nil))
		for _, spans := range rows {
			asked = append(asked, line(spans, nil))
		}
	}
	keys := line(m.detailKeys(*p, pane), nil)
	// A heading says nothing without its text, so what the session asks is there whole,
	// under a line of the top at least, or not at all.
	if len(asked) > max(0, height-2) {
		asked, message = nil, did.Said
	}
	room := height - len(top) - len(asked) - 1
	// A detail too low for all of it gives up its latest message first, then what the
	// work is, and then the lines from the top that are left over.
	if len(work) > 0 {
		work = append(work[:min(len(work), max(0, room-1))], "")
		if len(work) == 1 {
			work = nil
		}
	}
	room -= len(work)
	// An empty line parts the message from what the session asks.
	if len(asked) > 0 {
		room--
	}

	// The latest message has the room that the rest leaves. One that is the question alone
	// is said once.
	var said []string
	if lines := m.saidLines(message, text); room-1 >= minDetailSaid && len(lines) > 0 {
		if len(asked) > 0 {
			said = append(said, "")
		}
		said = append(said, line(heading(saidHeading, did.SaidAt, text), nil))
		for _, spans := range lastLines(lines, did.Earlier, room-1) {
			said = append(said, line(spans, nil))
		}
	}

	lines := append(top, work...)
	lines = append(append(lines[:min(len(lines), max(0, height-len(asked)-1))], asked...), said...)
	for len(lines)+1 < height {
		lines = append(lines, "")
	}
	return append(lines, keys)[:height]
}
