package board

import (
	"image/color"
	"testing"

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

// A color tells one thing: yellow is a session that needs the user, whatever for, and green one to
// read, and so on, on a terminal with fewer colors too. One of 16 tells a failure and a session at
// rest from others by their marks alone.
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
			hues := map[string]hue{"needs you": yellow, "unread": green, "working": cyan}
			if name != "ANSI" {
				hues["failed"], hues["at rest"] = red, slate
			}
			for what, hue := range hues {
				c := profile.Convert(m.ink(hue))
				if other, isTaken := taken[c]; isTaken {
					t.Errorf("with %s on %v %q has the color of %q", profile, ground, what, other)
				}
				taken[c] = what
			}
		}
		lipgloss.Writer.Profile++
	}
}
