package board

import (
	"fmt"
	"image/color"
	"regexp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	minColumnWidth = 24
	maxColumnWidth = 64
	columnGap      = 2
	maxTitleLines  = 2
	maxAskLines    = 5
	maxSaidLines   = 3
	maxDoingLines  = 2 // of what a session at work does now
	maxTaskLines   = 2 // of what a session runs in the background
	maxAboutLines  = 2 // of what a session is about, by its recap
	maxNextLines   = 2 // of the next step that a recap names, or of what Claude said since

	// doingMark goes before a thing that a session at work does.
	doingMark = "\u203a "

	maxMessageLines = 3

	noSession = "no session"

	// These mark that there are cards in columns beyond the edge of the screen.
	moreLeft, moreRight = "< ", " >"

	// rule is the line between the sessions of no project and the columns of projects. It
	// takes the middle of that column's gap, which is a character wider for it.
	rule      = "\u2502"
	ruleWidth = 1
)

// gap is the room that a column leaves between its cards and the next column.
func gap(c int) int {
	if c == sessions {
		return columnGap + ruleWidth
	}
	return columnGap
}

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

const (
	keyGap = "   "
	// floor is the line between the columns and the footer, and floorJoint is where the rule
	// after the column of sessions ends on it.
	floor      = "\u2500"
	floorJoint = "\u2534"
)

// Text has the terminal's own colors, so it follows its theme.
var (
	normal = lipgloss.NewStyle()
	dim    = lipgloss.NewStyle().Faint(true)
	bold   = lipgloss.NewStyle().Bold(true)

	namePattern = regexp.MustCompile(`^(P-\d+)[\s-]*(.*)$`)

	// labelPattern matches a pane label that a Rex configuration put a position before,
	// such as "A2 - ".
	labelPattern = regexp.MustCompile(`^([A-Z]+\d+) - (.+)$`)
)

// hue is a color of the board's own, as it is on a dark terminal and on a light one. Each
// one but gray tells one thing: a state of a session.
type hue struct{ dark, light color.RGBA }

func rgb(v uint32) color.RGBA { return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff} }

var (
	gray   = hue{rgb(0x8a93a6), rgb(0x5f6775)}
	cyan   = hue{rgb(0x45c1e8), rgb(0x0e7fa8)}
	yellow = hue{rgb(0xf2c037), rgb(0x9a6700)}
	purple = hue{rgb(0xc58af9), rgb(0x8b3fc7)}
	green  = hue{rgb(0x5bd08a), rgb(0x1c8048)}
	red    = hue{rgb(0xf2616b), rgb(0xc92a3a)}

	// orange is for the name of the selected card in the footer. No state has it.
	orange = hue{rgb(0xf59e42), rgb(0xb8560a)}

	// solid is for text on a ground that a hue fills.
	solid = hue{rgb(0x10131a), rgb(0xffffff)}

	// shades go with the columns from unsorted to done, in the bar of their shares.
	shades = []hue{
		{rgb(0x363b47), rgb(0xd6d9df)}, {rgb(0x525866), rgb(0xb3b8c2)}, {rgb(0x747b89), rgb(0x8a909c)},
		{rgb(0x9aa1ae), rgb(0x606673)}, {rgb(0xc9ced8), rgb(0x3a3f4a)},
	}
)

// ink returns a hue as it is on the terminal's background, which counts as dark while it is
// unknown.
// onPicked returns a hue as it is on the picked card, whose ground is the color of the
// terminal's text: the one made for the other kind of terminal, which contrasts there.
func (m model) onPicked(h hue) color.RGBA {
	if m.ink(h) == h.dark {
		return h.light
	}
	return h.dark
}

func (m model) ink(h hue) color.RGBA {
	if m.background != nil {
		if r, g, b, _ := m.background.RGBA(); 299*r+587*g+114*b > 500*0xffff {
			return h.light
		}
	}
	return h.dark
}

// badges describes what Claude Code is doing in a project's open session. The fill is the
// share of the hue in the title bar of a card: the more a state calls for the user, the more.
// A card whose fill is 0 has no bar.
var badges = map[string]struct {
	text string
	hue  hue
	fill float64
}{
	"working":   {"* working", cyan, 0.42},
	"blocked":   {"! needs you", yellow, 1},
	commitReady: {"$ commit ready", purple, 1},
	"error":     {"x failed", red, 1},
	"done":      {"+ unread", green, 0.42},
	"idle":      {"o idle", gray, 0.3},
	noReport:    {"? no report", gray, 0},
}

