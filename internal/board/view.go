package board

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	maxMessageLines = 3

	// rule is the line between the list of the sessions and the detail of the selected one.
	// It runs down the whole body of the board, in a column of its own between them.
	rule      = "\u2502"
	ruleWidth = 1
)

const (
	keyGap = "   "
	// floor is the line between the columns and the footer, and floorJoint is where the rule
	// after the list of sessions ends on it.
	floor      = "\u2500"
	floorJoint = "\u2534"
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
	body := m.renderSessions()
	if m.view == projectsView {
		var views []string
		for _, l := range m.lanes() {
			views = append(views, m.renderLane(l))
		}
		body = lipgloss.NewStyle().Height(m.bodyHeight()).MaxHeight(m.bodyHeight()).
			Render(lipgloss.JoinHorizontal(lipgloss.Top, views...))
	}
	name := ""
	if p := m.selected(); p != nil {
		name = m.name(*p)
	} else if m.count(everything) == 0 && m.view == projectsView && m.showsAll() {
		name = "no projects yet; \"proj new TITLE\" makes one"
	} else if m.count(everything) == 0 && m.view == projectsView {
		name = "no projects" + m.in(m.category) + " yet; \"proj new TITLE\" makes one"
	}
	return m.withHelp(header + body + "\n" + m.clip(m.footer(name)))
}

// floorLine closes the columns off from the footer, across the whole width.
func (m model) floorLine() string {
	line := []rune(strings.Repeat(floor, m.width))
	if joint := m.listWidth(); m.loaded && m.view == sessionsView && joint < len(line) {
		line[joint] = []rune(floorJoint)[0]
	}
	return dim.Render(string(line))
}

// selection is the line of the footer for the selected card: a band across the board, so
// that it stands apart from the keys under it, with the card's number on a tag, after its
// category if the name has that, and its title
// in bold orange. After it comes a note, such as the filter.
func (m model) selection(name, note string) string {
	number, title := "", name
	for _, pattern := range []*regexp.Regexp{fullNamePattern, labelPattern} {
		if parts := pattern.FindStringSubmatch(name); parts != nil {
			number, title = parts[1], parts[2]
			break
		}
	}
	var spans []span
	if number != "" {
		tag := bold.Foreground(m.ink(orange)).Reverse(true)
		if ground := m.mix(m.ink(gray), 0.6); ground != nil {
			tag = bold.Foreground(m.ink(orange)).Background(ground)
		}
		spans = append(spans, span{" " + number + " ", tag})
	}
	spans = append(spans, span{" " + title, bold.Foreground(m.ink(orange))}, span{note, dim})
	return row(m.width, m.mix(m.ink(gray), 0.22), spans, nil)
}

// footer is a line that closes the columns off, a line for the selection, or the footerLines
// in its place, and, after an empty line, a line of keys.
func (m model) footer(name string) string {
	if m.finding {
		found := name
		if strings.TrimSpace(m.query) == "" {
			found = findPrompts[m.view]
		} else if m.selected() == nil {
			found = "no match"
		}
		var help []string
		for _, h := range m.hints() {
			help = append(help, h.press+" "+h.does)
		}
		return m.floorLine() + "\n" + bold.Render("search: "+m.query) + "_   " + found + "\n\n" + dim.Render(strings.Join(help, findKeyGap))
	}
	lines := m.footerLines()
	if len(lines) == 0 {
		note := ""
		if m.headerHeight() == 0 && m.filter != everything && m.view == projectsView {
			note = fmt.Sprintf("   only %s (%s)", m.chips(0, true)[m.filter].text, filterKey)
		}
		note = m.selectedIn() + note
		line := name + dim.Render(note)
		if m.selected() != nil && m.view == sessionsView {
			line = m.selection(name, note)
		}
		lines = []string{line}
	}
	help, end := "", 0
	for _, k := range m.hints() {
		help += strings.Repeat(" ", k.x-end) + normal.Render(k.press) + " " + dim.Render(k.does)
		end = k.x + k.width
	}
	// An empty line keeps the keys apart from what is above them.
	lines = append([]string{m.floorLine()}, lines...)
	return strings.Join(append(lines, "", help), "\n")
}

