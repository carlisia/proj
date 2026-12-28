package board

import (
	"image/color"
	"testing"

	"charm.land/lipgloss/v2"
)

// A state that needs the user has a button on its card and a label in the detail, and no
// other state has either. Each has a badge, and a group that the list has a heading for.
func TestEveryStateHasItsTraits(t *testing.T) {
	marks := map[string]state{}
	for s, has := range states {
		if waits := s.needsYou(); (has.button != "") != waits || (has.label != "") != waits {
			t.Errorf("%q waits for the user: %v, and has the button %q and the label %q", s, waits, has.button, has.label)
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

// A commit to make is in a green that is not the one of an unread session, nor the color of any
// other state, on a terminal with fewer colors too.
func TestACommitHasAColorOfItsOwn(t *testing.T) {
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
			commit := profile.Convert(m.ink(states[stateCommit].hue))
			for s, has := range states {
				if s != stateCommit && profile.Convert(m.ink(has.hue)) == commit {
					t.Errorf("with %s on %v the state %q has the color of a commit", profile, ground, s)
				}
			}
		}
		lipgloss.Writer.Profile++
	}
}
