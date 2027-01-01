package board

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/usage"
)

const (
	minHeight      = 24 // of a terminal that has room for the header
	minChipsHeight = 10 // of one that has room for the filters alone, on one line
	minMetersWidth = 90 // of a board that has room for the limits of a provider
	maxMeters      = 4  // the most lines of the usage table; the last one is the empty line under the header
	meterWidth     = 8

	// The lines of the names in the header, each with the line above and below it for the pill of
	// the one that is lit. A header that is short has all of them on its one line.
	viewRow     = 1
	categoryRow = 4 // in a header that listsCategories

	// pillPad is how many columns a name has on each side, which the pill of a lit one covers. It is
	// tightPad in a header that is short, or that has no room for all it can say, see spaced.
	pillPad  = 2
	tightPad = 1

	// usageGap is between the usage table and what is on its left.
	usageGap = 2
	// closeGap is between the columns of a usage table that has no room for its bars.
	closeGap = 1
	// ageGap is between the age of old limits and the first of them.
	ageGap = "   "

	// high is the percentage used from which the bar and the share of a limit are yellow.
	high = 75

	// veryHigh is the percentage used from which a limit is red.
	veryHigh = 90

	// closeCall is the percentage forecast from which a limit is yellow.
	closeCall = 80

	// oldLimits is the age from which the limits show how old they are.
	oldLimits = 10 * time.Minute

	// refreshAfter is the age from which the board asks for new ones, and how long it waits
	// between two tries.
	refreshAfter = 5 * time.Minute
)

func (m model) headerHeight() int {
	if m.short() {
		return 1
	}
	if m.height < minHeight {
		return 0
	}
	last := viewRow
	if m.listsCategories() {
		last = categoryRow
	}
	if m.view == sessionsView {
		last++ // the list has no line of its own on top, and is an empty one apart from the pills
	}
	return max(last+1, m.usageHeight()) + 1
}

// onNames tells whether a line of the screen belongs to the names on a line of the header: that
// one, or above or below it, where a pill reaches.
func (m model) onNames(y, line int) bool {
	if m.short() {
		return y == 0
	}
	return m.headerHeight() > 0 && y >= line-1 && y <= line+1
}

// spaced returns the board with the room that the names of the header have for a pill, which is one
// for all of them: pillPad where everything that the header can say fits with it, and else tightPad.
// Everything is that of both views, with the limits of every provider at their widest. So neither
// another view nor another provider moves the names, and a wider terminal never brings them together.
func (m model) spaced() model {
	if m.padding > 0 {
		return m
	}
	m.padding = tightPad
	if m.short() {
		return m
	}
	all, need := m, 0
	all.padding, all.width = pillPad, math.MaxInt32
	usage, height := all.fullUsage()
	for _, v := range []view{sessionsView, projectsView} {
		if v == sessionsView && m.opts.Sessions == nil {
			continue
		}
		all.view = v
		need = max(need, all.headRow().end+usage)
		if names, _, at := all.categoryLine(); names != nil {
			width := spanWidth(entrySpans(names))
			if height >= at {
				width += usage // reaches down to the pills of the categories
			}
			need = max(need, width)
		}
	}
	if need <= m.width {
		m.padding = pillPad
	}
	return m
}

// pad puts the room for a pill on both sides of a name of a header that is spaced.
func (m model) pad(name string) string {
	pad := strings.Repeat(" ", m.padding)
	return pad + name + pad
}

// lead is where the room for the first name of a line starts, so that its text is in column pillPad.
// A header that is short starts at the edge.
func (m model) lead() int {
	if m.short() {
		return 0
	}
	return pillPad - m.padding
}

// listsCategories tells whether the header has a line of the categories, which it has over the
// projects of a workspace with two or more.
func (m model) listsCategories() bool { return m.view == projectsView && len(m.categories) > 1 }

// short tells whether the header is the line of the views alone, which a low terminal has
// room for. The filters are then within reach without a keyboard.
func (m model) short() bool { return m.height < minHeight && m.height >= minChipsHeight }

