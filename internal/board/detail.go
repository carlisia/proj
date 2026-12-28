package board

import (
	"cmp"
	"fmt"
	"image/color"
	"math"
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
	"github.com/carlisia/rex-proj/internal/rex"
)

const (
	// minDetailWidth is the least that the detail of the selected session takes beside the
	// list, with the rule between the two. A board too narrow for both has the list alone.
	minDetailWidth = 50

	// maxDetailText is how wide the text of the detail runs on a wide board.
	maxDetailText = 100

	// The rows of the detail that are to spare go to what it runs in the background until all
	// of that shows, and then to its latest message, which has none before each of the workers
	// is named. minDetailSaid is how many rows the message has under its heading at least, or
	// it is left out. A message that needs fewer has those.
	minDetailSaid = 3

	maxWorkerRows  = 2  // rows that a worker takes at most, with its note
	maxWorkerModel = 20 // columns that the name of a worker's model takes at most

	maxDoingRows = 4 // rows that the latest step takes at most

	saidHeading = "Last message"
	restsNote   = " rests" // goes after the name of a worker that rests
	shellNote   = "shell"  // is where the model of a worker stands, for a shell command

	// The labels of what a recap tells of a session: what its work is, the step to take
	// next, and what it waits on. Their texts start labelGap past the longest of them.
	goalLabel, nextLabel, waitLabel = "Goal", "Next", "Waiting on"
	labelGap                        = 2

	// staleNext and staleWait go before a next step and before what a session waits on,
	// where the session has said or done something since the recap that names them.
	staleNext, staleWait = "(may be done)", "(may be over)"

	// The labels of the latest step of a session, in a turn or not, and of what it started
	// and that runs apart from its own turn. They are in the column of the other labels.
	doingLabel, workersLabel = "Doing", "Workers"

	// clearedLabel is the label of what a session asked before the user cleared it, and
	// clearedMark goes before that, in its text.
	clearedLabel, clearedMark = "Asked", "(cleared)"

	// minHeadingRule is how short the rule of a section's heading gets before the heading
	// gives up its age for it.
	minHeadingRule = 3
)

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

