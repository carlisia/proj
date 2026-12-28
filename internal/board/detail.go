package board

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/rex"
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
	maxTaskRows    = 2 // rows that one of those takes at most, with its note
	minDetailSaid  = 3 // lines that the latest message takes at least, or it is left out

	// saidShare is how much of the detail its latest message takes at most, under its
	// heading and with it: one row in saidShare of those that the detail has. The rows that
	// it leaves stay empty.
	saidShare = 3

	maxDoingRows = 4 // rows that the step it is at takes at most

	saidHeading = "Last message"
	restsNote   = " rests" // goes after the name of a background task that rests

	// The labels of what a recap tells of a session: what its work is, the step to take
	// next, and what it waits on. Their texts start labelGap past the longest of them.
	goalLabel, stepLabel, waitLabel = "Goal", "Next", "Waiting on"
	labelGap                        = 2

	// staleStep and staleWait go before a next step and before what a session waits on,
	// where the session has said or done something since the recap that names them.
	staleStep, staleWait = "(may be done)", "(may be over)"

	// The labels of the step that a session is at while it works, and of what it started
	// and that runs apart from its own turn. They are in the column of the other labels.
	doingLabel, tasksLabel = "Doing", "Workers"

	// clearedLabel is the label of what a session asked before the user cleared it, and
	// clearedMark goes before that, in its text.
	clearedLabel, clearedMark = "Asked", "(cleared)"

	// minHeadingRule is how short the rule of a section's heading gets before the heading
	// gives up its age for it.
	minHeadingRule = 3
)

// asksLabels name what a session that waits has for the user, by its state.
var asksLabels = map[string]string{"blocked": "Asks", commitReady: "Commit", "error": "Failed"}

// askShare is how much of the hue of its state the text of what a session asks has. The
// rest is the terminal's background: a hue that is made for a mark glares over rows of text.
const askShare = 0.8

// askInk is the style of what a session asks, from the hue of its state: that hue at
// askShare, and the hue as it is while the terminal's background is unknown. It is never
// bold, which the mark of the state is.
func (m model) askInk(tint color.RGBA) lipgloss.Style {
	if ink := m.mix(tint, askShare); ink != nil {
		return normal.Foreground(ink)
	}
	return normal.Foreground(tint)
}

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

// labelled lays sections out, each as rows of its own: the labels in bold, in a column of
// their own, and the rows of each text past it. One with nothing to say, and its label,
// is left out.
func labelled(sections []section, width int) [][][]span {
	column := 0
	for _, s := range sections {
		if s.rows != nil {
			column = max(column, lipgloss.Width(s.label)+labelGap)
		}
	}
	var blocks [][][]span
	for _, s := range sections {
		if s.rows == nil {
			continue
		}
		var block [][]span
		label := s.label
		for _, row := range s.rows(max(1, width-column)) {
			block = append(block, append([]span{{fmt.Sprintf("%-*s", column, label), bold}}, row...))
			label = ""
		}
		if len(block) > 0 {
			blocks = append(blocks, block)
		}
	}
	return blocks
}

// section is a part of the detail that has a label: rows gives the rows of its text in a
// width, and is nil for a section that has nothing to say.
type section struct {
	label string
	rows  func(width int) [][]span
}

// told is the rows of a text in a style for a section, after a note in dim where there is
// one: wrapped, and cut off with dots after the most rows there may be, or whole when most
// is 0. It is nil for no text.
func told(note, text string, style lipgloss.Style, most int) func(width int) [][]span {
	if text == "" {
		return nil
	}
	return func(width int) [][]span {
		var spans []span
		if note != "" {
			spans = append(spans, span{note + " ", dim})
		}
		return capped(wrapSpans(append(spans, span{text, style}), width), most, width)
	}
}

