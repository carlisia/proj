package board

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
)

// The columns from left to right.
const (
	unsorted = iota // projects whose status is missing or is not one of the others
	backlog
	active
	waiting
	done
)

// columns holds the status that goes with each column.
var columns = []string{
	backlog: project.Backlog, active: project.Active, waiting: project.Waiting, done: project.Done,
}

const (
	minColumnWidth = 25 // with the gap after it, as the next one
	maxColumnWidth = 65
	columnGap      = 3
	maxTitleLines  = 2
	maxAskLines    = 5
	maxSaidLines   = 2
	maxWorkerLines = 2 // of what a session runs in the background
	maxGoalLines   = 2 // of a session's goal
	maxNextLines   = 2 // of the next step that a recap names, or of what Claude said since

	noSession = "no session"

	// edgeGap goes before the text of every line in a column, as wide as cardEdge.
	edgeGap = "  "

	// These mark that there are cards in columns beyond the edge of the screen. The first takes the
	// place of the edgeGap.
	moreLeft, moreRight = "< ", " >"
)

// drag notes that the pointer has left the held card, and says where a release would put it.
func (m *model) drag(x, y int) {
	if m.held.key == "" || m.held.key != m.picked || m.view != projectsView {
		return
	}
	column, card := m.at(x, y)
	if !m.held.moved && column == m.column && (card == m.index() || card == m.held.under) {
		return
	}
	p, at := m.card(), m.index()
	if p == nil {
		return
	}
	m.held.moved, m.held.over = true, column
	// Unsorted has no column while it is empty. It comes in for the card, once that puts nothing
	// else under the pointer, or once the pointer is at the edge that it comes in at.
	if with := *m; !m.held.unsorted {
		with.held.unsorted = true
		if c, i := with.at(x, y); c == column && i == card || x == 0 {
			m.held.unsorted, m.held.over = true, c
			column, card = c, i
		}
	}
	from, to := m.group(at)
	switch {
	case column >= 0 && column != m.column && m.showsAll():
		m.report("release to move to "+cmp.Or(columns[column], "unsorted")+"; it stays"+m.in(p.Category), nil)
	case column >= 0 && column != m.column:
		m.report("release to move to "+cmp.Or(columns[column], "unsorted"), nil)
	case card >= 0 && (card < from || card >= to) && sorted[column] == "":
		place, end := "first", from
		if card >= to {
			place, end = "last", to-1
		}
		says := "release to make it the "
		if at == end {
			says = "it is the "
		}
		m.report(says+place+" of the cards"+m.in(p.Category)+stays, nil)
	default:
		m.report("release on another card or column to move it there", nil)
	}
}

// stays says why a card does not go past those of its category.
const stays = "; a card stays in its category"

// group returns the range of the cards in the selected column that are of the category of one
// of them. They are all of its cards while one category is shown.
func (m model) group(card int) (from, to int) {
	cards := m.cards[m.column]
	for from = card; from > 0 && cards[from-1].Category == cards[card].Category; from-- {
	}
	for to = card + 1; to < len(cards) && cards[to].Category == cards[card].Category; to++ {
	}
	return from, to
}

