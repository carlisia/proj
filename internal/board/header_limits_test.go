package board

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/rex"
	"github.com/carlisia/rex-proj/internal/usage"
)

const aDay = 24 * time.Hour

// usageBar is the bar of a limit in the usage table with this many of its cells filled.
func usageBar(used int) string {
	return strings.Repeat("\u2501", used) + strings.Repeat("\u2500", meterWidth-used)
}

// headerText returns the lines of the header, without colors.
func headerText(m model) []string {
	return strings.Split(ansi.Strip(m.header()), "\n")[:m.headerHeight()]
}

// ofWindow returns a limit of a window of this length, of which this much is left.
func ofWindow(name string, used int, window, left time.Duration) usage.Limit {
	return usage.Limit{Name: name, Used: used, Resets: time.Now().Add(left + 30*time.Second), Window: window}
}

// toldNow returns limits that a provider has just reported.
func toldNow(each ...usage.Limit) usage.Limits {
	return usage.Limits{At: time.Now(), Looked: time.Now(), Each: each}
}

func TestWindowName(t *testing.T) {
	for w, want := range map[time.Duration]string{
		0:                           "",
		-time.Hour:                  "",
		30 * time.Minute:            "30m",
		5 * time.Hour:               "5h",
		299 * time.Minute:           "5h",
		aDay:                        "24h",
		7 * aDay:                    "Week",
		7*aDay - time.Minute:        "Week",
		30 * aDay:                   "30d",
		30*aDay - time.Minute:       "30d",
		2*aDay - time.Nanosecond:    "48h",
		2 * aDay:                    "2d",
		2*time.Hour - time.Second:   "120m",
		2*time.Hour + 1*time.Second: "2h",
	} {
		if got := windowName(w); got != want {
			t.Errorf("%v is %q, want %q", w, got, want)
		}
	}
}

func TestClockHasADateBeyondAWeek(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 30, 0, 0, time.Local) // a Monday
	for want, left := range map[string]time.Duration{
		"11:30 AM": 2 * time.Hour,
		"Tue 9 AM": aDay,
		"Mon 9 AM": 7 * aDay,
		"Jan 4":    7*aDay + time.Minute,
		"Jan 12":   15 * aDay,
	} {
		if got := clock(now.Add(left), now); got != want {
			t.Errorf("in %v: %q, want %q", left, got, want)
		}
	}
}

// A limit that every model counts toward is named by its window, and another by what counts toward
// it, with its window unless that is the week.
func TestLimitsAreNamedByTheirWindow(t *testing.T) {
	const month = 30 * aDay
	for want, l := range map[string]usage.Limit{
		"5h":         ofWindow("5h", 1, 5*time.Hour, time.Hour),
		"5h ":        ofWindow("All models", 1, 5*time.Hour, time.Hour),
		"Week":       ofWindow("All models", 1, 7*aDay, aDay),
		"30d":        ofWindow("", 1, month, aDay),
		"Fable":      ofWindow("Fable", 1, 7*aDay, aDay),
		"Spark 5h":   ofWindow("Spark", 1, 5*time.Hour, time.Hour),
		"Large 30d":  ofWindow("Large", 1, month, aDay),
		"All models": ofWindow("All models", 1, 0, time.Hour),
		"Large":      ofWindow("Large", 1, 0, time.Hour),
	} {
		if got := limitName(l); got != strings.TrimSpace(want) {
			t.Errorf("%+v is %q, want %q", l, got, want)
		}
	}
}

// A limit without a known reset has its bar and its share, and says nothing of what is to come.
// One that has been reset is left out all the same.
func TestLimitWithoutAKnownReset(t *testing.T) {
	month := usage.Limit{Name: "All models", Used: 40, Window: 30 * aDay}
	hours := usage.Limit{Name: "5h", Used: 95, Window: 5 * time.Hour}
	ended := ofWindow("Ended", 7, 30*aDay, -time.Hour)
	for _, width := range []int{160, 100} {
		lines := headerText(update(providersBoard(t, "Codex", toldNow(hours, ended, month)), tea.WindowSizeMsg{Width: width, Height: 30}))
		for i, want := range []string{"  5h   " + usageBar(8) + " 95%", "  30d  " + usageBar(3) + " 40%"} {
			if !strings.HasSuffix(lines[viewRow+i], want) {
				t.Errorf("at %d, line %d does not end in %q:\n%s", width, viewRow+i, want, strings.Join(lines, "\n"))
			}
		}
		if text := strings.Join(lines, "\n"); len(lines) != 4 || strings.Contains(text, "Ended") || strings.Contains(text, "resets") {
			t.Errorf("at %d, there is more in:\n%s", width, text)
		}
	}
}

