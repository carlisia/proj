package board

import (
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
)

// A state that needs the user has a button on its card, and no other state has one. Each has a
// badge, and a group that the list has a heading for.
func TestEveryStateHasItsTraits(t *testing.T) {
	marks := map[string]state{}
	for s, has := range states {
		if waits := s.needsYou(); (has.button != "") != waits {
			t.Errorf("%q waits for the user: %v, and has the button %q", s, waits, has.button)
		}
		if other, taken := marks[has.mark]; taken || has.mark == "" || has.word == "" {
			t.Errorf("%q has the badge %q %q; %q has that mark: %v", s, has.mark, has.word, other, taken)
		}
		marks[has.mark] = s
		if has.group < 0 || int(has.group) >= len(groups) {
			t.Errorf("%q is in the group %d of %d", s, has.group, len(groups))
		}
	}
}

// A color shows one thing: yellow is a session that needs the user, whatever for, and green one to
// read, and so on, on a terminal with fewer colors too. One of 16 tells a session at rest from others
// by its mark alone.
func TestEveryGroupHasAColorOfItsOwn(t *testing.T) {
	for s, has := range states {
		if want := groups[has.group].hue; has.hue != want && s != stateFailed {
			t.Errorf("the state %q is in %v, and its group in %v", s, has.hue, want)
		}
	}
	was := lipgloss.Writer.Profile
	t.Cleanup(func() { lipgloss.Writer.Profile = was })
	lipgloss.Writer.Profile = 3 // that of 16 colors, which the ones with more follow
	for _, name := range []string{"ANSI", "ANSI256", "TrueColor"} {
		profile := lipgloss.Writer.Profile
		if profile.String() != name {
			t.Fatalf("the profile is %s, want %s", profile, name)
		}
		for _, ground := range []color.Color{color.Black, color.White} {
			m := model{background: ground}
			taken := map[color.Color]string{}
			hues := map[string]hue{"needs you": yellow, "unread": green, "working": cyan, "failed": red}
			if name != "ANSI" {
				hues["at rest"] = slate
			}
			for what, hue := range hues {
				c := profile.Convert(m.strong(hue))
				if other, isTaken := taken[c]; isTaken {
					t.Errorf("with %s on %v %q has the color of %q", profile, ground, what, other)
				}
				taken[c] = what
			}
		}
		lipgloss.Writer.Profile++
	}
}

// All that is yellow in either view is a yellow on a terminal that has 16 colors too, a limit that is
// tight included. It is the bright one on a dark ground alone. The entry over the footer that is lit has
// the ink of what is lit in the header there, see litStyle.
func TestYellowIsYellowWith16Colors(t *testing.T) { atHours(t, yellowWith16Colors, 10) }

func yellowWith16Colors(t *testing.T) {
	was := *lipgloss.Writer
	t.Cleanup(func() { *lipgloss.Writer = was })
	cards, _ := everyState(t)
	list := update(detailBoard(t), spareLook(7, 1, 0))
	near := toldNow(ofWindow("5h", 65, 5*time.Hour, time.Hour))
	for _, m := range []model{cards, list} {
		m.providers = []provider{{Provider: Provider{Name: "Claude"}, limits: near}, {Provider: Provider{Name: "Codex"}, limits: near}}
		for ground, code := range map[color.Color]string{nil: "33", color.Black: "93", color.White: "33"} {
			m.background = ground
			lipgloss.Writer.Profile = was.Profile
			yellows, colored := []string{inkOf(m.strong(yellow)), inkOf(m.strong(straw))}, screenCells(m.render())
			lipgloss.Writer.Profile = 3 // that of 16 colors
			var few strings.Builder
			lipgloss.Writer.Forward = &few
			if _, err := lipgloss.Writer.Write([]byte(m.render())); err != nil {
				t.Fatal(err)
			}
			seen := 0
			lines := screenCells(few.String())
			for y, line := range lines[:m.headerHeight()+m.bodyHeight()] {
				for x, c := range line {
					if c.text == " " || !slices.Contains(yellows, colored[y][x].ink) {
						continue
					}
					if seen++; !strings.HasPrefix(c.attributes, code+" ") {
						t.Errorf("view %d on %v: %q in line %d has the codes %q, want %s", m.view, ground, c.text, y, c.attributes, code)
					}
				}
			}
			if seen == 0 {
				t.Errorf("view %d on %v: nothing is yellow", m.view, ground)
			}
		}
	}
}
