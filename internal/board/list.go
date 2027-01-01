package board

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
)

// view is one of the two views of the board.
type view int

const (
	projectsView view = iota // the projects, in columns by their status
	sessionsView             // the open sessions, in one list
)

const (
	// rowGap is between a column of the list and the next, and timeGap before that of the times.
	rowGap, timeGap = 2, 4

	// minNameWidth is how much of a longer name a row shows before what is beside it is cut
	// short, and the least that the tabs leave to the names.
	minNameWidth = 16

	// The folders and branches start at the middle of a row or before it: far enough to the left
	// for the widest of them, but not into the first minNamesWidth columns of the names, which have
	// room for minNameWidth of a name and the word after it. In a list that leaves them less than
	// minPlaceWidth they are left out.
	minNamesWidth, minPlaceWidth = 27, 10

	// The list beside the detail takes listShare of the board's width, within these two.
	listShare                  = 0.45
	minListWidth, maxListWidth = 68, 96
)

// tabOf splits a pane's label into the position that a Rex configuration put before it, such
// as "A2", and the name after it. The position is empty for a label that has none.
func tabOf(label string) (tab, name string) {
	if parts := labelPattern.FindStringSubmatch(label); parts != nil {
		return parts[1], parts[2]
	}
	return "", label
}

// byTab orders two positions as the tab bar has them: "B1" before "AA1", and "A2" before
// "A10". A session without a position comes after those that have one.
func byTab(a, b string) int {
	if (a == "") != (b == "") {
		if a == "" {
			return 1
		}
		return -1
	}
	letters := func(tab string) string { return strings.TrimRight(tab, "0123456789") }
	number := func(tab string) int {
		n, _ := strconv.Atoi(tab[len(letters(tab)):])
		return n
	}
	return cmp.Or(cmp.Compare(len(letters(a)), len(letters(b))), cmp.Compare(letters(a), letters(b)), cmp.Compare(number(a), number(b)))
}

// listed returns the open sessions in the order of the list: group by group, and within a
// group by their time, the latest first. During a search in the list it has only those the
// query names. While the query stays the same, sameSearch, the selected one stays too, so that no
// other row takes its place right before a key opens it.
func (m model) listed(sameSearch bool) []session {
	var rows []session
	for _, s := range m.sessions {
		if m.view != sessionsView || m.found(s.target, s) || sameSearch && key(s.target) == m.chosen {
			rows = append(rows, s)
		}
	}
	slices.SortStableFunc(rows, func(a, b session) int {
		// The time is the one that the age of a row counts from, so the ages of a group grow
		// down the list. A session that has none comes last, and tabs order those of one time.
		return cmp.Or(cmp.Compare(a.state.traits().group, b.state.traits().group), b.stateSince().Compare(a.stateSince()), byTab(a.tab, b.tab),
			cmp.Compare(a.target.Name, b.target.Name), cmp.Compare(a.id, b.id))
	})
	return rows
}

// current returns the key of what is selected in the view that is up.
func (m model) current() string {
	if m.view == sessionsView {
		return m.chosen
	}
	return m.picked
}

// row returns the place of the selected session in the list. It is 0 in an empty list.
func (m model) row() int {
	return max(0, slices.IndexFunc(m.rows, func(s session) bool { return key(s.target) == m.chosen }))
}

// chosenRow returns the selected session, when the list is up and has any.
func (m model) chosenRow() (s session, isUp bool) {
	if m.view != sessionsView || len(m.rows) == 0 {
		return session{}, false
	}
	return m.rows[m.row()], true
}

// choose selects a row of the list, or the nearest one there is.
func (m *model) choose(i int) {
	if len(m.rows) == 0 {
		m.chosen = ""
		return
	}
	m.chosen = key(m.rows[min(max(i, 0), len(m.rows)-1)].target)
}