// place sorts the projects into columns, highest rank first, and keeps the selection on
// the same project, following it when its status changed. With all categories shown, each
// column has the cards of one after those of another, in the order of the header.
func (m *model) place(projects []project.Project) {
	// A project whose folder was renamed stays selected, in either view.
	for _, selected := range []*string{&m.picked, &m.chosen} {
		is := func(p project.Project) bool { return key(p) == *selected }
		if i := slices.IndexFunc(m.all, is); i >= 0 && !slices.ContainsFunc(projects, is) {
			if now, ok := m.all[i].Renamed(); ok {
				*selected = key(now)
			}
		}
	}
	m.all = projects
	switched := m.keepCategory()
	m.sessions = m.joined()
	// The selected row of the list stays so wherever its session now is in it. When the
	// session has closed, the row that took its place is selected.
	at := m.row()
	m.rows = m.listed()
	if !slices.ContainsFunc(m.rows, func(s session) bool { return key(s.target) == m.chosen }) {
		m.choose(at)
	}
	before := m.filter
	if !m.started && m.looked != nil {
		m.started = true
		// The board comes up on the sessions when any of them is open, with the first row of
		// their list selected: a session that needs the user, when one does.
		if m.opts.Sessions != nil && len(m.rows) > 0 {
			m.view = sessionsView
			m.choose(0)
		}
		if m.wanted && !m.anyNeedsYou() && m.message == "" {
			m.report(nothingNeedsYou, nil)
		}
	}
	// A filter that lets nothing through in any category gives way to the nearest one before it
	// that does, in the order of the chips. All cards come first, so the way ends there.
	for m.filter > everything && m.count(m.filter) == 0 {
		m.filter--
	}
	// The selected card stays when its session changes, so that no other one takes its place
	// right before a key opens it. It leaves with the selection.
	shows := func(p project.Project) bool {
		return m.shows(p) || m.query == "" && m.filter == before && key(p) == m.picked
	}
	bare := !slices.ContainsFunc(m.cards, func(c []project.Project) bool { return len(c) > 0 })
	m.cards = make([][]project.Project, len(columns))
	for _, p := range projects {
		if !m.here(p) || !shows(p) {
			continue
		}
		c := columnOf(p.Status)
		m.cards[c] = append(m.cards[c], p)
	}
	// The cards of a single category are equal in this.
	byCategory := func(a, b project.Project) int {
		return cmp.Or(cmp.Compare(slices.Index(m.categories, a.Category), slices.Index(m.categories, b.Category)), cmp.Compare(a.Category, b.Category))
	}
	for c, cards := range m.cards {
		byRank := func(a, b project.Project) int {
			return cmp.Or(cmp.Compare(b.Rank, a.Rank), cmp.Compare(b.Name, a.Name))
		}
		if sorted[c] == "" {
			slices.SortFunc(cards, func(a, b project.Project) int { return cmp.Or(byCategory(a, b), byRank(a, b)) })
			continue
		}
		at := make(map[string]time.Time, len(cards))
		for _, p := range cards {
			at[key(p)] = m.activity(p)
		}
		// A project that does not say when it was done comes after those that do. The rank
		// orders the cards of one time, and none of them otherwise.
		slices.SortFunc(cards, func(a, b project.Project) int {
			return cmp.Or(byCategory(a, b), b.Finished.Compare(a.Finished), at[key(b)].Compare(at[key(a)]), byRank(a, b))
		})
	}
	// The cards that are done are those of the projects that were done last. One that is
	// selected or has an open session is a card too, and so is every one that a search finds.
	m.older = 0
	if searching := m.view == projectsView && len(strings.Fields(m.query)) > 0; !searching {
		each := map[string]int{} // by category
		m.cards[done] = slices.DeleteFunc(m.cards[done], func(p project.Project) bool {
			each[p.Category]++
			if _, isOpen := m.session(p); each[p.Category] <= maxDone || isOpen || key(p) == m.picked {
				return false
			}
			m.older++
			return true
		})
	}
	if !m.loaded {
		m.loaded = true
		// Start on a column that has something in it.
		if len(m.cards[m.column]) == 0 {
			m.column = m.firstFull()
		}
	}
	for c, cards := range m.cards {
		if slices.ContainsFunc(cards, func(p project.Project) bool { return key(p) == m.picked }) {
			m.column = c
			return
		}
	}
	if len(m.cards[m.column]) == 0 && (switched || bare || m.filter != everything || m.query != "" || m.column == unsorted) {
		m.column = m.firstFull()
	}
	m.selectCard(0)
}

// firstFull returns the first column that has cards, or the one of the backlog when none has.
func (m model) firstFull() int {
	if c := slices.IndexFunc(m.cards, func(c []project.Project) bool { return len(c) > 0 }); c >= 0 {
		return c
	}
	return backlog
}

func columnOf(status string) int {
	return max(unsorted, slices.Index(columns, strings.ToLower(status)))
}

