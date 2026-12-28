package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/usage"
)

const aDay = 24 * time.Hour

// headerText returns the lines of the header, without colors.
func headerText(m model) []string {
	return strings.Split(ansi.Strip(m.render()), "\n")[:m.headerHeight()]
}

// ofWindow returns a limit of a window of this length, of which this much is left.
func ofWindow(name string, used int, window, left time.Duration) usage.Limit {
	return usage.Limit{Name: name, Used: used, Resets: time.Now().Add(left + 30*time.Second), Window: window}
}

// toldNow returns limits that a provider has just told of.
func toldNow(each ...usage.Limit) usage.Limits {
	return usage.Limits{At: time.Now(), Looked: time.Now(), Each: each}
}

func TestWindowName(t *testing.T) {
	for w, want := range map[time.Duration]string{
		0:                           "",
		-time.Hour:                  "",
		30 * time.Minute:            "30-minute",
		5 * time.Hour:               "5-hour",
		299 * time.Minute:           "5-hour",
		aDay:                        "24-hour",
		7 * aDay:                    "Weekly",
		7*aDay - time.Minute:        "Weekly",
		30 * aDay:                   "30-day",
		30*aDay - time.Minute:       "30-day",
		2*aDay - time.Nanosecond:    "48-hour",
		2 * aDay:                    "2-day",
		2*time.Hour - time.Second:   "120-minute",
		2*time.Hour + 1*time.Second: "2-hour",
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

// The title has the length of the window, and a limit that is not under it has its own, once.
func TestLimitsAreNamedByTheirWindow(t *testing.T) {
	const month = 30 * aDay
	jan := func(left time.Duration) string { return time.Now().Add(left + 30*time.Second).Format("Jan 2") }
	for _, tt := range []struct {
		what   string
		limits []usage.Limit
		want   []string // in the header, in this order
		not    string
	}{
		{"one of 30 days", []usage.Limit{ofWindow("All models", 9, month, 15*aDay+11*time.Hour)},
			[]string{"30-day limit, resets " + jan(15*aDay+11*time.Hour), "  15d 11h left", "All models  \u2501", "  9%  (~18% at reset)"}, "Weekly"},
		{"the first tenth of one", []usage.Limit{ofWindow("All models", 9, month, 28*aDay)},
			[]string{"30-day limit", "  9%"}, "at reset"},
		{"Claude's of 5 hours", []usage.Limit{ofWindow("5h", 42, 5*time.Hour, 2*time.Hour), ofWindow("All models", 59, 7*aDay, 2*aDay)},
			[]string{" 5h          \u2501", "Weekly limit", "All models  \u2501"}, "5-hour"},
		{"another's of 5 hours", []usage.Limit{ofWindow("All models", 42, 5*time.Hour, 2*time.Hour), ofWindow("All models", 59, 7*aDay, 2*aDay)},
			[]string{" 5-hour: All models  \u2501", "Weekly limit", " All models          \u2501"}, "Weekly:"},
		{"two long ones", []usage.Limit{ofWindow("All models", 42, 7*aDay, 2*aDay), ofWindow("All models", 9, month, 15*aDay)},
			[]string{"Weekly limit", " All models          \u2501", " 30-day: All models  \u2501", "resets " + jan(15*aDay)}, "30-day limit"},
		{"named by its length alone", []usage.Limit{ofWindow("", 42, 5*time.Hour, 2*time.Hour)}, []string{" 5-hour  \u2501"}, ":  "},
		{"of a length not known", []usage.Limit{ofWindow("All models", 42, 0, 2*time.Hour)}, []string{" All models  \u2501", "42%  resets "}, "limit"},
	} {
		text := strings.Join(headerText(providersBoard(t, "Codex", toldNow(tt.limits...))), "\n")
		rest := text
		for _, want := range tt.want {
			_, after, ok := strings.Cut(rest, want)
			if !ok {
				t.Errorf("%s: no %q where it should be in:\n%s", tt.what, want, text)
				break
			}
			rest = after
		}
		if strings.Contains(text, tt.not) {
			t.Errorf("%s: there is %q in:\n%s", tt.what, tt.not, text)
		}
	}
}

// A limit without a known reset has its bar, and says nothing about one. One that has been
// reset is left out all the same.
func TestLimitWithoutAKnownReset(t *testing.T) {
	month := usage.Limit{Name: "All models", Used: 40, Window: 30 * aDay}
	hours := usage.Limit{Name: "5h", Used: 95, Window: 5 * time.Hour}
	ended := ofWindow("Ended", 7, 30*aDay, -time.Hour)
	bar := func(used int) string {
		return strings.Repeat("\u2501", used) + strings.Repeat("\u2500", meterWidth-used)
	}
	for _, width := range []int{160, 100} {
		m := update(providersBoard(t, "Codex", toldNow(hours, ended, month)), tea.WindowSizeMsg{Width: width, Height: 30})
		text := strings.Join(headerText(m), "\n")
		for _, want := range []string{"5h          " + bar(19) + "   95%  ", "30-day limit   ", "All models  " + bar(8) + "   40%  "} {
			if !strings.Contains(text, want) {
				t.Errorf("at %d, no %q in:\n%s", width, want, text)
			}
		}
		for _, not := range []string{"reset", "left", "Ended", "limit,"} {
			if strings.Contains(text, not) {
				t.Errorf("at %d, there is %q in:\n%s", width, not, text)
			}
		}
	}
	// One that has a reset tells of it under a title that has none.
	known := ofWindow("Large", 40, 30*aDay, 15*aDay)
	text := strings.Join(headerText(providersBoard(t, "Codex", toldNow(month, known))), "\n")
	if want := "40%  (~80% at reset)  resets " + known.Resets.Format("Jan 2"); !strings.Contains(text, want) {
		t.Errorf("no %q in:\n%s", want, text)
	}
	text = strings.Join(headerText(providersBoard(t, "Codex", toldNow(known, month))), "\n")
	if strings.Count(text, "resets ") != 1 {
		t.Errorf("not one reset, that of the title, in:\n%s", text)
	}
}

// What a provider tells in words has no bar, and one that has stopped is not known. The limits
// that have all been reset tell nothing.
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
		{"a balance", usage.Limits{Balance: "$17.46 of credit left"}, "$17.46 of credit left  \n", false},
		{"an old balance", usage.Limits{Balance: "$17.46 of credit left", At: time.Now().Add(-26 * time.Minute)}, "26m ago", false},
		{"a balance beside a limit", both, "$5.00 of credit left  ", true},
		{"stopped", usage.Limits{Unknown: "signed out"}, "limits not known: signed out  \n", false},
		{"stopped long ago", usage.Limits{Unknown: "signed out", At: time.Now().Add(-3 * time.Hour)}, "limits not known: signed out  \n", false},
		{"stopped without a reason", usage.Limits{}, "limits not known  \n", false},
		{"all reset", toldNow(ofWindow("Large", 9, 30*aDay, -time.Minute)), "limits not known  \n", false},
		{"a long reason", usage.Limits{Unknown: strings.Repeat("no answer ", 20)}, "limits not known: no answer no answer ", false},
	} {
		for _, width := range []int{160, 100, minMetersWidth} {
			m := press(providersBoard(t, "Claude Codex", claude, codex), usageKey)
			m = tell(update(m, tea.WindowSizeMsg{Width: width, Height: 40}), claude, tt.limits)
			text := strings.Join(headerText(m), "\n")
			if !strings.Contains(text, tt.want) || strings.Contains(text, "%") != tt.bar || strings.Contains(text, "ago") != (tt.what == "an old balance") {
				t.Errorf("%s, at %d: no %q, or more than it, in:\n%s", tt.what, width, tt.want, text)
			}
			if !strings.Contains(text, "SESSIONS 8   PROJECTS 4  ") {
				t.Errorf("%s, at %d: the views are cut off:\n%s", tt.what, width, text)
			}
		}
	}
	// With no other provider there is nothing to tell it from, and the header is without it.
	alone := tell(providersBoard(t, "Claude", claude), usage.Limits{Unknown: "signed out"})
	if text := strings.Join(headerText(alone), "\n"); strings.Contains(text, "not known") {
		t.Errorf("one provider alone:\n%s", text)
	}
}

