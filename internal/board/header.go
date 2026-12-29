package board

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/usage"
)

const (
	minHeight      = 24 // of a terminal that has room for the header
	minChipsHeight = 10 // of one that has room for the filters alone, on one line
	minMetersWidth = 90 // of a board that has room for the limits of the plan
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
		chips := all.headRow().chips
		need = max(need, chips[len(chips)-1].end()+usage)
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

// short tells whether the header is the line of the filters alone, which a low terminal has
// room for. The filters are then within reach without a keyboard.
func (m model) short() bool { return m.height < minHeight && m.height >= minChipsHeight }

// header sums up the board: its views, what is used of the plan, and over the sessions their
// groups, or over the projects their categories and filters.
func (m model) header() string {
	m = m.spaced()
	if m.short() {
		filters := m.filterSpans(m.headRow().chips)
		if m.view == sessionsView {
			return row(m.width, nil, filters, nil)
		}
		if names, _, _ := m.categoryLine(); names != nil {
			return row(m.width, nil, filters, entrySpans(names))
		}
		return row(m.width, nil, filters, []span{{ansi.Truncate(m.in(m.category), m.width-spanWidth(filters), "..."), bold}})
	}
	lines := make([][]span, m.headerHeight()) // the left side of each
	lead := span{strings.Repeat(" ", m.lead()), normal}
	lines[viewRow] = []span{lead}
	top := m.headRow()
	for _, v := range top.names {
		lines[viewRow] = append(lines[viewRow], m.tab(v.view == m.view, span{strings.TrimSpace(v.text), normal})...)
	}
	if lines[viewRow] = append(lines[viewRow], top.in...); len(lines[viewRow]) > 1 {
		lines[viewRow] = append(lines[viewRow], span{m.pad(rule), m.lineStyle()})
	}
	lines[viewRow] = append(lines[viewRow], m.filterSpans(top.chips)...)
	if names, _, at := m.categoryLine(); names != nil {
		lines[at] = append([]span{lead}, entrySpans(names)...)
		lines[at-1], lines[at+1] = pillEdges(lines[at])
	}
	lines[viewRow-1], lines[viewRow+1] = pillEdges(lines[viewRow])
	beside := func(height int) int {
		left := spanWidth(lines[viewRow])
		if height >= categoryRow && m.listsCategories() {
			left = max(left, spanWidth(lines[categoryRow]))
		}
		return m.width - usageGap - left
	}
	table := m.usageTable(beside)
	// The table starts beside the names where an empty line is left under it, and else over them.
	start, under := 0, len(lines)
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
	if age := m.howOld(limits, time.Now()); age != "" && table != nil {
		const gap = "   "
		room := func(text string) int {
			return m.width - usageGap - spanWidth(lines[start]) - lipgloss.Width(text+gap)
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
			table[0] = append([]span{{age, m.muted()}, {gap, normal}}, table[0]...)
		}
	}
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

// headRow is the row that the header has for the views and the chips. A short header has the chips
// of it alone.
type headRow struct {
	names []viewName
	in    []span // the category that is up, where no line of the categories names it
	chips []chip
}

// headRow lays out the row. What has no room goes in this order: the names of the chips, the
// category, the names of the views, and then open and everything, unless that is the one that is
// on. The marks and the counts of the others stay. The first two also go where the usage table
// would not fit in its narrowest form. No provider moves any of it when it takes its turn.
func (m model) headRow() headRow {
	m = m.spaced()
	need := 0
	if width := m.leastUsage(); width > 0 {
		need = usageGap + width
	}
	row := headRow{names: m.viewNames()}
	switch {
	case m.short():
		row.names, need = nil, 0
		if m.listsCategories() {
			need = spanWidth(entrySpans(m.categoryEntries(math.MaxInt)))
		} else if m.view == projectsView {
			need = lipgloss.Width(m.in(m.category))
		}
	case row.names == nil:
		row.names = []viewName{{view: projectsView, text: m.pad(fmt.Sprintf("PROJECTS %d", m.count(everything))), x: m.lead()}}
	}
	if m.view == projectsView && !m.short() && !m.listsCategories() && len(m.categories) > 0 {
		row.in = []span{{m.pad(strings.TrimSpace(m.in(m.category))), normal}}
	}
	chips := m.chips()
	end := func(names bool) int {
		x := m.lead() + spanWidth(row.in)
		if len(row.names) > 0 {
			last := row.names[len(row.names)-1]
			x += last.x - m.lead() + lipgloss.Width(last.text) + lipgloss.Width(m.pad(rule))
		}
		row.chips = m.layChips(chips, x, names)
		return row.chips[len(row.chips)-1].end()
	}
	at := end(true)
	if at+need > m.width {
		at = end(false)
	}
	if at+need > m.width {
		row.in = nil
		at = end(false)
	}
	if at > m.width {
		row.names = nil
		at = end(false)
	}
	for _, f := range []filter{open, everything} {
		if at > m.width && m.view == projectsView && f != m.filter {
			row.chips = slices.DeleteFunc(row.chips, func(c chip) bool { return c.filter == f })
			at = m.lead()
			for i := range row.chips {
				row.chips[i].x = at
				at = row.chips[i].end()
			}
		}
	}
	return row
}

// limitName is a limit in the usage table: the window alone for the one of all models, and else
// what counts toward it, with its window unless that is the week.
func limitName(l usage.Limit) string {
	window := windowName(l.Window)
	switch {
	case l.Name == "", l.Name == allModels:
		return cmp.Or(window, l.Name)
	case window == "", window == weekly, l.Name == window:
		return l.Name
	}
	return l.Name + " " + window
}

// allModels is what the readers call a limit that every model counts toward.
const allModels = "All models"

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
	used              int
	warns             bool // whether it is close or will run out
	style             lipgloss.Style
	words             string
}

// usageRows is what the table shows for a provider, in this many lines at most: its limits, but
// for those that have been reset since they were read, and then its balance. Where there are
// more, those that warn come first, and the last ones are left out and counted.
func (m model) usageRows(limits usage.Limits, now time.Time, most int) (rows []usageRow, more int) {
	for _, l := range current(limits, now) {
		r := usageRow{name: limitName(l), share: fmt.Sprintf("%d%%", l.Used), next: outlook(l, now), used: l.Used, style: normal}
		if h := verdict(l, now); h != green {
			r.warns, r.style = true, normal.Foreground(m.strong(h))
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
		slices.SortStableFunc(rows, func(a, b usageRow) int {
			switch {
			case a.warns == b.warns:
				return 0
			case a.warns:
				return -1
			}
			return 1
		})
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
		rows, _ := m.usageRows(p.limits, time.Now(), maxMeters-1)
		most = max(most, len(rows))
	}
	return most
}

// usageForm is how much of its columns the usage table has.
type usageForm int

const (
	withBar  usageForm = iota
	withNext           // and no bar
	withWarnings
	withShare
)

// usageTable is what the header has at its right, on lines of its own: the limits of the
// provider that is up. Its lines are of one width. With more than one provider its last column has
// the name, and the place among them under it. Under those is how many limits the table leaves out,
// if any.
// The caller says how much room there is for a table of so many lines. What does not fit goes in
// this order: the bars, what is to come of the limits that do not warn, and all the limits but
// one, which then has what it has room for. The table is nil where not even that fits.
func (m model) usageTable(room func(height int) int) [][]span {
	providers, at := m.cycle()
	if m.width < minMetersWidth || len(providers) == 0 {
		return nil
	}
	now := time.Now()
	rows, more := m.usageRows(providers[at].limits, now, maxMeters)
	name, place := "", ""
	var side []string
	if len(providers) > 1 {
		name, place = providers[at].Name, fmt.Sprintf("%d/%d", at+1, len(providers))
		side = []string{name, place}
	}
	if more > 0 {
		side = []string{name, place, moreLimits(more)}
	}
	for form := withBar; form < withShare; form++ {
		if lines := m.usageLines(rows, side, sideWidth(providers, more), form, room(max(len(rows), len(side)))); lines != nil {
			return lines
		}
	}
	rows, more = m.usageRows(providers[at].limits, now, 1)
	side = []string{name}
	if more > 0 {
		side = append(side, moreLimits(more))
	}
	for form := withBar; form <= withShare; form++ {
		if lines := m.usageLines(rows, side, sideWidth(providers, more), form, room(len(side))); lines != nil {
			return lines
		}
	}
	return nil
}

// moreLimits counts the limits that the usage table leaves out.
func moreLimits(n int) string { return fmt.Sprintf("+%d more", n) }

// sideWidth is how wide the last column of the usage table is, with the gap before it. Among several
// providers it has room for the name of each and for moreLimits, whichever is up and whatever is left
// out, so that the name and the place start where they do for every other. One provider has the
// column only while limits are left out.
func sideWidth(providers []provider, more int) int {
	width := 0
	if more > 0 || len(providers) > 1 {
		width = lipgloss.Width(moreLimits(max(more, 1)))
	}
	if len(providers) > 1 {
		for _, p := range providers {
			width = max(width, lipgloss.Width(p.Name))
		}
	}
	if width == 0 {
		return 0
	}
	return usageGap + width
}

// leastWords is the fewest columns that the words in the place of a limit are cut to.
const leastWords = len(limitsNotKnown)

// usageLines draws the usage table, with the texts of side down its last column, which takes a
// width, or returns nil when it is wider than the room for it.
func (m model) usageLines(rows []usageRow, side []string, width int, form usageForm, room int) [][]span {
	room -= width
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
			if room < min(leastWords, lipgloss.Width(r.words)) {
				return nil
			}
			lines[i] = append(lines[i], span{ansi.Truncate(r.words, min(room, m.width/2), "..."), m.muted()})
			widest = max(widest, spanWidth(lines[i]))
			continue
		}
		lines[i] = append(lines[i], span{pad(r.name, names) + "  ", normal})
		if form == withBar {
			used := cellsOf(r.used)
			lines[i] = append(lines[i], span{strings.Repeat("\u2501", used), r.style},
				span{strings.Repeat("\u2500", meterWidth-used), normal.Foreground(m.ink(rail))}, span{" ", normal})
		}
		lines[i] = append(lines[i], span{pad(r.share, shares), r.style})
		if r.next != "" && (form <= withNext || form == withWarnings && r.warns) {
			style := r.style
			if !r.warns {
				style = m.muted()
			}
			lines[i] = append(lines[i], span{"  ", normal}, span{r.next, style})
		}
		widest = max(widest, spanWidth(lines[i]))
	}
	if widest > room {
		return nil
	}
	for i, line := range lines {
		text, style := "", m.muted()
		if i < len(side) {
			text = side[i]
		}
		if i == 0 {
			style = normal
		}
		gap := widest - spanWidth(line) + min(usageGap, width)
		lines[i] = append(line, span{pad("", gap), normal}, span{pad(text, width-usageGap), style})
	}
	return lines
}

