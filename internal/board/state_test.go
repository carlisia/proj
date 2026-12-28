package board

import "testing"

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