// show puts the other view up. What the user selected in the one that was up is selected in
// the other too, where that one has it: the row of a project's session, or the card of a
// session's project, which a filter that hides it gives way to. A view that the user selected
// nothing in leaves the other as it was, so going there and back changes nothing.
func (m *model) show(v view) {
	if m.opts.Sessions == nil || v == m.view {
		return
	}
	was := m.current()
	moved := was != m.came
	// The card of a session in a second tab is that of its project, as for the first.
	if s, isOpen := m.sessionAt(was); isOpen && !isNoProject(s.project) {
		was = key(s.project)
	}
	is := func(p project.Project) bool { return key(p) == was }
	m.view, m.held.key, m.copying = v, "", nil
	switch {
	case !moved:
	case v == sessionsView:
		if slices.ContainsFunc(m.rows, func(s session) bool { return is(s.target) }) {
			m.chosen = was
		}
	default:
		if i := slices.IndexFunc(m.all, is); i >= 0 {
			if !m.here(m.all[i]) {
				m.showCategory(m.all[i].Category)
			}
			m.goWith(m.all[i])
			m.place(m.all)
		}
		for c, cards := range m.cards {
			if slices.ContainsFunc(cards, is) {
				m.column, m.picked = c, was
			}
		}
	}
	m.came = m.current()
}

// leadsToDetail reports whether viewKey leads from the card of a project, once it is selected, to the
// detail of the project's session. It leads to another session from a card that was selected as the
// projects came up, where the list then had that one selected. In a search it is a letter.
func (m model) leadsToDetail(p project.Project) bool {
	chosen, _ := m.sessionAt(m.chosen)
	return !m.finding && m.detailWidth() > 0 && (key(p) != m.came || key(p) == key(chosen.project))
}

// leadsToCard is the same the other way: from a session, once it is selected, to the card of its
// project.
func (m model) leadsToCard(s session) bool {
	return !m.finding && !isNoProject(s.project) && (key(s.target) != m.came || key(s.project) == m.picked)
}

// other returns the view that is not up.
func (m model) other() view {
	if m.view == sessionsView {
		return projectsView
	}
	return sessionsView
}

// listKey does what a key means in the list of sessions alone, and reports whether it took
// the key. A key that means the same in both views is left to press.
func (m *model) listKey(key string) bool {
	switch key {
	case moveUpKey, moveDownKey, idleKey:
		if len(m.rows) > 0 && m.detailWidth() == 0 {
			m.report(onlyInDetail(key), nil)
			return true
		}
	}
	switch key {
	case upKey:
		m.choose(m.row() - 1)
	case downKey:
		m.choose(m.row() + 1)
	case firstKey:
		m.choose(0)
	case lastKey:
		m.choose(len(m.rows) - 1)
	case stateKey:
		m.nextGroup(1)
	case backStateKey:
		m.nextGroup(-1)
	case leftKey, rightKey:
	case moveUpKey:
		m.scrollSaid(-1)
	case moveDownKey:
		m.scrollSaid(1)
	case idleKey:
		m.showIdle()
	case moveLeftKey, moveRightKey, moveToKey:
		if s, isUp := m.chosenRow(); isUp && isNoProject(s.project) {
			m.report("only projects move; ask Claude in that session to run the CLI command \"proj record NUMBER\"", nil)
			break
		}
		m.report("only projects move, on their own view; "+viewKey+" shows it", nil)
	case inactiveKey:
		if len(m.categories) == 0 {
			return false // the key does nothing on the projects of such a workspace either
		}
		m.report("only projects become inactive, on their own view; "+viewKey+" shows it", nil)
	default:
		return false
	}
	return true
}

// nextGroup selects the first session of the next group that has any, down the list (1) or up
// it (-1), and goes on from the last group to the first.
func (m *model) nextGroup(by int) {
	var starts []int // the first row of each group that has rows
	at := 0
	for i := range m.rows {
		if i == 0 || m.groupAt(i) != m.groupAt(i-1) {
			starts = append(starts, i)
		}
		if i <= m.row() {
			at = len(starts) - 1
		}
	}
	if len(starts) > 0 {
		m.choose(starts[(at+by+len(starts))%len(starts)])
	}
}

// goToGroup selects the first session of a group, where the list has any.
func (m *model) goToGroup(g group) {
	if i := slices.IndexFunc(m.rows, func(s session) bool { return s.state.traits().group == g }); i >= 0 {
		m.choose(i)
	}
}

// groupAt returns the group of a row of the list.
func (m model) groupAt(row int) group { return m.rows[row].state.traits().group }