// goal is the goal that a recap names, without the label that it may have there, which the
// detail has its own for.
func goal(said string) string {
	lead := goalLabel + ":"
	if len(said) <= len(lead) || !strings.EqualFold(said[:len(lead)], lead) {
		return said
	}
	said = strings.TrimSpace(said[len(lead):])
	first, size := utf8.DecodeRuneInString(said)
	return string(unicode.ToUpper(first)) + said[size:]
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
	return lines[from:], earlier + from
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
	s, isUp := m.chosenRow()
	if !isUp || m.detailWidth() == 0 || !s.state.needsYou() {
		return 0, 0, 0
	}
	return m.listWidth() + ruleWidth + 1, m.headerHeight() + m.bodyHeight() - 1, lipgloss.Width(s.button())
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
func (m model) detailKeys(s session) []span {
	var keys []span
	if s.state.needsYou() {
		pressed := lipgloss.NewStyle().Bold(true).Foreground(m.ink(solid)).Background(m.ink(s.state.traits().hue))
		keys = []span{{s.button(), pressed}, {"  " + openKey, dim}}
	} else {
		keys = []span{{openKey, normal}, {" open", dim}}
	}
	// A session of a project can start over from the checkpoint. One of no project cannot.
	if !isNoProject(s.project) {
		keys = append(keys, span{keyGap + freshKey, normal}, span{" reset", dim})
	}
	switch {
	case s.cleared:
		keys = append(keys, span{keyGap + clearKey, normal}, span{" needs you again", dim})
	case s.state.clearable():
		keys = append(keys, span{keyGap + clearKey, normal}, span{" clear", dim})
	}
	return keys
}

// stateSince is when the time beside the state of a session counts from. A session at work
// counts from when the session began, where its transcript tells: Claude Code reports that
// state again at each step it takes, so the time of the report is that of the latest step.
// Any other state counts from its report, which is when the session came to it.
func (s session) stateSince() time.Time {
	if s.state == stateWorking && !s.did.Began.IsZero() {
		return s.did.Began
	}
	return s.since
}

// doing is the latest step of a session, in a turn or not: the last thing it did, by what
// Claude said it is for where it said so. It is empty for a session with no step to tell.
func doing(did claude.Activity) string {
	for _, step := range slices.Backward(did.Steps) {
		if !step.Said {
			return cmp.Or(step.Note, step.Text)
		}
	}
	return ""
}

// workerRank orders what a session started in its detail: what waits, what works, what rests.
func workerRank(worker rex.Worker) int {
	switch state(worker.State) {
	case stateAsks:
		return 0
	case stateWorking:
		return 1
	}
	return 2
}

// workerSince is when the time beside a worker counts from. A worker at work counts from
// when it began. Any other counts from when it came to its state, or from when it began
// where no record tells of that.
func workerSince(worker rex.Worker) time.Time {
	if state(worker.State) == stateWorking || worker.Changed.IsZero() {
		return worker.Since
	}
	return worker.Changed
}

// workerDetail has what a session started and that runs apart from its own turn, as rows of a
// width: how many are at work, wait and rest, in words, after the pulse of a session that
// rests, and then each worker by name with its note. Those that wait come first and say why.
//
// Before its name a worker has the time of workerSince, where its record tells: in a column as
// wide as the longest of those times, which the names line up after. A list in which no
// worker tells has no such column. The model that a worker runs on has a column like it, next,
// where a shell command has shellNote.
//
// It takes no more rows than most. Each worker has one before any has a second for its note,
// and where not every worker has one, the last row says how many are left out.
func (m model) workerDetail(s session, width, most int) [][]span {
	if len(s.workers) == 0 || most <= 0 {
		return nil
	}
	var count []span
	for _, of := range []struct {
		n         int
		one, many string
		style     lipgloss.Style
	}{
		{s.running, "running", "running", normal},
		{s.waiting, "waits", "wait", bold.Foreground(m.ink(yellow))},
		{len(s.workers) - s.running - s.waiting, "rests", "rest", dim},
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
	if s.rests() {
		// The workers of a session that does not work itself are the only thing of it that moves.
		count = append([]span{{m.beat() + " ", dim.Foreground(m.ink(cyan))}}, count...)
	}
	workers := slices.Clone(s.workers)
	slices.SortStableFunc(workers, func(a, b rex.Worker) int { return workerRank(a) - workerRank(b) })
	lines := [][]span{count}
	now, times, column := time.Now(), make([]string, len(workers)), 0
	models, named := make([]string, len(workers)), 0
	for i, worker := range workers {
		if since := workerSince(worker); !since.IsZero() {
			times[i] = age(now.Sub(since))
			column = max(column, lipgloss.Width(times[i]))
		}
		models[i] = ansi.Truncate(modelText(worker.Model), maxWorkerModel, "...")
		if worker.Shell {
			models[i] = shellNote
		}
		named = max(named, lipgloss.Width(models[i]))
	}
	// led puts a time and a model before the first of a worker's rows, and their widths before
	// the others.
	led := func(at, model string, ink lipgloss.Style, rows [][]span) [][]span {
		for i, row := range rows {
			var lead []span
			if column > 0 {
				lead = append(lead, span{fmt.Sprintf("%*s  ", column, at), ink})
			}
			if named > 0 {
				rest := strings.Repeat(" ", apart(named)-lipgloss.Width(model))
				lead = append(lead, span{model, m.modelInk()}, span{rest, normal})
			}
			rows[i] = append(lead, row...)
			at, model = "", ""
		}
		return rows
	}
	width -= apart(column) + apart(named)
	for i, worker := range workers {
		rest, left := len(workers)-i, most-len(lines)
		if rest > left && left <= 1 {
			if left == 1 {
				lines = append(lines, led("", "", dim, [][]span{{{fmt.Sprintf("%d more", rest), dim}}})...)
			}
			break
		}
		spans, ink, timeInk := []span{{worker.Name, dim}}, dim, dim
		switch workerRank(worker) {
		case 0:
			ink = normal.Foreground(m.ink(yellow))
			spans = []span{{worker.Name, normal}, {" " + waitsNote, bold.Foreground(m.ink(yellow))}}
		case 1:
			timeInk = m.askInk(m.ink(green)) // as dim as what a session asks
			spans = []span{{worker.Name, timeInk}}
		case 2:
			spans = append(spans, span{" " + restsNote, dim})
		}
		if worker.Note != "" {
			spans = append(spans, span{": " + worker.Note, ink})
		}
		// The workers under this one have a row each before it has a second.
		rows := min(maxWorkerRows, max(1, left-rest+1))
		lines = append(lines, led(times[i], models[i], timeInk, capped(wrapSpans(spans, width), rows, width))...)
	}
	return lines
}

// renderDetail draws the detail of the selected session in a width, as lines of a height.
// From the top it has the session's name and state, where it is, what there is to tell of
// it and what it asks, each under a label, and the end of its latest message, in the rows
// that the rest leaves to it. On the last line of all it has the keys that act on the session.
//
// It has an empty row above the keys, which only a worker's name or the session's own takes,
// and more of them only once each worker is named.
func (m model) renderDetail(width, height int) []string {
	s, isUp := m.chosenRow()
	if !isUp || height <= 0 {
		return nil
	}
	did, badge := s.did, s.state.traits()
	tint := m.ink(badge.hue)
	text := max(1, min(width-2, maxDetailText))
	line := func(left, right []span) string {
		return " " + row(width-1, nil, append([]span{}, left...), right)
	}

	// Its name, and what state it is in for how long: beside the name where both fit.
	state := []span{{badge.mark + " " + badge.word, bold.Foreground(tint)}}
	if since := s.stateSince(); !since.IsZero() {
		state = append(state, span{" for " + lasting(time.Since(since)), dim})
	}
	name := s.name
	if !isNoProject(s.project) {
		name = m.name(s.project)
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
	if s.tab != "" {
		where = append(where, "tab "+s.tab)
	}
	if at := s.location(""); at != "" {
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

	// What its work is, what it did last, and what it runs beside that.
	next, wait := claude.SplitNext(did.Next)
	nextNote, waitNote := "", ""
	if did.Next == "" {
		next, wait = claude.SplitNext(did.StaleNext)
		nextNote, waitNote = staleNext, staleWait
	}
	workerRows := math.MaxInt // that what it runs may take
	stepInk := normal
	if !s.busy() {
		stepInk = dim // outside a turn the step is past
	}
	sections := []section{
		{goalLabel, told("", goal(did.Goal), normal, 0)},
		{nextLabel, told(nextNote, next, normal, 0)},
		{waitLabel, told(waitNote, wait, normal, 0)},
		{doingLabel, told("", doing(did), stepInk, maxDoingRows)},
	}
	if len(s.workers) > 0 {
		sections = append(sections, section{workersLabel, func(width int) [][]span { return m.workerDetail(s, width, workerRows) }})
	}

	// What it asks comes under that, and the keys are on the last line of all.
	asks := ""
	if s.state.needsYou() || s.cleared {
		asks = s.asks()
	}
	// The detail says nothing twice. Where the message ends with what the session asks, and
	// that fits here whole, it is here as the message has it, and the message ends before it.
	message := did.Said
	if asks != "" {
		ink := m.askInk(tint)
		label, mark := badge.label, ""
		if s.cleared {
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
	var texts, workers, asked [][]span
	layOut := func() {
		blocks := labelled(sections, text)
		texts, workers, asked = nil, nil, nil
		if last := len(blocks) - 1; asks != "" {
			blocks, asked = blocks[:last], blocks[last]
		}
		if last := len(blocks) - 1; len(s.workers) > 0 {
			blocks, workers = blocks[:last], blocks[last]
		}
		for i, block := range blocks {
			if i > 0 {
				texts = append(texts, nil)
			}
			texts = append(texts, block...)
		}
		// A label says nothing without its text, so what the session asks is there whole,
		// under a line of the top at least, or not at all.
		if len(asked) > max(0, height-2) {
			asked, message = nil, did.Said
		}
	}
	layOut()

	// What it runs and its message share the rows that the rest leaves. Each part of the
	// detail but the last has an empty line after it, which free counts with the part.
	free := height - len(top) - 1
	for _, part := range [][][]span{texts, asked} {
		free -= parted(part)
	}
	all := m.saidLines(message, text-lipgloss.Width(quoteMark))
	least := len(all)
	if did.Earlier > 0 {
		least++
	}
	least = 1 + min(least, minDetailSaid) // with its heading
	// An empty line keeps the keys apart from what is above them. The message and the texts
	// make room for it. It is left out where a worker needs the row for its name, and where the
	// first line of the top does.
	gap := 1
	if len(s.workers) > 0 && free <= 1+len(s.workers) || height-len(asked) < 3 {
		gap = 0
	}
	// One that is the question alone is said once, and none is said before each worker has a row
	// for its name, under the count of them.
	isSaid := len(message) > 0 && free-gap >= least+parted(workers[:min(len(workers), 1+len(s.workers))])
	if len(workers) > 0 {
		room := free - gap
		if isSaid {
			room -= least + 1
		}
		// The count of what it runs stays, also where the texts above it are cut for it.
		if room = max(1, room); len(workers) > room {
			workerRows = room
			layOut()
		}
		free -= parted(workers)
	}
	// A detail too low for all of it gives up its latest message first, then the names of
	// what it runs, then what the work is, and then the lines from the top that are left over.
	if over := gap - 1 - free; over > 0 {
		texts = texts[:max(0, len(texts)-over)]
		for len(texts) > 0 && len(texts[len(texts)-1]) == 0 {
			texts = texts[:len(texts)-1]
		}
	}

	lines := top
	for _, part := range [][][]span{texts, workers} {
		for _, spans := range part {
			lines = append(lines, line(spans, nil))
		}
		if len(part) > 0 {
			lines = append(lines, "")
		}
	}
	lines = lines[:min(len(lines), max(0, height-len(asked)-1-gap))]
	for _, spans := range asked {
		lines = append(lines, line(spans, nil))
	}
	if isSaid {
		if len(asked) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, line(heading(saidHeading, did.SaidAt, text), nil))
		rows, before := lastLines(all, did.Earlier, free-1-gap)
		if before > 0 {
			lines = append(lines, line(counted(before), nil))
		}
		for _, spans := range rows {
			lines = append(lines, line(m.quoted(spans), nil))
		}
	}
	for len(lines)+1 < height {
		lines = append(lines, "")
	}
	return append(lines, line(m.detailKeys(s), nil))[:height]
}

// parted is how many rows a part of the detail takes with the empty line that parts it from
// the next one. A part that is not there takes none.
func parted(part [][]span) int {
	if len(part) == 0 {
		return 0
	}
	return len(part) + 1
}