// header sums up the board: its views, each with its counts, what is used of a provider, and over the
// projects their categories.
func (m model) header() string {
	m = m.spaced()
	if m.short() {
		filters := m.headSpans(m.headRow())
		if m.view == sessionsView {
			return row(m.width, nil, filters, nil)
		}
		if names, _, _ := m.categoryLine(); names != nil {
			return row(m.width, nil, filters, entrySpans(names))
		}
		in := ""
		if room := m.width - spanWidth(filters); room > pillGap+len(cutMark) {
			in = ansi.Truncate(m.in(m.category), room, cutMark)
		}
		return row(m.width, nil, filters, []span{{in, bold}})
	}
	lines := make([][]span, m.headerHeight()) // the left side of each
	lead := span{strings.Repeat(" ", m.lead()), normal}
	lines[viewRow] = m.headSpans(m.headRow())
	if names, _, at := m.categoryLine(); names != nil {
		lines[at] = append([]span{lead}, entrySpans(names)...)
		lines[at-1], lines[at+1] = pillEdges(lines[at])
	}
	lines[viewRow-1], lines[viewRow+1] = pillEdges(lines[viewRow])
	table, start := m.countedBeside(lines)
	ends := make([][]span, len(lines))
	copy(ends[start:], table)
	drawn := make([]string, len(lines))
	for i := range lines {
		if lines[i] != nil || ends[i] != nil {
			drawn[i] = row(m.width, nil, lines[i], ends[i])
		}
	}
	return strings.Join(drawn, "\n")
}

// countedBeside is usageBeside with how many more providers warn, after the one that is named under the
// provider that is up. The last column is wider for it whichever is up, so that the names stay in their
// place, and the number is left out for all where the table of one has no room for it as it is.
func (m model) countedBeside(lines [][]span) (table [][]span, start int) {
	table, start = m.usageBeside(lines)
	providers, at := m.cycle()
	column, count := 0, ""
	for i := range providers {
		if name, _, rest := warningBeside(providers, i, m.now()); rest > 0 {
			text := warnMark + name + moreProviders(rest)
			column = max(column, lipgloss.Width(text))
			if i == at {
				count = text
			}
		}
	}
	if column == 0 {
		return table, start
	}
	wider := func(line []span) int { return max(0, column-lipgloss.Width(line[len(line)-1].text)) }
	for _, p := range providers {
		m.shown = p.Name
		its, from := m.usageBeside(lines)
		for i, line := range its[:min(len(its), len(lines)-from)] {
			if spanWidth(lines[from+i])+usageGap+spanWidth(line)+wider(line) > m.width {
				return table, start
			}
		}
	}
	for i, line := range table {
		last := &line[len(line)-1]
		room := strings.Repeat(" ", wider(line))
		if last.text += room; i == 1 && count != "" {
			last.text = count + strings.Repeat(" ", lipgloss.Width(last.text)-lipgloss.Width(count))
		}
	}
	return table, start
}

// usageBeside is the usage table with the age of old limits, as there is room for them beside the left
// side of the header, and the line of it that the table starts on.
func (m model) usageBeside(lines [][]span) (table [][]span, start int) {
	beside := func(height int) int {
		left := spanWidth(lines[viewRow])
		if height >= categoryRow && m.listsCategories() {
			left = max(left, spanWidth(lines[categoryRow]))
		}
		return m.width - usageGap - left
	}
	table = m.usageTable(beside)
	// The table starts beside the names where an empty line is left under it, and else over them.
	under := len(lines)
	if m.listsCategories() {
		under = categoryRow
	}
	if viewRow+len(table) < under {
		start = viewRow
	}
	// The age of old limits goes before the first one, with the reason why no newer ones came. Where
	// the names leave no room for both, the table starts over them: there only the pill of a lit one
	// can be in the way. The reason goes before any of the table does, and the age stays.
	limits := m.provider().limits
	if age := m.howOld(limits, m.now()); age != "" && table != nil {
		room := func(text string) int {
			return m.width - usageGap - spanWidth(lines[start]) - lipgloss.Width(text+ageGap)
		}
		both := age
		if limits.Unknown != "" {
			both = limits.Unknown + ", " + age
		}
		if spanWidth(table[0]) > room(both) {
			start = 0
		}
		if spanWidth(table[0]) > room(age) {
			table = m.usageTable(func(height int) int { return min(beside(height), room(age)) })
		}
		if table != nil {
			if spanWidth(table[0]) <= room(both) {
				age = both
			}
			table[0] = append([]span{{age, m.muted()}, {ageGap, normal}}, table[0]...)
		}
	}
	return table, start
}