// nothingNeedsYou is what the board says when no session needs the user.
const nothingNeedsYou = "nothing needs you"

// nextNeedsYou selects the next session that needs the user: down the list from the
// selected one, and on from the top. The list stays as it is.
func (m *model) nextNeedsYou() {
	if m.opts.Sessions != nil && m.looked == nil {
		// Nobody knows yet. The first look puts the list up with the first of them selected.
		m.started, m.wanted = false, true
		return
	}
	from := m.row() + 1
	// From the projects it is the first of them, with the list put up: only the list has the
	// sessions of no project.
	if m.view != sessionsView {
		from = 0
	}
	for i := range m.rows {
		at := (from + i) % len(m.rows)
		if m.opts.Sessions != nil && m.rows[at].passes(needsYou) {
			m.show(sessionsView)
			m.choose(at)
			return
		}
	}
	m.report(nothingNeedsYou, nil)
}

// anyNeedsYou reports whether an open session needs the user.
func (m model) anyNeedsYou() bool {
	return slices.ContainsFunc(m.sessions, func(s session) bool { return s.passes(needsYou) })
}

// needed takes down nothingNeedsYou, also from under an error, once a session needs the user.
func (m *model) needed() {
	if !m.anyNeedsYou() {
		return
	}
	for _, said := range []*string{&m.message, &m.covered} {
		if *said == nothingNeedsYou {
			*said = ""
		}
	}
}

// listWidth is how wide the list of sessions is.
func (m model) listWidth() int { return m.width - m.detailWidth() }

// modelText is the name of a model as the board has it: in lower case with its space, as
// "fable 5.2" for "Fable 5.2".
func modelText(name string) string {
	return strings.ToLower(name)
}

// rowLines draws the row of a session in the list. In columns it has its name, its folder and
// branch, the position of its tab, and its time in its state. One that needs the user has a stripe
// in the color of its state, and a second line with that state and what it asks. Any other has the
// mark of its state where the stripe would be. The selected row has a ground of its own.
func (m model) rowLines(s session, width int, cols widths, picked bool) []string {
	badge, muted := s.state.traits(), m.muted()
	var ground color.Color
	if picked {
		ground = m.deepGround()
	}
	ink := normal.Foreground(m.strong(s.state.wordHue()))
	edge := span{badge.mark, ink}
	switch {
	case s.state.needsYou():
		edge = span{"\u2502", normal.Foreground(m.strong(badge.hue))}
	case s.state == stateWorking:
		edge.text = spinner[m.frame%len(spinner)]
	}
	end := width - 1 - cols.age // where the time starts
	since := ""
	if at := s.stateSince(); !at.IsZero() {
		since = age(m.now().Sub(at))
	}
	right := []span{{fmt.Sprintf("%*s ", cols.age, since), muted}}

	// The name has the room up to the next thing on its row.
	place := s.location(s.title)
	places := end - timeGap
	if cols.tab > 0 {
		places = cols.tab - rowGap
	}
	names := places
	if cols.place > 0 && place != "" {
		names = cols.place - rowGap
	}
	left := []span{edge, {" ", normal}}
	left = append(left, m.nameSpans(s, max(0, names-cardEdge))...)
	to := func(column int) {
		left = append(left, span{strings.Repeat(" ", max(0, column-spanWidth(left))), normal})
	}
	if cols.place > 0 && place != "" {
		to(cols.place)
		left = append(left, span{ansi.Truncate(place, places-cols.place, "..."), muted})
	}
	if cols.tab > 0 {
		to(cols.tab)
		left = append(left, span{s.tab, muted})
	}
	lines := []string{row(width, ground, left, right)}
	if !s.state.needsYou() {
		return lines
	}
	under := []span{edge, {" ", normal}, {badge.mark + " " + badge.word, ink}, {"  " + s.preview(), normal}}
	return append(lines, row(width, ground, under, []span{{" ", normal}}))
}

// noProject is what the detail has in place of a project's number for a session of no project.
const noProject = "no project"

