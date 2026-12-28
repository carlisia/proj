package board

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/usage"
)

const (
	summaryLines   = 5   // above the bar of the shares
	roomyLines     = 6   // the same, when there is room to spread them out
	barLines       = 2   // the bar, and a line under it
	minHeight      = 24  // of a terminal that has room for the header
	minChipsHeight = 10  // of one that has room for the filters alone, on one line
	minRoomyHeight = 36  // of one that has room to spread it out
	minMetersWidth = 90  // of a terminal that has room for the limits of the plan
	minWordsWidth  = 130 // of one that has room to say how long they last
	maxMeters      = 4   // with their title
	meterWidth     = 20

	// titleEnd is what the title of the limits of one window ends its first part with.
	titleEnd = " limit"

	// metersMargin is between the limits and what is on each side of them.
	metersMargin = "  "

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
	if m.view == sessionsView {
		return m.listHeader()
	}
	return m.summaryHeight() + m.gapLines() + barLines
}

// summaryHeight is how many lines the header has above the bar of the shares, less those of
// gapLines. The limits of the plan are placed by it, and so stay put between the views. The
// list of sessions has no filters and no bar, so its header has only those that listHeader
// counts in, from the first to the last that says something.
func (m model) summaryHeight() int {
	if m.roomy() {
		return roomyLines
	}
	return summaryLines
}

// listHeader is how many lines the header has over the list of sessions: as far as the last
// one that says something, be it the counts or a limit of any provider, and an empty one. Then
// the list starts, and the detail beside it.
func (m model) listHeader() int {
	return max(m.viewRow()+1, len(m.meters())-1) + 2
}

// listsCategories tells whether the header has a line of the categories, which it has over the
// projects of a workspace with two or more.
func (m model) listsCategories() bool { return m.view == projectsView && len(m.categories) > 1 }

// gapLines is how many lines the header is taller by for the line of the categories. That line
// has an empty one above it and one below. The lowest terminal with a full header goes without
// the one above, so the cards never have fewer lines than a header without categories leaves
// them there.
func (m model) gapLines() int {
	if m.listsCategories() && m.height > minHeight {
		return 1
	}
	return 0
}

// viewRow is the line of the names of the views. A roomy header has an empty line above it.
func (m model) viewRow() int {
	if m.roomy() {
		return 1
	}
	return 0
}

// short tells whether the header is the line of the filters alone, which a low terminal has
// room for. The filters are then within reach without a keyboard.
func (m model) short() bool { return m.height < minHeight && m.height >= minChipsHeight }

// roomy tells whether the header is spread out, for the limits of the plan to be easy to read.
func (m model) roomy() bool {
	return len(m.providers) > 0 && m.height >= minRoomyHeight && m.width >= minMetersWidth
}

// categoryRow is the line of the categories, in a header that listsCategories.
func (m model) categoryRow() int { return m.viewRow() + 2 + m.gapLines() }

// chipRow is the line of the filters.
func (m model) chipRow() int {
	switch {
	case m.short():
		return 0
	case m.listsCategories():
		return m.categoryRow() + 2
	}
	return m.viewRow() + 3
}

// chipRoom is how much of that line the filters can have: what a limit on it leaves, or the name
// of the category in a short header.
func (m model) chipRoom() int {
	if m.short() {
		return m.width - lipgloss.Width(m.in(m.category))
	}
	if meters := m.meters(); m.chipRow() < len(meters) && meters[m.chipRow()] != nil {
		return m.width - spanWidth(meters[m.chipRow()]) - 2*len(metersMargin)
	}
	return m.width
}