// pillGap is between the name of a view and the first of its counts, so that the pills of both stay
// apart when both are lit, and between the last count and what a short header has beside it.
const pillGap = 1

// headRow is the row of the header that has the views, each with its counts. It is the same
// whichever view is up, but for what is lit and for the category.
type headRow struct {
	names []viewName
	rule  int // where the room of the rule between the two views starts, 0 for none
	chips []chip
	in    []span // the category that is up, where no line of the categories names it
	end   int    // where the next thing starts
}

// headCut is what the row leaves out where it has no room: this, and all that come before it.
type headCut int

const (
	cutNothing headCut = iota
	cutCategory
	cutSpare  // the room that a count of one digit has for a second one
	cutCounts // of the view that is not up
	cutOther  // that view
	cutNames
)

// headRow lays out the row. All but the view that is up goes also where the usage table would not fit
// in its narrowest form, or in a short header the categories, so that no provider is ever left out.
// None moves any of the row when it takes its turn.
func (m model) headRow() headRow {
	m = m.spaced()
	need := 0
	if width := m.leastUsage(); width > 0 {
		need = usageGap + width
	}
	if m.short() && m.view == projectsView {
		need = lipgloss.Width(m.in(m.category))
		if m.listsCategories() {
			for need = 1; m.categoryEntries(need) == nil; need++ {
			}
			need += pillGap
		}
	}
	row := m.layRow(cutNothing)
	for cut := cutCategory; cut <= cutNames; cut++ {
		if cut > cutOther {
			need = 0
		}
		if row.end+need <= m.width {
			break
		}
		row = m.layRow(cut)
	}
	return row
}

// layRow puts what the row does not leave out in its places. Up to two digits no count moves
// anything that has a name, while the row has the spare room.
func (m model) layRow(cut headCut) (row headRow) {
	spare := func(count int) int {
		if cut >= cutSpare {
			return 0
		}
		return max(0, len("99")-len(strconv.Itoa(count)))
	}
	x := m.lead()
	for _, v := range []view{sessionsView, projectsView} {
		isUp := v == m.view
		if v == sessionsView && m.opts.Sessions == nil || !isUp && cut >= cutOther {
			continue
		}
		if len(row.names) > 0 {
			row.rule, x = x, x+lipgloss.Width(headRule)
		}
		name, count, chips := "SESSIONS", len(m.sessions), []chip(nil)
		if v == projectsView {
			name, count = "PROJECTS", len(m.all)
		}
		if cut < cutNames {
			row.names = append(row.names, viewName{v, x, m.pad(fmt.Sprintf("%s %d", name, count))})
			x += lipgloss.Width(row.names[len(row.names)-1].text) + spare(count) + pillGap
		}
		if !isUp && cut >= cutCounts {
			continue
		}
		if chips = m.groupChips(); v == projectsView {
			chips = m.filterChips()
		}
		x = m.layChips(chips, x)
		for _, c := range chips {
			x += spare(c.count)
		}
		row.chips = append(row.chips, chips...)
	}
	if cut < cutCategory && m.view == projectsView && !m.short() && !m.listsCategories() && len(m.categories) > 0 {
		row.in = []span{{m.pad(strings.TrimSpace(m.in(m.category))), normal}}
	}
	row.end = x + spanWidth(row.in)
	return row
}

// headRule parts the two views in the header.
const headRule = " " + rule + " "

// headSpans draws the row, up to its end.
func (m model) headSpans(row headRow) []span {
	type part struct {
		x     int
		spans []span
	}
	var parts []part
	for _, name := range row.names {
		parts = append(parts, part{name.x, m.tab(name.view == m.view, span{strings.TrimSpace(name.text), normal})})
	}
	for _, c := range row.chips {
		parts = append(parts, part{c.x, m.chipSpans(c)})
	}
	if row.rule > 0 {
		parts = append(parts, part{row.rule, []span{{headRule, m.lineStyle()}}})
	}
	slices.SortFunc(parts, func(a, b part) int { return cmp.Compare(a.x, b.x) })
	parts = append(parts, part{row.end - spanWidth(row.in), row.in}, part{row.end, nil})
	var spans []span
	x := 0
	for _, p := range parts {
		if p.x > x {
			spans = append(spans, span{strings.Repeat(" ", p.x-x), normal})
		}
		spans, x = append(spans, p.spans...), p.x+spanWidth(p.spans)
	}
	return spans
}