// sorted says how the cards of a column are in order, for each column that the board keeps
// in order itself. The cards of the other columns are in the order that the user gives them,
// which is their rank.
var sorted = map[int]string{active: "by activity", waiting: "by activity", done: "by when its projects were done"}

// maxDone is how many cards a category has in the Done column: those that were done last.
// The other projects that are done are counted under them.
const maxDone = 10

// byActivity reports whether a project's card is in the order of what activity returns.
func byActivity(p project.Project) bool {
	return sorted[columnOf(p.Status)] != "" && p.Finished.IsZero()
}

// activity returns when a project was last active: when its open session last reported, or
// else when the session that it has on record said its last message, or else when its
// README.md was last written. A README.md that was written later than the session says
// counts for more: a move to another column writes it, so a card comes first where it is
// moved to. It is the zero time for a project that has none of them.
func (m model) activity(p project.Project) time.Time {
	at := m.said[p.Session]
	if s, isOpen := m.session(p); isOpen && !s.since.IsZero() {
		at = s.since
	}
	if p.Changed.After(at) {
		at = p.Changed
	}
	return at
}

// projectsKey does what a key means among the projects alone, and reports whether it took
// the key. A key that means the same in both views is left to press.
func (m *model) projectsKey(key string) bool {
	switch key {
	case leftKey:
		m.selectColumn(-1)
	case rightKey:
		m.selectColumn(1)
	case upKey:
		m.selectCard(m.index() - 1)
	case downKey:
		m.selectCard(m.index() + 1)
	case firstKey:
		m.selectCard(0)
	case lastKey:
		m.selectCard(len(m.cards[m.column]) - 1)
	case moveLeftKey:
		m.move(-1)
	case moveRightKey:
		m.move(1)
	case moveUpKey:
		m.reorder(-1, m.index()-1)
	case moveDownKey:
		m.reorder(1, m.index()+1)
	case stateKey:
		m.setFilter(m.filterBeside(1))
	case backStateKey:
		m.setFilter(m.filterBeside(-1))
	case categoryKey:
		m.nextCategory(1)
	case backCategoryKey:
		m.nextCategory(-1)
	case moveToKey, inactiveKey:
		if len(m.categories) == 0 {
			return false
		}
		switch key {
		case moveToKey:
			m.aim("")
		case inactiveKey:
			m.aimInactive()
		}
	default:
		return false
	}
	return true
}

// selectColumn goes to the next column that has cards, to the left (-1) or right (1). It
// selects the card that was selected there last, or else the one beside the current one.
func (m *model) selectColumn(by int) {
	c := m.column + by
	for c >= 0 && c < len(columns) && len(m.cards[c]) == 0 {
		c += by
	}
	if c < 0 || c >= len(columns) {
		return
	}
	row := m.index()
	m.left = slices.Clone(m.left)
	m.left[m.column] = m.picked
	if i := slices.IndexFunc(m.cards[c], func(p project.Project) bool { return key(p) == m.left[c] }); i >= 0 {
		row = i
	}
	m.column = c
	m.selectCard(row)
}

// selectCard selects a card of the current column, or the nearest one there is.
func (m *model) selectCard(i int) {
	cards := m.cards[m.column]
	if len(cards) == 0 {
		m.picked = ""
		return
	}
	m.picked = key(cards[min(max(i, 0), len(cards)-1)])
}

func (m model) index() int {
	return max(0, slices.IndexFunc(m.cards[m.column], func(p project.Project) bool { return key(p) == m.picked }))
}

// card returns the selected card of the projects, whichever view is up.
func (m model) card() *project.Project {
	cards := m.cards[m.column]
	if len(cards) == 0 {
		return nil
	}
	return &cards[m.index()]
}

// neighbor returns the key of the card after the selected one in its column, or of the one before
// the last. It is empty when the selected card is the only one.
func (m model) neighbor() string {
	cards, i := m.cards[m.column], m.index()
	if len(cards) < 2 {
		return ""
	}
	if i++; i == len(cards) {
		i -= 2
	}
	return key(cards[i])
}

