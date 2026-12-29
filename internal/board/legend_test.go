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
// the chip that is lit in the header. A lit entry is neither faint nor bold, and is on the ground of
// what is selected, with a column of that on each side.
func litOver(t *testing.T, m model) (entry, ink, chip string) {
	t.Helper()
	lines := strings.Split(m.render(), "\n")
	line := lines[m.headerHeight()+m.bodyHeight()]
	on := screenCells(normal.Background(m.deepGround()).Render("x"))[0][0]
	for _, c := range screenCells(line)[0] {
		if strings.TrimSpace(c.attributes) == "2" {
			continue
		}
		if c.ground != on.ground || c.attributes != on.attributes {
			t.Errorf("a lit entry has %+v, want it on the ground of %+v", c, on)
		}
		entry, ink = entry+c.text, c.ink
	}
	if words := strings.TrimSpace(entry); entry != "" && entry != " "+words+" " {
		t.Errorf("what is lit is %q, want a column on each side of it", entry)
	} else {
		entry = words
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

// The entry over the footer of the group that is lit in the header is lit too, in both views, on any
// ground and with 16 colors. The others are faint. On the projects without a filter no chip is lit,
// and the entry is that of the selected card, if its session is open.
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
				hue := m.strong(hues[want])
				if want == "o idle" || ground == nil || profile > 0 {
					hue = m.ink(paper)
				}
				if cell := screenCells(normal.Foreground(hue).Render("x"))[0][0]; cell.ink != ink {
					t.Errorf("on %v: %s has the color %q, want %q", ground, want, ink, cell.ink)
				}
			}
			m.show(projectsView)
			for f := needsYou; f < filters; f++ {
				m.setFilter(f)
				check(m, filterGroups[f].inWords())
			}
			if len(seen) != 4 {
				t.Errorf("the filters light %v", seen)
			}
			m.setFilter(everything)
			ofCards := map[string]bool{}
			for column, cards := range m.cards {
				for i, p := range cards {
					m.column = column
					m.selectCard(i)
					want := ""
					if s, isOpen := m.session(p); isOpen && s.state.traits().group != groupUnknown {
						want = s.state.traits().group.inWords()
					}
					if entry, _, chip := litOver(t, m); entry != want || chip != "" {
						t.Errorf("on %v: with the card of %s, %q is lit over the footer and %q in the header, want %q and none", ground, titleOf(p), entry, chip, want)
					}
					ofCards[want] = true
				}
			}
			if len(ofCards) != 5 {
				t.Errorf("the cards light %v, want each group, and none for a closed session", ofCards)
			}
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

// The words over the footer are at one place whatever is lit, down to the narrowest board that has
// them. One column less has the line alone.
func TestTheLegendInANarrowBoard(t *testing.T) {
	const words = " ! needs you  + unread  * working  o idle "
	cards, _ := everyState(t)
	for f := everything; f < filters; f++ {
		m := onItsOwn(cards)
		m.setFilter(f)
		for width, want := range map[int]string{len(words) + 4: "\u2500\u2500" + words + "\u2500\u2500", len(words) + 3: strings.Repeat("\u2500", len(words)+3)} {
			m = update(m, tea.WindowSizeMsg{Width: width, Height: 30})
			line := strings.Split(m.render(), "\n")[m.headerHeight()+m.bodyHeight()]
			if got := ansi.Strip(line); got != want {
				t.Errorf("filter %d in %d columns: %q, want %q", f, width, got, want)
			}
			if isLit := strings.Contains(line, "48;"); isLit != (width == len(words)+4) {
				t.Errorf("filter %d in %d columns: an entry is lit: %v", f, width, isLit)
			}
		}
	}
}

// With 16 colors, and where the terminal does not report its background, the words that are lit read
// on their ground.
func TestTheLitWordsReadWithFewColors(t *testing.T) {
	was := lipgloss.Writer.Profile
	t.Cleanup(func() { lipgloss.Writer.Profile = was })
	for _, ground := range []color.Color{nil, color.Black, color.White} {
		m := model{background: ground}
		for _, few := range []bool{false, true} {
			if lipgloss.Writer.Profile = was; few {
				lipgloss.Writer.Profile = 3
			}
			if ground != nil && !few {
				continue // see TestTheColorsReadOnTheirGrounds
			}
			for g := groupNeedsYou; g < groupUnknown; g++ {
				if got := m.litStyle(g).GetForeground(); got != color.Color(m.ink(paper)) {
					t.Errorf("on %v, with 16 colors %v: %s has the ink %v", ground, few, g.inWords(), got)
				}
			}
		}
	}
}
