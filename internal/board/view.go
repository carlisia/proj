package board

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	maxMessageLines = 4

	// rule is the line between the list of the sessions and the detail of the selected one.
	// It runs down the whole body of the board, in a column of its own between them.
	rule      = "\u2502"
	ruleWidth = 1
)

const (
	keyGap = "   "
	// floor is the line between the columns and the footer.
	floor = "\u2500"
)

func (m model) View() tea.View {
	v := tea.NewView(m.draw())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "Projects"
	return v
}

func (m model) render() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	if !m.loaded {
		return m.withHelp(m.clip(m.footer("loading...")))
	}

	header := ""
	if m.headerHeight() > 0 {
		header = m.header() + "\n"
	}
	body := ""
	if m.view == sessionsView {
		body = m.renderSessions()
	} else {
		var views []string
		shown := m.atPress()
		for _, l := range shown.lanes() {
			views = append(views, shown.renderLane(l))
		}
		body = lipgloss.NewStyle().Height(m.bodyHeight()).MaxHeight(m.bodyHeight()).
			Render(lipgloss.JoinHorizontal(lipgloss.Top, views...))
	}
	name := ""
	if p := m.selected(); p != nil {
		name = m.name(*p)
	} else if m.countHere(everything) == 0 && m.view == projectsView && m.showsAll() {
		name = "no projects yet; the CLI command \"proj new TITLE\" makes one"
	} else if m.countHere(everything) == 0 && m.view == projectsView {
		name = "no projects" + m.in(m.category) + " yet; the CLI command \"proj new TITLE\" makes one"
	}
	// The terminal leaves out the last lines of a board that is higher than it is. The first ones go
	// here in their place, so that the keys are in the last row.
	lines := strings.Split(header+body+"\n"+m.clip(m.footer(name)), "\n")
	return m.withHelp(strings.Join(lines[max(0, len(lines)-m.height):], "\n"))
}

// floorLine closes the columns off from the footer, across the whole width. At its right it says
// what the marks of the header mean, where the board is wide enough for that. The one of legendGroup
// is lit, on a ground that takes a column of the gap on each side of it.
func (m model) floorLine() string {
	const after = 2
	marks := marksInWords()
	words := " " + strings.Join(marks, "  ") + " "
	before := m.width - lipgloss.Width(words) - after
	if before < after {
		return dim.Render(strings.Repeat(floor, m.width))
	}
	line := strings.Repeat(floor, before) + words + strings.Repeat(floor, after)
	lit, isLit := m.legendGroup()
	if !isLit || int(lit) >= len(marks) {
		return dim.Render(line)
	}
	on := " " + marks[lit] + " "
	start, end, _ := strings.Cut(line, on)
	return dim.Render(start) + m.litStyle(lit).Render(on) + dim.Render(end)
}

// litStyle is the style of a group over the footer while it is lit: its color, on the ground of what
// is selected. The idle ones have no color to stand out by, and the colors do not read on that ground
// with 16 colors, or where the terminal does not report its background. Those have the ink of what is
// lit in the header.
func (m model) litStyle(g group) lipgloss.Style {
	ink := m.strong(groups[g].hue)
	if groups[g].hue == slate || m.background == nil || fewColors() {
		ink = m.ink(paper)
	}
	return normal.Foreground(ink).Background(m.deepGround())
}

// footer is a line that closes the columns off, a line for the selection, or the footerLines
// in its place, the savingLine, and, after an empty line, a line of keys. Beside the detail, which
// starts with the name of what is selected, it has the first and the last of those lines alone.
func (m model) footer(name string) string {
	if m.finding {
		// The end of a long query stays in view, which is where typing goes on, with room after it
		// to say that nothing matches.
		const asks = "search: "
		query := endOf(m.query, max(1, m.width-len(asks+"_"+keyGap+noMatch)))
		asked := bold.Render(asks+query) + "_" + keyGap
		var found string
		if strings.TrimSpace(m.query) == "" {
			found = findPrompts[m.view]
		} else if m.selected() == nil {
			found = m.unmatched()
		} else {
			found = m.withClosedNote(name, m.width-lipgloss.Width(asked))
		}
		var help []string
		for _, h := range m.hints() {
			help = append(help, h.press+" "+h.does)
		}
		return m.floorLine() + "\n" + asked + found + "\n\n" + dim.Render(strings.Join(help, findKeyGap))
	}
	lines := m.footerLines()
	if len(lines) == 0 && !m.isQuiet() {
		note := ""
		if m.filter != everything && m.view == projectsView {
			note = fmt.Sprintf("   %s (%s)", m.filterInWords(), stateKey)
		}
		for _, lasting := range []string{m.cloud, m.unanswered()} {
			if lasting != "" {
				note += keyGap + lasting
			}
		}
		room := max(0, m.width-lipgloss.Width(note))
		name = ansi.Truncate(m.withClosedNote(name+dim.Render(m.selectedIn()), room), room, cutMark)
		lines = []string{name + dim.Render(note)}
	}
	help, end := "", 0
	for _, k := range m.hints() {
		help += strings.Repeat(" ", k.x-end) + normal.Render(k.press) + " " + dim.Render(k.does)
		end = k.x + k.width
	}
	if m.footerHeight() == 2 {
		return m.floorLine() + "\n" + help
	}
	if saving := m.savingLine(); saving != "" {
		lines = append(lines, saving)
	}
	// An empty line keeps the keys apart from what is above them.
	lines = append([]string{m.floorLine()}, lines...)
	return strings.Join(append(lines, "", help), "\n")
}