// What a provider says in words has no bar, and one that has stopped is not known. The limits
// that have all been reset say nothing.
func TestProviderWithoutLimits(t *testing.T) {
	claude, codex := toldNow(ofWindow("All models", 59, 7*aDay, 2*aDay)), toldNow(ofWindow("Large", 9, 30*aDay, 15*aDay))
	both := codex
	both.Balance = "$5.00 of credit left"
	for _, tt := range []struct {
		what   string
		limits usage.Limits
		want   string
		bar    bool
	}{
		{"a balance", usage.Limits{Balance: "$17.46 of credit left"}, "  $17.46 of credit left  Codex  \n", false},
		{"an old balance", usage.Limits{Balance: "$17.46 of credit left", At: time.Now().Add(-26 * time.Minute)}, "26m ago", false},
		{"a balance beside a limit", both, "  $5.00 of credit left", true},
		{"stopped", usage.Limits{Unknown: "signed out"}, "  limits not known: signed out  Codex  \n", false},
		{"stopped long ago", usage.Limits{Unknown: "signed out", At: time.Now().Add(-3 * time.Hour)}, "  limits not known: signed out  Codex  \n", false},
		{"stopped without a reason", usage.Limits{}, "  limits not known  Codex  \n", false},
		{"all reset", toldNow(ofWindow("Large", 9, 30*aDay, -time.Minute)), "  limits not known  Codex  \n", false},
		{"a long reason", usage.Limits{Unknown: strings.Repeat("no answer ", 20)}, "limits not known: no answ", false},
	} {
		for _, width := range []int{160, 110, 107} {
			m := press(providersBoard(t, "Claude Codex", claude, codex), usageKey)
			m = tell(update(m, tea.WindowSizeMsg{Width: width, Height: 40}), claude, tt.limits)
			text := strings.Join(headerText(m), "\n")
			if !strings.Contains(text, tt.want) || strings.Contains(text, "%") != tt.bar || strings.Contains(text, "ago") != (tt.what == "an old balance") {
				t.Errorf("%s, at %d: no %q, or more than it, in:\n%s", tt.what, width, tt.want, text)
			}
			if !strings.Contains(closer(text), "SESSIONS 8  PROJECTS 4  \u2502") {
				t.Errorf("%s, at %d: the views are cut off:\n%s", tt.what, width, text)
			}
		}
	}
	// With no other provider there is nothing to tell it from, and it has no name.
	alone := tell(providersBoard(t, "Claude", claude), usage.Limits{Unknown: "signed out"})
	if text := strings.Join(headerText(alone), "\n"); !strings.Contains(text, "   limits not known: signed out\n") || strings.Contains(text, "Claude") {
		t.Errorf("one provider alone:\n%s", text)
	}
}

// Among several providers the usage table has the name of the one that is up at the right end of its
// first line, and the place among them under it, in both views. Both have one column, whichever
// provider is up and whatever it says. No provider makes the header another height or moves what is
// beside the table or under it. A table that has room for one limit alone says under the name how
// many it leaves out, and not the place.
func TestProvidersTakeTurnsInOneHeader(t *testing.T) {
	atHours(t, providersTakeTurns, widestHours...)
}

func providersTakeTurns(t *testing.T) {
	week, month := ofWindow("All models", 59, 7*aDay, 2*aDay), ofWindow("All models", 9, 30*aDay, 15*aDay)
	fable, hours := week, ofWindow("5h", 42, 5*time.Hour, 2*time.Hour)
	fable.Name = "Fable"
	amp, stopped := usage.Limits{Balance: "$17.46 of credit left"}, usage.Limits{Unknown: "signed out"}
	names := []string{"Claude", "Codex", "Amp", "Cursor"}
	for _, tt := range []struct {
		what   string
		claude usage.Limits
		height int // of the header of the projects; that of the sessions has 4 lines
	}{
		{"two limits", toldNow(week, fable), 3},
		{"all three", toldNow(hours, week, fable), 4},
		{"more than there is room for", toldNow(hours, week, fable, month, week), 4},
		{"one limit", toldNow(week), 3},
		{"a balance", amp, 3},
	} {
		for _, size := range [][2]int{{190, 40}, {150, 36}, {130, 30}, {108, minHeight}} {
			m := providersBoard(t, strings.Join(names, " "), tt.claude, toldNow(month), amp, amp)
			m = update(tell(m, tt.claude, toldNow(month), amp, stopped), tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			for _, view := range []view{sessionsView, projectsView} {
				m.show(view)
				height := map[bool]int{true: 4, false: tt.height}[view == sessionsView]
				under := func(m model) string {
					return strings.Join(strings.Split(ansi.Strip(m.render()), "\n")[m.headerHeight():], "\n")
				}
				below, filters := under(m), chipsText(m)
				for i, name := range names {
					lines := headerText(m)
					place := fmt.Sprintf("%d/%d", i+1, len(names))
					// The column has room for the widest of the names and for how many are left out.
					top := max(0, slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, name) }))
					side := func(line int) string { return ansi.Cut(lines[top+line], size[0]-usageGap-len("+1 more"), size[0]) }
					if got := side(0); got != fmt.Sprintf("  %-7s", name) || strings.Count(strings.Join(lines, ""), name) != 1 {
						t.Errorf("%s, %v, view %d: the first line ends in %q, want %s there alone:\n%s", tt.what, size, view, got, name, strings.Join(lines, "\n"))
					}
					if got := strings.TrimRight(side(1), " "); got != "  "+place && got != "" && !strings.HasPrefix(got, "  +") || strings.Count(strings.Join(lines, ""), "/4") > 1 {
						t.Errorf("%s, %v, view %d: %q is under %s, want %s:\n%s", tt.what, size, view, got, name, place, strings.Join(lines, "\n"))
					}
					if size[0] >= 150 && !strings.Contains(lines[top+1], place) {
						t.Errorf("%s, %v, view %d: gave way to one limit:\n%s", tt.what, size, view, strings.Join(lines, "\n"))
					}
					if m.headerHeight() != height || under(m) != below || view == projectsView && chipsText(m) != filters {
						t.Errorf("%s, %v, view %d: %s has a header of %d lines, want %d, or moves what is beside or under it", tt.what, size, view, name, m.headerHeight(), height)
					}
					for _, line := range lines {
						if ansi.StringWidth(line) > size[0] {
							t.Errorf("%s, %v: wider than the terminal: %q", tt.what, size, line)
						}
					}
					m = press(m, usageKey)
				}
			}
		}
	}
}

// The usage table is one table in both views: every column of it starts at one place, its last one
// ends at the right end, and what a limit is about to do has the color of the limit.
func TestTheUsageTable(t *testing.T) { atHours(t, usageTable, widestHours...) }