// limitName is a limit in the usage table: the window alone for the one of all models, and else
// what counts toward it, with its window unless that is the week.
func limitName(l usage.Limit) string {
	window := windowName(l.Window)
	switch {
	case l.Name == "", l.Name == usage.AllModels:
		return cmp.Or(window, l.Name)
	case window == "", window == weekly, l.Name == window:
		return l.Name
	}
	return l.Name + " " + window
}

const weekly = "Week"

// windowName is the length of a window: "5h", "Week" or "30d". It is rounded, since a provider
// can be a minute off, and empty when the length is not known.
func windowName(w time.Duration) string {
	const day = 24 * time.Hour
	switch {
	case w <= 0:
		return ""
	case w < 2*time.Hour:
		return fmt.Sprintf("%dm", w.Round(time.Minute)/time.Minute)
	case w < 2*day:
		return fmt.Sprintf("%dh", w.Round(time.Hour)/time.Hour)
	case w.Round(day) == 7*day:
		return weekly
	}
	return fmt.Sprintf("%dd", w.Round(day)/day)
}

// current returns the limits that have not been reset since they were read.
func current(limits usage.Limits, now time.Time) []usage.Limit {
	return slices.DeleteFunc(slices.Clone(limits.Each), func(l usage.Limit) bool {
		return !l.Resets.IsZero() && !l.Resets.After(now)
	})
}

// usageRow is a line of the usage table: a limit, or the words that a provider has in its place.
type usageRow struct {
	name, share, next string
	back              string // when one that runs out can be used again, to go after next
	used              int
	warns             int // 1 when it is close, 2 when it will run out or nearly has, and else 0
	style             lipgloss.Style
	words             string
}

// usageRows is what the table shows for a provider, in this many lines at most: its limits, but
// for those that have been reset since they were read, and then its balance. Where there are
// more, those that will run out come first and then those that are close, and the last ones are
// left out and counted.
func (m model) usageRows(limits usage.Limits, now time.Time, most int) (rows []usageRow, more int) {
	read := readAt(limits, now)
	for _, l := range current(limits, now) {
		r := usageRow{name: limitName(l), share: fmt.Sprintf("%d%%", l.Used), next: outlook(l, read, now), used: l.Used, style: normal}
		if strings.HasPrefix(r.next, runsOut) || strings.HasPrefix(r.next, outSince) {
			r.back = ", back " + clock(l.Resets, now)
		}
		if h := verdict(l, read); h != green {
			r.warns, r.style = 1, normal.Foreground(m.strong(h))
			if h == red {
				r.warns = 2
			}
		}
		rows = append(rows, r)
	}
	if limits.Balance != "" {
		rows = append(rows, usageRow{words: limits.Balance})
	}
	if len(rows) == 0 {
		return []usageRow{{words: unknownWords(limits)}}, 0
	}
	if len(rows) > most {
		slices.SortStableFunc(rows, func(a, b usageRow) int { return b.warns - a.warns })
		rows, more = rows[:most], len(rows)-most
	}
	return rows, more
}

// usageHeight is how many lines the header has for the usage table, over its empty one: as many as
// the provider with the most needs, so that usageKey moves nothing.
func (m model) usageHeight() int {
	providers, _ := m.cycle()
	if m.width < minMetersWidth || len(providers) == 0 {
		return 0
	}
	most := 0
	for _, p := range providers {
		rows, _ := m.usageRows(p.limits, m.now(), maxMeters-1)
		most = max(most, len(rows))
	}
	return most
}

// usageForm is how much of its columns the usage table has.
type usageForm int

const (
	withBack usageForm = iota
	withBar            // and not when a limit is back
	withNext           // and no bar
	withWarnings
	withShare
)

