package board

import (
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

// With one provider the header has its limits and nothing that tells it from another: these are
// all the cells of it.
func TestOneProviderHasAHeaderOfItsLimitsAlone(t *testing.T) {
	all := ofWindow("All models", 59, 7*aDay, 38*time.Hour)
	fable, hours := all, ofWindow("5h", 42, 5*time.Hour, 2*time.Hour)
	fable.Name, fable.Used = "Fable", 12
	title, own := "Weekly limit, resets "+all.Resets.Format("Mon 3 PM"), "  resets "+clock(hours.Resets, time.Now())
	bar := func(used, later int) string {
		return strings.Repeat("\u2501", used) + strings.Repeat("\u2504", later) + strings.Repeat("\u2500", meterWidth-used-later)
	}
	for _, tt := range []struct {
		width, height int
		limits        []usage.Limit
		right         []string // of each line of the header, with a tab where the room goes
	}{
		{160, 40, []usage.Limit{all, fable}, []string{
			"",
			title + "\t  1d 14h left",
			"",
			"All models  " + bar(12, 4) + "   59%  (~76% at reset)",
			"Fable       " + bar(3, 0) + "   12%  (~15% at reset)",
			"",
		}},
		{160, 40, []usage.Limit{hours, all, fable}, []string{
			"5h          " + bar(9, 5) + "   42%  (~70% at reset)" + own,
			title + "\t  1d 14h left",
			"",
			"All models  " + bar(12, 4) + "   59%  (~76% at reset)",
			"Fable       " + bar(3, 0) + "   12%  (~15% at reset)",
			"",
		}},
		{100, 30, []usage.Limit{all, fable}, []string{
			"",
			title + "\t  1d 14h left",
			"All models  " + bar(12, 4) + "   59%",
			"Fable       " + bar(3, 0) + "   12%",
			"",
		}},
	} {
		m := update(providersBoard(t, "Claude", toldNow(tt.limits...)), tea.WindowSizeMsg{Width: tt.width, Height: tt.height})
		left := make([]string, len(tt.right))
		left[m.viewRow()], left[m.viewRow()+1] = "SESSIONS 8   PROJECTS 4", ansi.Strip(row(200, nil, m.counts(), nil))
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