func usageTable(t *testing.T) {
	now := time.Now()
	hours, week, fable := ofWindow("5h", 38, 5*time.Hour, 3*time.Hour-90*time.Second), ofWindow("All models", 41, 7*aDay, 3*aDay), ofWindow("Fable", 5, 7*aDay, 3*aDay)
	short := func(l usage.Limit) string { return clock(l.Resets, now) }
	early := ofWindow("Large", 0, 30*aDay, 29*aDay)
	spent := ofWindow("All models", 100, 7*aDay, 3*aDay)
	soon := ofWindow("Spark", 90, 5*time.Hour, 3*time.Hour)
	runs := outlook(soon, now)
	if !strings.HasPrefix(runs, "runs out ") {
		t.Fatalf("the limit that runs out says %q", runs)
	}
	codex := weekOf("All models", 1)
	for _, tt := range []struct {
		what   string
		limits usage.Limits
		want   []string // the lines, up to the column of the name
		warns  []hue
	}{
		{"as drawn", toldNow(hours, week, fable), []string{
			"5h     " + usageBar(3) + " 38%  ~94% by " + short(hours),
			"Week   " + usageBar(3) + " 41%  ~71% by " + short(week),
			"Fable  " + usageBar(1) + " 5%   ~8% by " + short(fable),
		}, []hue{yellow, green, green}},
		{"the rest that it can say", toldNow(early, spent, soon), []string{
			"Large 30d  " + usageBar(0) + " 0%    resets " + short(early),
			"Week       " + usageBar(8) + " 100%  used up, resets " + short(spent),
			"Spark 5h   " + usageBar(7) + " 90%   " + runs,
		}, []hue{green, red, red}},
		{"those that warn come first of too many", toldNow(week, fable, early, soon, hours), []string{
			"Spark 5h  " + usageBar(7) + " 90%  " + runs,
			"5h        " + usageBar(3) + " 38%  ~94% by " + short(hours),
			"Week      " + usageBar(3) + " 41%  ~71% by " + short(week),
			"Fable     " + usageBar(1) + " 5%   ~8% by " + short(fable),
		}, []hue{red, yellow, green, green}},
	} {
		const width = 190
		board := update(providersBoard(t, "Claude Codex", tt.limits, codex), tea.WindowSizeMsg{Width: width, Height: 40})
		board.background = color.Black
		widest := 0
		for _, line := range tt.want {
			widest = max(widest, ansi.StringWidth(line))
		}
		side := []string{"Claude", "1/2", "", ""}
		if len(tt.limits.Each) > len(tt.want) {
			side[2] = "+1 more"
		}
		for _, view := range []view{sessionsView, projectsView} {
			board.show(view)
			cells := screenCells(board.render())
			for i, want := range tt.want {
				var got strings.Builder
				line := cells[i][width-widest-2*usageGap-len("+1 more"):]
				for _, c := range line {
					got.WriteString(c.text)
				}
				full := "  " + want + strings.Repeat(" ", widest-ansi.StringWidth(want)+usageGap) + fmt.Sprintf("%-7s", side[i])
				if got.String() != full {
					t.Errorf("%s, view %d: line %d is %q, want %q", tt.what, view, i, got.String(), full)
					continue
				}
				bar := usageGap + strings.IndexAny(want, "\u2501\u2500")
				share := bar + meterWidth + 1
				ink, next := "", inkOf(slate.dark)
				if h := tt.warns[i]; h != green {
					ink, next = inkOf(h.dark), inkOf(h.dark)
				}
				last := usageGap + widest - 1
				for line[last].text == " " {
					last--
				}
				if strings.Contains(want, "\u2501") && line[bar].ink != ink || line[share].ink != ink || line[last].ink != next || line[usageGap].ink != "" {
					t.Errorf("%s, view %d: line %d has the inks %q, %q and %q, want %q, %q and %q", tt.what, view, i, line[bar].ink, line[share].ink, line[last].ink, ink, ink, next)
				}
			}
		}
	}
}

