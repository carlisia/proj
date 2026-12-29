package board

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// litOver returns the entry over the footer that is lit, with the color it has, and the group of
// the chip that is lit in the header. A lit entry is neither faint nor bold, and has no ground.
func litOver(t *testing.T, m model) (entry, ink, chip string) {
	t.Helper()
	lines := strings.Split(m.render(), "\n")
	line := lines[m.headerHeight()+m.bodyHeight()]
	for _, c := range screenCells(line)[0] {
		if strings.Contains(c.attributes, "2") {
			continue
		}
		if c.ground != "" || c.attributes != "" {
			t.Errorf("a lit entry has %+v", c)
		}
		entry, ink = entry+c.text, c.ink
	}
	if want := strings.Repeat(floor, m.width-len(" ! needs you  + unread  * working  o idle ")-2) + " ! needs you  + unread  * working  o idle " + floor + floor; ansi.Strip(line) != want {
		t.Errorf("the line over the footer is %q", ansi.Strip(line))
	}
	for _, c := range m.headRow().chips {
		if c.lit {
			chip += c.group.inWords()
		}
	}
	return entry, ink, chip
}

// The entry over the footer of the group that is lit in the header has the color of that group, in
// both views, on any ground and with 16 colors. The others are faint, and none is lit where no chip is.
func TestTheLegendLightsUpTheSelectedGroup(t *testing.T) {
	was := lipgloss.Writer.Profile
	t.Cleanup(func() { lipgloss.Writer.Profile = was })
	cards, _ := everyState(t)
	hues := map[string]hue{"! needs you": yellow, "+ unread": green, "* working": cyan, "o idle": slate}
	for _, profile := range []int{0, 3} { // that of the test, and that of 16 colors
		if profile > 0 {
			lipgloss.Writer.Profile = 3
		}
		for _, ground := range []color.Color{nil, color.Black, color.White} {
			m := update(onItsOwn(cards), tea.WindowSizeMsg{Width: 160, Height: 40})
			m.background, m.drawn = ground, &drawn{}
			seen := map[string]bool{}
			check := func(m model, want string) {
				t.Helper()
				entry, ink, chip := litOver(t, m)
				if entry != want || chip != want {
					t.Fatalf("on %v: %q is lit over the footer and %q in the header, want %q", ground, entry, chip, want)
				}
				if want == "" {
					return
				}
				seen[want] = true
				hue := normal.Foreground(m.strong(hues[want]))
				if want == "o idle" && (ground == nil || profile > 0) {
					hue = normal
				}
				if cell := screenCells(hue.Render("x"))[0][0]; cell.ink != ink {
					t.Errorf("on %v: %s has the color %q, want %q", ground, want, ink, cell.ink)
				}
			}
			m.show(projectsView)
			for f := everything; f < filters; f++ {
				m.setFilter(f)
				want := ""
				if f != everything {
					want = filterGroups[f].inWords()
				}
				check(m, want)
			}
			if len(seen) != 4 {
				t.Errorf("the filters light %v", seen)
			}
			m.setFilter(everything)
			m.show(sessionsView)
			failed := false
			for i, s := range m.rows {
				m.choose(i)
				want := ""
				if g := s.state.traits().group; g != groupUnknown {
					want = g.inWords()
				}
				check(m, want)
				failed = failed || s.state == stateFailed
			}
			if !failed {
				t.Error("no session failed")
			}
			m.rows, m.sessions, m.looked = nil, nil, map[string]session{}
			check(m, "")
		}
	}
}