// nameSpans is the name of a session on its row, in a room, in bold when the session is a project's,
// as the title of its card is, and after it what runs beside the
// session, and that the user cleared it or that the board does not know its state, or that its
// tab closes once it has saved a checkpoint. The name is
// cut first, down to minNameWidth.
func (m model) nameSpans(s session, room int) []span {
	var note []span
	switch {
	case m.saves(s):
		note = []span{{"  " + savesNote, m.muted()}}
	case s.cleared && !s.state.needsYou():
		note = []span{{"  " + clearedNote, m.muted()}}
	case s.state.traits().group == groupUnknown:
		note = []span{{"  " + s.state.traits().word, m.muted()}}
	}
	name := s.called()
	least := min(lipgloss.Width(name), minNameWidth)
	beside := m.beside(s, false)
	if least+spanWidth(beside)+spanWidth(note) > room {
		beside = m.beside(s, true)
	}
	beside = append(beside, note...)
	name = ansi.Truncate(name, max(least, room-spanWidth(beside)), "...")
	weight := normal
	if !isNoProject(s.project) {
		weight = bold
	}
	return clip(append([]span{{name, weight}}, beside...), room)
}

// beside counts the workers of a session on its row, after its name: all that it has, as its detail
// does, and then those that wait on the user, as in "5 workers, 1 waits", or the latter alone in
// short. It is nil for a session whose workers do not show, see showsWorkers.
func (m model) beside(s session, short bool) []span {
	if !s.showsWorkers() {
		return nil
	}
	count := fmt.Sprintf("  %d workers", len(s.workers))
	if len(s.workers) == 1 {
		count = "  1 worker"
	}
	if s.waiting == 0 {
		return []span{{count, m.muted()}}
	}
	waits := fmt.Sprintf("%d wait", s.waiting)
	if s.waiting == 1 {
		waits = "1 waits"
	}
	calls := normal.Foreground(m.strong(yellow))
	if short {
		return []span{{"  " + waits, calls}}
	}
	return []span{{count + ", ", m.muted()}, {waits, calls}}
}

// widths are the columns of a list, which are the same on all of its rows. The names start at
// cardEdge, and the times end one column before the end of the row.
type widths struct {
	place int // where the folders and branches start; 0 for a list that has none
	tab   int // where the positions of the tabs start; 0 for the same
	age   int // how wide the times are
}

// widths returns the columns of the list in a width. The tabs are just before the times. As the
// list gets narrower, first the folders and branches move to the left, then they are cut, then
// they go, and then the tabs do.
func (m model) widths(width int) widths {
	var c widths
	name, place, tab := 0, 0, 0
	for _, s := range m.rows {
		name = max(name, spanWidth(m.nameSpans(s, width)))
		place = max(place, lipgloss.Width(s.location(s.title)))
		tab = max(tab, lipgloss.Width(s.tab))
		if at := s.stateSince(); !at.IsZero() {
			c.age = max(c.age, len(age(m.now().Sub(at))))
		}
	}
	end := width - 1 - c.age - timeGap
	if at := end - tab; tab > 0 && at-rowGap-cardEdge >= minNameWidth {
		c.tab, end = at, at-rowGap
	}
	at := min(max((width+1)/2, cardEdge+name+rowGap), end-place)
	if at = max(at, cardEdge+minNamesWidth+rowGap); place > 0 && end-at >= minPlaceWidth {
		c.place = at
	}
	return c
}

// entry is a row of the list as it is drawn: an empty line where one parts it from the row before,
// the heading of its group when it is the first of that, and then its own lines.
type entry struct {
	text string
	gap  int // 1 for one that starts with an empty line, which the first on the screen has not
	lead int // how many of its lines come before the row's own
}