// selectedIn names the category of what is selected, where the header does not: for a project's
// session in the list, which has those of every category, and on a board without a header.
func (m model) selectedIn() string {
	if s, listed := m.chosenRow(); listed && !isNoProject(s.project) {
		if m.showsAll() && s.project.Category != "" {
			return "" // the name has it
		}
		return m.in(s.project.Category)
	}
	if m.view == projectsView && m.headerHeight() == 0 {
		if m.showsAll() {
			return "   all categories"
		}
		if m.filter != everything {
			return "" // the words for the filter have it
		}
		return m.in(m.category)
	}
	return ""
}

// footerLines are what the footer has in place of the selection: what the board asks, or else
// the latest message. A question goes first, since openKey answers it whatever else is said.
// There are none while the board has neither. A question whose session or card is not selected any
// more gives way to what became of it.
func (m model) footerLines() []string {
	if m.naming.key != "" {
		return m.naming.lines(m)
	}
	if asked := m.asking(); asked != nil {
		return asked
	}
	if m.aimed.key != "" {
		return wrapWhole(m.missed(m.aimed), max(1, m.width), m.mostLines())
	}
	rows := m.messageRows()
	d := detailDrawing{lines: make([]string, len(rows)), over: rows, buttons: -1}
	for i, spans := range rows {
		d.lines[i] = spans[0].style.Render(unmarked(spans[0].text))
	}
	if m.copying != nil && m.copying.foot != nil {
		m.showSelected(d, 0)
	}
	return d.lines
}

// messageRows are the lines of the message, with the marks for copying it. While the user selects
// text of a message, they are those of that one.
func (m model) messageRows() [][]span {
	if m.copying != nil && m.copying.foot != nil {
		return m.copying.foot
	}
	if m.message == "" {
		return nil
	}
	style := normal
	if m.failed {
		style = normal.Foreground(m.ink(red))
	}
	// A line of the message before the last one is cut to a line, and goes first where there is
	// no room for all: the last one can be a command to copy.
	var rows [][]span
	texts := strings.Split(m.message, "\n")
	for i, text := range texts {
		most := m.mostLines()
		if i < len(texts)-1 {
			most = 1
		}
		for _, line := range wrapWholeOn(text, max(1, m.width), most) {
			rows = append(rows, []span{{line, style}})
		}
	}
	return rows[max(0, len(rows)-m.mostLines()):]
}

// mostLines is how many footerLines there can be.
func (m model) mostLines() int { return min(maxMessageLines, max(1, m.height-8)) }

// clears says what clearKey does to the selected card: it clears one that needs the user,
// takes that back on one that was cleared, and marks an unread or an idle one. It is empty for any
// other card.
//
// The rank is that in the help line: to clear goes where needsYouKey does, and to mark is the first
// to go, for the sake of the keys that have no button on a card or in the detail.
func (m model) clears() (does string, rank int) {
	p := m.selected()
	if p == nil {
		return "", 0
	}
	s, isOpen := m.session(*p)
	switch {
	case isOpen && s.cleared:
		return "needs you again", 1
	case isOpen && s.state.clearable():
		return "clear", 1
	case isOpen && s.state == stateUnread:
		return "mark read", markRank
	case isOpen && s.state == stateIdle:
		return "mark unread", markRank
	}
	return "", 0
}

// hint is a key of the help line as it is on screen: from x, as wide as its own text. A
// click on it does what the key does, and one on the gap beside it does nothing.
type hint struct {
	shortcut
	x, width int
}