// leastUsage is how wide the usage table is in its narrowest form, whichever provider is up. It is
// zero where the header has none.
func (m model) leastUsage() int {
	providers, _ := m.cycle()
	if m.width < minMetersWidth || m.short() {
		return 0
	}
	least := 0
	for _, p := range providers {
		rows, more := m.usageRows(p.limits, time.Now(), 1)
		width := lipgloss.Width(rows[0].name) + usageGap + len(rows[0].share)
		if rows[0].words != "" {
			width = min(leastWords, lipgloss.Width(rows[0].words))
		}
		least = max(least, width+sideWidth(providers, more))
	}
	return least
}

// fullUsage is how wide the usage table is with all that it can say, with the gap before it, and how
// high, whichever provider is up. What is to come of a limit counts as the widest that it is but for
// one that is used up, so that no hour of the day makes it another width. It is zero where there are
// no limits.
func (m model) fullUsage() (width, height int) {
	providers, _ := m.cycle()
	for _, p := range providers {
		rows, more := m.usageRows(p.limits, time.Now(), maxMeters)
		names, words, next := 0, 0, len("runs out Wed 12 PM")
		for _, r := range rows {
			if r.words != "" {
				words = lipgloss.Width(r.words)
				continue
			}
			names, next = max(names, lipgloss.Width(r.name)), max(next, len(r.next))
		}
		full := usageGap + meterWidth + 1 + len("100%") + usageGap + next
		if names == 0 {
			full = min(full, words) // which can be cut
		}
		width = max(width, usageGap+names+full+sideWidth(providers, more))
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

// forecast is the percentage that will be used when a limit resets, if use goes on as it has
// since the window began. It is zero when that is not known, or too short ago to tell.
func forecast(l usage.Limit, now time.Time) int {
	passed := l.Window - l.Resets.Sub(now)
	if l.Window <= 0 || l.Resets.IsZero() || passed < l.Window/10 {
		return 0
	}
	return int(float64(l.Used) * float64(l.Window) / float64(passed))
}

// verdict is the color of a limit: green while it will last, yellow when that will be close,
// and red when it will run out before it resets, or nearly has.
func verdict(l usage.Limit, now time.Time) hue {
	later := forecast(l, now)
	switch {
	case l.Used >= veryHigh, later >= 100:
		return red
	case later >= closeCall:
		return yellow
	}
	return green
}

// outlook says in the usage table what is to come of a limit. It is empty for one that does not
// say when it resets.
func outlook(l usage.Limit, now time.Time) string {
	if l.Resets.IsZero() {
		return ""
	}
	resets := clock(l.Resets, now)
	switch later := forecast(l, now); {
	case l.Used >= 100:
		return "used up, resets " + resets
	case later >= 100:
		began := l.Resets.Add(-l.Window)
		return "runs out " + clock(began.Add(time.Duration(float64(now.Sub(began))*100/float64(l.Used))), now)
	case later > 0:
		return fmt.Sprintf("~%d%% by %s", later, resets)
	}
	return "resets " + resets
}

// clock is a time from now on. Beyond today it is a whole hour, with its weekday, and it
// is a date beyond a week.
func clock(t, now time.Time) string {
	t, now = t.Local(), now.Local()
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

// filterSpans draws chips. Their marks have the colors of the states, also on the one that is
// lit. One that has nothing is muted.
func (m model) filterSpans(chips []chip) []span {
	var spans []span
	for _, c := range chips {
		name, rest := []span(nil), strings.TrimSpace(c.text)
		style := normal
		if c.count == 0 {
			style = m.muted()
		}
		if c.mark != "" {
			mark := style
			if c.count > 0 {
				mark = normal.Foreground(m.strong(groups[c.group].hue))
			}
			name, rest = append(name, span{c.mark, mark}), rest[len(c.mark):]
		}
		spans = append(spans, m.tab(c.lit, append(name, span{rest, style})...)...)
	}
	return spans
}
