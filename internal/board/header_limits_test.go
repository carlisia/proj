package board

import (
	"cmp"
	"fmt"
	"image/color"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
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

// The forecast of figures that are not read again stays that of their reading. The time that it gave
// does not move, and once it has passed the table says that the limit may be used up. The warning of a
// provider that is not up stays too, until the limit resets.
func TestAnOldForecastIsOfItsReading(t *testing.T) {
	atOneMoment(t, func(t *testing.T) {
		at := time.Now()
		hours := usage.Limit{Name: "5h", Used: 40, Window: 5 * time.Hour, Resets: at.Add(4 * time.Hour)}
		limits := usage.Limits{At: at, Looked: at, Each: []usage.Limit{hours}}
		m := providersBoard(t, "Claude Codex", limits, limits)
		for _, tt := range []struct {
			later time.Duration
			says  string
		}{
			{0, "runs out 11:00 AM"},
			{time.Hour, "runs out 11:00 AM"},
			{time.Hour, "may be out since 11:00 AM"},
			{90 * time.Minute, "may be out since 11:00 AM"},
		} {
			time.Sleep(tt.later)
			if header := strings.Join(headerText(m), "\n"); !strings.Contains(header, tt.says) || !strings.Contains(header, warnMark+"Codex") {
				t.Errorf("%s after the reading the header has no %q, or no warning of Codex:\n%s", time.Since(at), tt.says, header)
			}
		}
		// The words for a time that has passed are longer, and fit the header at every width.
		for width := 60; width <= 200; width++ {
			for _, line := range headerText(update(m, tea.WindowSizeMsg{Width: width, Height: 40})) {
				if ansi.StringWidth(line) > width {
					t.Fatalf("at %d columns a line of the header has %d:\n%s", width, ansi.StringWidth(line), line)
				}
			}
		}
		time.Sleep(time.Hour)
		if header := strings.Join(headerText(m), "\n"); strings.Contains(header, "may be out since") || strings.Contains(header, warnMark+"Codex") {
			t.Errorf("once the limit has reset the header still warns:\n%s", header)
		}
	})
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
		for i, want := range []string{"  5h   " + usageBar(8) + " 95% used", "  30d  " + usageBar(3) + " 40% used"} {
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
		{"a balance", usage.Limits{Balance: "$17.46 of credit left"}, "  $17.46 of credit left  Codex   \n", false},
		{"an old balance", usage.Limits{Balance: "$17.46 of credit left", At: time.Now().Add(-26 * time.Minute)}, "26m ago", false},
		{"a balance beside a limit", both, "  $5.00 of credit left", true},
		{"stopped", usage.Limits{Unknown: "signed out"}, "  limits not known: signed out  Codex   \n", false},
		{"stopped long ago", usage.Limits{Unknown: "signed out", At: time.Now().Add(-3 * time.Hour)}, "  limits not known: signed out  Codex   \n", false},
		{"stopped without a reason", usage.Limits{}, "  limits not known  Codex   \n", false},
		{"all reset", toldNow(ofWindow("Large", 9, 30*aDay, -time.Minute)), "  limits not known  Codex   \n", false},
		{"a long reason", usage.Limits{Unknown: strings.Repeat("no answer ", 20)}, "limits not known: no answ", false},
	} {
		for _, width := range []int{160, 130} {
			m := press(providersBoard(t, "Claude Codex", claude, codex), usageKey)
			m = tell(update(m, tea.WindowSizeMsg{Width: width, Height: 40}), claude, tt.limits)
			text := strings.Join(headerText(m), "\n")
			if !strings.Contains(text, tt.want) || strings.Contains(text, "%") != tt.bar || strings.Contains(text, "ago") != (tt.what == "an old balance") {
				t.Errorf("%s, at %d: no %q, or more than it, in:\n%s", tt.what, width, tt.want, text)
			}
			if !strings.Contains(closer(text), "SESSIONS 8  ! 3  * 2  + 1  o 1  \u2502  PROJECTS 4  ! 1  * 1  + 1  o 0") {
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
// first line, and under it the key for the next one, or another one that warns, in both views. Both have one column, whichever
// provider is up and whatever it says. No provider makes the header another height or moves what is
// beside the table or under it. A table that has room for one limit alone says under the name how
// many it leaves out, unless another provider warns.
func TestProvidersTakeTurnsInOneHeader(t *testing.T) {
	atHours(t, providersTakeTurns, widestHours...)
}

func providersTakeTurns(t *testing.T) {
	week, month := ofWindow("All models", 59, 7*aDay, 2*aDay), ofWindow("All models", 9, 30*aDay, 15*aDay)
	fable, hours := week, ofWindow("5h", 42, 5*time.Hour, 2*time.Hour)
	fable.Name = "Fable"
	amp, stopped := usage.Limits{Balance: "$17.46 of credit left"}, usage.Limits{Unknown: "signed out"}
	names := []string{"Claude", "Codex", "Cursor", "Amp"} // as usageKey goes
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
			m = update(tell(m, tt.claude, toldNow(month), stopped, amp), tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			for _, view := range []view{sessionsView, projectsView} {
				m.show(view)
				height := map[bool]int{true: 4, false: tt.height}[view == sessionsView]
				under := func(m model) string {
					return strings.Join(strings.Split(ansi.Strip(m.render()), "\n")[m.headerHeight():], "\n")
				}
				below, filters := under(m), viewsText(m)
				for _, name := range names {
					lines := headerText(m)
					place := usageKey + " next"
					if name != "Claude" && len(tt.claude.Each) > 0 {
						place = warnMark + "Claude"
					}
					// The column has room for the widest of the names and for how many are left out, and in a
					// tight header for the mark of a provider only when that one warns.
					column := len(warnMark + "Claude")
					if len(tt.claude.Each) == 0 && m.spaced().padding == tightPad {
						column = len("+1 more")
					}
					top := max(0, slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, name) }))
					side := func(line int) string {
						return ansi.Cut(lines[top+line], size[0]-closeGap-column, size[0])
					}
					if got := side(0); got != fmt.Sprintf(" %-*s", column, name) || strings.Count(strings.Join(lines, ""), name) != 1 {
						t.Errorf("%s, %v, view %d: the first line ends in %q, want %s there alone:\n%s", tt.what, size, view, got, name, strings.Join(lines, "\n"))
					}
					if got := strings.TrimRight(side(1), " "); got != " "+place && got != "" && !strings.HasPrefix(got, " +") {
						t.Errorf("%s, %v, view %d: %q is under %s, want %s:\n%s", tt.what, size, view, got, name, place, strings.Join(lines, "\n"))
					}
					if size[0] >= 150 && !strings.Contains(lines[top+1], place) {
						t.Errorf("%s, %v, view %d: gave way to one limit:\n%s", tt.what, size, view, strings.Join(lines, "\n"))
					}
					if m.headerHeight() != height || under(m) != below || view == projectsView && viewsText(m) != filters {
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
// ends at the right end, and what a limit is about to do has the color of the limit. The shares line
// up on the right, each with a muted word after it, and have the color of what is used, as the bar has.
func TestTheUsageTable(t *testing.T) { atHours(t, usageTable, widestHours...) }

func usageTable(t *testing.T) {
	now := time.Now()
	hours, week, fable := ofWindow("5h", 38, 5*time.Hour, 3*time.Hour-90*time.Second), ofWindow("All models", 41, 7*aDay, 3*aDay), ofWindow("Fable", 5, 7*aDay, 3*aDay)
	short := func(l usage.Limit) string { return clock(l.Resets, now) }
	early := ofWindow("Large", 0, 30*aDay, 29*aDay)
	spent := ofWindow("All models", 100, 7*aDay, 3*aDay)
	soon := ofWindow("Spark", 90, 5*time.Hour, 3*time.Hour)
	runs := outlook(soon, now, now)
	if !strings.HasPrefix(runs, runsOut) {
		t.Fatalf("the limit that runs out says %q", runs)
	}
	codex := weekOf("All models", 1)
	for _, tt := range []struct {
		what   string
		limits usage.Limits
		want   []string // the lines, up to the column of the name
		warns  []hue    // of what is to come of each limit
		spent  []hue    // of the bar and the share of each limit
	}{
		{"as drawn", toldNow(hours, week, fable), []string{
			"5h     " + usageBar(3) + " 38% used\u2502tight until " + short(hours),
			"Week   " + usageBar(3) + " 41% used\u2502resets " + short(week),
			"Fable  " + usageBar(1) + "  5% used\u2502resets " + short(fable),
		}, []hue{straw, green, green}, []hue{green, green, green}},
		{"the rest that it can say", toldNow(early, spent, soon), []string{
			"Large 30d  " + usageBar(0) + "   0% used\u2502resets " + short(early),
			"Week       " + usageBar(8) + " 100% used\u2502resets " + short(spent),
			"Spark 5h   " + usageBar(7) + "  90% used\u2502" + runs + ", back " + short(soon),
		}, []hue{green, red, red}, []hue{green, red, red}},
		{"those that warn come first of too many", toldNow(week, fable, early, soon, hours), []string{
			"Spark 5h  " + usageBar(7) + " 90% used\u2502" + runs + ", back " + short(soon),
			"5h        " + usageBar(3) + " 38% used\u2502tight until " + short(hours),
			"Week      " + usageBar(3) + " 41% used\u2502resets " + short(week),
			"Fable     " + usageBar(1) + "  5% used\u2502resets " + short(fable),
		}, []hue{red, straw, green, green}, []hue{red, green, green, green}},
	} {
		const width = 190
		board := update(providersBoard(t, "Claude Codex", tt.limits, codex), tea.WindowSizeMsg{Width: width, Height: 40})
		board.background = color.Black
		widest := 0
		for _, line := range tt.want {
			widest = max(widest, ansi.StringWidth(line))
		}
		side := []string{"Claude", "u next", "", ""}
		if len(tt.limits.Each) > len(tt.want) {
			side[2] = "+1 more"
		}
		for _, view := range []view{sessionsView, projectsView} {
			board.show(view)
			cells := screenCells(board.render())
			for i, want := range tt.want {
				var got strings.Builder
				line := cells[i][width-widest-2*usageGap-len(warnMark+"Claude"):]
				for _, c := range line {
					got.WriteString(c.text)
				}
				full := "  " + want + strings.Repeat(" ", widest-ansi.StringWidth(want)+usageGap) + fmt.Sprintf("%-8s", side[i])
				if got.String() != full {
					t.Errorf("%s, view %d: line %d is %q, want %q", tt.what, view, i, got.String(), full)
					continue
				}
				bar := usageGap + strings.IndexAny(want, "\u2501\u2500")
				share := usageGap + ansi.StringWidth(want[:strings.Index(want, "%")])
				ink, next := "", inkOf(slate.dark)
				if h := tt.spent[i]; h != green {
					ink = inkOf(h.dark)
				}
				if h := tt.warns[i]; h != green {
					next = inkOf(h.dark)
				}
				if strings.Contains(want, ", back ") {
					next = inkOf(slate.dark)
				}
				if used := usageGap + ansi.StringWidth(want[:strings.Index(want, "used")]); line[used].ink != inkOf(slate.dark) {
					t.Errorf("%s, view %d: line %d has the word after the share in %q", tt.what, view, i, line[used].ink)
				}
				if at := strings.Index(want, "\u2502"); line[usageGap+ansi.StringWidth(want[:at])].ink != inkOf(seam.dark) {
					t.Errorf("%s, view %d: line %d has a bar that is not in its own ink", tt.what, view, i)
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

// With room for fewer limits than there are, one that will run out is never left out for one that is
// only close, whatever their order.
func TestTheUsageTableKeepsTheLimitThatRunsOut(t *testing.T) {
	close, out := ofWindow("Close", 45, 7*aDay, 3*aDay+12*time.Hour), ofWindow("Out", 95, 7*aDay, aDay)
	for _, tt := range []struct {
		what   string
		limits []usage.Limit
		most   int
		want   []string
	}{
		{"one line", []usage.Limit{close, out}, 1, []string{"Out"}},
		{"four lines", []usage.Limit{close, close, close, close, out}, 4, []string{"Out", "Close", "Close", "Close"}},
		{"room for all", []usage.Limit{close, out}, 4, []string{"Close", "Out"}},
	} {
		rows, more := model{}.usageRows(toldNow(tt.limits...), time.Now(), tt.most)
		var got []string
		for _, r := range rows {
			got = append(got, r.name)
		}
		if !slices.Equal(got, tt.want) || more != len(tt.limits)-len(tt.want) {
			t.Errorf("%s: the table has %q and leaves out %d, want %q", tt.what, got, more, tt.want)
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
					if strings.Contains(line, "% used") || strings.Contains(line, "credit") {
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
				if tt.more != "" && !strings.Contains(m.header(), m.muted().Render(tt.more)) && !strings.Contains(m.header(), m.muted().Render(tt.more+" ")) {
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
			if got := strings.TrimSpace(ansi.Strip(row(room, nil, table[1], nil))); !strings.HasSuffix(got, fmt.Sprintf("+%d more", all-1)) {
				t.Errorf("%s, in %d columns: under the one limit is %q", tt.what, room, got)
			}
		}
		if warns := strings.Contains(fmt.Sprint(tt.limits.Each), "Close"); warns && !alone {
			t.Errorf("%s: no width has one limit alone", tt.what)
		}
	}
}

// What has no room beside the views and the filters leaves the usage table a column at a time: when a
// limit is back, the bars, what is to come where no limit warns, and then every line but the first. A limit that warns says what is to come of it for as long as there is room for its words.
// The columns come closer once the bars have gone, and a share is never without its word.
func TestTheUsageTableGivesWay(t *testing.T) {
	var hours []int
	for hour := range 24 {
		hours = append(hours, hour)
	}
	atHours(t, usageTableGivesWay, hours...)
}

func usageTableGivesWay(t *testing.T) {
	oneApart := regexp.MustCompile(`(?m)^\S+ \d+%`) // the longest name, with one space after it
	week := func(name string, used int) usage.Limit { return ofWindow(name, used, 7*aDay, 3*aDay) }
	for _, tt := range []struct {
		what   string
		limits usage.Limits
		says   string // of the limit that warns, if one does
		forms  []int  // those that some width has
	}{
		{"one runs out", toldNow(week("Large", 22), week("All models", 70)), runsOut, []int{0, 1, 2, 4, 5}},
		{"one is close", toldNow(week("Large", 22), week("All models", 50)), "tight until ", []int{1, 2, 4, 5}},
		{"all last", toldNow(week("All models", 41), week("Large", 22)), "", []int{1, 2, 3, 4, 5}},
	} {
		m := providersBoard(t, "Claude Codex", tt.limits, weekOf("All models", 1))
		was := 0
		seen, closer := map[int]bool{}, false
		for room := 90; room >= 0; room-- {
			lines := m.usageTable(func(int) int { return room })
			var text string
			for _, line := range lines {
				if spanWidth(line) > room || spanWidth(line) != spanWidth(lines[0]) {
					t.Fatalf("%s: in %d columns a line has %d", tt.what, room, spanWidth(line))
				}
				text += ansi.Strip(row(spanWidth(line), nil, line, nil)) + "\n"
			}
			if strings.Count(text, "%") != strings.Count(text, "% used") {
				t.Errorf("%s: in %d columns a share has no word:\n%s", tt.what, room, text)
			}
			if regexp.MustCompile(`used\x{2502} *(\n|Claude|u next|\+)|used\x{2502} |used +(resets|tight|runs)`).MatchString(text) {
				t.Errorf("%s: in %d columns a bar has nothing right after it, or is missing:\n%s", tt.what, room, text)
			}
			if close := oneApart.MatchString(text); close {
				if closer = true; strings.Contains(text, "\u2501") {
					t.Errorf("%s: in %d columns the bars stay and the gaps do not:\n%s", tt.what, room, text)
				}
			}
			form := 0 // how much has gone
			for i, gone := range []bool{!strings.Contains(text, ", back "), !strings.Contains(text, "\u2501"), !strings.Contains(text, "resets "), !strings.Contains(text, "Large"), lines == nil} {
				if gone {
					form = i + 1
				}
			}
			if form < was {
				t.Errorf("%s: in %d columns, after form %d:\n%s", tt.what, room, was, text)
			}
			if words := len(tt.says + "Wed 12 PM"); room >= usageGap+words+usageGap+len(warnMark+"Claude") && !strings.Contains(text, tt.says) {
				t.Errorf("%s: in %d columns the warning has no words:\n%s", tt.what, room, text)
			}
			was, seen[form] = form, true
		}
		if !closer {
			t.Errorf("%s: at no width do the columns come closer", tt.what)
		}
		for form := range 6 {
			if want := slices.Contains(tt.forms, form); seen[form] != want {
				t.Errorf("%s: a width has form %d: %v, want %v", tt.what, form, seen[form], want)
			}
		}
	}
}

// At every width that has the limits, a limit that warns says in words what is to come of it, and
// while another provider is up its name stands there, in the color of the worst of its limits.
func TestAWarningIsNeverOutOfSight(t *testing.T) { atHours(t, warningNeverOutOfSight, 0, 12, 22) }

func warningNeverOutOfSight(t *testing.T) {
	lasts, close, out := ofWindow("Fable", 22, 7*aDay, 3*aDay), ofWindow("All models", 50, 7*aDay, 3*aDay), ofWindow("All models", 70, 7*aDay, 3*aDay)
	for _, tt := range []struct {
		words string
		color hue
		each  []usage.Limit
	}{
		{"tight until ", straw, []usage.Limit{lasts, close}},
		{runsOut, red, []usage.Limit{close, lasts, out}},
	} {
		board := providersBoard(t, "Claude Codex Amp", toldNow(tt.each...), toldNow(lasts), usage.Limits{Balance: "$5.00 of credit left"})
		board.background = color.Black
		for _, view := range []view{sessionsView, projectsView} {
			board.show(view)
			hadBack := false
			for width := minMetersWidth; width <= 200; width++ {
				m := update(board, tea.WindowSizeMsg{Width: width, Height: 40})
				if text := strings.Join(headerText(m), "\n"); !strings.Contains(text, tt.words) || strings.Contains(text, warnMark+"Claude") {
					t.Errorf("view %d, %d columns: no %q, or a mark, with Claude up:\n%s", view, width, tt.words, text)
				} else if back := strings.Contains(text, ", back "); hadBack && !back {
					t.Errorf("view %d, %d columns: says less than a narrower header:\n%s", view, width, text)
				} else {
					hadBack = back
				}
				for range 2 {
					m = press(m, usageKey)
					if want := normal.Foreground(m.strong(tt.color)).Render(warnMark + "Claude"); !strings.Contains(m.header(), want) {
						t.Errorf("view %d, %d columns: Claude does not warn beside %s:\n%s", view, width, m.provider().Name, strings.Join(headerText(m), "\n"))
					}
				}
			}
		}
	}
}

// Where one limit alone has room, the rest is counted also while another provider warns, at every width
// and whether or not one of them warns itself.
func TestTheRestIsCountedBesideAWarning(t *testing.T) { atHours(t, restCountedBesideAWarning, 9, 12) }

func restCountedBesideAWarning(t *testing.T) {
	lasts, tight, out := ofWindow("5h", 5, 5*time.Hour, 2*time.Hour), ofWindow("Fable", 50, 7*aDay, 3*aDay), ofWindow("All models", 70, 7*aDay, 3*aDay)
	board := providersBoard(t, "Claude Codex", toldNow(lasts, out, tight), toldNow(out))
	for _, view := range []view{sessionsView, projectsView} {
		board.show(view)
		alone := 0
		for width := minMetersWidth; width <= 200; width++ {
			m := update(board, tea.WindowSizeMsg{Width: width, Height: 40})
			lines := headerText(m)
			text := strings.Join(lines, "\n")
			shown := strings.Count(text, usedWord)
			if shown == 1 {
				alone++
			}
			if (shown == 1) != strings.Contains(text, moreLimits(2)) || shown != 1 && shown != 3 || !strings.Contains(text, warnMark+"Codex") {
				t.Errorf("view %d, %d columns: %d limits of 3:\n%s", view, width, shown, text)
			}
		}
		if alone == 0 {
			t.Errorf("view %d: no width has one limit alone", view)
		}
	}
}

// The warning of another provider counts how many more of those that are not up warn, in the color of the
// one that it names: the worst, and the first by name among equals. It counts no limits, and not the one
// that is up.
func TestTheWarningCountsTheRest(t *testing.T) { atHours(t, warningCountsTheRest, 12) }

func warningCountsTheRest(t *testing.T) {
	lasts, tight, out := ofWindow("Fable", 5, 7*aDay, 3*aDay), ofWindow("All models", 50, 7*aDay, 3*aDay), ofWindow("All models", 70, 7*aDay, 3*aDay)
	quiet, near, over := toldNow(lasts), toldNow(tight, tight), toldNow(out)
	names := "Claude Cursor Gemini Quartz" // of one width, so that a quiet one has the same column
	for what, tt := range map[string]struct {
		limits []usage.Limits
		says   []string // under each that is up, empty where no other warns
		colors []hue
	}{
		"none":  {[]usage.Limits{quiet, quiet, quiet, quiet}, make([]string, 4), make([]hue, 4)},
		"one":   {[]usage.Limits{quiet, over, quiet, quiet}, []string{"! Cursor", "", "! Cursor", "! Cursor"}, []hue{red, {}, red, red}},
		"two":   {[]usage.Limits{near, over, quiet, quiet}, []string{"! Cursor", "! Claude", "! Cursor +1", "! Cursor +1"}, []hue{red, straw, red, red}},
		"three": {[]usage.Limits{near, over, near, quiet}, []string{"! Cursor +1", "! Claude +1", "! Cursor +1", "! Cursor +2"}, []hue{red, straw, red, red}},
	} {
		board := providersBoard(t, names, tt.limits...)
		board.background = color.Black
		for _, view := range []view{sessionsView, projectsView} {
			board.show(view)
			counted := 0
			for width := minMetersWidth; width <= 180; width++ {
				m := update(board, tea.WindowSizeMsg{Width: width, Height: 40})
				columns, numbers := map[int]bool{}, map[bool]bool{}
				for i, name := range strings.Fields(names) {
					text := strings.Join(headerText(m), "\n")
					full := tt.says[i]
					says, _, counts := strings.Cut(full, " +")
					if counts {
						numbers[strings.Contains(text, full)] = true
						if strings.Contains(text, full) {
							says, counted = full, counted+1
						}
					}
					if says == "" {
						if strings.Contains(text, warnMark+"C") {
							t.Errorf("%s warn, view %d, %d columns: a warning is under %s:\n%s", what, view, width, name, text)
						}
					} else if want, _ := strings.CutSuffix(normal.Foreground(m.strong(tt.colors[i])).Render(says), "\x1b[m"); !strings.Contains(m.header(), want) || strings.Contains(text, says+" +") {
						t.Fatalf("%s warn, view %d, %d columns: under %s is not %q:\n%s", what, view, width, name, says, text)
					}
					for line := range strings.SplitSeq(text, "\n") {
						if before, _, isIts := strings.Cut(line, name); isIts && !strings.HasSuffix(before, warnMark) {
							columns[ansi.StringWidth(before)] = true
						}
						if ansi.StringWidth(line) > width {
							t.Errorf("%s warn, view %d, %d columns: too wide: %q", what, view, width, line)
						}
					}
					m = press(m, usageKey)
				}
				if len(columns) != 1 || len(numbers) > 1 {
					t.Errorf("%s warn, view %d, %d columns: the names start in the columns %v, and a number shows: %v", what, view, width, columns, numbers)
				}
			}
			if most := strings.Count(strings.Join(tt.says, ""), " +") * (180 - minMetersWidth + 1); (counted > 0) != (most > 0) || most > 0 && counted == most {
				t.Errorf("%s warn, view %d: a number shows %d times of %d", what, view, counted, most)
			}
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
	long := usage.Limits{Unknown: "codex app-server gave an answer that this version of rex-proj cannot read"}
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

// withMore returns a board with 80 more projects, each with a session, so that no count in the header
// has a single digit.
func withMore(m model) model {
	look := listLook()
	for _, p := range m.providers {
		look.limits = append(look.limits, p.limits)
	}
	m.all = slices.Clone(m.all)
	for i := range 80 {
		id := fmt.Sprint("more", i)
		look.sessions[id] = sessions.OpenSession{Label: id, State: string([]state{stateAsks, stateUnread, stateWorking, stateIdle}[i%4])}
		m.all = append(m.all, project.Project{Name: fmt.Sprintf("P-%d more", 100+i), Dir: id, Status: "active", Session: id})
	}
	return update(m, look)
}

// Every provider has its name in the header, and under it the key for the next one or the name of
// one that warns, from minMetersWidth on, whatever it can
// say, whatever is lit, and however many digits the counts have.
func TestNoProviderIsLeftOut(t *testing.T) {
	t.Parallel()
	full := toldNow(ofWindow("5h", 42, 5*time.Hour, 2*time.Hour), ofWindow("All models", 59, 7*aDay, 38*time.Hour))
	old, credit := full, usage.Limits{Balance: "$17.46 of credit left"}
	old.At, old.Unknown = time.Now().Add(-26*time.Minute), "signed out"
	oldCredit := credit
	oldCredit.At, oldCredit.Unknown = old.At, old.Unknown
	for what, limits := range map[string][]usage.Limits{
		"a balance": {full, full, credit}, "signed out": {full, full, {Unknown: "signed out"}},
		"nothing known": {full, {}, {}}, "old": {old, old, oldCredit},
	} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			board := onItsOwn(headerFrame{limits: limits}.board(t))
			for _, board := range []model{board, withMore(board)} {
				for width := minMetersWidth; width <= 140; width += 3 {
					for lit := range 2 * filters {
						m := board
						m.width, m.height, m.view = width, 40, sessionsView
						if m.goToGroup(group(lit)); lit >= filters {
							m.view, m.filter = projectsView, lit-filters
						}
						for i, name := range []string{"Claude", "Codex", "Amp"} {
							m.shown = name
							if lines := headerText(m); !strings.Contains(strings.Join(lines, "\n"), name) || i > 0 && what != "old" && !strings.Contains(strings.Join(lines, "\n"), usageKey+" next") && !strings.Contains(strings.Join(lines, "\n"), warnMark) {
								t.Fatalf("%d columns, view %d, count %d: %s is not in the header:\n%s", width, m.view, lit, name, strings.Join(lines, "\n"))
							}
						}
					}
				}
			}
		})
	}
}

// usageApart checks that the header has a usage table wherever one can be, apart from the names beside
// it.
func usageApart(t *testing.T, m model) {
	t.Helper()
	lines, end := headerText(m), m.headRow().end
	beside := func(line int) string { return ansi.Cut(lines[line], end, m.width) }
	rest := beside(viewRow)
	told := strings.TrimSpace(beside(0)+rest) != ""
	if told != (m.width >= minMetersWidth) || told && !strings.HasPrefix(rest, "  ") {
		t.Errorf("%d columns: there are limits: %v:\n%s", m.width, told, strings.Join(lines, "\n"))
	}
}

// What the header leaves out for want of room is never what is lit, nor the name of the view that is up
// for the limits or the categories alone, nor these while it has the other view.
func TestWhatTheHeaderKeeps(t *testing.T) {
	t.Parallel()
	full := headerFrames()[9]
	board := onItsOwn(full.board(t))
	for i := range 95 {
		s := board.sessions[0]
		s.id = fmt.Sprintf("another-%d", i)
		board.sessions = append(board.sessions, s)
	}
	board.show(projectsView)
	board.setFilter(needsYou)
	several := inCategories(board, "personal", "work")
	for width := 24; width <= 200; width++ {
		for _, height := range []int{12, 40} {
			for _, m := range []model{board, several} {
				m.width, m.height = width, height
				row := m.headRow()
				if !slices.ContainsFunc(row.chips, func(c chip) bool { return c.filter == needsYou && c.lit }) {
					t.Errorf("%dx%d: the filter that is on is not in the header: %+v", width, height, row.chips)
				}
				if names, _, _ := m.categoryLine(); len(row.names) == 2 && m.listsCategories() && names == nil {
					t.Errorf("%dx%d: the header has the other view and no categories", width, height)
				}
				if m.spaced().layRow(cutOther).end <= width && len(row.names) == 0 {
					t.Errorf("%dx%d: the header has room for the name of the view that is up, and has %+v", width, height, row)
				}
				if m.show(sessionsView); slices.ContainsFunc(m.headRow().chips, func(c chip) bool { return c.lit && c.view == projectsView }) {
					t.Errorf("%dx%d: a filter is lit while the sessions are up", width, height)
				}
			}
		}
	}
}

// The footer has the words for the marks, and for the filter that is on, as the header has marks alone.
func TestTheFooterHasTheWordsForTheMarks(t *testing.T) {
	const marks = " ! needs you  * working  + unread  o idle "
	m := onProjects(providersBoard(t, "Claude", usage.Limits{}))
	m.setFilter(needsYou)
	for width := 40; width <= 60; width++ {
		m.width = width
		lines := strings.Split(ansi.Strip(m.footer(strings.Repeat("name ", 20))), "\n")
		if has := strings.Contains(lines[0], marks); has != (width >= ansi.StringWidth(marks)+4) || ansi.StringWidth(lines[0]) != width {
			t.Errorf("%d columns: the line over the footer is %q", width, lines[0])
		}
		if !strings.HasPrefix(lines[1], "name ") || !strings.HasSuffix(lines[1], "...   only ! needs you 1 (tab)") || ansi.StringWidth(lines[1]) > width {
			t.Errorf("%d columns: the footer says %q", width, lines[1])
		}
	}
}

// The row of the views has the counts of the one that is up at every width, and two spaces before
// the usage table. What goes, goes in one order: the counts of the other view, that view, and the
// name of the one that is up. A click on either end of a count puts its view up with its group
// or its filter, and one on a name puts that view up with every project.
func TestTheCountsStayAtEveryWidth(t *testing.T) {
	t.Parallel()
	const sessions, projects = "SESSIONS 8  ! 3  * 2  + 1  o 1", "PROJECTS 4  ! 1  * 1  + 1  o 0"
	forms := map[view][]string{}
	for _, v := range []view{sessionsView, projectsView} {
		forms[v] = []string{sessions + "  \u2502  " + projects}
		if v == sessionsView {
			forms[v] = append(forms[v], sessions+"  \u2502  PROJECTS 4", sessions, strings.TrimPrefix(sessions, "SESSIONS 8  "))
		} else {
			forms[v] = append(forms[v], "SESSIONS 8  \u2502  "+projects, projects, strings.TrimPrefix(projects, "PROJECTS 4  "))
		}
	}
	for _, f := range headerFrames() {
		for what, categories := range map[string][]string{"no category": nil, "a category": {"personal"}, "more of them": {"personal", "work"}} {
			if f.view == sessionsView && categories != nil {
				continue
			}
			t.Run(f.name+", "+what, func(t *testing.T) {
				t.Parallel()
				board := f.board(t)
				if categories != nil {
					board = inCategories(board, categories...)
				}
				board = onItsOwn(board)
				was := map[int]int{12: 4, 40: 4}
				for width := ansi.StringWidth("! 3  * 2  + 1  o 1") + 2*pillPad; width <= 200; width++ {
					if width == minMetersWidth {
						was[40] = 4 // the usage comes in, which takes the room of others
					}
					for _, height := range []int{12, 40} {
						m := board
						m.width, m.height = width, height
						line := strings.Split(ansi.Strip(m.header()), "\n")[namesRow(m)]
						row := m.headRow()
						got, hasCategory := strings.CutSuffix(closer(ansi.Cut(line, 0, row.end)), "  in personal")
						form := slices.Index(forms[f.view], got)
						if form < 0 || form > was[height] || ansi.StringWidth(line) != width || hasCategory && (what != "a category" || form > 0) {
							t.Fatalf("%dx%d: the row is %q after form %d, in %q", width, height, got, was[height], line)
						}
						another := form != was[height]
						was[height] = form
						if !m.short() {
							usageApart(t, m)
						}
						if !another && width%10 != 0 {
							continue // the clicks land as on the last board
						}
						for _, c := range row.chips {
							for _, x := range []int{c.x, c.end() - 1} {
								on, _ := m.click(x, namesRow(m))
								if on.view != c.view || c.view == sessionsView && (on.groupAt(on.row()) != c.group || len(on.rows) != 8) || c.view == projectsView && c.count > 0 && on.filter != c.filter {
									t.Errorf("%dx%d: a click on %q puts view %d up with filter %d", width, height, c.text, on.view, on.filter)
								}
							}
						}
						for _, name := range row.names {
							for _, x := range []int{name.x, name.x + ansi.StringWidth(name.text) - 1} {
								from := m
								from.setFilter(working)
								if on, _ := from.click(x, namesRow(m)); on.view != name.view || (on.filter == everything) != (m.view == projectsView && name.view == projectsView) {
									t.Errorf("%dx%d: a click on %q puts view %d up with filter %d", width, height, name.text, on.view, on.filter)
								}
							}
						}
					}
				}
				if was[12] != 0 || was[40] != 0 {
					t.Errorf("the widest terminal lacks some of the row: %v", was)
				}
			})
		}
	}
}

// The pill of the view that is up and that of a lit count have an empty column between them and
// around them, on each of their lines, at both paddings, on a rounded short header and at every
// width. What is lit moves nothing. From 120 columns on, neither does the view, the provider nor a
// count under 100.
func TestTwoPillsNeverTouch(t *testing.T) {
	t.Parallel()
	limits := toldNow(ofWindow("5h", 38, 5*time.Hour, time.Hour), ofWindow("All models", 41, 7*aDay, 2*aDay))
	plain := onItsOwn(providersBoard(t, "Claude Codex", limits, toldNow(ofWindow("All models", 9, 30*aDay, 15*aDay))))
	many := withMore(plain)
	if got, want := viewsText(many), "SESSIONS 88  ! 23  * 22  + 21  o 21  \u2502  PROJECTS 84  ! 21  * 21  + 21  o 20"; got != want {
		t.Fatalf("the row is %q, want %q", got, want)
	}
	everyCategory := inCategories(plain, "personal", "work")
	everyCategory.category = project.All
	for what, boards := range map[string][]model{"no category": {plain, many}, "a category": {inCategories(plain, "personal")},
		"categories": {inCategories(plain, "personal", "work")}, "all of them": {everyCategory}} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			for i, board := range boards {
				boards[i] = onItsOwn(board)
			}
			pillsApart(t, boards)
		})
	}
}

// pillsApart checks boards that differ in their counts alone.
func pillsApart(t *testing.T, boards []model) {
	places := func(row headRow) (at []int) {
		for _, name := range row.names {
			at = append(at, name.x)
		}
		return at
	}
	paddings := map[int]bool{}
	for width := 24; width <= 200; width += 4 {
		for _, height := range []int{12, 40} {
			same := places(update(boards[0], tea.WindowSizeMsg{Width: width, Height: height}).headRow())
			for n, board := range boards {
				for turn := range 4 {
					m := update(board, tea.WindowSizeMsg{Width: width, Height: height})
					v := []view{sessionsView, projectsView}[turn%2]
					m.show(v)
					m.shown, m.opts.Rounded = []string{"Claude", "Codex"}[turn/2], turn/2 == 1
					var was []int
					for lit := range 4 {
						if v == sessionsView {
							m.goToGroup(group(lit))
						} else {
							m.filter = needsYou + filter(lit)
						}
						paddings[m.spaced().padding] = true
						row := m.headRow()
						at := places(row)
						if width >= 120 && !slices.Equal(at, same) {
							t.Fatalf("%dx%d, board %d, view %d, provider %d: the names are at %v, want %v", width, height, n, v, turn/2, at, same)
						}
						var pills [][2]int
						for _, name := range row.names {
							if name.view == v {
								pills = append(pills, [2]int{name.x, name.x + ansi.StringWidth(name.text)})
							}
						}
						for _, c := range row.chips {
							if at = append(at, c.x); c.lit {
								pills = append(pills, [2]int{c.x, c.end()})
							}
						}
						if was != nil && !slices.Equal(at, was) {
							t.Fatalf("%dx%d, view %d: with count %d lit the parts are at %v, and were at %v", width, height, v, lit, at, was)
						}
						if was = at; len(pills) != min(1, len(row.names))+1 {
							t.Fatalf("%dx%d, view %d: %d pills", width, height, v, len(pills))
						}
						drawn := strings.Split(m.header(), "\n")
						lines := screenCells(strings.Join(drawn[:min(len(drawn), viewRow+2)], "\n"))
						for y := range lines {
							for _, pill := range pills {
								for _, x := range []int{pill[0] - 1, pill[1]} {
									if x >= 0 && x < len(lines[y]) && (lines[y][x].text != " " || lines[y][x].ground != "") {
										t.Fatalf("%dx%d, view %d, count %d: %+v is against a pill in column %d of line %d:\n%s", width, height, v, lit, lines[y][x], x, y, ansi.Strip(m.header()))
									}
								}
							}
						}
					}
				}
			}
		}
	}
	if len(paddings) != 2 {
		t.Errorf("the boards had the paddings %v alone", paddings)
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
		"three providers": {old(toldNow(hours, week, fable)), old(toldNow(ofWindow("All models", 9, 7*aDay, 2*aDay))), old(usage.Limits{Balance: "$5.00 of credit left"})},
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
						// blank is the room left of the age, past the row of the views on its line.
						blank := func(before string, line int) int {
							if line == viewRow {
								return ansi.StringWidth(before) - usageGap - m.headRow().end
							}
							return len(before) - len(strings.TrimRight(before, " ")) - usageGap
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
			from, first, last := m.headRow().end, -1, -1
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

// The bar and the share of a limit go by what is used alone, on a dark terminal and on a light one:
// plain up to 74%, the yellow of a limit that is tight from 75%, and red from 90%, whether the limit will
// run out, be tight or last. The words after the rule have the color of what is to come.
func TestTheBarAndTheShareGoByWhatIsUsed(t *testing.T) {
	for _, background := range []color.Color{color.Black, color.White} {
		for used, spent := range map[int]hue{24: green, 25: green, 74: green, 75: straw, 80: straw, 89: straw, 90: red, 92: red} {
			for _, left := range []time.Duration{4 * time.Hour, 216 * time.Minute, 6 * time.Minute} {
				l := ofWindow("5h", used, 5*time.Hour, left)
				m := providersBoard(t, "Claude", toldNow(l))
				m.background = background
				want, next := "", inkOf(m.strong(slate))
				if spent != green {
					want = inkOf(m.strong(spent))
				}
				if h := verdict(l, time.Now()); h != green {
					next = inkOf(m.strong(h))
				}
				var line []cell
				for _, cells := range screenCells(m.render())[:m.headerHeight()] {
					if at := slices.IndexFunc(cells, func(c cell) bool { return c.text == "%" }); at > 0 {
						line = cells
					}
				}
				bar := slices.IndexFunc(line, func(c cell) bool { return c.text == "\u2501" })
				share := slices.IndexFunc(line, func(c cell) bool { return c.text == "%" })
				rule := share + slices.IndexFunc(line[max(share, 0):], func(c cell) bool { return c.text == thenMark })
				if bar < 0 || share < 0 || rule < share {
					t.Fatalf("%d%% used, %v left: the table has no bar, share or rule:\n%s", used, left, ansi.Strip(m.header()))
				}
				if line[bar].ink != want || line[share-1].ink != want || line[share].ink != want || line[rule+1].ink != next {
					t.Errorf("on %v, %d%% used, %v left: the bar is in %q and the share in %q, want %q; what is to come is in %q, want %q",
						background, used, left, line[bar].ink, line[share].ink, want, line[rule+1].ink, next)
				}
			}
		}
	}
}