// hints lays out the help line, which is the last line of the board.
func (m model) hints() []hint {
	keys, gap := m.shownKeys(), keyGap
	switch m.input() {
	case helpInput:
		keys = helpKeys
		if _, most := m.helpRoom(); most == 0 {
			keys = slices.DeleteFunc(slices.Clone(keys), func(k shortcut) bool { return k.press == scrollKeys })
		}
	case findInput:
		keys, gap = findKeys, findKeyGap
	case namingInput:
		keys = newKeys
		if len(m.newIn()) < 2 {
			keys = slices.DeleteFunc(slices.Clone(keys), func(k shortcut) bool { return k.press == stateKey })
		}
	case aimInput:
		if m.asking() == nil {
			break // there is no question on the screen that they would answer
		}
		keys = aimKeys
		if tab := m.aimed.tab; tab != nil {
			keys = slices.DeleteFunc(slices.Clone(closeKeys), func(k shortcut) bool {
				return k.press == saveKey && !tab.offers || k.press == newKey && !tab.makes
			})
			keys[0].does = "close the " + tab.was.place()
			keys = upTo(rankThatFits(keys, m.width), keys)
		} else if m.aimed.fresh {
			keys = freshKeys
		} else if m.aimed.to == "" {
			keys = archiveKeys
		}
	}
	hints := make([]hint, 0, len(keys))
	x := 0
	for _, k := range keys {
		hints = append(hints, hint{k, x, lipgloss.Width(k.press + " " + k.does)})
		x += k.room() + len(gap)
	}
	if spare := m.width - (x - len(gap)); spare > 0 && m.naming.key == "" {
		for i := range hints {
			if slices.Contains(rightKeys, hints[i].press) {
				hints[i].x += spare
			}
		}
	}
	return hints
}

// tapped returns the key of the hint at a point, if a click there presses one. A hint that
// a narrow terminal cuts off, or puts its mark of that over, takes no click.
func (m model) tapped(x, y int) (tea.KeyPressMsg, bool) {
	hints := m.hints()
	if y != m.height-1 || len(hints) == 0 {
		return tea.KeyPressMsg{}, false
	}
	room := m.width
	if last := hints[len(hints)-1]; last.x+last.width > m.width {
		room -= len(cutMark)
	}
	for _, h := range hints {
		if key, taps := taps[h.press]; taps && x >= h.x && x < h.x+h.width && h.x+h.width <= room {
			return key, true
		}
	}
	return tea.KeyPressMsg{}, false
}

// shownKeys returns as many keys as the help line has room for: those of leadKeys, and then as
// many of the others as fit beside them.
func (m model) shownKeys() []shortcut {
	keys := projectsKeys
	if m.view == sessionsView {
		keys = listKeys
	}
	beside := besideKeys
	if m.opts.Sessions == nil {
		// A board that does not look at sessions has no list of them to go to.
		of := func(k shortcut) bool { return k.press == viewKey || k.press == clearKey }
		keys, beside = slices.DeleteFunc(slices.Clone(keys), of), slices.DeleteFunc(slices.Clone(beside), of)
	}
	if !m.cycles() {
		keys = slices.DeleteFunc(slices.Clone(keys), func(k shortcut) bool { return k.press == usageKey })
	}
	if m.view == projectsView && len(m.categories) < 2 {
		// One category has no other to go to, and a workspace without any has none of these keys.
		keys = slices.DeleteFunc(slices.Clone(keys), func(k shortcut) bool {
			return k.press == categoryKey || k.press == moveToKey || k.press == archiveKey && len(m.categories) == 0
		})
	}
	if m.view == projectsView && m.filterBeside(1) == m.filter {
		keys = slices.DeleteFunc(slices.Clone(keys), func(k shortcut) bool { return k.press == stateKey })
	}
	if m.view == projectsView && sorted[m.column] != "" {
		keys = slices.Clone(keys)
		keys[slices.IndexFunc(keys, func(k shortcut) bool { return k.does == "move" })].press = moveKeys
	}
	most := rankThatFits(slices.Concat(leadKeys, beside), m.width)
	lead := upTo(most, leadKeys)
	if does, rank := m.clears(); does != "" && most > 0 {
		keys = slices.Insert(slices.Clone(keys), 0, shortcut{clearKey, does, rank})
	}
	if len(lead) == len(leadKeys) {
		var last []shortcut
		if does := m.closes(); does != "" {
			last = append(last, shortcut{closeKey, does, closeRank})
		}
		// copyKey stands after every other key of the selection, so that it moves none of them.
		if m.copies() {
			last = append(last, shortcut{copyKey, "copy", copyRank})
		}
		at := slices.IndexFunc(keys, func(k shortcut) bool { return slices.Contains(rightKeys, k.press) })
		keys = slices.Insert(slices.Clone(keys), at, last...)
	}
	room := m.width
	for _, k := range lead {
		room -= k.room() + len(keyGap)
	}
	if m.view == sessionsView && len(lead) > 0 && lead[0].press == cardKeys {
		lead[0].press = rowKeys
	}
	return append(lead, upTo(rankThatFits(keys, room), keys)...)
}