// usageTable is what the header has at its right, on lines of its own: the limits of the
// provider that is up. Its lines are of one width. With more than one provider its last column has
// the name, and under it the key for the next one, or another provider that warns. Under those is
// how many limits the table leaves out, if any.
// The caller says how much room there is for a table of so many lines. What does not fit goes in
// this order: when a limit is back, the bars, one of the two spaces between the columns, what is to
// come of the limits that do not warn, and all the limits but one, which then has what it has room
// for. What is to come of one that warns goes on a line of its own where it has no room beside it.
// The table is nil where not even the name and the share of that limit fit.
func (m model) usageTable(room func(height int) int) [][]span {
	providers, at := m.cycle()
	if m.width < minMetersWidth || len(providers) == 0 {
		return nil
	}
	now := m.now()
	rows, more := m.usageRows(providers[at].limits, now, maxMeters)
	var name, under span
	warned := false
	var side []span
	if len(providers) > 1 {
		name, under = span{providers[at].Name, normal}, span{nextHint, m.muted()}
		if other, h, _ := warningBeside(providers, at, now); h != green {
			warned, under = true, span{warnMark + other, normal.Foreground(m.strong(h))}
		}
		side = []span{name, under}
	}
	if more > 0 {
		side = []span{name, under, {moreLimits(more), m.muted()}}
	}
	// draw returns nil where the rows have no room in this form, on so many lines.
	draw := func(form usageForm, height int) [][]span {
		width, room := m.sideWidth(providers, more), room(height)
		lines := m.usageLines(rows, side, width, usageGap, form, room)
		if lines == nil && form > withBar {
			lines = m.usageLines(rows, side, width, closeGap, form, room)
		}
		return lines
	}
	form := withBack
	if m.padding == tightPad {
		// The names give up their spare room sooner, and a wider header would lose what this one has.
		form = withBar
	}
	for ; form < withShare; form++ {
		if lines := draw(form, max(len(rows), len(side))); lines != nil {
			return lines
		}
	}
	rows, more = m.usageRows(providers[at].limits, now, 1)
	side = []span{name}
	if warned {
		side = append(side, under)
	}
	if more > 0 {
		side = append(side, span{moreLimits(more), m.muted()})
	}
	for form := withBack; form <= withShare; form++ {
		if form == withShare && rows[0].warns > 0 && rows[0].next != "" {
			rows = append(rows, usageRow{words: rows[0].next, warns: rows[0].warns, style: rows[0].style})
			if lines := draw(form, len(rows)); lines != nil {
				return lines
			}
			rows = rows[:1]
		}
		if lines := draw(form, len(side)); lines != nil {
			return lines
		}
	}
	return nil
}

// warnMark goes before the name of a provider that warns while another one is up.
const warnMark = "! "

// nextHint is under the name of the provider that is up while no other one warns.
const nextHint = usageKey + " next"

// onNextHint tells whether a point of the screen is on nextHint, which ends a line of the usage table.
func (m model) onNextHint(x, y int) bool { return m.onTableEnd(x, y, nextHint) }

// warnedAt returns the provider that warns beside the one that is up, when a point of the screen is on
// its name: that ends a line of the usage table after warnMark, with how many more warn where the
// table has room for that. It is empty for any other point.
func (m model) warnedAt(x, y int) string {
	providers, at := m.cycle()
	name, warns, rest := warningBeside(providers, at, m.now())
	if warns == green {
		return ""
	}
	if m.onTableEnd(x, y, warnMark+name) || rest > 0 && m.onTableEnd(x, y, warnMark+name+moreProviders(rest)) {
		return name
	}
	return ""
}

// onTableEnd tells whether a point of the screen is on a text that ends a line of the usage table.
// The categories have a line to themselves, so that a name among them is never taken for it. A header
// of one line or of none has no usage table.
func (m model) onTableEnd(x, y int, text string) bool {
	if m.short() || y < 0 || y >= m.headerHeight() {
		return false
	}
	lines := strings.Split(ansi.Strip(m.header()), "\n")
	if names, _, at := m.categoryLine(); y >= len(lines) || names != nil && y == at {
		return false
	}
	line := strings.TrimRight(lines[y], " ")
	from := lipgloss.Width(line) - lipgloss.Width(text)
	return strings.HasSuffix(line, " "+text) && x >= from && x < from+lipgloss.Width(text)
}

// warningBeside finds the provider that warns the most among those that are not up, its color, which is
// green when none does, and how many more of them warn.
func warningBeside(providers []provider, at int, now time.Time) (name string, most hue, rest int) {
	most, rest = green, -1
	for i, p := range providers {
		if i == at {
			continue
		}
		warns := false
		for _, l := range current(p.limits, now) {
			h := verdict(l, readAt(p.limits, now))
			warns = warns || h != green
			if h == red && most != red || h == straw && most == green {
				name, most = p.Name, h
			}
		}
		if warns {
			rest++
		}
	}
	return name, most, max(rest, 0)
}