// move changes the selected project's status to that of a neighboring column.
func (m *model) move(by int) {
	p, to := m.selected(), m.column+by
	if p == nil || to < 0 || to >= len(columns) {
		return
	}
	status := columns[to]
	if to == unsorted {
		status = m.was[key(*p)]
	} else if m.column == unsorted {
		m.was = maps.Clone(m.was)
		if m.was == nil {
			m.was = map[string]string{}
		}
		m.was[key(*p)] = p.Status
	}
	moved := *p
	if err := moved.SetStatus(status); err != nil {
		m.report("", err)
		return
	}
	// Coming back to this column then selects the card after the moved one.
	if near := m.neighbor(); near != "" {
		m.left = slices.Clone(m.left)
		m.left[m.column] = near
	}
	m.replace(p, moved)
	m.report(m.name(moved)+" -> "+cmp.Or(columns[to], "unsorted"), nil)
}

// reorder moves the selected card past its neighbor above (-1) or below (1), by giving it a
// rank between those of its new neighbors. Cards of equal rank leave no room between them,
// so the card then goes past all of them. It goes no further than the cards of its category do.
func (m *model) reorder(by, past int) {
	p := m.selected()
	if p == nil {
		return
	}
	// The cards of such a column have no place but the one that the board gives them.
	if order := sorted[m.column]; order != "" {
		name := columns[m.column]
		m.report(strings.ToUpper(name[:1])+name[1:]+" is sorted "+order+"; "+moveKeys+" move a card", nil)
		return
	}
	cards := m.cards[m.column]
	start, end := m.group(m.index())
	if past = min(max(past, start), end-1); past == m.index() {
		if beyond := past + by; beyond >= 0 && beyond < len(cards) {
			place := map[int]string{-1: "first", 1: "last"}[by]
			m.report(m.name(*p)+" is the "+place+" of the cards"+m.in(p.Category)+stays, nil)
		}
		return
	}
	for near := past; near >= start && near < end; near += by {
		// Ranks fall from top to bottom, so moving up means a higher one.
		from := cards[near].Rank
		rank := from - float64(by)
		if far := near + by; far >= start && far < end {
			rank = (from + cards[far].Rank) / 2
			if rank == from || rank == cards[far].Rank {
				continue
			}
		}
		moved := *p
		if err := moved.SetRank(rank); err != nil {
			m.report("", err)
			return
		}
		m.replace(p, moved)
		m.report(m.name(moved)+" moved "+map[int]string{-1: "up", 1: "down"}[by], nil)
		return
	}
}

// replace swaps a card for its edited version and puts it where it now belongs.
func (m *model) replace(card *project.Project, edited project.Project) {
	m.edits++
	projects := slices.Clone(m.all)
	projects[slices.IndexFunc(projects, func(p project.Project) bool { return p.Dir == card.Dir })] = edited
	m.place(projects)
}

// lane is a column as it is on screen. Its width has the gap to the next one in it, for which the
// last one can be too wide for the board.
type lane struct{ column, x, width int }

// lanes lays out the columns from left to right. Empty ones fold to their heading, and the
// others share the rest, with twice as much for those that have an open session. A narrow
// terminal shows as many as fit, with the selected one. Unsorted is among them while it has a
// card, and while the user drags one, see drag.
func (m model) lanes() []lane {
	none := len(m.cards[unsorted]) == 0
	first := unsorted
	if none && (m.held.key == "" || !m.held.unsorted) {
		first = backlog
	}
	share := func(c int) int {
		if len(m.cards[c]) == 0 {
			return 0
		}
		for _, p := range m.cards[c] {
			if _, isOpen := m.session(p); isOpen {
				return 2
			}
		}
		return 1
	}
	least := func(c int) int {
		if len(m.cards[c]) == 0 {
			return len(edgeGap) + lipgloss.Width(m.heading(c)) + columnGap
		}
		return minColumnWidth
	}
	// room is what the lanes before a column can take. The last of them needs no gap after it, but
	// for a folded one that has the mark of what is beyond it there.
	room := func(to int) int {
		if to == len(columns) || len(m.cards[to-1]) > 0 {
			return m.width + columnGap
		}
		return m.width
	}
	// The view stays where it is while the selected column is in it, so that nothing moves under
	// the pointer between two clicks.
	from := max(first, min(m.from, m.column))
	if none && from == backlog {
		from = first
	}
	var to, used int
	for ; ; from++ {
		to, used = from+1, least(from)
		for to < len(columns) && used+least(to) <= room(to+1) {
			used += least(to)
			to++
		}
		if m.column < to {
			break
		}
	}
	for to == len(columns) && from > first && used+least(from-1) <= room(to) {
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
			width = min(width+(room(to)-used)*share(c)/shares, maxColumnWidth)
		}
		width = min(width, room(to))
		lanes = append(lanes, lane{c, x, width})
		x += width
	}
	return lanes
}