// A fourth limit is on the empty line under the header, and moves nothing. What the table leaves out
// is counted at its right, in muted text also when it warns: past the fourth line, and past the only
// one where the terminal has no room for more. A balance counts as a limit does.
func TestTheUsageTableCountsWhatItLeavesOut(t *testing.T) {
	close := ofWindow("Close", 65, 5*time.Hour, time.Hour)
	calm := func(n int) []usage.Limit {
		var each []usage.Limit
		for i := range n {
			each = append(each, ofWindow(fmt.Sprint("Calm", i), 1, 7*aDay, aDay))
		}
		return each
	}
	with := func(balance string, each ...usage.Limit) usage.Limits {
		limits := toldNow(each...)
		limits.Balance = balance
		return limits
	}
	for _, tt := range []struct {
		what   string
		limits usage.Limits
		rows   int
		more   string
	}{
		{"three", with("", calm(3)...), 3, ""},
		{"four", with("", calm(4)...), 4, ""},
		{"five", with("", append(calm(4), close)...), 4, "+1 more"},
		{"six", with("", append(calm(5), close)...), 4, "+2 more"},
		{"six that warn", with("", close, close, close, close, close, close), 4, "+2 more"},
		{"three and a balance", with("$5.00 of credit left", calm(3)...), 4, ""},
		{"four and a balance", with("$5.00 of credit left", calm(4)...), 4, "+1 more"},
	} {
		for _, names := range []string{"Claude", "Claude Codex"} {
			board := providersBoard(t, names, slices.Repeat([]usage.Limits{tt.limits}, len(strings.Fields(names)))...)
			board.background = color.Black
			for _, view := range []view{sessionsView, projectsView} {
				board.show(view)
				m := update(board, tea.WindowSizeMsg{Width: 170, Height: 40})
				screen := strings.Split(ansi.Strip(m.render()), "\n")
				rows := 0
				for _, line := range screen[:4] {
					if strings.Contains(line, "%  ") || strings.Contains(line, "credit") {
						rows++
					}
				}
				if m.headerHeight() != 4 || rows != tt.rows || strings.Contains(screen[4], "%") || strings.TrimSpace(ansi.Truncate(screen[3], 80, "")) != "" {
					t.Errorf("%s, %s, view %d: %d rows in a header of %d lines, want %d in 4:\n%s", tt.what, names, view, rows, m.headerHeight(), tt.rows, strings.Join(screen[:6], "\n"))
				}
				if warns := strings.Contains(tt.more, "+") && strings.Contains(fmt.Sprint(tt.limits.Each), "Close"); warns && !strings.Contains(screen[0], "Close") {
					t.Errorf("%s, %s, view %d: the limit that warns is not the first:\n%s", tt.what, names, view, screen[0])
				}
				if got := strings.Contains(screen[2], tt.more); !got || strings.Contains(strings.Join(screen[:4], "\n"), " more") != (tt.more != "") {
					t.Errorf("%s, %s, view %d: want %q on the third line:\n%s", tt.what, names, view, tt.more, strings.Join(screen[:4], "\n"))
				}
				if tt.more != "" && !strings.Contains(m.header(), m.muted().Render(tt.more)) {
					t.Errorf("%s, %s, view %d: %q is not muted", tt.what, names, view, tt.more)
				}
			}
		}
		// In room for one limit alone, the rest is counted under it.
		m := providersBoard(t, "Claude", tt.limits)
		all := len(tt.limits.Each) + min(1, len(tt.limits.Balance))
		alone := false
		for room := 60; room > 10; room-- {
			table := m.usageTable(func(int) int { return room })
			if len(table) != 2 {
				continue
			}
			alone = true
			if got := strings.TrimSpace(ansi.Strip(row(room, nil, table[1], nil))); got != fmt.Sprintf("+%d more", all-1) {
				t.Errorf("%s, in %d columns: under the one limit is %q", tt.what, room, got)
			}
		}
		if warns := strings.Contains(fmt.Sprint(tt.limits.Each), "Close"); warns && !alone {
			t.Errorf("%s: no width has one limit alone", tt.what)
		}
	}
}

// What has no room beside the views and the filters leaves the usage table a column at a time: the
// bars, then what is to come of the limits that do not warn, and then every line but the first. The
// second makes no table narrower whose widest line is that of a limit that warns, which is so at
// some hours of the day, and then no width has it.
func TestTheUsageTableGivesWay(t *testing.T) {
	var hours []int
	for hour := range 24 {
		hours = append(hours, hour)
	}
	atHours(t, usageTableGivesWay, hours...)
}

func usageTableGivesWay(t *testing.T) {
	warns, lasts := ofWindow("5h", 38, 5*time.Hour, 3*time.Hour-90*time.Second), ofWindow("All models", 41, 7*aDay, 3*aDay)
	limits := toldNow(warns, lasts, ofWindow("Fable", 22, 7*aDay, 3*aDay))
	narrows := len(clock(lasts.Resets, time.Now())) > len(clock(warns.Resets, time.Now()))
	m := providersBoard(t, "Claude Codex", limits, limits)
	was := -1
	seen := map[int]bool{}
	for room := 80; room >= 0; room-- {
		lines := m.usageTable(func(int) int { return room })
		var text string
		for _, line := range lines {
			if spanWidth(line) > room || spanWidth(line) != spanWidth(lines[0]) {
				t.Fatalf("in %d columns a line has %d", room, spanWidth(line))
			}
			text += ansi.Strip(row(spanWidth(line), nil, line, nil)) + "\n"
		}
		form := 0 // how much has gone
		for i, gone := range []bool{!strings.Contains(text, "\u2501"), !strings.Contains(text, "~71%"), !strings.Contains(text, "Week"), !strings.Contains(text, "~94%"), lines == nil} {
			if gone {
				form = i + 1
			}
		}
		if form < was || form == 1 && !strings.Contains(text, "~38%") || form <= 3 && !strings.Contains(text, "~94%") || lines != nil && !strings.Contains(text, "38%") {
			t.Errorf("in %d columns, after form %d:\n%s", room, was, text)
		}
		was, seen[form] = form, true
	}
	for form := range 6 {
		if want := form != 2 || narrows; form != 3 && seen[form] != want {
			t.Errorf("a width has form %d: %v, want %v", form, seen[form], want)
		}
	}
}

// With one provider the header has its limits and nothing that tells it from another: these are
// all the cells of it.
func TestOneProviderHasAHeaderOfItsLimitsAlone(t *testing.T) {
	atHours(t, oneProviderHeader, widestHours...)
}

