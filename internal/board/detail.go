package board

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/text"
)

const (
	// minDetailWidth is the least that the detail of the selected session takes beside the
	// list, with the rule between the two. A board too narrow for both has the list alone.
	minDetailWidth = 50

	// maxDetailText is how wide the text of the detail runs on a wide board.
	maxDetailText = 100

	// detailEdge is how many columns of the detail are empty before its text.
	detailEdge = 2

	// The latest message has saidRows under its heading before the workers have any but that of
	// their count, and after them what they leave. Where the detail is too low for that many, it
	// has what there is, and with less than minDetailSaid it is left out. A message that needs
	// fewer rows has all that it needs, in either case.
	saidRows, minDetailSaid = 8, 3

	// saidHeadRows is how many rows the heading of the message takes, with an empty one on each side.
	saidHeadRows = 3

	maxWorkerRows = 2  // rows that a worker takes at most, with its note
	maxModel      = 20 // columns that the name of a model takes at most
	minCutModel   = 8  // columns that a cut name keeps at least where the start stays beside it

	maxDoingRows = 4 // rows that the latest step takes at most

	saidHeading = "Last message"
	shellNote   = "shell" // is where the model of a worker stands, for a shell command

	// The labels of what a recap says about a session: what its work is, the step to take
	// next, and what it waits on.
	goalLabel, nextLabel, waitLabel = "Goal", "Next", "Waits on"

	// staleGoal, staleNext and staleWait go before a goal, a next step and what a session
	// waits on, where it has said or done something since the recap that names them.
	staleGoal, staleNext, staleWait = "(may be out of date)", "(may be done)", "(may be over)"

	// The labels of the latest step of a session, in a turn and once that is over, and of what
	// it started and that runs apart from its own turn. They are in the column of the others.
	doingLabel, doneLabel, workersLabel = "Doing", "Done", "Workers"

	// clearedLabel is the label of what a session asked before the user cleared it, and
	// clearedMark goes before that, in its text.
	clearedLabel, clearedMark = "Asked", "(cleared)"

	// labelColumn is where the text beside every label starts, whichever labels a session has.
	labelColumn = len(workersLabel) + 3
)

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

// goal is the goal that a recap names, without the label that it may have there, which the
// detail and a card have their own for.
func goal(said string) string {
	lead := goalLabel + ":"
	if len(said) <= len(lead) || !strings.EqualFold(said[:len(lead)], lead) {
		return said
	}
	said = strings.TrimSpace(said[len(lead):])
	first, size := utf8.DecodeRuneInString(said)
	return string(unicode.ToUpper(first)) + said[size:]
}