func (m model) heading(c int) string {
	title := strings.ToUpper(cmp.Or(columns[c], "unsorted"))
	style := normal
	if len(m.cards[c]) == 0 {
		style = m.muted()
	}
	return style.Render(title) + m.muted().Render(fmt.Sprintf(" %d", len(m.cards[c])))
}

// leads returns how many lines a card has over it for the heading of its category: an empty one
// and the heading for the first card of each category but the first, and else none.
func (m model) leads(column, card int) int {
	cards := m.cards[column]
	if card > 0 && cards[card-1].Category != cards[card].Category {
		return 2
	}
	return 0
}

// overCards returns how many lines a column has over its cards, of which from is the topmost: its
// heading and the line under that, and one for what is above the cards where there is any, see
// aboveCards.
func (m model) overCards(column, from int) int {
	if from > 0 || m.showsAll() && len(m.cards[column]) > 0 {
		return 3
	}
	return 2
}

// aboveCards is the line over the topmost card of a lane. It counts the cards that are hidden
// above, and has the heading of the category of that card while all of them are shown.
func (m model) aboveCards(l lane, from int) string {
	width := l.width - columnGap
	if !m.showsAll() {
		return m.muted().Render(ansi.Truncate(fmt.Sprintf("%s%d more above", edgeGap, from), width, ""))
	}
	count := []span{{edgeGap, normal}}
	if from > 0 {
		count = []span{{fmt.Sprintf(" %d above", from), m.muted()}, {edgeGap, normal}}
	}
	name := ansi.Truncate(m.groupHeading(l.column, m.cards[l.column][from].Category), max(0, width-spanWidth(count)), cutMark)
	return row(width, nil, []span{{name, normal}}, count)
}

// groupHeading names a category over its cards in a column. While the user drags a card over
// the column, the heading of the category that it stays in is orange.
func (m model) groupHeading(column int, category string) string {
	style := bold.Foreground(m.chipInk())
	if p := m.card(); m.held.key != "" && m.held.moved && m.held.over == column && p != nil && p.Category == category &&
		(column != m.column || sorted[column] == "") {
		style = style.Foreground(m.ink(orange))
	}
	return style.Render(edgeGap + categoryLabel(category))
}

// visible renders the cards of a lane, and returns the range of them to show, which has the
// selected card.
func (m model) visible(l lane) (cards []string, from, to int) {
	if l.column == m.column {
		return m.visibleWith(l, m.index())
	}
	return m.visibleWith(l, -1)
}

// visibleWith is visible with another card in the range, or with any if it is -1. A card that
// is the first of its category has the heading over it, but for the topmost one: its heading is
// in aboveCards, where it stays while the cards under it scroll.
func (m model) visibleWith(l lane, picked int) (cards []string, from, to int) {
	width := l.width - columnGap
	leads := make([]int, len(m.cards[l.column]))
	for i, p := range m.cards[l.column] {
		card := m.renderCard(p, width, l.column == m.column && key(p) == m.picked)
		if leads[i] = m.leads(l.column, i); leads[i] > 0 {
			card = "\n" + ansi.Truncate(m.groupHeading(l.column, p.Category), width, cutMark) + "\n" + card
		}
		cards = append(cards, card)
	}
	height := m.bodyHeight()
	if m.earlier(l) != "" {
		height--
	}
	// The cards have the lines of the counts of hidden ones for themselves when there are none.
	for folds := 0; ; {
		from, to = window(cards, leads, m.first[l.column], picked, height-m.overCards(l.column, 0)-folds)
		hidden := m.overCards(l.column, from) - m.overCards(l.column, 0)
		if to < len(cards) {
			hidden++
		}
		if hidden <= folds {
			break
		}
		folds = hidden
	}
	if from < to {
		for range leads[from] {
			_, cards[from], _ = strings.Cut(cards[from], "\n")
		}
	}
	return cards, from, to
}

