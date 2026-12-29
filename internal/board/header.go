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
	minMetersWidth = 90 // of a terminal that has room for the limits of the plan
	maxMeters      = 4  // the most lines of the usage table; the last one is the empty line under the header
	meterWidth     = 8

	viewRow     = 0 // the line of the names of the views
	categoryRow = 2 // that of the categories, in a header that listsCategories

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
	lines := 1
	if m.view == sessionsView {
		lines = 2 // the counts are under the views
	} else if m.listsCategories() {
		lines = categoryRow + 1
	}
	return max(lines, m.usageHeight()) + 1
}

// listsCategories tells whether the header has a line of the categories, which it has over the
// projects of a workspace with two or more.
func (m model) listsCategories() bool { return m.view == projectsView && len(m.categories) > 1 }

// short tells whether the header is the line of the filters alone, which a low terminal has
// room for. The filters are then within reach without a keyboard.
func (m model) short() bool { return m.height < minHeight && m.height >= minChipsHeight }

// header sums up the board: its views, what is used of the plan, and over the sessions how many
// are open, or over the projects their categories and filters.
func (m model) header() string {
	if m.short() {
		if m.view == sessionsView {
			return row(m.width, nil, m.counts(), nil)
		}
		filters := m.filterSpans(m.headRow().chips)
		if names, _, _ := m.categoryLine(); names != nil {
			return row(m.width, nil, filters, entrySpans(names))
		}
		return row(m.width, nil, filters, []span{{ansi.Truncate(m.in(m.category), m.width-spanWidth(filters), "..."), bold}})
	}
	lines, last := make([][]span, m.headerHeight()), 0 // the left side of each
	var table [][]span
	if m.view == projectsView {
		top := m.headRow()
		for _, v := range top.names {
			lines[viewRow] = append(lines[viewRow], m.tab(v.view == m.view, span{strings.TrimSpace(v.text), normal})...)
		}
		if lines[viewRow] = append(lines[viewRow], top.in...); len(lines[viewRow]) > 0 {
			lines[viewRow] = append(lines[viewRow], span{divider, m.muted()})
		}
		lines[viewRow] = append(lines[viewRow], m.filterSpans(top.chips)...)
		if names, _, at := m.categoryLine(); names != nil {
			lines[at], last = entrySpans(names), at
		}
		table = m.usageTable(func(height int) int {
			if height > last {
				return m.width - usageGap - max(spanWidth(lines[viewRow]), spanWidth(lines[last]))
			}
			return m.width - usageGap - spanWidth(lines[viewRow])
		})
	} else {
		lines[viewRow] = m.title()
		table = m.usageTable(func(int) int { return m.width - usageGap - spanWidth(lines[viewRow]) })
	}
	ends := make([][]span, len(lines))
	copy(ends, table)
	limits := m.provider().limits
	aged := false
	if age := m.howOld(limits, time.Now()); age != "" && table != nil {
		aged = true
		ends[1] = append([]span{{age, m.muted()}, {"   ", normal}}, ends[1]...)
		if len(table) < 2 {
			ends[1] = ends[1][:1]
		}
	}
	if m.view == sessionsView {
		lines[1] = m.wholeCounts(m.width - spanWidth(ends[1]) - min(usageGap, spanWidth(ends[1])))
	}
	// The reason comes last, into room that the rest of its line leaves, so it moves nothing.
	if reason := limits.Unknown + ", "; aged && limits.Unknown != "" &&
		spanWidth(lines[1])+usageGap+lipgloss.Width(reason)+spanWidth(ends[1]) <= m.width {
		ends[1][0].text = reason + ends[1][0].text
	}
	drawn := make([]string, len(lines))
	for i := range lines {
		// The last line is empty, but for a table that is as high as the header.
		if i < len(lines)-1 || ends[i] != nil {
			drawn[i] = row(m.width, nil, lines[i], ends[i])
		}
	}
	return strings.Join(drawn, "\n")
}

// headRow is the row that the header over the projects has for the views and the filters. A short
// header has the filters of it alone.
type headRow struct {
	names []viewName
	in    []span // the category that is up, where no line of the categories tells it
	chips []chip
}

// divider stands between the views and the filters.
const divider = " " + rule + " "