// noReport is the state of a session that Rex has no report of. What it does is not known:
// it can be at work, or need the user.
const noReport = ""

// badgeOf returns the badge of a state. One that the board does not know has its own name
// on the badge, as in "? paused", since it may be one that needs the user.
func badgeOf(state string) struct {
	text string
	hue  hue
	fill float64
} {
	if badge, known := badges[state]; known {
		return badge
	}
	badge := badges[noReport]
	badge.text = "? " + ansi.Truncate(strings.Join(strings.Fields(ansi.Strip(state)), " "), 16, "...")
	return badge
}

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
	} else if len(m.everyone()) == 0 {
		name = "no projects yet; \"proj new TITLE\" makes one"
	}
	return header + body + "\n" + m.clip(m.footer(name))
}

// floorLine closes the columns off from the footer, across the whole width.
func (m model) floorLine() string {
	line := []rune(strings.Repeat(floor, m.width))
	joint := -1
	if lanes := m.lanes(); m.view == projectsView && len(lanes) > 1 && lanes[0].column == sessions {
		joint = lanes[1].x - columnGap
	} else if m.view == sessionsView && m.detailWidth() > 0 {
		joint = m.listWidth()
	}
	if m.loaded && joint >= 0 && joint < len(line) {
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

// lane is a column as it is on screen.
type lane struct{ column, x, width int }

// lanes lays out the columns from left to right. Empty ones fold to their heading, and the
// others share the rest, with twice as much for those that have an open session. A narrow
// terminal shows as many as fit, with the selected one.
func (m model) lanes() []lane {
	share := func(c int) int {
		if len(m.cards[c]) == 0 {
			return 0
		}
		for _, p := range m.cards[c] {
			if _, isOpen := m.pane(p); isOpen {
				return 2
			}
		}
		return 1
	}
	least := func(c int) int {
		if len(m.cards[c]) == 0 {
			return lipgloss.Width(m.heading(c)) + gap(c)
		}
		return minColumnWidth - columnGap + gap(c)
	}
	// The view stays where it is while the selected column is in it, so that nothing moves under
	// the pointer between two clicks.
	from := max(m.leftmost(), min(m.from, m.column))
	var to, used int
	for ; ; from++ {
		to, used = from+1, least(from)
		for to < len(columns) && used+least(to) <= m.width {
			used += least(to)
			to++
		}
		if m.column < to {
			break
		}
	}
	for to == len(columns) && from > m.leftmost() && used+least(from-1) <= m.width {
		from--
		used += least(from)
	}
	shares := 0
	for c := from; c < to; c++ {
		shares += share(c)
	}
	lanes := make([]lane, 0, to-from)
	x := 0
	for c := from; c < to; c++ {
		width := least(c)
		if share(c) > 0 {
			width = min(width+(m.width-used)*share(c)/shares, maxColumnWidth)
		}
		width = min(width, m.width)
		lanes = append(lanes, lane{c, x, width})
		x += width
	}
	return lanes
}

func (m model) heading(c int) string {
	title := strings.ToUpper(columns[c])
	switch c {
	case sessions:
		title = "SESSIONS"
	case unsorted:
		title = "UNSORTED"
	}
	style := bold
	if len(m.cards[c]) == 0 {
		style = dim
	}
	if c == m.column {
		style = style.Underline(true)
	}
	return style.Render(title) + dim.Render(fmt.Sprintf(" %d", len(m.cards[c])))
}

// grouped reports whether the header names the two groups of columns: SESSIONS and PROJECTS.
func (m model) grouped() bool { return m.headerHeight() > 0 && !m.short() && m.leftmost() == sessions }

// laneHeading is the heading at the top of a column. That of the sessions is empty while the
// header has it.
func (m model) laneHeading(c int) string {
	if c == sessions && m.grouped() {
		return ""
	}
	return m.heading(c)
}

func (m model) bodyHeight() int {
	footer := 4
	if m.message != "" {
		footer = 3 + len(m.messageLines())
	}
	return m.height - footer - m.headerHeight()
}

// visible renders the cards of a lane, and returns the range of them to show.
func (m model) visible(l lane) (cards []string, from, to int) {
	for _, p := range m.cards[l.column] {
		cards = append(cards, m.renderCard(p, l.width-gap(l.column), l.column == m.column && key(p) == m.picked))
	}
	picked := -1
	if l.column == m.column {
		picked = m.index()
	}
	// The heading, and a line above and below the cards for the counts of hidden ones.
	from, to = window(cards, m.first[l.column], picked, m.bodyHeight()-3)
	return cards, from, to
}

func (m model) renderLane(l lane) string {
	cards, from, to := m.visible(l)
	above, below := "", ""
	if from > 0 {
		above = dim.Render(fmt.Sprintf("  %d more above", from))
	}
	if to < len(cards) {
		below = dim.Render(fmt.Sprintf("  %d more below", len(cards)-to))
	}
	heading := m.laneHeading(l.column)
	lanes := m.lanes()
	before, after := m.beyond()
	if before >= 0 && l == lanes[0] {
		heading = bold.Render(moreLeft) + heading
	}
	if after >= 0 && l == lanes[len(lanes)-1] {
		heading += bold.Render(moreRight)
	}
	lines := append([]string{ansi.Truncate(heading, l.width, ""), above}, cards[from:to]...)
	text := strings.Join(append(lines, below), "\n")
	if l.column != sessions || l == lanes[len(lanes)-1] {
		return lipgloss.NewStyle().Width(l.width).Render(text)
	}
	// The rule runs down the whole board, so that it also shows below the last card.
	height, side := m.bodyHeight(), l.width-columnGap
	line := strings.TrimSuffix(strings.Repeat(dim.Render(rule)+"\n", height), "\n")
	text = lipgloss.NewStyle().Width(side).Height(height).MaxHeight(height).Render(text)
	return lipgloss.NewStyle().Width(l.width).Render(lipgloss.JoinHorizontal(lipgloss.Top, text, line))
}

// at returns the column and the card at a point of the screen, or -1 for either, and
// whether the point is on the card's button.
func (m model) at(x, y int) (column, card int, button bool) {
	y -= m.headerHeight()
	if !m.loaded || y < 0 || y >= m.bodyHeight() {
		return -1, -1, false
	}
	for _, l := range m.lanes() {
		if x < l.x || x >= l.x+l.width {
			continue
		}
		cards, from, to := m.visible(l)
		bottom := 2 // below the heading and the line under it
		for i := from; i < to && y >= bottom; i++ {
			bottom += lipgloss.Height(cards[i])
			if y < bottom {
				// The last line of a card is the gap to the next one.
				pane, _ := m.pane(m.cards[l.column][i])
				label := buttonOf(pane)
				button = y == bottom-2 && label != "" && x-l.x < cardEdge+lipgloss.Width(label)
				return l.column, i, button
			}
		}
		return l.column, -1, false
	}
	return -1, -1, false
}

// hidden returns how far to scroll for the cards that the line at a point counts, such as
// "3 more below": up to a screenful, negative for those above. It is 0 for any other line.
func (m model) hidden(x, y int) int {
	y -= m.headerHeight()
	for _, l := range m.lanes() {
		if x < l.x || x >= l.x+l.width {
			continue
		}
		cards, from, to := m.visible(l)
		bottom := 2
		for _, card := range cards[from:to] {
			bottom += lipgloss.Height(card)
		}
		switch {
		case y == 1 && from > 0:
			return -min(from, max(1, to-from-1))
		case y == bottom && to < len(cards):
			return max(1, to-from-1)
		}
	}
	return 0
}

// scroll moves the cards of the column under the pointer. The selection stays, unless its card
// leaves the screen: then the nearest one that shows is selected.
func (m *model) scroll(x, y, by int) {
	column, _, _ := m.at(x, y)
	if column < 0 || len(m.cards[column]) == 0 {
		return
	}
	m.first = slices.Clone(m.first)
	m.first[column] = min(max(0, m.first[column]+by), len(m.cards[column])-1)
	if column != m.column {
		return
	}
	for _, l := range m.lanes() {
		if l.column == column {
			cards, _, _ := m.visible(l)
			from, to := window(cards, m.first[column], -1, m.bodyHeight()-3)
			m.selectCard(min(max(m.index(), from), to-1))
		}
	}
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

// beyond returns the nearest column with cards on either side of the screen, or -1.
func (m model) beyond() (before, after int) {
	before, after = -1, -1
	lanes := m.lanes()
	for c := range m.cards {
		if len(m.cards[c]) == 0 {
			continue
		}
		if c < lanes[0].column {
			before = c
		} else if c > lanes[len(lanes)-1].column && after < 0 {
			after = c
		}
	}
	return before, after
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

// wrap breaks text into lines, and cuts it off after the most there may be.
func wrap(text string, width, most int) []string {
	lines := strings.Split(ansi.Wrap(text, width, ""), "\n")
	if len(lines) > most {
		lines = lines[:most]
		lines[most-1] = ansi.Truncate(lines[most-1]+"...", width, "...")
	}
	return lines
}