// earlier is the line under the cards of a lane that counts the projects which were done
// before those of the cards. It is empty for a lane that has all its cards.
func (m model) earlier(l lane) string {
	if l.column != done || m.older == 0 {
		return ""
	}
	return m.muted().Render(fmt.Sprintf("%s%d done earlier", edgeGap, m.older))
}

func (m model) renderLane(l lane) string {
	cards, from, to := m.visible(l)
	inset, heading := edgeGap, m.heading(l.column)
	lanes := m.lanes()
	before, after := m.beyond()
	if before >= 0 && l == lanes[0] {
		inset = bold.Render(moreLeft)
	}
	if after >= 0 && l == lanes[len(lanes)-1] {
		heading += bold.Render(moreRight)
	}
	width := min(l.width, m.width-l.x)
	const overBar = 2 // the lines over the area of the scroll bar
	lines := []string{
		ansi.Truncate(inset+heading, width, ""),
		m.lineStyle().Render(strings.Repeat(floor, min(l.width-columnGap, width))),
	}
	if m.overCards(l.column, from) > len(lines) {
		lines = append(lines, m.aboveCards(l, from))
	}
	lines = append(lines, cards[from:to]...)
	if to < len(cards) {
		lines = append(lines, m.muted().Render(fmt.Sprintf("%s%d more below", edgeGap, len(cards)-to)))
	}
	if earlier := m.earlier(l); earlier != "" {
		lines = append(lines, earlier)
	}
	all, shown, first := 0, 0, 0
	for i, card := range cards {
		height := lipgloss.Height(card)
		all += height
		if i < from {
			first += height
		} else if i < to {
			shown += height
		}
	}
	scroll := barOf(m.bodyHeight()-overBar, all, shown, first)
	for len(lines) < overBar+scroll.to {
		lines = append(lines, "")
	}
	drawn := lipgloss.NewStyle().Width(width).Render(strings.Join(lines, "\n"))
	if scroll == (bar{}) {
		return drawn
	}
	// The bar is in the gap after the cards, apart from them.
	lines = strings.Split(drawn, "\n")
	if column := l.width - columnGap + 1; column < width {
		m.drawBar(lines, scroll, overBar, column, 0)
	} else {
		m.drawBar(lines, scroll, overBar, m.width, m.headerHeight())
	}
	return strings.Join(lines, "\n")
}

// at returns the column and the card at a point of the screen, or -1 for either.
func (m model) at(x, y int) (column, card int) {
	y -= m.headerHeight()
	if !m.loaded || y < 0 || y >= m.bodyHeight() {
		return -1, -1
	}
	for _, l := range m.lanes() {
		if x < l.x || x >= l.x+l.width {
			continue
		}
		cards, from, to := m.visible(l)
		bottom := m.overCards(l.column, from)
		for i := from; i < to && y >= bottom; i++ {
			top := bottom
			if i > from {
				top += m.leads(l.column, i)
			}
			bottom += lipgloss.Height(cards[i])
			if y < top {
				break // on the heading of a category
			}
			if y < bottom {
				return l.column, i
			}
		}
		return l.column, -1
	}
	return -1, -1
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
		bottom := m.overCards(l.column, from)
		for _, card := range cards[from:to] {
			bottom += lipgloss.Height(card)
		}
		switch {
		case y == 2 && from > 0:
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
	column, _ := m.at(x, y)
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
			_, from, to := m.visibleWith(l, -1)
			m.selectCard(min(max(m.index(), from), to-1))
		}
	}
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