func oneProviderHeader(t *testing.T) {
	week := ofWindow("All models", 41, 7*aDay, 3*aDay)
	fable, hours := week, ofWindow("5h", 38, 5*time.Hour, 3*time.Hour-90*time.Second)
	fable.Name, fable.Used = "Fable", 22
	now := time.Now()
	const views = "SESSIONS 8  PROJECTS 4  \u2502  "
	// The pills are those of SESSIONS 8 and of the first group, with PROJECTS 4 and the line between.
	edge := func(left, line, right string, pad, group int) string {
		pill := func(width int) string { return left + strings.Repeat(line, width+2*pad-2) + right }
		return strings.Repeat(" ", pillPad-pad) + pill(10) + strings.Repeat(" ", 10+1+4*pad) + pill(group)
	}
	for _, tt := range []struct {
		width, height int
		limits        []usage.Limit
		groups        string
		pad, pill     int
		right         []string
	}{
		{160, 40, []usage.Limit{week, fable}, "! needs you 3  + unread 1  * working 2  o idle 1  ? unknown 1", pillPad, 13, []string{
			"Week   " + usageBar(3) + " 41%  ~71% by " + clock(week.Resets, now),
			"Fable  " + usageBar(2) + " 22%  ~38% by " + clock(week.Resets, now),
		}},
		{101, 24, []usage.Limit{hours, week, fable}, "! 3  + 1  * 2  o 1  ? 1", tightPad, 3, []string{
			"5h     " + usageBar(3) + " 38%  ~94% by " + clock(hours.Resets, now),
			"Week   " + usageBar(3) + " 41%  ~71% by " + clock(week.Resets, now),
			"Fable  " + usageBar(2) + " 22%  ~38% by " + clock(week.Resets, now),
		}},
	} {
		m := update(providersBoard(t, "Claude", toldNow(tt.limits...)), tea.WindowSizeMsg{Width: tt.width, Height: tt.height})
		names := "  " + views + tt.groups + " "
		if tt.pad == pillPad {
			names = roomy(names)
		}
		left := []string{edge("\u2597", "\u2584", "\u2596", tt.pad, tt.pill), names, edge("\u259d", "\u2580", "\u2598", tt.pad, tt.pill)}
		widest := 0
		for _, right := range tt.right {
			widest = max(widest, ansi.StringWidth(right))
		}
		var want []string
		right := slices.Concat(make([]string, len(left)-len(tt.right)), tt.right) // two start beside the names
		for i, left := range left {
			want = append(want, left+strings.Repeat(" ", tt.width-ansi.StringWidth(left)-widest)+right[i]+strings.Repeat(" ", widest-ansi.StringWidth(right[i])))
		}
		want = append(want, "")
		if got := headerText(m); !slices.Equal(got, want) {
			t.Errorf("%dx%d: the header is\n%s\nwant\n%s", tt.width, tt.height, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// headerFrame is a board to draw the header of.
type headerFrame struct {
	name   string
	limits []usage.Limits // of Claude, Codex and Amp, or of Claude alone
	steps  int            // how often the user presses usageKey
	view   view
}

// headerFrames has a frame for each thing that a provider can report. All figures are made up.
func headerFrames() []headerFrame {
	week, month := ofWindow("All models", 59, 7*aDay, 38*time.Hour), ofWindow("All models", 9, 30*aDay, 15*aDay+11*time.Hour)
	fable, hours, open := week, ofWindow("5h", 42, 5*time.Hour, 2*time.Hour), month
	fable.Name, fable.Used, open.Resets = "Fable", 96, time.Time{}
	claude, full, codex := toldNow(week, fable), toldNow(hours, week, fable), toldNow(month)
	both := toldNow(ofWindow("All models", 31, 5*time.Hour, time.Hour), ofWindow("All models", 62, 7*aDay, 3*aDay))
	aged, agedFull, credit := codex, full, both
	aged.At, credit.Balance = time.Now().Add(-26*time.Minute), "$5.00 of credit left"
	agedFull.At = aged.At
	amp := usage.Limits{Balance: "$17.46 of credit left"}
	long := usage.Limits{Unknown: "codex app-server gave an answer that this version of proj cannot read"}
	return []headerFrame{
		{"Claude shown, 1 of 3", []usage.Limits{claude, codex, amp}, 0, sessionsView},
		{"After u: Codex, one 30-day limit", []usage.Limits{claude, codex, amp}, 1, sessionsView},
		{"After u again: Amp, a balance", []usage.Limits{claude, codex, amp}, 2, sessionsView},
		{"Codex has stopped, with a reason", []usage.Limits{claude, {Unknown: "signed out"}, amp}, 1, sessionsView},
		{"Codex has stopped, with a long reason", []usage.Limits{claude, long, amp}, 1, sessionsView},
		{"Codex has stopped, no reason, or all its limits have ended", []usage.Limits{claude, {}, amp}, 1, sessionsView},
		{"One provider alone: no name and no u", []usage.Limits{claude}, 0, sessionsView},
		{"One provider alone, with the 5-hour window", []usage.Limits{full}, 0, sessionsView},
		{"One provider alone that has stopped", []usage.Limits{{Unknown: "signed out"}}, 0, sessionsView},
		{"An account that still has the 5-hour window", []usage.Limits{full, codex, amp}, 0, sessionsView},
		{"That account, told 26 minutes ago", []usage.Limits{agedFull, codex, amp}, 0, sessionsView},
		{"After u from that one: Codex", []usage.Limits{full, codex, amp}, 1, sessionsView},
		{"Codex with 5 hours and a week", []usage.Limits{claude, both, amp}, 1, sessionsView},
		{"Codex with 5 hours, a week and a balance", []usage.Limits{claude, credit, amp}, 1, sessionsView},
		{"Codex tells of no reset", []usage.Limits{claude, toldNow(open), amp}, 1, sessionsView},
		{"Codex told 26 minutes ago", []usage.Limits{claude, aged, amp}, 1, sessionsView},
		{"The projects, Codex up", []usage.Limits{claude, codex, amp}, 1, projectsView},
		{"The projects, Codex with 5 hours and a week", []usage.Limits{claude, both, amp}, 1, projectsView},
	}
}

// board returns the board of a frame. Every provider has given its limits before.
func (f headerFrame) board(t *testing.T) model {
	t.Helper()
	names := []string{"Claude", "Codex", "Amp"}[:len(f.limits)]
	before := make([]usage.Limits, len(names))
	for i := range before {
		before[i] = weekOf("All models", 1)
	}
	m := tell(providersBoard(t, strings.Join(names, " "), before...), f.limits...)
	m.show(f.view)
	for range f.steps {
		m = press(m, usageKey)
	}
	return m
}

// inCategories returns the board with its projects in the first of these categories, which is up.
func inCategories(m model, categories ...string) model {
	m.categories, m.category, m.all = categories, categories[0], slices.Clone(m.all)
	for i := range m.all {
		m.all[i].Category = categories[0]
	}
	m.place(m.all)
	return m
}

// usageApart checks that the usage table, where the header has room for one, is apart from the names
// beside it, and that no wider board is without one. It returns whether there is one.
func usageApart(t *testing.T, m model, narrower bool) bool {
	t.Helper()
	chips := m.headRow().chips
	lines := headerText(m)
	beside := func(line int) string { return ansi.Cut(lines[line], chips[len(chips)-1].end(), m.width) }
	rest := beside(viewRow)
	told := strings.TrimSpace(beside(0)+rest) != ""
	if told != narrower && (narrower || m.width >= 140) || told && !strings.HasPrefix(rest, "  ") {
		t.Errorf("%d columns: there are limits: %v, and in a narrower board: %v:\n%s", m.width, told, narrower, strings.Join(lines, "\n"))
	}
	return told
}

// The row over the sessions has every group at every width, whole or as its mark and its count, and
// two spaces before the usage table. A click on either end of a group selects its first session,
// and the group of the selected session is the lit one.
func TestTheGroupsStayAtEveryWidth(t *testing.T) {
	const names, marks = "! needs you 3  + unread 1  * working 2  o idle 1  ? unknown 1", "! 3  + 1  * 2  o 1  ? 1"
	t.Parallel()
	for _, f := range headerFrames() {
		if f.view == projectsView {
			continue
		}
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			list := f.board(t)
			named, told := false, false
			for width := ansi.StringWidth(marks) + 2*pillPad; width <= 200; width++ {
				if width == minMetersWidth {
					named = false // the usage comes in, which takes the room of the names
				}
				for _, height := range []int{12, 40} {
					m := list
					m.width, m.height = width, height
					line, chips := ansi.Strip(strings.Split(m.header(), "\n")[namesRow(m)]), m.headRow().chips
					got := closer(ansi.Cut(line, chips[0].x, chips[len(chips)-1].end()))
					if got != names && got != marks || ansi.StringWidth(line) != width {
						t.Fatalf("%s, %dx%d: the groups are %q in %q", f.name, width, height, got, line)
					}
					if height == 40 {
						if named && got != names {
							t.Errorf("%s: the names of the groups go again at %d columns", f.name, width)
						}
						named = got == names
					}
					if !m.short() {
						told = usageApart(t, m, told)
					}
					for i, c := range chips {
						for _, x := range []int{c.x, c.end() - 1} {
							on, _ := m.click(x, namesRow(m))
							lit := slices.IndexFunc(on.headRow().chips, func(c chip) bool { return c.lit })
							if want := []string{"B1", "A10", "A2", "A1", "E1"}[i]; chosenTab(on) != want || lit != i || len(on.rows) != 8 {
								t.Errorf("%s, %dx%d: a click on %q selects %s, with chip %d lit", f.name, width, height, c.text, chosenTab(on), lit)
							}
						}
					}
				}
			}
			if !named {
				t.Errorf("%s: the widest terminal lacks the names of the groups", f.name)
			}
		})
	}
}

// The group that is lit in the header is that of the selected session: it moves with the selection,
// with tab, and with the session to its next state, and leaves the rows of the list as they are.
func TestTheLitGroupIsThatOfTheSelection(t *testing.T) {
	m, _ := listBoard(t)
	m = update(m, tea.BackgroundColorMsg{Color: color.Black})
	lit := func(m model) string {
		t.Helper()
		_, chips, _ := strings.Cut(strings.Split(m.header(), "\n")[viewRow], "\u2502")
		var on []string
		text, ground := "", ""
		for _, c := range screenCells(chips)[0] {
			if c.ground != ground {
				if ground != "" {
					on = append(on, strings.TrimSpace(text))
				}
				text, ground = "", c.ground
			}
			text += c.text
		}
		return strings.Join(on, ", ")
	}
	rows := tabs(m)
	for _, tt := range []struct{ keys, want string }{
		{"g", "! needs you 3"}, {"j j", "! needs you 3"}, {"j", "+ unread 1"}, {"tab", "* working 2"}, {"tab", "o idle 1"}, {"G", "? unknown 1"}, {"tab", "! needs you 3"}, {"shift+tab k", "o idle 1"},
	} {
		if m = press(m, strings.Fields(tt.keys)...); lit(m) != tt.want || tabs(m) != rows {
			t.Errorf("after %s the header has %q lit, want %q, over %s", tt.keys, lit(m), tt.want, tabs(m))
		}
	}
	look := listLook()
	look.sessions["s5"] = rex.OpenSession{Label: "A1 - tax forms", State: "working"}
	if m = update(m, look); lit(m) != "* working 3" {
		t.Errorf("after its session went to work the header has %q lit", lit(m))
	}
}

// The row over the projects is never cut at the marks and the counts of its filters, and never
// has the usage table against them. A click on either end of each filter sets it.
func TestTheFiltersStayAtEveryWidth(t *testing.T) {
	t.Parallel()
	limits := toldNow(ofWindow("5h", 38, 5*time.Hour, time.Hour), ofWindow("All models", 41, 7*aDay, 2*aDay), ofWindow("Fable", 22, 7*aDay, 2*aDay))
	names := "All 4  Open 3  ! needs you 1  + unread 1  * working 1  o idle 0"
	marks := "All 4  Open 3  ! 1  + 1  * 1  o 0"
	least := "! 1  + 1  * 1  o 0"
	plain := onProjects(providersBoard(t, "Claude Codex", limits, limits))
	for what, board := range map[string]model{"no category": plain, "a category": inCategories(plain, "personal"), "more of them": inCategories(plain, "personal", "work")} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			board := onItsOwn(board)
			named, told := false, false
			for width := ansi.StringWidth("All 4  "+least) + 2*pillPad; width <= 200; width++ {
				if width == minMetersWidth {
					named = false // the usage comes in, which takes the room of the names
				}
				for _, height := range []int{12, 40} {
					m := board
					m.width, m.height = width, height
					line, chips := ansi.Strip(strings.Split(m.header(), "\n")[namesRow(m)]), m.headRow().chips
					got := closer(ansi.Cut(line, chips[0].x, chips[len(chips)-1].end()))
					if !strings.HasSuffix(got, least) && got != names || !strings.HasPrefix(got, "All 4  ") || width >= ansi.StringWidth(marks)+2*pillPad && got != names && got != marks || ansi.StringWidth(line) != width {
						t.Fatalf("%s, %dx%d: the filters are %q in %q", what, width, height, got, line)
					}
					if height == 40 {
						if named && got != names {
							t.Errorf("%s: the names of the filters go again at %d columns", what, width)
						}
						named = got == names
					}
					if !m.short() {
						told = usageApart(t, m, told)
					}
					for _, c := range chips {
						if c.filter == idle {
							continue // which has nothing, and gives way
						}
						for _, x := range []int{c.x, c.end() - 1} {
							on, _ := m.click(x, namesRow(m))
							if on.filter != c.filter || !strings.Contains(closer(chipsText(on)), strings.TrimSpace(c.text)) {
								t.Errorf("%s, %dx%d: a click on %q sets filter %d", what, width, height, c.text, on.filter)
							}
						}
					}
				}
			}
			if !named {
				t.Errorf("%s: the widest terminal lacks the names of the filters", what)
			}
		})
	}
}