// moreProviders counts, after the name of a provider that warns, the others that do.
func moreProviders(n int) string { return fmt.Sprintf(" +%d", n) }

// moreLimits counts the limits that the usage table leaves out.
func moreLimits(n int) string { return fmt.Sprintf("+%d more", n) }

// sideWidth is how wide the last column of the usage table is. Among several
// providers it has room for the name of each after warnMark and for moreLimits, whichever is up and
// whatever is left out, so that the name and what is under it start where they do for every other.
// With tightPad it has room for warnMark only before the providers that warn.
// One provider has the column only while limits are left out.
func (m model) sideWidth(providers []provider, more int) int {
	width := 0
	if more > 0 || len(providers) > 1 {
		width = lipgloss.Width(moreLimits(max(more, 1)))
	}
	if len(providers) > 1 {
		for _, p := range providers {
			name := warnMark + p.Name
			if _, h, _ := warningBeside([]provider{p}, -1, m.now()); h == green && m.padding == tightPad {
				name = p.Name
			}
			width = max(width, lipgloss.Width(name))
		}
	}
	return width
}

// usedWord goes after the share of a limit, which could else be read as what is left.
const usedWord = " used"

// thenMark goes between that word and what is to come of the limit, whatever the gap between the
// columns. On lines right under each other it reads as one line.
const thenMark = rule

// leastWords is the fewest columns that the words in the place of a limit are cut to.
const leastWords = len(limitsNotKnown)

// usageLines draws the usage table, with the texts of side down its last column, which takes a
// width, and this gap between the columns, or returns nil when it is wider than the room for it.
func (m model) usageLines(rows []usageRow, side []span, width, gap int, form usageForm, room int) [][]span {
	between := span{strings.Repeat(" ", gap), normal}
	if width > 0 {
		room -= gap + width
	}
	names, shares := 0, 0
	for _, r := range rows {
		names, shares = max(names, lipgloss.Width(r.name)), max(shares, len(r.share))
	}
	pad := func(text string, width int) string {
		return text + strings.Repeat(" ", max(0, width-lipgloss.Width(text)))
	}
	lines := make([][]span, max(len(rows), len(side)))
	widest := 0
	for i := range lines {
		if i >= len(rows) {
			continue
		}
		r := rows[i]
		if r.words != "" {
			least, style := min(leastWords, lipgloss.Width(r.words)), m.muted()
			if r.warns > 0 {
				least, style = lipgloss.Width(r.words), r.style
			}
			if room < least {
				return nil
			}
			lines[i] = append(lines[i], span{ansi.Truncate(r.words, max(least, min(room, m.width/2)), "..."), style})
			widest = max(widest, spanWidth(lines[i]))
			continue
		}
		lines[i] = append(lines[i], span{pad(r.name, names), normal}, between)
		// The bar and the share go by what is used alone, whatever is to come of the limit.
		spent := normal
		switch {
		case r.used >= veryHigh:
			spent = normal.Foreground(m.strong(red))
		case r.used >= high:
			spent = normal.Foreground(m.strong(straw))
		}
		if form <= withBar {
			used := cellsOf(r.used)
			lines[i] = append(lines[i], span{strings.Repeat("\u2501", used), spent},
				span{strings.Repeat("\u2500", meterWidth-used), normal.Foreground(m.ink(rail))}, span{" ", normal})
		}
		lines[i] = append(lines[i], span{fmt.Sprintf("%*s", shares, r.share), spent}, span{usedWord, m.muted()})
		if r.next != "" && (form <= withNext || form == withWarnings && r.warns > 0) {
			style := r.style
			if r.warns == 0 {
				style = m.muted()
			}
			lines[i] = append(lines[i], span{thenMark, m.seamStyle()}, span{r.next, style})
			if form == withBack && r.back != "" {
				lines[i] = append(lines[i], span{r.back, m.muted()})
			}
		}
		widest = max(widest, spanWidth(lines[i]))
	}
	if widest > room {
		return nil
	}
	for i, line := range lines {
		text, style := "", normal
		if i < len(side) {
			text, style = side[i].text, side[i].style
		}
		lines[i] = append(line, span{pad("", widest-spanWidth(line)), normal})
		if width > 0 {
			lines[i] = append(lines[i], between, span{pad(text, width), style})
		}
	}
	return lines
}