// selectedIn tells the category of what is selected, where the header does not: for a project's
// session in the list, which has those of every category, and on a board without a header.
func (m model) selectedIn() string {
	if s, listed := m.chosenRow(); listed && !isNoProject(s.project) {
		if m.name(s.project) != s.project.Name {
			return "" // the name has it
		}
		return m.in(s.project.Category)
	}
	if m.view == projectsView && m.headerHeight() == 0 {
		if m.showsAll() {
			return "   all categories"
		}
		return m.in(m.category)
	}
	return ""
}

// footerLines are what the footer has in place of the selection: what the board asks, or else
// the latest message. A question goes first, since openKey answers it whatever else is told.
// There are none while the board has neither.
func (m model) footerLines() []string {
	if asked := m.asking(); asked != nil || m.message == "" {
		return asked
	}
	style := normal
	if m.failed {
		style = normal.Foreground(m.ink(red))
	}
	lines := wrap(m.message, max(1, m.width), m.mostLines())
	for i := range lines {
		lines[i] = style.Render(lines[i])
	}
	return lines
}

// mostLines is how many footerLines there can be.
func (m model) mostLines() int { return min(maxMessageLines, max(1, m.height-8)) }

// clears says what clearKey does to the selected card: it clears one that needs the user,
// and takes that back on one that was cleared. It is empty for any other card.
func (m model) clears() string {
	p := m.selected()
	if p == nil {
		return ""
	}
	s, isOpen := m.session(*p)
	switch {
	case isOpen && s.cleared:
		return "needs you again"
	case isOpen && s.state.clearable():
		return "clear"
	}
	return ""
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
	if m.helping {
		keys = helpKeys
		if _, most := m.helpRoom(); most == 0 {
			keys = slices.DeleteFunc(slices.Clone(keys), func(k shortcut) bool { return k.press == scrollKeys })
		}
	} else if m.finding {
		keys, gap = findKeys, findKeyGap
	} else if m.aimed.key != "" {
		keys = aimKeys
		if m.aimed.to == "" {
			keys = inactiveKeys
		}
	}
	hints := make([]hint, 0, len(keys))
	x := 0
	for _, k := range keys {
		hints = append(hints, hint{k, x, lipgloss.Width(k.press + " " + k.does)})
		x += k.room() + len(gap)
	}
	if spare := m.width - (x - len(gap)); spare > 0 {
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
			return k.press == tabKey || k.press == moveToKey || k.press == inactiveKey && len(m.categories) == 0
		})
	}
	if m.view == projectsView && sorted[m.column] != "" {
		keys = slices.Clone(keys)
		keys[slices.IndexFunc(keys, func(k shortcut) bool { return k.does == "move" })].press = moveKeys
	}
	most := rankThatFits(slices.Concat(leadKeys, beside), m.width)
	lead := upTo(most, leadKeys)
	// clearKey goes where needsYouKey does, which has the same rank.
	if does := m.clears(); does != "" && most > 0 {
		keys = slices.Insert(slices.Clone(keys), 0, shortcut{clearKey, does, 1})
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

func (m model) clip(text string) string {
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], m.width, cutMark)
	}
	return strings.Join(lines, "\n")
}

func (m model) bodyHeight() int {
	// The footer has three more lines: the floor, an empty one and the keys.
	return m.height - 3 - max(1, len(m.footerLines())) - m.headerHeight()
}

// settle keeps each view scrolled to where it is shown.
func (m *model) settle() {
	if !m.loaded || m.width == 0 {
		return
	}
	if m.view == sessionsView {
		_, m.top, _ = m.onScreen()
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
// leads are how many lines of each card do not show when it is the topmost one, nil for none.
func window(cards []string, leads []int, first, picked, height int) (from, to int) {
	if len(cards) == 0 {
		return 0, 0
	}
	if leads == nil {
		leads = make([]int, len(cards))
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
