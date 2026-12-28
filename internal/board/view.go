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

// keys is the projects' help line. The highest rank goes first where there is no room.
var keys = []shortcut{
	{"hjkl gG", "select", 4}, {"HJKL", "move", 5}, {"enter", "open", 0}, {"f", "fresh", 6},
	{"/", "find", 2}, {"n", "needs you", 1}, {"tab", "filter", 3}, {viewKey, "sessions", 2}, {"q", "quit", 0},
}

// listKeys is the help line of the list of sessions.
var listKeys = []shortcut{
	{"jk gG", "select", 4}, {"enter", "open", 0}, {"f", "fresh", 6}, {"/", "find", 2},
	{"n", "needs you", 1}, {"tab", "group", 3}, {viewKey, "projects", 2}, {"q", "quit", 0},
}

type shortcut struct {
	press, does string
	rank        int
}

// moveKeys are the keys that move a card to a column beside its own. They are all that the
// help line names for a column whose cards the board keeps in order.
const moveKeys = "HL"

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
		return m.clip(m.footer("loading..."))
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
		name = p.Name
	} else if len(m.all) == 0 && m.view == projectsView {
		name = "no projects yet; \"proj new TITLE\" makes one"
	}
	return header + body + "\n" + m.clip(m.footer(name))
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
// that it stands apart from the keys under it, with the card's number on a tag and its title
// in bold orange. After it comes a note, such as the filter.
func (m model) selection(name, note string) string {
	number, title := "", name
	for _, pattern := range []*regexp.Regexp{namePattern, labelPattern} {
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

// footer is a line that closes the columns off, a line for the selection, or the latest
// message, and, after an empty line, a line of keys.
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
		return m.floorLine() + "\n" + bold.Render("find: "+m.query) + "_   " + found + "\n\n" + dim.Render(strings.Join(help, findKeyGap))
	}
	style := normal
	if m.failed {
		style = normal.Foreground(m.ink(red))
	}
	var lines []string
	if m.message != "" {
		for _, line := range m.messageLines() {
			lines = append(lines, style.Render(line))
		}
	} else {
		note := ""
		if m.headerHeight() == 0 && m.filter != everything && m.view == projectsView {
			note = fmt.Sprintf("   only%s (tab)", strings.TrimRight(m.chips()[m.filter].text, " "))
		}
		line := name + dim.Render(note)
		if m.selected() != nil {
			line = m.selection(name, note)
		}
		lines = []string{line}
	}
	var help []string
	for _, k := range m.hints() {
		help = append(help, normal.Render(k.press)+" "+dim.Render(k.does))
	}
	// An empty line keeps the keys apart from what is above them.
	lines = append([]string{m.floorLine()}, lines...)
	return strings.Join(append(lines, "", strings.Join(help, keyGap)), "\n")
}

func (m model) messageLines() []string {
	return wrap(m.message, max(1, m.width), min(maxMessageLines, max(1, m.height-8)))
}

// help names as many keys as there is room for.
func (m model) help() string {
	var shown []string
	for _, k := range m.shownKeys() {
		shown = append(shown, k.press+" "+k.does)
	}
	return strings.Join(shown, keyGap)
}

// clears says what clearKey does to the selected card: it clears one that needs the user,
// and takes that back on one that was cleared. It is empty for any other card.
func (m model) clears() string {
	p := m.selected()
	if p == nil {
		return ""
	}
	pane, isOpen := m.pane(*p)
	switch {
	case isOpen && m.set[p.Session]:
		return "needs you again"
	case isOpen && clearable(pane.State):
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

// taps has the key that a click on a hint presses. A hint that names several keys, such as
// the ones that select, is not in it: a click cannot tell which of them is meant.
var taps = map[string]tea.KeyPressMsg{
	"enter":  {Code: tea.KeyEnter},
	"esc":    {Code: tea.KeyEscape},
	"tab":    {Code: tea.KeyTab},
	"f":      {Code: 'f', Text: "f"},
	"/":      {Code: '/', Text: "/"},
	"n":      {Code: 'n', Text: "n"},
	"q":      {Code: 'q', Text: "q"},
	clearKey: {Code: rune(clearKey[0]), Text: clearKey},
	viewKey:  {Code: rune(viewKey[0]), Text: viewKey},
}

// hints lays out the help line, which is the last line of the board.
func (m model) hints() []hint {
	keys, gap := m.shownKeys(), keyGap
	if m.finding {
		keys, gap = findKeys, findKeyGap
	}
	hints := make([]hint, 0, len(keys))
	x := 0
	for _, k := range keys {
		width := lipgloss.Width(k.press + " " + k.does)
		hints = append(hints, hint{k, x, width})
		x += width + len(gap)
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

// shownKeys returns as many keys as the help line has room for.
func (m model) shownKeys() []shortcut {
	keys := keys
	switch {
	case m.view == sessionsView:
		keys = listKeys
	case m.opts.Panes == nil:
		// A board that does not look at sessions has no list of them to go to.
		keys = slices.DeleteFunc(slices.Clone(keys), func(k shortcut) bool { return k.press == viewKey })
	}
	if m.view == projectsView && sorted[m.column] != "" {
		keys = slices.Clone(keys)
		keys[slices.IndexFunc(keys, func(k shortcut) bool { return k.does == "move" })].press = moveKeys
	}
	if does := m.clears(); does != "" {
		at := slices.IndexFunc(keys, func(k shortcut) bool { return k.press == "n" }) + 1
		keys = slices.Insert(slices.Clone(keys), at, shortcut{clearKey, does, 1})
	}
	for most := len(keys); ; most-- {
		var shown []shortcut
		width := 0
		for _, k := range keys {
			if k.rank <= most {
				shown = append(shown, k)
				width += lipgloss.Width(k.press+" "+k.does) + len(keyGap)
			}
		}
		if most == 0 || width-len(keyGap) <= m.width {
			return shown
		}
	}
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
	footer := 4
	if m.message != "" {
		footer = 3 + len(m.messageLines())
	}
	return m.height - footer - m.headerHeight()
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
// it as it takes to show the picked card, if any, and to leave no room unused below.
func window(cards []string, first, picked, height int) (from, to int) {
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
		for used > height && from < picked && to <= picked {
			used -= lipgloss.Height(cards[from])
			from++
		}
		if used > height && to > from {
			return from, to
		}
	}
	for from > 0 && used+lipgloss.Height(cards[from-1]) <= height {
		from--
		used += lipgloss.Height(cards[from])
	}
	return from, to
}