// leastUsage is how wide the usage table is in its narrowest form that has what is to come of a limit
// that warns, with the age of old limits, whichever provider is up. It is zero where the header has
// none.
func (m model) leastUsage() int {
	providers, _ := m.cycle()
	if m.width < minMetersWidth || m.short() {
		return 0
	}
	least := 0
	for _, p := range providers {
		rows, more := m.usageRows(p.limits, m.now(), 1)
		width := lipgloss.Width(rows[0].name) + closeGap + len(rows[0].share+usedWord)
		if rows[0].words != "" {
			width = min(leastWords, lipgloss.Width(rows[0].words))
		}
		if rows[0].warns > 0 {
			width = max(width, lipgloss.Width(rows[0].next))
		}
		if age := m.howOld(p.limits, m.now()); age != "" {
			width += lipgloss.Width(age + ageGap)
		}
		if side := m.sideWidth(providers, more); side > 0 {
			width += closeGap + side
		}
		least = max(least, width)
	}
	return least
}

// fullUsage is how wide the usage table is with all that it can say, with the gap before it, and how
// high, whichever provider is up, but for when a limit is back. What is to come of a limit counts as
// the widest that it is but for one that is nearly used up, so that no hour of the day makes it
// another width. It is zero where there are
// no limits.
func (m model) fullUsage() (width, height int) {
	providers, _ := m.cycle()
	for _, p := range providers {
		rows, more := m.usageRows(p.limits, m.now(), maxMeters)
		names, words, next := 0, 0, len("tight until Wed 12 PM")
		for _, r := range rows {
			if r.words != "" {
				words = lipgloss.Width(r.words)
				continue
			}
			names, next = max(names, lipgloss.Width(r.name)), max(next, len(r.next))
		}
		full := usageGap + meterWidth + 1 + len("100%"+usedWord) + lipgloss.Width(thenMark) + next
		if names == 0 {
			full = min(full, words) // which can be cut
		}
		if side := m.sideWidth(providers, more); side > 0 {
			full += usageGap + side
		}
		width = max(width, usageGap+names+full)
		height = max(height, len(rows))
	}
	return width, height
}

// howOld is the age that limits show, or "" for those that are new enough to go without one or
// that have nothing left to show.
func (m model) howOld(limits usage.Limits, now time.Time) string {
	old := now.Sub(limits.At)
	if limits.At.IsZero() || old < oldLimits || len(current(limits, now)) == 0 && limits.Balance == "" {
		return ""
	}
	return age(old) + " ago"
}

const limitsNotKnown = "limits not known"

// unknownWords says that limits are not known, and why when the provider gave a reason.
func unknownWords(limits usage.Limits) string {
	if limits.Unknown == "" {
		return limitsNotKnown
	}
	return limitsNotKnown + ": " + limits.Unknown
}

// cellsOf is how much of a bar a percentage fills. Anything above zero shows.
func cellsOf(percent int) int {
	return min(meterWidth, max((percent*meterWidth+50)/100, min(percent, 1)))
}

// readAt is the moment that the figures of limits are of: when the provider gave them, or now
// where that is not known. A forecast is made as of then, so that old figures do not come to look
// better by their age alone.
func readAt(limits usage.Limits, now time.Time) time.Time {
	if limits.At.IsZero() || limits.At.After(now) {
		return now
	}
	return limits.At
}

// forecast is the percentage that will be used when a limit resets, if use goes on as it had
// until it was read. It is zero when that is not known, or too short after its start to tell.
func forecast(l usage.Limit, read time.Time) int {
	passed := l.Window - l.Resets.Sub(read)
	if l.Window <= 0 || l.Resets.IsZero() || passed < l.Window/10 {
		return 0
	}
	return int(float64(l.Used) * float64(l.Window) / float64(passed))
}

// verdict is the color of a limit: green while it will last, straw when that will be close,
// and red when it will run out before it resets, or nearly has.
func verdict(l usage.Limit, read time.Time) hue {
	later := forecast(l, read)
	switch {
	case l.Used >= veryHigh, later >= 100:
		return red
	case later >= closeCall:
		return straw
	}
	return green
}

// runsOut and outSince start what outlook says of a limit that will not last: before the time that
// the forecast gives, and from then on, when no newer figures say whether it did run out.
const (
	runsOut  = "runs out "
	outSince = "may be out since "
)