// listing draws the rows of the list in a width, and returns the range of them that shows in
// a height: from the top one, or as near to it as it takes to show the picked row, if any.
func (m model) listing(width, height, picked int) (entries []entry, from, to int) {
	cols := m.widths(width)
	counts := make([]int, len(groups))
	for i := range m.rows {
		counts[m.groupAt(i)]++
	}
	texts, gaps := make([]string, 0, len(m.rows)), make([]int, 0, len(m.rows))
	for i, s := range m.rows {
		var lines []string
		g := m.groupAt(i)
		starts := i == 0 || g != m.groupAt(i-1)
		if i > 0 && (starts || s.state.needsYou() || m.rows[i-1].state.needsYou()) {
			lines = append(lines, "")
		}
		gaps = append(gaps, len(lines))
		if starts {
			lines = append(lines, groups[g].title+m.muted().Render(fmt.Sprintf(" %d", counts[g])))
		}
		lead := len(lines)
		lines = append(lines, m.rowLines(s, width, cols, key(s.target) == m.chosen)...)
		entries = append(entries, entry{strings.Join(lines, "\n"), gaps[i], lead})
		texts = append(texts, entries[i].text)
	}
	// A line above the rows counts those that have no room there. So does one below them.
	// The rows have either line for themselves when it has none to count.
	for folds := 0; ; {
		from, to = window(texts, gaps, m.top, picked, height-folds)
		hidden := 0
		if from > 0 {
			hidden++
		}
		if to < len(texts) {
			hidden++
		}
		if hidden <= folds {
			return entries, from, to
		}
		folds = hidden
	}
}

// rowWidth is how wide the rows of the list are. A column of the list is empty before the rule.
func (m model) rowWidth() int {
	if m.detailWidth() > 0 {
		return m.listWidth() - ruleWidth
	}
	return m.listWidth()
}

// onScreen returns the list as it is on screen, with the selected row in view.
func (m model) onScreen() (entries []entry, from, to int) {
	picked := -1
	if len(m.rows) > 0 {
		picked = m.row()
	}
	return m.listing(m.rowWidth(), m.bodyHeight(), picked)
}

// foldLine counts the rows of a range that the list has no room for, and says how many of
// them need the user, as in "7 more below, 2 need you". It is empty for an empty range.
func (m model) foldLine(from, to int, where string) string {
	if from >= to {
		return ""
	}
	needing := 0
	for _, s := range m.rows[from:to] {
		if s.passes(needsYou) {
			needing++
		}
	}
	line := m.muted().Render(fmt.Sprintf("%d more %s", to-from, where))
	calls := normal.Foreground(m.strong(yellow))
	switch needing {
	case 0:
	case 1:
		line += m.muted().Render(", ") + calls.Render("1 needs you")
	default:
		line += m.muted().Render(", ") + calls.Render(fmt.Sprintf("%d need you", needing))
	}
	return line
}

// renderSessions draws the view of the sessions: their list, and past a rule the detail of
// the selected one, on a board wide enough for it.
func (m model) renderSessions() string {
	list := m.renderList()
	width := m.detailWidth()
	if width == 0 {
		return list
	}
	lines := strings.Split(list, "\n")
	detail := m.drawDetail(width-ruleWidth, m.bodyHeight())
	for i := range min(len(lines), len(detail.lines)) {
		lines[i] += strings.Repeat(" ", max(0, m.listWidth()-lipgloss.Width(lines[i]))) + dim.Render(rule) + detail.lines[i]
	}
	m.drawBar(lines, detail.bar, detail.said, m.listWidth()+ruleWidth+detailEdge+maxDetailText+1, m.headerHeight())
	return strings.Join(lines, "\n")
}