// The age of limits stands left of the usage table on its first line, and moves no column of it. A
// provider whose last look failed has the reason before it, whole, where a line has room for both.
// The table starts over the names when it has no room beside them, and is else as with the age alone.
func TestTheReasonIsBesideTheAge(t *testing.T) { atHours(t, reasonBesideTheAge, 10) }

func reasonBesideTheAge(t *testing.T) {
	const age = "3h ago"
	week := ofWindow("All models", 59, 7*aDay, 2*aDay)
	fable, hours := week, ofWindow("5h", 42, 5*time.Hour, 2*time.Hour)
	fable.Name = "Fable"
	old := func(l usage.Limits) usage.Limits {
		l.At = time.Now().Add(-3*time.Hour - time.Minute)
		return l
	}
	names := []string{"Claude", "Codex", "Amp"}
	for what, tells := range map[string][]usage.Limits{
		"one limit": {old(toldNow(week))}, "three limits": {old(toldNow(hours, week, fable))}, "a balance": {old(usage.Limits{Balance: "$5.00 of credit left"})},
		"three providers": {old(toldNow(hours, week, fable)), old(toldNow(week)), old(usage.Limits{Balance: "$5.00 of credit left"})},
	} {
		plain := providersBoard(t, strings.Join(names[:len(tells)], " "), tells...)
		for i := range 2 * len(tells) {
			up, reason := i%len(tells), []string{"signed out, ", "signed in without a ChatGPT plan, "}[i/len(tells)]
			failed := slices.Clone(tells)
			for i := range failed {
				failed[i].Unknown = strings.TrimSuffix(reason, ", ")
			}
			projects := onProjects(plain)
			shown := false
			for view, board := range map[string]model{"sessions": plain, "projects": projects,
				"a category": inCategories(projects, "personal"), "categories": inCategories(projects, "personal", "work")} {
				for width := minMetersWidth; width <= 170; width++ {
					for _, height := range []int{30} {
						m := board
						m.width, m.height = width, height
						without := strings.Split(ansi.Strip(m.header()), "\n")
						m.learn(failed)
						with := strings.Split(ansi.Strip(m.header()), "\n")
						at := slices.IndexFunc(without, func(line string) bool { return strings.Contains(line, age) })
						if at < 0 && slices.Equal(with, without) && !strings.ContainsAny(strings.Join(with, ""), "%$") {
							continue // no room for limits
						}
						to := slices.IndexFunc(with, func(line string) bool { return strings.Contains(line, age) })
						if at < 0 || at > viewRow || to < 0 || to > at || len(with) != len(without) {
							t.Fatalf("%s, %s, %dx%d: no age, or another height:\n%s", what, view, width, height, strings.Join(with, "\n"))
						}
						// blank is the room left of the age, less what a pill needs of it.
						blank := func(before string, line int) int {
							return len(before) - len(strings.TrimRight(before, " ")) - usageGap - line*m.spaced().padding
						}
						alone, after, _ := strings.Cut(without[at], age)
						before, table, _ := strings.Cut(with[to], age)
						cut, says := strings.CutSuffix(before, reason)
						shown = shown || says
						if says && blank(cut, to) < 0 || !says && (to != 0 || blank(before, to) >= len(reason)) || says && to < at && blank(alone, at) >= len(reason) {
							t.Errorf("%s, %s, %dx%d: the reason is there: %v, on line %d:\n%s", what, view, width, height, says, to, strings.Join(with, "\n"))
						}
						// What is left of the table, and the table itself, are the same.
						from := width - ansi.StringWidth(after)
						for i := range with {
							left := strings.TrimRight(ansi.Cut(with[i], 0, from), " ")
							if i == to {
								left = strings.TrimRight(cut, " ")
							}
							was := strings.TrimRight(ansi.Cut(without[i], 0, from), " ")
							if i == at {
								was = strings.TrimRight(alone, " ")
							}
							if left != was {
								t.Errorf("%s, %s, %dx%d: line %d has %q, and with the age alone %q", what, view, width, height, i, left, was)
							}
							if i > 0 && at+i < len(with) && strings.TrimSpace(ansi.Cut(with[to+i], from, width)) != strings.TrimSpace(ansi.Cut(without[at+i], from, width)) || table != after {
								t.Errorf("%s, %s, %dx%d: the table is another:\n%s", what, view, width, height, strings.Join(with, "\n"))
							}
						}
					}
				}
			}
			if !shown {
				t.Errorf("%s, %s: %q never shows", what, names[up], reason)
			}
			plain = press(plain, usageKey)
		}
	}
}