// outlook says in the usage table what is to come of a limit, in words that are others for each
// color, but for one that is used up. It is empty for one that does not say when it resets.
func outlook(l usage.Limit, read, now time.Time) string {
	if l.Resets.IsZero() {
		return ""
	}
	resets := clock(l.Resets, now)
	switch later := forecast(l, read); {
	case l.Used >= 100: // nothing is left to run out
	case later >= 100:
		began := l.Resets.Add(-l.Window)
		out := began.Add(time.Duration(float64(read.Sub(began)) * 100 / float64(l.Used)))
		if !out.After(now) {
			return outSince + clock(out, now)
		}
		return runsOut + clock(out, now)
	case l.Used >= veryHigh:
		return fmt.Sprintf("%d%% left until %s", 100-l.Used, resets)
	case later >= closeCall:
		return "tight until " + resets
	}
	return "resets " + resets
}

// zoneFile has the time zone of the computer.
var zoneFile = "/etc/localtime"

// zoneNow returns the time zone that the computer is in. time.Local is the one that it was in when the
// board started. TZ goes before the file, as it does for time.Local.
func zoneNow() *time.Location {
	if _, isSet := os.LookupEnv("TZ"); isSet {
		return time.Local
	}
	data, err := os.ReadFile(zoneFile)
	if err != nil {
		return time.Local
	}
	zone, err := time.LoadLocationFromTZData("Local", data)
	if err != nil {
		return time.Local
	}
	return zone
}

// now is the time that the board is drawn for, in the zone that the last look found the computer in.
func (m model) now() time.Time {
	at := m.clock
	if at.IsZero() {
		at = time.Now()
	}
	return at.In(cmp.Or(m.zone, time.Local))
}

// clock is a time from now on. Beyond today it is a whole hour, with its weekday, and it
// is a date beyond a week. It is in the time zone of now.
func clock(t, now time.Time) string {
	t = t.In(now.Location())
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("3:04 PM")
	}
	if t.Sub(now) > 7*24*time.Hour {
		return t.Format("Jan 2")
	}
	return t.Format("Mon 3 PM")
}

// tab draws a name of the header with the room for its pill on each side. One that is lit is on
// deep, and in a short header on a board that is Rounded it has half circles in the place of the
// spaces. The header is spaced.
func (m model) tab(lit bool, name ...span) []span {
	pad := strings.Repeat(" ", m.padding)
	left, right := span{pad, normal}, span{pad, normal}
	if lit {
		ground := m.deepGround()
		for i, s := range name {
			if _, plain := s.style.GetForeground().(lipgloss.NoColor); plain {
				s.style = s.style.Foreground(m.ink(paper))
			}
			name[i].style = s.style.Background(ground)
		}
		left.style, right.style = normal.Background(ground), normal.Background(ground)
		if edge := normal.Foreground(ground); m.opts.Rounded && m.short() {
			left, right = span{"\ue0b6", edge}, span{"\ue0b4", edge}
		}
	}
	return append(append([]span{left}, name...), right)
}

// pillEdges returns what goes above and below a line of names: half a line of the ground of each
// that is lit, with its corners cut off. They end with the last pill.
func pillEdges(line []span) (above, below []span) {
	gap := 0
	for i := 0; i < len(line); {
		if !hasBackground(line[i].style) {
			gap += lipgloss.Width(line[i].text)
			i++
			continue
		}
		before := span{strings.Repeat(" ", gap), normal}
		above, below, gap = append(above, before), append(below, before), 0
		ink, width := normal.Foreground(line[i].style.GetBackground()), 0
		for ; i < len(line) && hasBackground(line[i].style); i++ {
			width += lipgloss.Width(line[i].text)
		}
		above = append(above, span{"\u2597" + strings.Repeat("\u2584", width-2) + "\u2596", ink})
		below = append(below, span{"\u259d" + strings.Repeat("\u2580", width-2) + "\u2598", ink})
	}
	return above, below
}

// chipSpans draws a chip. Its mark has the color of its state, also on one that is lit. One that has
// nothing is muted.
func (m model) chipSpans(c chip) []span {
	style := normal
	if c.count == 0 {
		style = m.muted()
	}
	mark := style
	if c.count > 0 {
		mark = normal.Foreground(m.strong(groups[c.group].hue))
	}
	return m.tab(c.lit, span{c.mark, mark}, span{strings.TrimSpace(c.text)[len(c.mark):], style})
}