// capped cuts rows off after the most there may be, with dots at the end of the last one
// that stays, within a width. Rows of 0 at most are whole.
func capped(rows [][]span, most, width int) [][]span {
	if most <= 0 || len(rows) <= most {
		return rows
	}
	const dots = "..."
	rows = rows[:most]
	var last []span
	room := max(0, width-len(dots))
	for _, s := range rows[most-1] {
		if w := lipgloss.Width(s.text); w <= room {
			last, room = append(last, s), room-w
			continue
		}
		if room > 0 {
			last = append(last, span{ansi.Truncate(s.text, room, ""), s.style})
		}
		break
	}
	// The dots are in the style of the text that they end.
	if len(last) == 0 {
		last = []span{{"", normal}}
	}
	last[len(last)-1].text += dots
	rows[most-1] = last
	return rows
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
// in a height, and how many come earlier: a line of the height is left to say so, and it
// counts those that the message has before the ones laid out.
func lastLines(lines [][]span, earlier, height int) (rows [][]span, before int) {
	if len(lines) <= height && earlier == 0 {
		return lines, 0
	}
	from := max(0, len(lines)-height+1)
	// An empty line under the count would only take the place of a line of text.
	for from < len(lines) && len(lines[from]) == 0 {
		from++
	}
	return lines[from:], earlier + from
}

// starts are the lines of a message that the end of it may start at in the detail. breaks
// are those where a part of the message starts: a heading, and a line after an empty one,
// which is the first of a paragraph, a list, a table or a block of code. The first line of
// all is one when the message is whole. A list is one part with all of its items and what
// is indented under them, and so is a fenced block, whatever empty lines they have.
//
// lines are those that are not indented, for a part too long to start at its first line.
func starts(said []string, whole bool) (breaks, lines []int) {
	fenced, listed := false, false
	for i, text := range said {
		trimmed := strings.TrimSpace(text)
		fence := strings.HasPrefix(trimmed, "```")
		if fenced || trimmed == "" {
			fenced = fenced != fence
			continue
		}
		indented := text != strings.TrimLeft(text, " \t")
		item := itemMark.MatchString(text)
		// An item under another, or under what is indented beneath one, goes on with its list.
		inside := indented || item && listed
		if i == 0 && whole || strings.HasPrefix(trimmed, "#") || i > 0 && strings.TrimSpace(said[i-1]) == "" && !inside {
			breaks = append(breaks, i)
		}
		if !indented {
			lines = append(lines, i)
		}
		fenced, listed = fence, item || indented && listed
	}
	return breaks, lines
}

// saidEnd lays the end of a message out in a width, for the detail: in no more rows than
// a height, of which one is for the line that says how many come earlier, where any do.
// It starts where a part of the message does, as starts has it, and has all that follows,
// so it may take fewer rows than it could. A last part too long for that starts at a line
// of its own, and a line too long for it has its last rows.
func (m model) saidEnd(said []string, earlier, width, height int) (rows [][]span, before int) {
	all := m.saidLines(said, width)
	if len(all) <= height && earlier == 0 {
		return all, 0
	}
	breaks, lines := starts(said, earlier == 0)
	for _, from := range [][]int{breaks, lines} {
		for _, at := range slices.Backward(from) {
			end := m.saidLines(said[at:], width)
			if len(end) >= height {
				break
			}
			rows = end
		}
		if len(rows) > 0 {
			return rows, earlier + len(all) - len(rows)
		}
	}
	return lastLines(all, earlier, height)
}

// counted is the line of the detail that says how many lines of a message come earlier
// than the ones under it.
func counted(earlier int) []span {
	if earlier == 1 {
		return []span{{"... 1 earlier line", dim}}
	}
	return []span{{fmt.Sprintf("... %d earlier lines", earlier), dim}}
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

// stateSince is when the time beside the state of a session counts from. A session at work
// counts from when the session began, where its transcript tells: Claude Code reports that
// state again at each step it takes, so the time of the report is that of the latest step.
// Any other state counts from its report, which is when the session came to it.
func stateSince(pane rex.Pane, did claude.Activity) time.Time {
	if pane.State == "working" && !did.Began.IsZero() {
		return did.Began
	}
	return pane.Since
}

// doing is the step that a session is at: the latest thing that Claude did in it, by what
// Claude said it is for where it said so. It is empty for a session with no step to tell.
func doing(did claude.Activity) string {
	for _, step := range slices.Backward(did.Steps) {
		if !step.Said {
			return cmp.Or(step.Note, step.Text)
		}
	}
	return ""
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

// taskDetail has what a session started and that runs apart from its own turn, as rows of a
// width: how many are at work, wait and rest, in words, after the pulse of a session that
// rests, and then each task by name with its note. Those that wait come first and say why.
//
// Before its name a task has how long ago it began, where its record tells: in a column as
// wide as the longest of those times, which the names line up after. A list in which no
// task tells has no such column.
func (m model) taskDetail(pane rex.Pane, width int) [][]span {
	if len(pane.Tasks) == 0 {
		return nil
	}
	var count []span
	working, waiting := pane.Count("working"), pane.Count("blocked")
	for _, of := range []struct {
		n         int
		one, many string
		style     lipgloss.Style
	}{
		{working, "running", "running", normal},
		{waiting, "waits", "wait", bold.Foreground(m.ink(yellow))},
		{len(pane.Tasks) - working - waiting, "rests", "rest", dim},
	} {
		if of.n == 0 {
			continue
		}
		if len(count) > 0 {
			count = append(count, span{", ", dim})
		}
		word := of.many
		if of.n == 1 {
			word = of.one
		}
		count = append(count, span{strconv.Itoa(of.n) + " " + word, of.style})
	}
	if rests(pane) {
		// The tasks of a session that does not work itself are the only thing of it that moves.
		count = append([]span{{m.beat() + " ", dim.Foreground(m.ink(cyan))}}, count...)
	}
	tasks := slices.Clone(pane.Tasks)
	slices.SortStableFunc(tasks, func(a, b rex.Task) int { return taskRank(a.State) - taskRank(b.State) })
	lines := [][]span{count}
	now, times, column := time.Now(), make([]string, len(tasks)), 0
	for i, task := range tasks {
		if !task.Since.IsZero() {
			times[i] = age(now.Sub(task.Since))
			column = max(column, lipgloss.Width(times[i]))
		}
	}
	// timed puts a time before the first of a task's rows, and its width before the others.
	timed := func(at string, rows [][]span) [][]span {
		for i, row := range rows {
			rows[i] = append([]span{{fmt.Sprintf("%*s  ", column, at), dim}}, row...)
			at = ""
		}
		return rows
	}
	if column == 0 {
		timed = func(_ string, rows [][]span) [][]span { return rows }
	}
	width -= apart(column)
	for i, task := range tasks {
		if rest := len(tasks) - i; i == maxDetailTasks-1 && rest > 1 {
			lines = append(lines, timed("", [][]span{{{fmt.Sprintf("%d more", rest), dim}}})...)
			break
		}
		spans, ink := []span{{task.Name, dim}}, dim
		switch taskRank(task.State) {
		case 0:
			ink = normal.Foreground(m.ink(yellow))
			spans = []span{{task.Name, normal}, {" " + waitsNote, bold.Foreground(m.ink(yellow))}}
		case 2:
			spans = append(spans, span{" " + restsNote, dim})
		}
		if task.Note != "" {
			spans = append(spans, span{": " + task.Note, ink})
		}
		lines = append(lines, timed(times[i], capped(wrapSpans(spans, width), maxTaskRows, width))...)
	}
	return lines
}

// renderDetail draws the detail of the selected session in a width, as lines of a height.
// From the top it has the session's name and state, where it is, what there is to tell of
// it and what it asks, each under a label, and the end of its latest message, in the rows
// that the rest leaves to it. On the last line of all it has the keys that act on the session.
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
	if since := stateSince(pane, did); !since.IsZero() {
		state = append(state, span{" for " + lasting(time.Since(since)), dim})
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
	named := modelText(did.Model)
	if named != "" {
		where = append(where, named)
	}
	for _, items := range flow(where, text) {
		// The model is the last of them, in the text and the ink of its row.
		spans := []span{{items, dim}}
		if rest, last := strings.CutSuffix(items, named); last && named != "" {
			spans = []span{{rest, dim}, {named, m.modelInk()}}
		}
		top = append(top, line(spans, nil))
	}
	top = append(top, "")

	// What its work is, what it does now, and what it runs beside that.
	step, wait := claude.SplitNext(did.Next)
	stepNote, waitNote := "", ""
	if did.Next == "" {
		step, wait = claude.SplitNext(did.StaleNext)
		stepNote, waitNote = staleStep, staleWait
	}
	sections := []section{
		{goalLabel, told("", goal(did.About), normal, 0)},
		{stepLabel, told(stepNote, step, normal, 0)},
		{waitLabel, told(waitNote, wait, normal, 0)},
	}
	if pane.State == "working" && pane.Kind != background {
		sections = append(sections, section{doingLabel, told("", doing(did), normal, maxDoingRows)})
	}
	if len(pane.Tasks) > 0 {
		sections = append(sections, section{tasksLabel, func(width int) [][]span { return m.taskDetail(pane, width) }})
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
		ink := m.askInk(tint)
		label, mark := cmp.Or(asksLabels[pane.State], clearedLabel), ""
		if m.set[p.Session] {
			label, mark = clearedLabel, clearedMark
		}
		sections = append(sections, section{label, func(width int) [][]span {
			rows := told(mark, asks, ink, maxAskLines)(width)
			closing, lines := claude.Closing(did.Said, asks)
			said := dressed(closing, ink, m.mix(m.ink(gray), codeShare))
			if mark != "" {
				said = append([]span{{mark + " ", dim}}, said...)
			}
			if whole := wrapSpans(said, width); lines > 0 && len(whole) <= maxAskLines {
				rows, message = whole, did.Said[:len(did.Said)-lines]
				for len(message) > 0 && strings.TrimSpace(message[len(message)-1]) == "" {
					message = message[:len(message)-1]
				}
			}
			return rows
		}})
	}
	// The labels share a column, and an empty line parts two of them. What the session
	// asks is the last of them, and is set apart: it stays when the others have to go.
	var work []string
	blocks := labelled(sections, text)
	for i, block := range blocks {
		lines := &work
		if asks != "" && i == len(blocks)-1 {
			lines = &asked
		} else if len(work) > 0 {
			work = append(work, "")
		}
		for _, spans := range block {
			*lines = append(*lines, line(spans, nil))
		}
	}
	keys := line(m.detailKeys(*p, pane), nil)
	// A label says nothing without its text, so what the session asks is there whole,
	// under a line of the top at least, or not at all.
	if len(asked) > max(0, height-2) {
		asked, message = nil, did.Said
	}
	room := height - len(top) - len(asked) - 1
	// A detail too low for all of it gives up its latest message first, then what the
	// work is, and then the lines from the top that are left over.
	if len(work) > 0 {
		work = work[:min(len(work), max(0, room-1))]
		for len(work) > 0 && work[len(work)-1] == "" {
			work = work[:len(work)-1]
		}
		work = append(work, "")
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
	// It has no more of the detail than its share, and that with its heading.
	most := min(room, max(height/saidShare, minDetailSaid+1)) - 1
	if most >= minDetailSaid && len(message) > 0 {
		if len(asked) > 0 {
			said = append(said, "")
		}
		said = append(said, line(heading(saidHeading, did.SaidAt, text), nil))
		rows, before := m.saidEnd(message, did.Earlier, text-lipgloss.Width(quoteMark), most)
		if before > 0 {
			said = append(said, line(counted(before), nil))
		}
		for _, spans := range rows {
			said = append(said, line(m.quoted(spans), nil))
		}
	}

	lines := append(top, work...)
	lines = append(append(lines[:min(len(lines), max(0, height-len(asked)-1))], asked...), said...)
	for len(lines)+1 < height {
		lines = append(lines, "")
	}
	return append(lines, keys)[:height]
}