// header sums up the board: its views, how many sessions are open, what is used of the plan, and
// the projects' filters and shares.
func (m model) header() string {
	if m.short() {
		if m.view == sessionsView {
			return row(m.width, nil, m.counts(), nil)
		}
		filters := m.filters()
		if names, _, _ := m.categoryLine(); names != nil {
			return row(m.width, nil, filters, entrySpans(names))
		}
		return row(m.width, nil, filters, []span{{ansi.Truncate(m.in(m.category), m.width-spanWidth(filters), "..."), bold}})
	}
	// A roomy header has an empty line on top, and its filters are next to the last limit, or
	// else its categories are.
	count, name := m.summaryHeight(), m.viewRow()
	starts, ends := make([][]span, count+m.gapLines()), make([][]span, count+m.gapLines())
	for i, meter := range m.meters() {
		if meter != nil {
			ends[i] = append(slices.Insert(meter, 0, span{metersMargin, normal}), span{metersMargin, normal})
		}
	}
	starts[name], starts[name+1] = m.title(), m.counts()
	if ends[name+1] != nil {
		starts[name+1] = m.wholeCounts(m.width - spanWidth(ends[name+1]))
	}
	if m.view == projectsView {
		starts[m.chipRow()] = m.filters()
	}
	if names, _, at := m.categoryLine(); names != nil {
		starts[at] = entrySpans(names)
	}
	// The reason comes last, into room that the rest of its line leaves, so it moves nothing.
	at := slices.IndexFunc(ends, func(end []span) bool { return end != nil }) // the line of the age
	if up := m.provider().limits; at >= 0 && up.Unknown != "" && m.howOld(up, time.Now()) != "" {
		reason := up.Unknown + ", "
		if spanWidth(starts[at])+spanWidth(ends[at])+lipgloss.Width(reason) <= m.width {
			ends[at][1].text = reason + ends[at][1].text // the margin is before the age
		}
	}
	var lines []string
	for i := range starts {
		lines = append(lines, row(m.width, nil, starts[i], ends[i]))
	}
	if m.view == sessionsView {
		return strings.Join(append(lines[:m.listHeader()-1], ""), "\n")
	}
	return strings.Join(append(lines, m.shares(), ""), "\n")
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

// title names the views on the first line of the header, the one that is up in bold,
// over a line. A board that does not look at sessions has the projects alone.
func (m model) title() []span {
	// The projects come last, and with them the category that is up, unless the line of the
	// categories tells it.
	var category []span
	switch {
	case m.listsCategories():
	case m.view == projectsView:
		category = m.named(bold)
	default:
		category = m.named(dim)
	}
	views := m.viewNames()
	if len(views) == 0 {
		return append([]span{{"PROJECTS", dim}}, category...)
	}
	var spans []span
	for i, v := range views {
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
	return append(spans, category...)
}

// limitLines shows what is used of a provider, a line for each limit, up to maxMeters
// lines. Those longer than a day come under a title, which says when they reset,
// and has a nil line after it when the header is roomy.
// One that has been reset since it was read is left out.
// A balance comes last, as its words.
func (m model) limitLines(limits usage.Limits, now time.Time) [][]span {
	var each []usage.Limit
	for _, l := range limits.Each {
		if l.Resets.IsZero() || l.Resets.After(now) {
			each = append(each, l)
		}
	}
	title := "" // the length of the window that has the title
	if i := slices.IndexFunc(each, hasTitle); i >= 0 {
		title = windowName(each[i].Window)
	}
	nameWidth := 0
	for _, l := range each {
		nameWidth = max(nameWidth, lipgloss.Width(limitName(l, title)))
	}
	var block [][]span
	over := false        // whether there is a title over the limits to come
	var titled time.Time // when the limits under the title reset
	for _, l := range each {
		if hasTitle(l) && !over {
			over, titled = true, l.Resets
			line := []span{{title + titleEnd, normal}}
			if !titled.IsZero() {
				line = append(line, span{", resets " + clock(titled, now), dim}, span{"  " + left(titled.Sub(now)) + " left", dim})
			}
			block = append(block, line)
			if m.roomy() {
				block = append(block, nil)
			}
		}
		line := append([]span{{fmt.Sprintf("%-*s  ", nameWidth, limitName(l, title)), dim}}, m.meter(l, now)...)
		if m.width >= minWordsWidth {
			line = append(line, m.outlook(l, now)...)
			if !l.Resets.IsZero() && !l.Resets.Equal(titled) {
				line = append(line, span{"  resets " + clock(l.Resets, now), dim})
			}
		}
		block = append(block, line)
	}
	if limits.Balance != "" {
		block = append(block, m.inWords(limits.Balance))
	}
	most := maxMeters
	if m.roomy() {
		most++
	}
	return block[:min(len(block), most)]
}

// howOld is the age that limits show, or "" for those that are new enough to go without one or
// that have nothing left to show.
func (m model) howOld(limits usage.Limits, now time.Time) string {
	old := now.Sub(limits.At)
	if limits.At.IsZero() || old < oldLimits || len(m.limitLines(limits, now)) == 0 {
		return ""
	}
	return age(old) + " ago"
}

// inWords is a line of a provider's own words, cut off where they would take more than half of
// the header.
func (m model) inWords(words string) []span {
	return []span{{ansi.Truncate(words, m.width/2, "..."), dim}}
}

// meters is what the header has at its right, from its first line on: the limits of the
// provider that is up, in the middle of the lines above the bar. A line without any is nil.
//
// Among several providers its name and its place are on the first line, over the limits,
// with nothing after them, so that they end at the right edge whatever the limits are. Each
// provider gets as many lines as the one with the most. So usageKey moves neither the name
// nor the list.
func (m model) meters() [][]span {
	providers, at := m.cycle()
	if m.width < minMetersWidth || len(providers) == 0 {
		return nil
	}
	now, several := time.Now(), len(providers) > 1
	var block [][]span
	most := 0
	for i, p := range providers {
		lines := m.limitLines(p.limits, now)
		if len(lines) == 0 && several {
			lines = m.notKnown(p.limits)
		}
		if i == at {
			block = lines
		}
		most = max(most, len(lines))
	}
	if most == 0 {
		return nil
	}

	var old []span // how old the limits are, before the first line
	if age := m.howOld(providers[at].limits, now); age != "" {
		old = []span{{age + "   ", dim}}
	}
	first := (m.summaryHeight() - most) / 2
	if several {
		first = 1
	}
	lines := make([][]span, first+most)
	widest := 0
	for _, line := range block {
		widest = max(widest, spanWidth(line))
	}
	for i, line := range block {
		if line == nil {
			continue
		}
		// The last part of the title goes to the right edge, and other lines start at the left.
		at, room := len(line), span{strings.Repeat(" ", widest-spanWidth(line)), normal}
		if strings.HasSuffix(line[0].text, titleEnd) && len(line) > 1 {
			at--
		}
		block[i] = slices.Insert(line, at, room)
	}
	if several {
		lines[0] = append(old, span{providers[at].Name, bold}, span{fmt.Sprintf(" %d/%d", at+1, len(providers)), dim})
	} else {
		block[0] = append(old, block[0]...)
	}
	copy(lines[first:], block)
	return lines
}

// notKnown stands for the limits of a provider that tells of none any more, or whose limits
// have all been reset since they were read.
func (m model) notKnown(limits usage.Limits) [][]span {
	words := "limits not known"
	if limits.Unknown != "" {
		words += ": " + limits.Unknown
	}
	return [][]span{m.inWords(words)}
}

// hasTitle tells whether a limit is of a window that is long enough to come under a title.
func hasTitle(l usage.Limit) bool { return l.Window > 24*time.Hour }

// windowName is the length of a window in words: "5-hour", "Weekly" or "30-day". It is
// rounded, since a provider can be a minute off, and empty when the length is not known.
func windowName(w time.Duration) string {
	const day = 24 * time.Hour
	switch {
	case w <= 0:
		return ""
	case w < 2*time.Hour:
		return fmt.Sprintf("%d-minute", w.Round(time.Minute)/time.Minute)
	case w < 2*day:
		return fmt.Sprintf("%d-hour", w.Round(time.Hour)/time.Hour)
	case w.Round(day) == 7*day:
		return "Weekly"
	}
	return fmt.Sprintf("%d-day", w.Round(day)/day)
}

// limitName is what stands before the bar of a limit: what counts toward it, after the length
// of its window unless the title over it has that, or the name itself is one, such as "5h".
func limitName(l usage.Limit, title string) string {
	length := windowName(l.Window)
	number, unit, _ := strings.Cut(length, "-")
	switch {
	case length == "", length == title, strings.EqualFold(l.Name, length), l.Name == number+unit[:min(1, len(unit))]:
		return l.Name
	case l.Name == "":
		return length
	}
	return length + ": " + l.Name
}

// meter shows a limit as a bar and a number. The bar has a stroke of its own for what is
// used, for what will be when the limit resets, and for the rest, so that it reads without
// colors too. The number looks like the part of the bar that it tells of.
func (m model) meter(l usage.Limit, now time.Time) []span {
	color := m.ink(verdict(l, now))
	used := cellsOf(l.Used)
	later := max(used, cellsOf(min(100, forecast(l, now))))
	return []span{
		{strings.Repeat("\u2501", used), normal.Foreground(color)},
		{strings.Repeat("\u2504", later-used), m.forecastStyle(l, now)},
		{strings.Repeat("\u2500", meterWidth-later), normal.Foreground(m.ink(shades[1]))},
		{fmt.Sprintf("  %3d%%", l.Used), bold.Foreground(color)},
	}
}

// forecastStyle is that of what a forecast says, in the bar and in words. It is muted while
// the limit will last, so that what is used stands out, and in full color otherwise.
func (m model) forecastStyle(l usage.Limit, now time.Time) lipgloss.Style {
	h := verdict(l, now)
	if h != green {
		return normal.Foreground(m.ink(h))
	}
	if muted := m.mix(m.ink(h), 0.55); muted != nil {
		return normal.Foreground(muted)
	}
	return dim
}

// cellsOf is how much of a meter a percentage fills. Anything above zero shows.
func cellsOf(percent int) int { return (percent*meterWidth + 99) / 100 }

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

// outlook says what forecast finds, to follow how much is used. It is empty when there is
// nothing to tell.
func (m model) outlook(l usage.Limit, now time.Time) []span {
	words := ""
	later := forecast(l, now)
	switch {
	case l.Used >= 100:
		words = "used up"
	case later >= 100:
		began := l.Resets.Add(-l.Window)
		words = "runs out " + clock(began.Add(time.Duration(float64(now.Sub(began))*100/float64(l.Used))), now)
	case later > 0:
		words = fmt.Sprintf("~%d%% at reset", later)
	default:
		return nil
	}
	return []span{{"  (" + words + ")", m.forecastStyle(l, now)}}
}

// left is a time to go, in its two largest units.
func left(d time.Duration) string {
	days, hours, minutes := int(d.Hours())/24, int(d.Hours())%24, int(d.Minutes())%60
	if days > 0 {
		return fmt.Sprintf("%dd %dh", days, hours)
	}
	return fmt.Sprintf("%dh %dm", hours, minutes)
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

func (m model) filters() []span {
	var spans []span
	for _, c := range m.chips() {
		if c.text == "" {
			continue
		}
		if len(spans) > 0 {
			spans = append(spans, span{" ", normal})
		}
		style := dim.Background(m.mix(m.ink(gray), 0.2))
		calls := c.filter == needsYou && m.count(needsYou) > 0
		switch {
		case c.filter == m.filter && calls:
			style = bold.Foreground(m.ink(solid)).Background(m.ink(yellow))
		case c.filter == m.filter:
			style = bold.Reverse(true)
		case calls:
			style = bold.Foreground(m.ink(yellow)).Background(m.mix(m.ink(yellow), 0.3))
		}
		spans = append(spans, span{c.text, style})
	}
	return spans
}

// shares is the whole board in one bar. Done comes first, so that it reads as progress.
func (m model) shares() string {
	counts := make([]int, len(columns))
	for _, p := range m.all {
		if m.here(p) {
			counts[columnOf(p.Status)]++
		}
	}
	var spans []span
	seen, drawn := 0, 0
	for c := len(columns) - 1; c >= unsorted; c-- {
		seen += counts[c]
		to := m.width * seen / max(1, m.count(everything))
		spans = append(spans, span{strings.Repeat("\u2584", to-drawn), normal.Foreground(m.ink(shades[c-unsorted]))})
		drawn = to
	}
	return row(m.width, nil, spans, nil)
}