// Among several providers the first line has the name and the place of the one that is up, in
// both views, and no provider makes the header another height or moves what is under it.
func TestProvidersTakeTurnsInOneHeader(t *testing.T) {
	week, month := ofWindow("All models", 59, 7*aDay, 2*aDay), ofWindow("All models", 9, 30*aDay, 15*aDay)
	fable, hours := week, ofWindow("5h", 42, 5*time.Hour, 2*time.Hour)
	fable.Name = "Fable"
	amp, stopped := usage.Limits{Balance: "$17.46 of credit left"}, usage.Limits{Unknown: "signed out"}
	names := []string{"Claude", "Codex", "Amp", "Cursor"}
	for _, tt := range []struct {
		what         string
		claude       usage.Limits
		wide, narrow int // how many lines the header has over the list
	}{
		{"two limits", toldNow(week, fable), 6, 5},
		{"all three", toldNow(hours, week, fable), 7, 6},
		{"one limit", toldNow(week), 5, 4},
		{"nothing longer than a line", amp, 3, 3},
	} {
		for _, size := range [][2]int{{160, 40}, {130, 36}, {100, 30}, {minMetersWidth, minHeight}} {
			codex := toldNow(month)
			want := tt.wide
			if size[1] < minRoomyHeight {
				want = tt.narrow
			}
			if tt.what == "nothing longer than a line" {
				codex = amp
				if size[1] >= minRoomyHeight {
					want++ // the empty line over the views
				}
			}
			m := providersBoard(t, strings.Join(names, " "), tt.claude, codex, amp, amp)
			m = update(tell(m, tt.claude, codex, amp, stopped), tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			for _, view := range []view{sessionsView, projectsView} {
				m.show(view)
				under := func(m model) string {
					return strings.Join(strings.Split(ansi.Strip(m.render()), "\n")[m.headerHeight():], "\n")
				}
				height, rest := m.headerHeight(), under(m)
				if view == sessionsView && height != want {
					t.Errorf("%s, %v: the header has %d lines, want %d", tt.what, size, height, want)
				}
				for i, name := range names {
					lines := headerText(m)
					tag := fmt.Sprintf("%s %d/%d  ", name, i+1, len(names))
					if text := strings.Join(lines, "\n"); !strings.Contains(lines[0], tag) || strings.Count(text, "/4 ") != 1 {
						t.Errorf("%s, %v, view %d: no %q on the first line, or another:\n%s", tt.what, size, view, tag, text)
					}
					if m.headerHeight() != height || under(m) != rest {
						t.Errorf("%s, %v, view %d: %s has a header of %d lines, want %d, or moves what is under it", tt.what, size, view, name, m.headerHeight(), height)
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

// The name and the place of a provider end in the same column whichever is up and whatever it
// tells, over its limits and with nothing after them. An age comes before the name.
func TestTheNameStaysWhereItIs(t *testing.T) {
	week := ofWindow("All models", 59, 7*aDay, 2*aDay)
	fable, hours := week, ofWindow("5h", 42, 5*time.Hour, 2*time.Hour)
	fable.Name = "Fable"
	month := toldNow(ofWindow("All models", 9, 30*aDay, 15*aDay))
	old, oldCredit := month, usage.Limits{At: time.Now().Add(-3 * time.Hour), Balance: "$5.00 of credit left"}
	old.At = time.Now().Add(-26 * time.Minute)
	names := []string{"Claude", "Codex", "Amp", "Cursor", "Gemini", "Pi", "Zed"}
	tells := []usage.Limits{toldNow(hours, week, fable), month, {Balance: "$17.46 of credit left"}, {Unknown: "signed out"}, {}, old, oldCredit}
	ages := []string{"", "", "", "", "", "26m ago   ", "3h ago   "}
	before := make([]usage.Limits, len(names))
	for i := range before {
		before[i] = weekOf("All models", 1)
	}
	board := tell(providersBoard(t, strings.Join(names, " "), before...), tells...)
	for _, view := range []view{sessionsView, projectsView} {
		board.show(view)
		for _, width := range []int{minMetersWidth, 91, 100, 129, minWordsWidth, 160, 200} {
			for _, height := range []int{minHeight, 30, minRoomyHeight} {
				m := update(board, tea.WindowSizeMsg{Width: width, Height: height})
				for i, name := range names {
					first := strings.Split(ansi.Strip(m.header()), "\n")[0]
					tag := fmt.Sprintf("%s%s %d/%d", ages[i], name, i+1, len(names))
					if at := strings.Index(first, tag); at < 0 || ansi.StringWidth(first[:at]+tag) != width-len(metersMargin) || !strings.HasSuffix(first[:at], "  ") {
						t.Errorf("view %d, %dx%d: %q does not end in column %d: %q", view, width, height, tag, width-len(metersMargin), first)
					}
					m = press(m, usageKey)
				}
			}
		}
	}
}

// With one provider the header has its limits and nothing that tells it from another: these are
// all the cells of it.
func TestOneProviderHasAHeaderOfItsLimitsAlone(t *testing.T) {
	all := ofWindow("All models", 59, 7*aDay, 38*time.Hour)
	fable, hours := all, ofWindow("5h", 42, 5*time.Hour, 2*time.Hour)
	fable.Name, fable.Used = "Fable", 12
	title, own := "Weekly limit, resets "+all.Resets.Format("Mon 3 PM"), "  resets "+clock(hours.Resets, time.Now())
	every := "8 sessions open   ! needs you 3   + unread 1   * working 2   o idle 1   ? unknown 1"
	bar := func(used, later int) string {
		return strings.Repeat("\u2501", used) + strings.Repeat("\u2504", later) + strings.Repeat("\u2500", meterWidth-used-later)
	}
	for _, tt := range []struct {
		width, height int
		limits        []usage.Limit
		counts        string
		right         []string // of each line of the header, with a tab where the room goes
	}{
		{160, 40, []usage.Limit{all, fable}, every, []string{
			"",
			title + "\t  1d 14h left",
			"",
			"All models  " + bar(12, 4) + "   59%  (~76% at reset)",
			"Fable       " + bar(3, 0) + "   12%  (~15% at reset)",
			"",
		}},
		{160, 40, []usage.Limit{hours, all, fable}, every, []string{
			"5h          " + bar(9, 5) + "   42%  (~70% at reset)" + own,
			title + "\t  1d 14h left",
			"",
			"All models  " + bar(12, 4) + "   59%  (~76% at reset)",
			"Fable       " + bar(3, 0) + "   12%  (~15% at reset)",
			"",
		}},
		{100, 30, []usage.Limit{all, fable}, "8 sessions open   ! needs you 3   + unread 1", []string{
			"",
			title + "\t  1d 14h left",
			"All models  " + bar(12, 4) + "   59%",
			"Fable       " + bar(3, 0) + "   12%",
			"",
		}},
	} {
		m := update(providersBoard(t, "Claude", toldNow(tt.limits...)), tea.WindowSizeMsg{Width: tt.width, Height: tt.height})
		left := make([]string, len(tt.right))
		left[m.viewRow()], left[m.viewRow()+1] = "SESSIONS 8   PROJECTS 4", tt.counts
		widest := 0
		for _, right := range tt.right {
			widest = max(widest, ansi.StringWidth(strings.Replace(right, "\t", "", 1)))
		}
		var want []string
		for i, right := range tt.right {
			right = strings.Replace(right, "\t", strings.Repeat(" ", widest-ansi.StringWidth(strings.Replace(right, "\t", "", 1))), 1)
			end := ""
			if right != "" {
				end = right + strings.Repeat(" ", widest-ansi.StringWidth(right)) + metersMargin
			}
			want = append(want, ansi.Strip(row(tt.width, nil, []span{{strings.TrimRight(left[i], " "), normal}}, []span{{end, normal}})))
		}
		want[len(want)-1] = "" // the one under the header is not filled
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

// headerFrames has a frame for each thing that a provider can tell. All figures are made up.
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

// board returns the board of a frame. Every provider has told of its limits before.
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

// filterLine returns the filters as a line has them that is this wide, with this one on: whole,
// and less those that go first.
func filterLine(m model, on filter, width int) string {
	texts := map[filter]string{everything: " All 4 ", open: " Open 3 ", working: " Working 1 ", unread: " 1 unread ", needsYou: " 1 needs you "}
	line := func() string {
		var shown []string
		for f := range filters {
			if texts[f] != "" {
				shown = append(shown, texts[f])
			}
		}
		return strings.Join(shown, " ")
	}
	for _, f := range []filter{open, working, unread, everything, needsYou} {
		if ansi.StringWidth(line()) > width && f != on {
			texts[f] = ""
		}
	}
	return line()
}

// The limits have two spaces before them at every width, and beside them are as many of the
// counts and of the filters as fit, all of them whole.
func TestNothingTouchesTheLimits(t *testing.T) {
	const gap = "  "
	check := func(t *testing.T, name string, m model, whole []string) {
		t.Helper()
		lines, meters := strings.Split(ansi.Strip(m.header()), "\n"), m.meters()
		if m.view == projectsView {
			room := m.width
			if at := m.chipRow(); at < len(meters) && meters[at] != nil {
				room -= spanWidth(meters[at]) + len(metersMargin) + len(gap)
			}
			if got, want := ansi.Truncate(lines[m.chipRow()], room, ""), filterLine(m, m.filter, room); strings.TrimRight(got, " ") != strings.TrimRight(want, " ") || !strings.Contains(got, " 1 needs you ") {
				t.Errorf("%s: the filters are %q, want %q", name, got, want)
			}
		}
		for i, meter := range meters {
			if meter == nil {
				continue
			}
			left := ansi.Truncate(lines[i], m.width-spanWidth(meter)-len(metersMargin), "")
			if ansi.StringWidth(lines[i]) != m.width || !strings.HasSuffix(left, gap) {
				t.Errorf("%s: line %d has no gap before the limits: %q", name, i, lines[i])
			}
			if i == m.viewRow()+1 {
				fits := slices.IndexFunc(whole, func(s string) bool { return ansi.StringWidth(s+gap) <= ansi.StringWidth(left) })
				if got := strings.TrimRight(left, " "); fits < 0 || got != whole[fits] {
					t.Errorf("%s: the counts are not the whole ones that fit: %q", name, lines[i])
				}
			}
			if i == m.viewRow() && !strings.HasPrefix(left, "SESSIONS 8   PROJECTS 4"+gap) {
				t.Errorf("%s: a view is cut: %q", name, lines[i])
			}
		}
	}
	for _, f := range headerFrames() {
		list := f.board(t)
		if list.view == projectsView {
			continue // its limits are those of another frame, whose projects are drawn below
		}
		var whole []string // the counts, and then less and less of the last ones
		for spans := list.counts(); len(spans) > 0; spans = spans[:max(0, len(spans)-2)] {
			whole = append(whole, ansi.Strip(row(spanWidth(spans), nil, spans, nil)))
		}
		projects := onProjects(list)
		for _, b := range []struct {
			what string
			m    model
			on   map[int]filter // the filter that is on, by the height
		}{
			{"sessions", list, map[int]filter{30: everything, 40: everything}},
			{"projects", projects, map[int]filter{30: everything, 40: working}},
			{"categories", inCategories(projects, "personal", "work"), map[int]filter{minHeight: working, 40: everything}},
		} {
			for width := minMetersWidth; width <= 200; width++ {
				for height, on := range b.on {
					m := b.m
					m.width, m.height, m.filter = width, height, on
					check(t, fmt.Sprintf("%s, %s, %dx%d, filter %d", f.name, b.what, width, height, on), m, whole)
				}
			}
		}
	}
}

// Where the terminal itself is too narrow for the filters, they are whole too, and a click
// on what is there sets it. Under its least height the header is one line, which has the
// category that is up as well.
func TestFiltersAreWholeOnANarrowTerminal(t *testing.T) {
	plain := onProjects(providersBoard(t, "Claude", toldNow()))
	for what, board := range map[string]model{"no category": plain, "a category": inCategories(plain, "personal"), "more of them": inCategories(plain, "personal", "work")} {
		for width := 21; width < minMetersWidth; width++ {
			for _, height := range []int{12, 30} {
				m := update(board, tea.WindowSizeMsg{Width: width, Height: height})
				for _, on := range []filter{everything, working, needsYou} {
					m.filter = on
					line := strings.Split(ansi.Strip(m.header()), "\n")[m.chipRow()]
					room := width
					if m.short() {
						room -= ansi.StringWidth(m.in(m.category))
					}
					want := filterLine(m, on, room)
					if m.short() && !strings.Contains(want, "needs you") && ansi.StringWidth(want+"  1 needs you ") <= width {
						want += "  1 needs you " // which goes after the name of the category
					}
					if !strings.HasPrefix(line, want) || strings.Contains(strings.TrimPrefix(line, want), "needs") || ansi.StringWidth(line) != width {
						t.Errorf("%s, %dx%d, filter %d: %q, want %q", what, width, height, on, line, want)
					}
					for _, c := range m.chips() {
						clicked, _ := m.click(c.x, m.chipRow())
						if x := ansi.StringWidth(line[:max(0, strings.Index(line, c.text))]); c.text != "" && (x != c.x || clicked.filter != c.filter) {
							t.Errorf("%s, %dx%d: a click on %q misses it", what, width, height, c.text)
						}
					}
				}
			}
		}
	}
}

// The filters that let nothing through are the first to go beside a limit, but for the one of
// what needs the user, which goes last with nothing in it too.
func TestEmptyFiltersGoFirst(t *testing.T) {
	limits := []usage.Limits{toldNow(ofWindow("All models", 59, 7*aDay, 2*aDay), ofWindow("Claude Fable 5 1M", 96, 7*aDay, 2*aDay))}
	for _, tt := range []struct {
		state string // of every session
		width int
		want  string
	}{
		{"blocked", 92, " All 4   Open 3   0 unread   3 needs you  "},
		{"working", 92, " All 4   Open 3   Working 3   0 needs you  "},
		{"working", minMetersWidth, " All 4   Working 3   0 needs you  "},
	} {
		look := listLook()
		look.limits = limits
		for id, s := range look.sessions {
			s.State = tt.state
			look.sessions[id] = s
		}
		m := update(onProjects(providersBoard(t, "Claude", limits[0])), look)
		m = update(m, tea.WindowSizeMsg{Width: tt.width, Height: 30})
		if line := ansi.Strip(strings.Split(m.header(), "\n")[m.chipRow()]); !strings.HasPrefix(line, tt.want) {
			t.Errorf("%s, %d columns: the filters are %q, want %q", tt.state, tt.width, line, tt.want)
		}
	}
}

// A provider whose last look failed has the reason before the age of its limits, whole, where the
// line has room for both. Nothing else in the header is other than with the age alone.
func TestTheReasonIsBesideTheAge(t *testing.T) {
	const age = "3h ago   "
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
					for _, height := range []int{minHeight, 30, minRoomyHeight} {
						m := board
						m.width, m.height = width, height
						without := strings.Split(ansi.Strip(m.header()), "\n")
						m.learn(failed)
						with := strings.Split(ansi.Strip(m.header()), "\n")
						at := slices.IndexFunc(without, func(line string) bool { return strings.Contains(line, age) })
						if at < 0 || len(with) != len(without) {
							t.Fatalf("%s, %s, %dx%d: no age, or another height:\n%s", what, view, width, height, strings.Join(with, "\n"))
						}
						before, after, _ := strings.Cut(without[at], age)
						blank := len(before) - len(strings.TrimRight(before, " "))
						whole := strings.TrimSuffix(before, strings.Repeat(" ", min(blank, len(reason)))) + reason + age + after
						switch {
						case with[at] == whole && blank >= len(reason)+len(metersMargin):
							shown = true
						// A filter ends with a blank of its own.
						case with[at] == without[at] && blank <= len(reason)+len(metersMargin):
						default:
							t.Errorf("%s, %s, %dx%d:\n%q, and with the age alone\n%q", what, view, width, height, with[at], without[at])
						}
						with[at] = without[at]
						if !slices.Equal(with, without) {
							t.Errorf("%s, %s, %dx%d: another line changes:\n%s", what, view, width, height, strings.Join(with, "\n"))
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
			{"old, and it failed", 26 * time.Minute, "signed out", "signed out, 26m ago   "},
			{"old, for no known reason", 26 * time.Minute, "", "26m ago   "},
			{"a reason without room", 26 * time.Minute, strings.Repeat("no answer ", 20), "26m ago   "},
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
				if tt.want != "" && !strings.Contains(m.header(), dim.Render(tt.want)) {
					t.Errorf("%s: %q is not dim, as an age is", tt.what, tt.want)
				}
				m = press(m, usageKey)
			}
		}
	}
}