// renderList draws the list of sessions as high as the board has room for: a line that
// counts the rows above, the rows, and a line that counts those below, after an empty one
// where there is room for that. Its scroll bar is in the last column of the rows, which they leave
// empty.
func (m model) renderList() string {
	height := m.bodyHeight()
	var lines []string
	var scroll bar
	picked := [2]int{} // the lines of the selected row, up to the second
	switch {
	case m.looked == nil:
		lines = []string{"", dim.Render("  looking at the sessions...")}
	case len(m.rows) == 0 && m.query == "":
		lines = []string{"", dim.Render("  no session is open; " + viewKey + " shows the projects")}
	default:
		entries, from, to := m.onScreen()
		if from > 0 {
			lines = append(lines, m.foldLine(0, from, "above"))
		}
		all, shown, first := 0, 0, 0
		for i, e := range entries {
			parts := strings.Split(e.text, "\n")
			all += len(parts)
			switch {
			case i < from:
				first += len(parts)
				continue
			case i >= to:
				continue
			}
			shown += len(parts)
			own := len(parts) - e.lead
			if i == from {
				parts = parts[e.gap:]
			}
			lines = append(lines, parts...)
			if i == m.row() {
				picked = [2]int{len(lines) - own, len(lines)}
			}
		}
		scroll = barOf(height, all, shown, first)
		if len(lines) < height-1 {
			lines = append(lines, "")
		}
		lines = append(lines, m.foldLine(to, len(entries), "below"))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	for i := scroll.from; i < scroll.to; i++ {
		var ground color.Color
		if i >= picked[0] && i < picked[1] {
			ground = m.deepGround()
		}
		lines[i] = m.barred(lines[i], m.rowWidth()-1, ground)
	}
	return strings.Join(lines[:max(0, height)], "\n")
}

// rowAt returns the row of the list at a point of the screen, or -1. For a point on a line
// that counts hidden rows it returns how far to scroll for them instead: up to a screenful,
// negative for those above.
func (m model) rowAt(x, y int) (row, scroll int) {
	y -= m.headerHeight()
	if !m.loaded || y < 0 || y >= m.bodyHeight() || x >= m.listWidth() || len(m.rows) == 0 {
		return -1, 0
	}
	entries, from, to := m.onScreen()
	bottom := 0
	if from > 0 {
		if y == 0 {
			return -1, -min(from, max(1, to-from-1))
		}
		bottom = 1 // below the line that counts the rows above
	}
	for i := from; i < to; i++ {
		if i == from {
			bottom -= entries[i].gap
		}
		top := bottom + entries[i].lead
		bottom += lipgloss.Height(entries[i].text)
		if y >= top && y < bottom {
			return i, 0
		}
	}
	if y >= bottom && y <= bottom+1 && to < len(entries) {
		return -1, max(1, to-from-1)
	}
	return -1, 0
}

// clickList takes a click where rowAt has a row, or a way to scroll. It selects the row, and one that
// was selected before opens on the release.
func (m model) clickList(row, by int) (model, tea.Cmd) {
	if by != 0 {
		m.scrollList(by)
		return m, nil
	}
	if row < 0 {
		return m, nil
	}
	if m.chosen == key(m.rows[row].target) {
		m.held.key = m.chosen
	}
	m.choose(row)
	return m, nil
}

// scrollList moves the rows of the list. The selection stays, unless its row leaves the
// screen: then the nearest one that shows is selected.
func (m *model) scrollList(by int) {
	if len(m.rows) == 0 {
		return
	}
	m.top = min(max(0, m.top+by), len(m.rows)-1)
	_, from, to := m.listing(m.rowWidth(), m.bodyHeight(), -1)
	m.choose(min(max(m.row(), from), to-1))
}

// wheel scrolls what is under the pointer: the list of sessions, the last message in the detail
// beside it, or a column of projects.
func (m *model) wheel(x, y, by int) {
	if m.view == projectsView {
		m.scroll(x, y, by)
		return
	}
	if y -= m.headerHeight(); y < 0 || y >= m.bodyHeight() {
		return
	}
	if x < m.listWidth() {
		m.scrollList(by)
		return
	}
	m.scrollSaid(by)
}

// viewName is the name of a view in the header, with how many it has and the room for a pill on
// both sides. A click on it puts that view up.
type viewName struct {
	view view
	x    int
	text string
}

// groupChips has a chip for each group of the list, with how many sessions are in it. What two tabs
// of a session both need the user for counts once. The sessions that the board knows no state of
// have a group in the list alone.
func (m model) groupChips() []chip {
	each := make([]int, len(groups))
	for _, s := range m.sessions {
		each[s.state.traits().group]++
	}
	each[groupNeedsYou] = len(m.needing())
	lit, isLit := m.litGroup()
	var chips []chip
	for g := groupNeedsYou; g < groupUnknown; g++ {
		chips = append(chips, chip{view: sessionsView, group: g, mark: groups[g].mark, count: each[g], lit: m.view == sessionsView && isLit && g == lit})
	}
	return chips
}

// onlyInDetail says why a key of the detail does nothing on a board that is too narrow for one.
func onlyInDetail(key string) string {
	needs := fmt.Sprintf("in the detail, which needs %d columns", minListWidth+minDetailWidth+2*margin)
	if key == idleKey {
		return "the workers are " + needs
	}
	return "the last message is " + needs + "; " + copyKey + " copies it"
}