// labelled lays sections out, each as rows of its own: the labels muted, in a column of
// their own, and the rows of each text from labelColumn. One with nothing to say, and its
// label, is left out.
func (m model) labelled(sections []section, width int) [][][]span {
	var blocks [][][]span
	for _, s := range sections {
		if s.rows == nil {
			continue
		}
		var block [][]span
		label := s.label
		for _, row := range s.rows(max(1, width-labelColumn)) {
			lead := fmt.Sprintf("%-*s", labelColumn, label)
			if label != "" {
				lead += labelMark
			}
			block = append(block, append([]span{{lead, m.muted()}}, row...))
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

// tell is the rows of a text for a section, after a muted note where there is one: wrapped,
// and cut off with dots after the most rows there may be, or whole when most is 0. It is nil
// for no text.
func (m model) tell(note, text string, most int) func(width int) [][]span {
	if text == "" {
		return nil
	}
	return func(width int) [][]span {
		var spans []span
		if note != "" {
			spans = append(spans, span{note + " ", m.muted()})
		}
		return capped(wrapSpans(append(spans, span{text, normal}), width), most, width)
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

// saidHead is the row over the latest message, in a width: its name, and at the right how many
// lines of it come before those that show, how many are below them, and how long ago it came,
// where that is known. In a line without room for all of that, the age goes first.
func (m model) saidHead(earlier, below int, at time.Time, width int) []span {
	lines := func(n int, kind string) string {
		if n == 1 {
			return "1 " + kind + "line"
		}
		return fmt.Sprintf("%d %slines", n, kind)
	}
	var right []span
	switch {
	case earlier > 0 && below > 0:
		right = []span{{fmt.Sprintf("%s, %d below", lines(earlier, "earlier "), below), m.muted()}}
	case earlier > 0:
		right = []span{{lines(earlier, "earlier "), m.muted()}}
	case below > 0:
		right = []span{{lines(below, "") + " below", m.muted()}}
	}
	if !at.IsZero() {
		ago := age(m.sinceShown(at)) + " ago"
		if len(right) > 0 {
			ago = keyGap + ago
		}
		if spanWidth(right)+lipgloss.Width(saidHeading+ago)+2 <= width {
			right = append(right, span{ago, m.muted()})
		}
	}
	gap := strings.Repeat(" ", max(0, width-lipgloss.Width(saidHeading)-spanWidth(right)))
	return append([]span{{saidHeading + gap + asideMark, m.muted()}}, right...)
}

// action is one of the actions on a line of the detail or of a card: the key that a click on it
// presses, and where it is on that line.
type action struct {
	key   string
	x     int
	spans []span
}

// actions are the actions on a line, from its left, keyGap apart.
type actions []action

// openAction is the button that opens a session: its key and then its label, as the footer has
// its keys.
func (m model) openAction(label string) action {
	return action{key: openKey, spans: []span{{" " + openKey + label, normal.Foreground(m.ink(solid)).Background(m.ink(paper))}}}
}

// withAction returns the actions with one more at their end: its key, and what it does.
func (m model) withAction(on actions, key, does string) actions {
	x := 0
	if len(on) > 0 {
		x = on.width() + len(keyGap)
	}
	return append(slices.Clip(on), action{key, x, []span{{key, normal}, {" " + does, m.muted()}}})
}

// withLast is withAction for the one that goes first where a line is too narrow for all of them.
func (m model) withLast(on actions, key, does string, width int) actions {
	if more := m.withAction(on, key, does); more.width() <= width {
		return more
	}
	return on
}

func (on actions) width() int {
	if len(on) == 0 {
		return 0
	}
	last := on[len(on)-1]
	return last.x + spanWidth(last.spans)
}

// at returns the key of the action in a column of the line, or "" beside them.
func (on actions) at(x int) string {
	for _, a := range on {
		if x >= a.x && x < a.x+spanWidth(a.spans) {
			return a.key
		}
	}
	return ""
}

// line is the actions as they are drawn.
func (on actions) line() []span {
	var spans []span
	for i, a := range on {
		if i > 0 {
			spans = append(spans, span{keyGap, normal})
		}
		spans = append(spans, a.spans...)
	}
	return spans
}

// headLines are the lines of the detail over its buttons: an empty one, the name of the session, its
// state, and an empty one.
const headLines = 4

// roomyDetail is the height from which the detail has the empty line over the name. There is room
// then for the buttons, all that a session can ask, a row for each of the five labels, saidRows of its
// message and the empty last line, with what is asked and each label under an empty line.
const roomyDetail = headLines + 1 + (1 + maxAskLines) + 5*2 + saidHeadRows + saidRows + 1

// buttonsAt is the line of the detail that has its buttons, in a height. It goes by the size of the
// terminal alone, so it is the same for every session, and while the footer says something: the empty
// line over the name goes first, below roomyDetail, and then the last of the lines over it go where
// what a session asks, with as many rows as that can have, would else have no room below. The name stays
// longest.
func (m model) buttonsAt(height int) int {
	quiet := height + m.footerHeight() - quietFooter
	head := headLines
	if quiet < roomyDetail {
		head--
	}
	return min(head, max(quiet-1-maxAskLines, 1), height-1)
}

// nameLine is what a session goes by, and after it the number of its project with the category, or that
// it has no project, and its tab, in one line of a width. Where it is too long the category goes first,
// and then the name is cut, down to minNameWidth. Below that the name has the line for itself, and is
// whole, for the line to cut.
func (m model) nameLine(s session, width int) (name, after string) {
	number, category := noProject, ""
	if !isNoProject(s.project) {
		number = ""
		if parts := namePattern.FindStringSubmatch(text.Shown(s.project.Name)); parts != nil {
			number = parts[1]
		}
		category = m.in(s.project.Category)
	}
	name = s.called()
	for _, project := range []string{strings.TrimSpace(number + category), number} {
		if after = ""; project != "" {
			after = " - " + project
		}
		if s.tab != "" {
			after += "  " + s.tab
		}
		if lipgloss.Width(name+after) <= width {
			return name, after
		}
	}
	room := width - lipgloss.Width(after)
	if room < minNameWidth {
		return name, ""
	}
	return ansi.Truncate(name, room, "..."), after
}

// detailButtons are the keys that act on the session of the detail, in a line of a width under its
// name. The first is that of its card, or one that opens a session which waits for nothing. After
// it they stand by how much they differ from one session to the next, the least first, so that a
// key keeps its place: the one that asks whether to close the tab, the one that leads to the card
// of its project, or makes one for a session of no project, the one that clears the session, and
// the one that starts a project fresh. Where a line is too narrow for all of them, the one for the
// tab goes first, and then the one for the project.
func (m model) detailButtons(s session, width int) actions {
	type button struct{ key, does string }
	var tab, card, fresh, clearing []button
	switch {
	case m.opts.CloseTab == nil:
	case m.saves(s):
		tab = []button{{closeKey, "Keep the " + s.place()}}
	default:
		tab = []button{{closeKey, "Close the " + s.place()}}
	}
	switch {
	case m.leadsToCard(s):
		card = []button{{viewKey, "Project"}}
	case m.canName(s):
		card = []button{{newKey, "New project"}}
	}
	// R starts the project of a session fresh. A session of no project has nothing to start.
	if !isNoProject(s.project) {
		fresh = []button{{freshKey, "Fresh"}}
	}
	switch {
	case s.cleared:
		clearing = []button{{clearKey, "Needs you again"}}
	case s.state.clearable():
		clearing = []button{{clearKey, "Clear"}}
	case s.state == stateUnread:
		clearing = []button{{clearKey, "Mark read"}}
	case s.state == stateIdle:
		clearing = []button{{clearKey, "Mark unread"}}
	}
	lay := func(all ...[]button) actions {
		on := actions{m.openAction(cmp.Or(s.button(), openButton))}
		for _, b := range slices.Concat(all...) {
			on = m.withAction(on, b.key, b.does)
		}
		return on
	}
	if lay(card, clearing, fresh).width() > width {
		card = nil
	}
	if lay(tab, card, clearing, fresh).width() > width {
		tab = nil
	}
	return lay(tab, card, clearing, fresh)
}

// detailRoom is how wide the text of the detail is in a width of the detail.
func detailRoom(width int) int { return max(1, min(width-detailEdge, maxDetailText)) }

// detailKey returns the key of the button or of the count under the pointer, or "" beside them.
func (m model) detailKey(x, y int) string {
	s, isUp := m.detailed()
	if !isUp || m.detailWidth() == 0 {
		return ""
	}
	at := m.drawDetail(m.detailWidth()-ruleWidth, m.bodyHeight())
	x, y = x-m.listWidth()-ruleWidth-detailEdge, y-m.headerHeight()
	switch {
	case y < 0:
	case y == at.buttons:
		return m.detailButtons(s, detailRoom(m.detailWidth()-ruleWidth)).at(x)
	case y == at.count && x >= labelColumn && x < labelColumn+spanWidth(m.workerCount(s)) && s.idle() > 0:
		return idleKey
	}
	return ""
}

// showIdle reveals the workers that are idle in the detail, or hides them. It stays as it is on a
// session that has none, where neither would show.
func (m *model) showIdle() {
	s, isUp := m.chosenRow()
	if !isUp || m.detailWidth() == 0 {
		return
	}
	if !s.showsWorkers() || s.idle() == 0 {
		m.report("this session has no idle workers", nil)
		return
	}
	m.revealsIdle = !m.revealsIdle
}

// stateSince is when the time beside the state of a session counts from, on its row, on its
// card and in the detail. A session at work counts from the latest message that the user sent
// it, where its transcript has that: Claude Code reports that state again at each step it
// takes, so the time of the report is that of the latest step. Any other state counts from its
// report, which is when the session came to it.
func (s session) stateSince() time.Time {
	if s.state == stateWorking && !s.did.Sent.IsZero() {
		return s.did.Sent
	}
	return s.since
}

// startOf says how long ago a session started, for after the time that its state has lasted. It is
// empty where that is unknown, and where it would say the same as that time: within a minute of it
// the two would differ for a moment only, as one of them goes on to the next unit. A start that is
// still to come, by a clock that is behind, is unknown too.
func (m model) startOf(s session) string {
	start, since := s.did.Started, s.stateSince()
	if start.IsZero() || m.sinceShown(start) < 0 {
		return ""
	}
	ago := age(m.sinceShown(start))
	if !since.IsZero() && (since.Sub(start) < time.Minute || age(m.sinceShown(since)) == ago) {
		return ""
	}
	return "   started " + ago + " ago"
}

// doing is the latest step of a session, in a turn or not: the last thing it did, by what
// Claude said it is for where it said so. It is empty for a session with no step to show. most
// is how many rows it takes at most: one for a command as it is.
func doing(did claude.Activity) (text string, most int) {
	for _, step := range slices.Backward(did.Steps) {
		switch {
		case step.Said:
		case step.Command && step.Note == "":
			return step.Text, 1
		default:
			return cmp.Or(step.Note, step.Text), maxDoingRows
		}
	}
	return "", 0
}

// workerState is the state that the detail shows of a worker. One that neither waits nor works is
// idle.
func workerState(worker sessions.Worker) state {
	switch s := state(worker.State); s {
	case stateAsks, stateWorking:
		return s
	}
	return stateIdle
}

// byState orders two workers in the detail: what waits, what works, what is idle, and in each a
// shell command after the agents.
func byState(a, b sessions.Worker) int {
	order := cmp.Compare(workerState(a).traits().group, workerState(b).traits().group)
	if order != 0 || a.Shell == b.Shell {
		return order
	}
	if a.Shell {
		return 1
	}
	return -1
}

// workerSince is when the time beside a worker counts from. A worker at work counts from
// when it began. Any other counts from when it came to its state, or from when it began
// where no record has that.
func workerSince(worker sessions.Worker) time.Time {
	if state(worker.State) == stateWorking || worker.Changed.IsZero() {
		return worker.Since
	}
	return worker.Changed
}

// workerCount says how many workers of a session are at work, wait and are idle. Those that are
// idle have the key beside them that reveals them, or hides them.
func (m model) workerCount(s session) []span {
	muted := m.muted()
	var count []span
	for _, of := range []struct {
		n         int
		one, many string
		style     lipgloss.Style
	}{
		{s.running, "running", "running", normal},
		{s.waiting, "waits", "wait", normal.Foreground(m.strong(yellow))},
		{s.idle(), "idle", "idle", muted},
	} {
		if of.n == 0 {
			continue
		}
		if len(count) > 0 {
			count = append(count, span{", ", muted})
		}
		word := of.many
		if of.n == 1 {
			word = of.one
		}
		count = append(count, span{strconv.Itoa(of.n) + " " + word, of.style})
	}
	switch {
	case s.idle() == 0:
	case !m.revealsIdle:
		count = append(count, span{keyGap + idleKey + " Reveal", muted})
	default:
		count = append(count, span{keyGap + idleKey + " Hide", muted})
	}
	return count
}

// workerDetail has what a session started and that runs apart from its own turn, as rows of a
// width: the count of them, and then each worker by name with its note. Those that wait come first
// and say why. Those that are idle come last, or are only counted once the user hides them.
//
// Before all else a worker has the mark of its state, in the color of that. Before its name it has
// the time of workerSince, where its record has it: in a column as
// wide as the longest of those times, which the names line up after. A list in which no
// worker has one gets no such column. The model that a worker runs on is at the right end of its
// first row, where a shell command has shellNote.
//
// It takes no more rows than most. Each worker has one before any has a second for its note,
// and where not every worker has one, the last row says how many are left out. One that is idle takes
// no row from the others: where they just fit, it is in the count alone.
func (m model) workerDetail(s session, width, most int) [][]span {
	if most <= 0 {
		return nil
	}
	muted, calls := m.muted(), normal.Foreground(m.strong(yellow))
	workers := slices.Clone(s.workers)
	if !m.revealsIdle {
		workers = slices.DeleteFunc(workers, func(w sessions.Worker) bool { return workerState(w) == stateIdle })
	}
	slices.SortStableFunc(workers, byState)
	lines := [][]span{m.workerCount(s)}
	times, column := make([]string, len(workers)), 0
	models, named := make([]string, len(workers)), 0
	for i, worker := range workers {
		if since := workerSince(worker); !since.IsZero() {
			times[i] = age(m.sinceShown(since))
			column = max(column, lipgloss.Width(times[i]))
		}
		models[i] = ansi.Truncate(modelText(worker.Model), maxModel, "...")
		if worker.Shell {
			models[i] = shellNote
		}
		named = max(named, lipgloss.Width(models[i]))
	}
	// led puts a mark and a time before the first of a worker's rows and a model after it, and the
	// width of the first two before the others.
	text := width - apart(1) - apart(column) - apart(named)
	led := func(mark span, at, model string, rows [][]span) [][]span {
		for i, row := range rows {
			if column > 0 {
				row = append([]span{{fmt.Sprintf("%*s  ", column, at), muted}}, row...)
			}
			row = append([]span{mark, {"  ", normal}}, row...)
			if model != "" {
				ink := m.modelStyle()
				if model == shellNote {
					ink = muted
				}
				row = append(row, atRight(row, model, width), span{model, ink})
			}
			rows[i] = row
			mark, at, model = span{" ", normal}, "", ""
		}
		return rows
	}
	for i, worker := range workers {
		rest, left := len(workers)-i, most-len(lines)
		if left == 0 {
			break
		}
		// The last row says how many are left out, unless those are idle and this one is not.
		if left == 1 && rest > 1 && (workerState(worker) == stateIdle || workerState(workers[i+1]) != stateIdle) {
			more := fmt.Sprintf("%d more", rest)
			// The idle ones come last, so those that the user revealed can all be past this row.
			if first := slices.IndexFunc(workers, func(w sessions.Worker) bool { return workerState(w) == stateIdle }); first > i {
				more += fmt.Sprintf(", %d of them idle", len(workers)-first)
			}
			lines = append(lines, led(span{" ", normal}, "", "", [][]span{{{more, muted}}})...)
			break
		}
		badge := workerState(worker).traits()
		name, ink := normal, normal
		switch workerState(worker) {
		case stateAsks:
			ink = calls
		case stateIdle:
			name, ink = muted, muted
		}
		spans := []span{{worker.Name, name}}
		if worker.Note != "" {
			spans = append(spans, span{": " + worker.Note, ink})
		}
		// The workers under this one have a row each before it has a second.
		rows := min(maxWorkerRows, max(1, left-rest+1))
		mark := span{badge.mark, normal.Foreground(m.strong(badge.hue))}
		lines = append(lines, led(mark, times[i], models[i], capped(wrapSpans(spans, text), rows, text))...)
	}
	return lines
}

// question is what a session asks, or asked before the user cleared it, as rows of a width after
// a note where there is one. A command to approve is in a block of its own, cut to the rows there
// may be, and any other text is plain but for its code. Where the message of the session ends
// with what it asks, and that fits here whole, it is here in the words of the message, and
// message is the rest: the detail says nothing twice.
func (m model) question(s session, note string, width int) (rows [][]span, message []string) {
	var lead []span
	if note != "" {
		lead = []span{{note + " ", m.muted()}}
	}
	asks, band := s.asks(), m.mix(m.ink(gray), codeShare)
	message = s.did.Said
	if asks == "" {
		return nil, message
	}
	plain := func(text string) []span {
		var refs claude.Refs
		if strings.Contains(text, "][") {
			refs = claude.RefsOf(s.did.Said, claude.Fences(s.did.Said))
		}
		spans := dressed(text, normal, band, refs)
		for i := range spans {
			spans[i].style = spans[i].style.UnsetBold().UnsetItalic()
		}
		return spans
	}
	if parts := approval.FindStringSubmatch(asks); parts != nil {
		rows, room := [][]span{append(lead, span{parts[1], normal})}, max(1, width-len(codeIndent)-codeMargin)
		for _, part := range capped(wrapSpans([]span{{parts[2], normal}}, room), maxAskLines-1, room) {
			code := ""
			for _, s := range part {
				code += s.text
			}
			rows = append(rows, codeRow(code, width, band))
		}
		return rows, message
	}
	closing, lines := claude.Closing(message, claude.Plain(asks))
	if whole := wrapSpans(append(lead, plain(closing)...), width); lines > 0 && len(whole) <= maxAskLines {
		message = message[:len(message)-lines]
		for len(message) > 0 && strings.TrimSpace(message[len(message)-1]) == "" {
			message = message[:len(message)-1]
		}
		return whole, message
	}
	return capped(wrapSpans(append(lead, plain(asks)...), width), maxAskLines, width), message
}

// detailDrawing is the detail as drawDetail draws it.
type detailDrawing struct {
	lines []string

	// These are the lines with the buttons and with the count of the workers, or -1.
	buttons, count int

	// room is how wide the text is. A row of over that is wider is cut there as it is drawn.
	room int

	// name is that of the session where the row nameAt has it cut, with something after it.
	name   string
	nameAt int

	// top is the line of the message that shows first, and end the one that does at its end. Both
	// are 0 where all of the message shows, or none.
	top, end int

	// said is the line that the message starts in, under its heading, and bar its scroll bar.
	// Without a message, said is the number of lines.
	said int
	bar  bar

	// over are the rows before the message, one for each of their lines, and all are those of the
	// message, whichever show. They are of the lines in message, as rows says of each.
	over, all [][]span
	rows      []saidRow
	message   []string
}

// drawDetail draws the detail of the selected session in a width, as lines of a height, and
// says which of them has its buttons. From the top it has the session's name, its state with its
// model, the keys that act on it, and what it asks. Under those comes what there is to say about it,
// each part under a label, and its latest message, in the rows that the rest leaves: the end of
// it, or the part that the user scrolled to.
//
// A detail too low for all of it gives up the names of what it runs first, then its latest
// message, then what the work is, and then the lines under its name. The buttons stay. Its last
// line is empty where there is room for that.
func (m model) drawDetail(width, height int) detailDrawing {
	s, isUp := m.detailed()
	if !isUp || height <= 0 {
		return detailDrawing{buttons: -1, count: -1}
	}
	var lines [][]span
	did, badge, muted := s.did, s.state.traits(), m.muted()
	text := detailRoom(width)
	drawn := detailDrawing{buttons: m.buttonsAt(height), count: -1, room: text}
	add := func(spans ...span) { lines = append(lines, spans) }

	// The name is beside the first session of the list, which has the heading of a group over it.
	if drawn.buttons == headLines {
		add()
	}
	name, after := m.nameLine(s, text)
	if name != s.called() {
		drawn.name, drawn.nameAt = s.called(), len(lines)
	}
	add(span{name, bold}, span{asideMark + after, muted})
	state := []span{{badge.mark + " " + badge.word, normal.Foreground(m.strong(s.state.wordHue()))}}
	if since := s.stateSince(); !since.IsZero() {
		state = append(state, span{"  for " + lasting(m.sinceShown(since)), muted})
	}
	// The model is at the right end, as those of the workers are. The start goes before it does.
	// A name that Claude Code saves can be longer than maxModel columns: it is cut to the room
	// that the line has for it, so that the state and the start stay in view.
	start, model, room := m.startOf(s), modelText(s.did.Model), text-spanWidth(state)
	if lipgloss.Width(model) > maxModel {
		cut := min(room-2, maxModel)
		if w := lipgloss.Width(start); w > 0 && room-w-2 >= minCutModel {
			state = append(state, span{start, muted})
			cut = min(room-w-2, maxModel)
		}
		if model = ansi.Truncate(model, cut, "..."); model != "" {
			state = append(state, atRight(state, model, text), span{model, m.modelStyle()})
		}
	} else {
		if model != "" {
			room -= apart(lipgloss.Width(model))
		}
		if lipgloss.Width(start) <= room {
			state = append(state, span{start, muted})
		}
		if model != "" && room >= 0 {
			state = append(state, atRight(state, model, text), span{model, m.modelStyle()})
		}
	}
	add(state...)
	add()
	lines = lines[:drawn.buttons]
	add(m.detailButtons(s, text).line()...)

	message := did.Said
	if s.state.needsYou() {
		// What the session asks is there whole, or not at all, and apart from the buttons where
		// there is room for that.
		room := height - len(lines)
		asked, rest := m.question(s, "", text)
		if len(asked) > 0 && len(asked) < room {
			add()
		}
		if len(asked) <= room {
			lines, message = append(lines, asked...), rest
		}
	}

	// What its work is, what it did last, and what it runs beside that.
	next, wait := claude.SplitNext(cmp.Or(did.Next, did.StaleNext))
	goalNote, nextNote, waitNote := "", "", ""
	if did.Stale {
		goalNote, nextNote, waitNote = staleGoal, staleNext, staleWait
	}
	step, stepRows := doing(did)
	stepLabel := doneLabel
	if s.inTurn() {
		stepLabel = doingLabel
	}
	var sections []section
	if s.cleared && !s.state.needsYou() {
		sections = append(sections, section{clearedLabel, func(width int) (rows [][]span) {
			rows, message = m.question(s, clearedMark, width)
			return rows
		}})
	}
	sections = append(sections,
		section{goalLabel, m.tell(goalNote, goal(did.Goal), 0)},
		section{nextLabel, m.tell(nextNote, next, 0)},
		section{waitLabel, m.tell(waitNote, wait, 0)},
		section{stepLabel, m.tell("", step, stepRows)},
	)
	workerRows := math.MaxInt // that what it runs may take
	if s.showsWorkers() {
		sections = append(sections, section{workersLabel, func(width int) [][]span { return m.workerDetail(s, width, workerRows) }})
	}
	// The labels share a column, and an empty line parts two of them.
	var texts, workers [][]span
	layOut := func() {
		blocks := m.labelled(sections, text)
		texts, workers = nil, nil
		if last := len(blocks) - 1; s.showsWorkers() {
			blocks, workers = blocks[:last], blocks[last]
		}
		for i, block := range blocks {
			if i > 0 {
				texts = append(texts, nil)
			}
			texts = append(texts, block...)
		}
	}
	layOut()

	// What it runs and its message share the rows that the rest leaves. The workers have that
	// of their count and no more before the message has as many as saidRows.
	free := height - len(lines) - parted(texts)
	told := m.laidOut(message, text)
	all := told.lines
	least := free - saidHeadRows - parted(workers[:min(len(workers), 1)]) // that the message has
	isSaid := len(message) > 0 && least >= min(len(all), minDetailSaid)
	// An empty row parts the last of them from the foot of the board, unless the message would have
	// less than its minimum for it, or without a message the last row of the texts would go.
	spare := least - min(len(all), minDetailSaid)
	if !isSaid {
		spare = least + saidHeadRows + max(0, len(texts)-1)
	}
	if spare > 0 {
		free, least = free-1, least-1
	}
	if len(workers) > 0 {
		room := free - 1
		if isSaid {
			room -= saidHeadRows + min(len(all), saidRows, least)
		}
		// The count of what it runs stays, also where the texts above it are cut for it.
		if room = max(1, room); len(workers) > room {
			workerRows = room
			layOut()
		}
		free -= parted(workers)
	}
	if free < 0 {
		texts = texts[:max(0, len(texts)+free)]
		for len(texts) > 0 && len(texts[len(texts)-1]) == 0 {
			texts = texts[:len(texts)-1]
		}
	}
	for i, part := range [][][]span{texts, workers} {
		if len(part) > 0 {
			add()
			if i == 1 {
				drawn.count = len(lines)
			}
		}
		lines = append(lines, part...)
	}
	if isSaid {
		room := min(len(all), free-saidHeadRows)
		end := len(all) - room
		top := end
		if m.scrolled.in(s) {
			top = min(top, m.scrolled.top)
		}
		add()
		add(m.saidHead(did.Earlier+top, end-top, did.SaidAt, text)...)
		add()
		drawn.top, drawn.end, drawn.bar = top, end, barOf(room, len(all), room, top)
		drawn.over, drawn.all, drawn.rows, drawn.message = lines, all, told.rows, message
		lines = append(slices.Clip(lines), all[top:top+room]...)
	} else {
		drawn.over = lines[:min(len(lines), height)]
	}
	drawn.said = len(drawn.over)
	drawn.lines = make([]string, height)
	for i, spans := range lines[:min(len(lines), height)] {
		if len(spans) > 0 {
			drawn.lines[i] = strings.Repeat(" ", detailEdge) + row(text, nil, spans, nil)
		}
	}
	if m.copying == nil || m.copying.foot == nil {
		m.showSelected(drawn, detailEdge)
	}
	return drawn
}

// apart is the width of something that is set apart from what is before it, and 0 for
// nothing.
func apart(width int) int {
	if width == 0 {
		return 0
	}
	return 2 + width
}

// atRight is what comes before a text for it to end a row of a width, in which these spans are.
func atRight(row []span, end string, width int) span {
	return span{strings.Repeat(" ", max(0, width-spanWidth(row)-lipgloss.Width(end))) + asideMark, normal}
}

// parted is how many rows a part of the detail takes with the empty line that parts it from
// what is above. A part that is not there takes none.
func parted(part [][]span) int {
	if len(part) == 0 {
		return 0
	}
	return len(part) + 1
}
