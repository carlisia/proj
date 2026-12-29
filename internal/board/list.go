package board

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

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
	// bandShare is how much gray the ground of the selected row has.
	bandShare = 0.22

	// chipShare is the same for the ground of a row's folder and branch.
	chipShare = 0.36

	// minGistWidth is the least room on a row of one line for what its session does.
	minGistWidth = 16

	// minNameWidth is how much of a longer name a row shows before its folder and branch give
	// way to the name. The count beside a session is in words where the whole name has room.
	minNameWidth = 16

	// viewGap is between the names of the views in the header.
	viewGap = "   "

	// The list beside the detail takes listShare of the board's width, within these two.
	listShare                  = 0.52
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
// query names.
func (m model) listed() []session {
	var rows []session
	for _, s := range m.sessions {
		if m.view != sessionsView || m.found(s.target, s) {
			rows = append(rows, s)
		}
	}
	slices.SortStableFunc(rows, func(a, b session) int {
		// The time is the one that the age of a row counts from, so the ages of a group grow
		// down the list. A session that has none comes last, and tabs order those of one time.
		return cmp.Or(cmp.Compare(a.state.traits().group, b.state.traits().group), b.since.Compare(a.since), byTab(a.tab, b.tab),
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
	m.view, m.held.key = v, ""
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

// thing is what the user selects in the view that is up, for what the board tells about it.
func (m model) thing() string {
	if m.view == sessionsView {
		return "session"
	}
	return "card"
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
	case upKey:
		m.choose(m.row() - 1)
	case downKey:
		m.choose(m.row() + 1)
	case firstKey:
		m.choose(0)
	case lastKey:
		m.choose(len(m.rows) - 1)
	case tabKey:
		m.nextGroup(1)
	case backTabKey:
		m.nextGroup(-1)
	case leftKey, rightKey:
	case moveLeftKey, moveRightKey, moveUpKey, moveDownKey:
		if s, isUp := m.chosenRow(); isUp && isNoProject(s.project) {
			m.report("only projects move; ask Claude in that session to run \"proj record NUMBER\"", nil)
			break
		}
		m.report("only projects move, on their own view; "+viewKey+" shows it", nil)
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

// groupAt returns the group of a row of the list.
func (m model) groupAt(row int) group { return m.rows[row].state.traits().group }

// nextNeedsYou selects the next session that needs the user: down the list from the
// selected one, and on from the top. The list stays as it is.
func (m *model) nextNeedsYou() {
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
	m.report("nothing needs you", nil)
}

// listWidth is how wide the list of sessions is.
func (m model) listWidth() int { return m.width - m.detailWidth() }

// modelShare is how much of its ink the name of a model has on the board. The rest is the
// terminal's background, so the name is dimmer than the name of its session.
const modelShare = 0.75

// modelText is the name of a model as the board has it: in lower case with its space, as
// "fable 5.2" for "Fable 5.2". A terminal draws all of its text in one size, so the name
// reads smaller by being lower and dimmer. A row, the detail and a card have it alike.
func modelText(name string) string {
	return strings.ToLower(name)
}

// modelInk is the style of a model's name on the board: its ink at modelShare, and faint
// while the terminal's background is unknown.
func (m model) modelInk() lipgloss.Style {
	if ink := m.mix(m.ink(brick), modelShare); ink != nil {
		return normal.Foreground(ink)
	}
	return dim.Foreground(m.ink(brick))
}

// rowLines draws the row of a session in the list. Its first line has the mark of its state,
// the position of its tab, its name, and at the right its model, its folder and branch, and its
// time in that state. A session that needs the user has a line of what it asks under that,
// and a line of what its work is. An unread one has a line of what it said last. Any other
// has one line, with what it does where there is room. The selected row is on a band.
func (m model) rowLines(s session, width int, cols widths, picked bool) []string {
	did, badge := s.did, s.state.traits()
	on := over(nil)
	if picked {
		on = invert
		if ground := m.mix(m.ink(gray), bandShare); ground != nil {
			on = over(ground)
		}
	}

	sign := badge.mark
	if s.busy() {
		sign = spinner[m.frame%len(spinner)]
	}
	// The name of a session that calls for a look stands out: one that waits, or is unread.
	named := normal
	if s.state.needsYou() || s.state == stateUnread {
		named = bold
	}
	left := []span{{" ", normal}, {sign + " ", bold.Foreground(m.ink(badge.hue))}}
	if cols.tab > 0 {
		left = append(left, span{fmt.Sprintf("%-*s  ", cols.tab, s.tab), dim})
	}
	left = append(left, span{s.name, named})
	// The time ends every row, in a column that is as wide as the longest time of the list,
	// so the folder and branch before it end at one column down the list.
	end := []span{{" ", normal}}
	if cols.age > 0 {
		since := ""
		if !s.since.IsZero() {
			since = age(time.Since(s.since))
		}
		end = []span{{fmt.Sprintf("   %*s ", cols.age, since), dim}}
	}
	// What the session runs beside it is counted before the columns of the row, and set apart.
	count, note := m.beside(s, false), s.noted()
	indent, room, whole := cols.indent(), width-cols.indent()-cols.end(), lipgloss.Width(s.name)
	model, where, wide := cols.of(room, whole, apart(spanWidth(count))+note, modelText(did.Model), s.location(s.title))
	var cells []span
	if wide > 0 && cols.model > 0 {
		// A session whose model is not known leaves its place in the column empty.
		rest := strings.Repeat(" ", cols.model-lipgloss.Width(model))
		cells = append(cells, span{"  ", normal}, span{model, m.modelInk()}, span{rest, normal})
	}
	// The folder and branch are there whole, or not at all: a cut name comes first.
	if wide > apart(cols.model) {
		chip := ""
		if where != "" {
			chip = " " + where + " "
		}
		style := dim
		if ground := m.mix(m.ink(gray), chipShare); ground != nil {
			style = dim.Background(ground)
		}
		// A row that has a model and no folder and branch leaves their place empty.
		cells = append(cells, span{strings.Repeat(" ", 2+cols.chip-lipgloss.Width(chip)), normal})
		if chip != "" {
			cells = append(cells, span{chip, style})
		}
	}
	if words := m.beside(s, true); whole+apart(spanWidth(words))+note+spanWidth(cells) <= room {
		count = words
	}
	var right []span
	if len(count) > 0 {
		right = append(append(right, span{"  ", normal}), count...)
	}
	right = append(append(right, cells...), end...)
	asks := s.asks()
	var under [][]span
	switch {
	case s.state.needsYou():
		if asks != "" {
			under = append(under, []span{{asks, normal}})
		}
		if said := cmp.Or(did.Goal, did.Text); said != "" && said != asks {
			under = append(under, []span{{said, dim}})
		}
	case s.cleared:
		// A cleared session has that one word after its name, which is cut to fit it.
		if free := width - spanWidth(left) + whole - spanWidth(right) - note; free >= min(whole, minNameWidth) {
			left[len(left)-1].text = ansi.Truncate(s.name, free, "...")
			left = append(left, span{"  " + clearedNote, dim})
		}
	case s.state == stateUnread:
		if said := cmp.Or(did.Text, did.Goal); said != "" {
			under = append(under, []span{{said, dim}})
		}
	default:
		if gist := s.gist(); gist != "" && width-spanWidth(left)-spanWidth(right) >= minGistWidth {
			left = append(left, span{"  " + gist, dim})
		}
	}
	lines := []string{paint(width, on, left, right)}
	for _, spans := range under {
		start := append([]span{{strings.Repeat(" ", indent), normal}}, spans...)
		lines = append(lines, paint(width, on, start, []span{{" ", normal}}))
	}
	return lines
}

// noted is how wide the word of a cleared session is after its name, with the space before
// it, and 0 for a session that is not cleared or that waits again. A name gives way to the
// word down to minNameWidth, and the columns of the row count it with what stands beside
// the name. The detail has what the session asks.
func (s session) noted() int {
	if s.state.needsYou() || !s.cleared {
		return 0
	}
	return apart(lipgloss.Width(clearedNote))
}

// beside counts what a session started and that runs apart from its own turn: the workers at
// work, as in "3 in the background", and those that wait on a prompt, as in "1 waits". A row
// has the counts on its own line and no names. A worker that rests counts for neither, and the
// result is nil for a session that has none at work and none that waits.
func (m model) beside(s session, words bool) []span {
	if s.running+s.waiting == 0 {
		return nil
	}
	spans := []span{{workerMark, normal.Foreground(m.ink(cyan))}}
	// The workers of a session that does not work itself are the only thing of it that moves.
	if s.rests() {
		spans = append([]span{{m.beat() + " ", dim.Foreground(m.ink(cyan))}}, spans...)
	}
	if s.running > 0 {
		// Without the words, the workers at work are a number alone, as in "& 3, 1 waits".
		count := strconv.Itoa(s.running)
		if words {
			count += " in the background"
		}
		spans = append(spans, span{count, dim})
	}
	if s.running > 0 && s.waiting > 0 {
		spans = append(spans, span{", ", dim})
	}
	switch s.waiting {
	case 0:
	case 1:
		spans = append(spans, span{"1 waits", bold.Foreground(m.ink(yellow))})
	default:
		spans = append(spans, span{fmt.Sprintf("%d wait", s.waiting), bold.Foreground(m.ink(yellow))})
	}
	return spans
}

// gist is what a row of one line says after its name: what its session does now while it
// works, or the name of a state that the board does not know. It is empty for a session
// with no step to tell.
func (s session) gist() string {
	switch {
	case s.busy():
		if step := doing(s.did); step != "" {
			return doingMark + step
		}
	case s.state != stateIdle && s.state != stateWorking:
		return s.state.traits().word
	}
	return ""
}

// widths are those of what the rows of a list have in columns, so that it lines up down the
// list. A column that is 0 wide is not there.
type widths struct {
	tab   int // of the positions of the tabs
	model int // of the names of the models
	chip  int // of the folders and branches, with the space on either side of them
	age   int // of the times
}

// indent is how far in the name of a row starts.
func (c widths) indent() int {
	if c.tab == 0 {
		return 3
	}
	return 3 + c.tab + 2
}

// end is how wide the end of a row is, where its time goes.
func (c widths) end() int {
	if c.age == 0 {
		return 1
	}
	return 3 + c.age + 1
}

// apart is the width of something that is set apart from what is before it, and 0 for
// nothing.
func apart(width int) int {
	if width == 0 {
		return 0
	}
	return 2 + width
}

// of returns what a row has of the columns, in the room between its tab and its time: its
// model and its folder and branch, each empty where the row has none of it, and how wide
// its part of the columns is. name and count are the widths of its name and of what is
// beside it.
//
// For its folder and branch, the name of a row gives way down to minNameWidth. A row
// without room for that has no folder and branch, and its model at its end, where its time
// is. So has a row with nothing in that column, unless its name is whole beside the empty
// place. A row without room for its model either has its name and its count alone, and so
// has a row with nothing to show in the columns.
func (c widths) of(room, name, count int, model, where string) (string, string, int) {
	if c.model == 0 {
		model = ""
	}
	if c.chip == 0 || lipgloss.Width(where)+2 > c.chip {
		where = ""
	}
	least, both := min(name, minNameWidth)+count, apart(c.model)+apart(c.chip)
	switch {
	case model == "" && where == "":
	case where != "" && least+both <= room, where == "" && name+count+both <= room:
		return model, where, both
	case model != "" && least+apart(c.model) <= room:
		return model, "", apart(c.model)
	}
	return "", "", 0
}

// widths returns the columns of the list in a width. The models have a column as wide as
// the longest of them, and the folders and branches have one after it.
//
// The width of that one is the width of all the rows, so the widest folder and branch would
// take from every name. It is the width that leaves the list short of the least: of each
// name that is cut beside the columns, and of each folder and branch that a row has no
// place for. Of two widths that leave it short of as much, it is the one with fewer models
// out of their column, and then the wider. The times stay in any width.
func (m model) widths(width int) widths {
	var c widths
	// What a row has to show: its name with the count, its model, its folder and branch.
	type whole struct {
		name, count  int
		model, where string
	}
	var rows []whole
	for _, s := range m.rows {
		c.tab = max(c.tab, lipgloss.Width(s.tab))
		if !s.since.IsZero() {
			c.age = max(c.age, len(age(time.Since(s.since))))
		}
		row := whole{lipgloss.Width(s.name), apart(spanWidth(m.beside(s, false))) + s.noted(), modelText(s.did.Model), s.location(s.title)}
		c.model = max(c.model, lipgloss.Width(row.model))
		rows = append(rows, row)
	}
	room := width - c.indent() - c.end()
	// short counts what a column of that width leaves out, and the models out of line. A
	// model that a row has no room for is left out whatever the width.
	short := func(chip int) (lost, astray int) {
		cols := c
		cols.chip = chip
		for _, row := range rows {
			model, where, wide := cols.of(room, row.name, row.count, row.model, row.where)
			if row.name+row.count+wide > room {
				lost++
			}
			if where != row.where {
				lost++
			}
			if model != "" && wide < apart(cols.model)+apart(cols.chip) {
				astray++
			}
		}
		return lost, astray
	}
	fewest, fewer := short(0)
	for _, row := range rows {
		chip := lipgloss.Width(row.where) + 2
		if row.where == "" {
			continue
		}
		// A column that no row has a place in leaves the list as short as none does.
		lost, astray := short(chip)
		better := lost < fewest
		if c.chip > 0 {
			better = cmp.Or(cmp.Compare(lost, fewest), cmp.Compare(astray, fewer), cmp.Compare(c.chip, chip)) < 0
		}
		if better {
			c.chip, fewest, fewer = chip, lost, astray
		}
	}
	return c
}

// entry is a row of the list as it is drawn: the heading of its group first, when it is the
// first row of that group, and then its own lines.
type entry struct {
	text string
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
	texts := make([]string, 0, len(m.rows))
	for i, s := range m.rows {
		var lines []string
		if g := m.groupAt(i); i == 0 || g != m.groupAt(i-1) {
			if i > 0 {
				lines = append(lines, "")
			}
			heading := bold.Foreground(m.ink(groups[g].hue)).Render(groups[g].title)
			lines = append(lines, " "+heading+dim.Render(fmt.Sprintf(" %d", counts[g])))
		}
		lead := len(lines)
		lines = append(lines, m.rowLines(s, width, cols, key(s.target) == m.chosen)...)
		entries = append(entries, entry{strings.Join(lines, "\n"), lead})
		texts = append(texts, entries[i].text)
	}
	// A line above the rows counts those that have no room there. So does one below them.
	// The rows have either line for themselves when it has none to count.
	for folds := 0; ; {
		from, to = window(texts, nil, m.top, picked, height-folds)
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

// onScreen returns the list as it is on screen, with the selected row in view.
func (m model) onScreen() (entries []entry, from, to int) {
	picked := -1
	if len(m.rows) > 0 {
		picked = m.row()
	}
	return m.listing(m.listWidth(), m.bodyHeight(), picked)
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
	line := dim.Render(fmt.Sprintf("  %d more %s", to-from, where))
	calls := bold.Foreground(m.ink(yellow))
	switch needing {
	case 0:
	case 1:
		line += dim.Render(", ") + calls.Render("1 needs you")
	default:
		line += dim.Render(", ") + calls.Render(fmt.Sprintf("%d need you", needing))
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
	detail := m.renderDetail(width-ruleWidth, m.bodyHeight())
	for i := range min(len(lines), len(detail)) {
		lines[i] += strings.Repeat(" ", max(0, m.listWidth()-lipgloss.Width(lines[i]))) + dim.Render(rule) + detail[i]
	}
	return strings.Join(lines, "\n")
}

// renderList draws the list of sessions as high as the board has room for: a line that
// counts the rows above, the rows, and a line that counts those below.
func (m model) renderList() string {
	height := m.bodyHeight()
	var lines []string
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
		for _, e := range entries[from:to] {
			lines = append(lines, strings.Split(e.text, "\n")...)
		}
		lines = append(lines, m.foldLine(to, len(entries), "below"))
	}
	for len(lines) < height {
		lines = append(lines, "")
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
		top := bottom + entries[i].lead
		bottom += lipgloss.Height(entries[i].text)
		if y >= top && y < bottom {
			return i, 0
		}
	}
	if y == bottom && to < len(entries) {
		return -1, max(1, to-from-1)
	}
	return -1, 0
}

// clickList selects the row under the pointer. A row selected before opens on the release.
func (m model) clickList(x, y int) (model, tea.Cmd) {
	// A click on the button of the detail opens the selected session.
	if next, cmd, took := m.clickDetail(x, y); took {
		return next, cmd
	}
	row, by := m.rowAt(x, y)
	if by != 0 {
		m.scrollList(by)
		return m, nil
	}
	if row < 0 {
		return m, nil
	}
	opens := m.chosen == key(m.rows[row].target)
	m.choose(row)
	m.held.key, m.held.opens, m.held.moved = m.chosen, opens, false
	return m, nil
}

// scrollList moves the rows of the list. The selection stays, unless its row leaves the
// screen: then the nearest one that shows is selected.
func (m *model) scrollList(by int) {
	if len(m.rows) == 0 {
		return
	}
	m.top = min(max(0, m.top+by), len(m.rows)-1)
	_, from, to := m.listing(m.listWidth(), m.bodyHeight(), -1)
	m.choose(min(max(m.row(), from), to-1))
}

// wheel scrolls what is under the pointer: the list of sessions, or a column of projects.
func (m *model) wheel(x, y, by int) {
	if m.view == projectsView {
		m.scroll(x, y, by)
		return
	}
	if y -= m.headerHeight(); y >= 0 && y < m.bodyHeight() && x < m.listWidth() {
		m.scrollList(by)
	}
}

// viewName is the name of a view in the header. A click on it puts that view up.
type viewName struct {
	view view
	x    int
	text string
}

// viewNames lays out the names of the two views, each with how many it has. There are none on
// a board that does not look at sessions, which has the projects alone. Over the projects each
// has a space on both sides, for the ends of the one that is lit, and nothing between them.
func (m model) viewNames() []viewName {
	if m.opts.Sessions == nil {
		return nil
	}
	names := []viewName{
		{view: sessionsView, text: fmt.Sprintf("SESSIONS %d", m.countOpen(everything))},
		{view: projectsView, text: fmt.Sprintf("PROJECTS %d", m.count(everything))},
	}
	x, gap := 0, len(viewGap)
	for i := range names {
		if m.view == projectsView {
			names[i].text, gap = " "+names[i].text+" ", 0
		}
		names[i].x = x
		x += lipgloss.Width(names[i].text) + gap
	}
	return names
}

// counts sums up the open sessions: how many there are, and how many each group of the list
// has. A group without sessions is left out. What two tabs of a session both need the user
// for counts once.
func (m model) counts() []span {
	each := make([]int, len(groups))
	for _, s := range m.sessions {
		each[s.state.traits().group]++
	}
	each[groupNeedsYou] = len(m.needing())
	open := len(m.sessions)
	summary := fmt.Sprintf("%d sessions open", open)
	if open == 1 {
		summary = "1 session open"
	}
	spans := []span{{summary, bold}}
	for g, group := range groups {
		if each[g] > 0 {
			spans = append(spans,
				span{"   " + group.mark, bold.Foreground(m.ink(group.hue))},
				span{fmt.Sprintf(" %s %d", group.name, each[g]), dim})
		}
	}
	return spans
}