// Limits that are new enough to show no age show no reason, and none is made up. One that is too
// long goes whole.
func TestTheReasonNeedsAnAge(t *testing.T) {
	week := ofWindow("All models", 59, 7*aDay, 2*aDay)
	for _, names := range []string{"Claude", "Claude Codex Amp"} {
		for _, tt := range []struct {
			what   string
			age    time.Duration
			reason string
			want   string
		}{
			{"a look that failed just now", 4 * time.Minute, "signed out", ""},
			{"old, and it failed", 26 * time.Minute, "signed out", "signed out, 26m ago"},
			{"old, for no known reason", 26 * time.Minute, "", "26m ago"},
			{"a reason without room", 26 * time.Minute, strings.Repeat("no answer ", 20), "26m ago"},
		} {
			limits := usage.Limits{At: time.Now().Add(-tt.age), Looked: time.Now(), Unknown: tt.reason, Each: []usage.Limit{week}}
			m := providersBoard(t, names, slices.Repeat([]usage.Limits{limits}, len(strings.Fields(names)))...)
			for range strings.Fields(names) {
				text := strings.Join(headerText(m), "\n")
				_, got, _ := strings.Cut(text, "  "+tt.want)
				if tt.want == "" && strings.Contains(text, "ago") || got == "" || strings.Contains(text, "signed out") != strings.Contains(tt.want, "signed out") || strings.Contains(text, "no answer") {
					t.Errorf("%s: want %q in:\n%s", tt.what, tt.want, text)
				}
				for _, size := range [][2]int{{minMetersWidth - 1, 40}, {20, 30}, {160, minHeight - 1}, {160, 5}} {
					small := update(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
					if text := ansi.Strip(small.render()); strings.Contains(text, "26m ago") || strings.Contains(text, "signed out") {
						t.Errorf("%s, %v: there is no room for the limits, and a part of them in:\n%s", tt.what, size, text)
					}
				}
				if tt.want != "" && !strings.Contains(m.header(), m.muted().Render(tt.want)) {
					t.Errorf("%s: %q is not muted, as an age is", tt.what, tt.want)
				}
				m = press(m, usageKey)
			}
		}
	}
}

// The usage table starts on the line of the names, over an empty line, where it is low enough for
// that, and else on the first line. It touches nothing that is under it, and what is beside and
// under it is the same for each number of limits that leaves the header as high.
func TestTheUsageTableStartsBesideTheNames(t *testing.T) {
	limits := func(n int) usage.Limits {
		var each []usage.Limit
		for i := range n {
			each = append(each, ofWindow(fmt.Sprint("Calm", i), 1, 7*aDay, aDay))
		}
		return toldNow(each...)
	}
	for _, tt := range []struct {
		what      string
		providers string
		on        func(m model) model
		under     int    // the line that the table must not touch; 0 for the first under the header
		starts    [4]int // the first line of a table of one limit, two, three and four
	}{
		{"sessions", "Claude", func(m model) model { return m }, 0, [4]int{1, 1, 0, 0}},
		{"projects", "Claude", onProjects, 0, [4]int{1, 0, 0, 0}},
		{"projects beside a provider with three", "Claude Codex", onProjects, 0, [4]int{1, 1, 0, 0}},
		{"categories", "Claude", func(m model) model { return inCategories(onProjects(m), "personal", "work") }, categoryRow, [4]int{1, 1, 0, 0}},
	} {
		was := map[int]string{} // by the height of the header
		for i, start := range tt.starts {
			n := i + 1
			names := strings.Fields(tt.providers)
			m := tt.on(update(providersBoard(t, tt.providers, []usage.Limits{limits(n), limits(3)}[:len(names)]...), tea.WindowSizeMsg{Width: 190, Height: 40}))
			chips := m.headRow().chips
			from, first, last := chips[len(chips)-1].end(), -1, -1
			lines := strings.Split(ansi.Strip(m.render()), "\n")
			for line := range m.headerHeight() {
				if table := ansi.Cut(lines[line], from, 190); strings.TrimSpace(table) != "" {
					if first < 0 {
						first = line
					}
					last = line
				}
				lines[line] = strings.TrimRight(ansi.Cut(lines[line], 0, from), " ")
			}
			if first != start || last-first+1 != max(n, len(names)) {
				t.Errorf("%s, %d limits: the table has lines %d to %d, want it from %d on", tt.what, n, first, last, start)
			}
			under := cmp.Or(tt.under, m.headerHeight())
			if last+1 >= under && n < maxMeters {
				t.Errorf("%s, %d limits: the table ends on line %d, right over line %d", tt.what, n, last, under)
			}
			rest := strings.Join(lines, "\n")
			if other, seen := was[m.headerHeight()]; seen && other != rest {
				t.Errorf("%s, %d limits: more than the table changes:\n%s\nwas\n%s", tt.what, n, rest, other)
			}
			was[m.headerHeight()] = rest
		}
	}
}