// upTo returns the keys up to a rank.
func upTo(rank int, keys []shortcut) []shortcut {
	return slices.DeleteFunc(slices.Clone(keys), func(k shortcut) bool { return k.rank > rank })
}

// rankThatFits returns the highest rank up to which keys fit in a width, or else lastRank.
func rankThatFits(keys []shortcut, width int) int {
	most := lastRank
	for _, k := range keys {
		most = max(most, k.rank)
	}
	for ; most > lastRank; most-- {
		taken := -len(keyGap)
		for _, k := range upTo(most, keys) {
			taken += k.room() + len(keyGap)
		}
		if taken <= width {
			break
		}
	}
	return most
}

// cutMark ends a line of the footer that the terminal is too narrow for.
const cutMark = "..."

// endOf returns a text that the user types as it fits in so many columns: all of it, or its end
// after cutMark.
func endOf(typed string, room int) string {
	over := ansi.StringWidth(typed) - room
	if over <= 0 {
		return typed
	}
	cut := cutMark
	if room <= len(cut) {
		cut = ""
	}
	// A wide character that is half over the edge is not cut, and goes with the next column.
	end := ansi.TruncateLeft(typed, over+len(cut), cut)
	if ansi.StringWidth(end) > room {
		end = ansi.TruncateLeft(typed, over+len(cut)+1, cut)
	}
	return end
}

func (m model) clip(text string) string {
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], m.width, cutMark)
	}
	return strings.Join(lines, "\n")
}

func (m model) bodyHeight() int { return m.height - m.footerHeight() - m.headerHeight() }

// quietFooter is how many lines the footer has beside the detail while it has nothing else to say.
const quietFooter = 2

// footerHeight is how many lines the footer has: the floor and the keys, and an empty line and
// those over it, but for a footer beside the detail that has nothing else to say.
func (m model) footerHeight() int {
	lines := max(1, len(m.footerLines()))
	if m.finding {
		lines = 1 // that of the search, which a message waits behind
	}
	if m.isQuiet() {
		lines = 0
	}
	if !m.finding && m.savingLine() != "" {
		lines++
	}
	if lines == 0 {
		return quietFooter
	}
	return 3 + lines
}

// isQuiet reports whether the footer is one beside the detail that says nothing of what is selected.
func (m model) isQuiet() bool {
	return len(m.footerLines()) == 0 && !m.finding && m.cloud == "" && m.unanswered() == "" && m.view == sessionsView && m.detailWidth() > 0
}

// settle keeps each view scrolled to where it is shown.
func (m *model) settle() {
	if !m.loaded || m.width == 0 {
		return
	}
	if m.view == sessionsView {
		_, m.top, _ = m.onScreen()
		if s, _ := m.detailed(); m.scrolled.key != "" && !m.scrolled.in(s) {
			m.scrolled = scrolled{}
		}
		return
	}
	first := make([]int, len(columns))
	copy(first, m.first)
	for _, l := range m.lanes() {
		_, first[l.column], _ = m.visible(l)
	}
	m.first = first
	m.from = m.lanes()[0].column
}

// window returns the range of cards to show in a height. It starts at first, or as near to
// it as it takes to show the picked card, if any, and to leave no room unused below. The
// leads are how many lines of each card do not show when it is the topmost one.
func window(cards []string, leads []int, first, picked, height int) (from, to int) {
	if len(cards) == 0 {
		return 0, 0
	}
	from = min(first, len(cards)-1)
	if picked >= 0 {
		from = min(from, picked)
	}
	used := 0
	for to = from; to < len(cards); to++ {
		used += lipgloss.Height(cards[to])
		for used-leads[from] > height && from < picked && to <= picked {
			used -= lipgloss.Height(cards[from])
			from++
		}
		if used-leads[from] > height && to > from {
			return from, to
		}
	}
	for from > 0 && used+lipgloss.Height(cards[from-1])-leads[from-1] <= height {
		from--
		used += lipgloss.Height(cards[from])
	}
	return from, to
}