// headRow lays out the row. What has no room goes in this order: the names of the filters, the
// category, the names of the views, and then open and everything, unless that is the one that is
// on. The marks and the counts of the others stay. The first two also go where the usage table
// would not fit in its narrowest form. No provider moves any of it when it takes its turn.
func (m model) headRow() headRow {
	need := 0
	if width := m.leastUsage(); width > 0 {
		need = usageGap + width
	}
	row := headRow{names: m.viewNames()}
	switch {
	case m.short():
		row.names = nil
		if need = lipgloss.Width(m.in(m.category)); m.listsCategories() {
			need = spanWidth(entrySpans(m.categoryEntries(math.MaxInt)))
		}
	case row.names == nil:
		row.names = []viewName{{view: projectsView, text: fmt.Sprintf(" PROJECTS %d ", m.count(everything))}}
	}
	if !m.short() && !m.listsCategories() && len(m.categories) > 0 {
		row.in = []span{{strings.TrimPrefix(m.in(m.category), " ") + " ", normal}}
	}
	end := func(names bool) int {
		x := spanWidth(row.in)
		if len(row.names) > 0 {
			last := row.names[len(row.names)-1]
			x += last.x + lipgloss.Width(last.text) + lipgloss.Width(divider)
		}
		row.chips = m.chips(x, names)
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
		if at > m.width && f != m.filter {
			row.chips = slices.DeleteFunc(row.chips, func(c chip) bool { return c.filter == f })
			at = 0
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

// wholeCounts is as many of the counts as there is room for beside the limits, none of them
// cut. The last ones go first, for what needs the user comes before them.
func (m model) wholeCounts(room int) []span {
	counts := m.counts()
	for len(counts) > 0 && spanWidth(counts) > room {
		counts = counts[:max(0, len(counts)-2)] // a mark, and what it counts
	}
	return counts
}

// title names the views on the first line of the header over the sessions, the one that is up
// in bold, over a line. The projects come last, and with them the category that is up.
func (m model) title() []span {
	var spans []span
	for i, v := range m.viewNames() {
		if i > 0 {
			spans = append(spans, span{viewGap, normal})
		}
		style := dim
		if v.view == m.view {
			style = bold.Underline(true)
		}
		name, count, _ := strings.Cut(v.text, " ")
		spans = append(spans, span{name, style}, span{" " + count, dim})
	}
	return append(spans, m.named(dim)...)
}

// usageRow is a line of the usage table: a limit, or the words that a provider has in its place.
type usageRow struct {
	name, share, next string
	used              int
	warns             bool // whether it is close or will run out
	style             lipgloss.Style
	words             string
}

// usageRows is what the table tells of a provider, in this many lines at most: its limits, but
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
// the provider with the most needs, so that usageKey moves nothing, and at least two, for the age.
func (m model) usageHeight() int {
	providers, _ := m.cycle()
	if m.width < minMetersWidth || len(providers) == 0 {
		return 0
	}
	most := 2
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

// usageTable is what the header has at its right, from its first line on: the limits of the
// provider that is up. Its lines are of one width. With more than one provider it has the name,
// and the place among them under it. Under those is how many limits the table leaves out, if any.
// The caller tells how much room there is for a table of so many lines. What does not fit goes in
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
		if lines := m.usageLines(rows, side, form, room(max(len(rows), len(side)))); lines != nil {
			return lines
		}
	}
	rows, more = m.usageRows(providers[at].limits, now, 1)
	side = []string{name}
	if more > 0 {
		side = append(side, moreLimits(more))
	}
	for form := withBar; form <= withShare; form++ {
		if lines := m.usageLines(rows, side, form, room(len(side))); lines != nil {
			return lines
		}
	}
	return nil
}

// moreLimits counts the limits that the usage table leaves out.
func moreLimits(n int) string { return fmt.Sprintf("+%d more", n) }

// sideWidth is how wide the usage table has the texts at its left, with the gap after them. That
// of moreLimits is one space, so that it seldom makes the table wider than a name does.
func sideWidth(side []string) int {
	width := 0
	for _, text := range side {
		switch {
		case strings.HasPrefix(text, "+"):
			width = max(width, lipgloss.Width(text)+1)
		case text != "":
			width = max(width, lipgloss.Width(text)+usageGap)
		}
	}
	return width
}

// leastWords is the fewest columns that the words in the place of a limit are cut to.
const leastWords = len(limitsNotKnown)

// usageLines draws the usage table, with the texts of side down its left, or returns nil when it
// is wider than the room for it.
func (m model) usageLines(rows []usageRow, side []string, form usageForm, room int) [][]span {
	left := sideWidth(side)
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
		text, style := "", m.muted()
		if i < len(side) {
			text = side[i]
		}
		if i == 0 {
			style = normal
		}
		lines[i] = []span{{pad(text, left), style}}
		if i >= len(rows) {
			continue
		}
		r := rows[i]
		if r.words != "" {
			if room-left < min(leastWords, lipgloss.Width(r.words)) {
				return nil
			}
			lines[i] = append(lines[i], span{ansi.Truncate(r.words, min(room-left, m.width/2), "..."), m.muted()})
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
		lines[i] = append(line, span{pad("", widest-spanWidth(line)), normal})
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
		var side []string
		if len(providers) > 1 {
			side = append(side, p.Name)
		}
		if more > 0 {
			side = append(side, moreLimits(more))
		}
		least = max(least, width+sideWidth(side))
	}
	return least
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
// tell when it resets.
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

// tab draws a name of the header with a space on each side. One that is lit is on deep, and on a
// board that is Rounded it has half circles in the place of the spaces.
func (m model) tab(lit bool, name ...span) []span {
	left, right := span{" ", normal}, span{" ", normal}
	if lit {
		ground := m.deepGround()
		for i, s := range name {
			if _, plain := s.style.GetForeground().(lipgloss.NoColor); plain {
				s.style = s.style.Foreground(m.ink(paper))
			}
			name[i].style = s.style.Background(ground)
		}
		left.style, right.style = normal.Background(ground), normal.Background(ground)
		if edge := normal.Foreground(ground); m.opts.Rounded {
			left, right = span{"\ue0b6", edge}, span{"\ue0b4", edge}
		}
	}
	return append(append([]span{left}, name...), right)
}

// filterSpans draws chips. Their marks have the colors of the states, also on the one that is
// lit. One that lets nothing through is muted.
func (m model) filterSpans(chips []chip) []span {
	var spans []span
	for _, c := range chips {
		name, rest := []span(nil), c.text
		style := normal
		if m.count(c.filter) == 0 {
			style = m.muted()
		}
		if sign := c.filter.mark(); sign != "" {
			ink := groups[filterGroups[c.filter]].hue
			if c.filter == idle {
				ink = slate
			}
			mark := style
			if m.count(c.filter) > 0 {
				mark = normal.Foreground(m.strong(ink))
			}
			name, rest = append(name, span{sign, mark}), rest[len(sign):]
		}
		spans = append(spans, m.tab(c.filter == m.filter, append(name, span{rest, style})...)...)
	}
	return spans
}
