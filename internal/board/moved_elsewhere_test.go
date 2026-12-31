package board

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/carlisia/rex-proj/internal/project"
)

// Two boards can show one project, and one of them can move it between two looks of the other.
func TestAProjectThatAnotherBoardMovedStaysWhereItIs(t *testing.T) {
	const says = "personal/P-002 b is not there any more, so nothing was moved"
	for name, keys := range map[string][]string{
		"to a category": {moveToKey, openKey},
		"inactive":      {inactiveKey, openKey},
		"to a column":   {moveRightKey},
		"in its column": {moveUpKey},
	} {
		t.Run(name, func(t *testing.T) {
			m, root := filedBoard(t, Options{}, "personal/P-001 a", "personal/P-002 b", "work/P-007 c")
			if name == "in its column" {
				for _, p := range m.all {
					if err := p.SetStatus(project.Backlog); err != nil {
						t.Fatal(err)
					}
				}
				m = reload(m)
			}
			for _, p := range m.all {
				if p.Name == "P-002 b" {
					m.picked = key(p)
				}
			}
			if name == "in its column" && m.index() == 0 {
				keys = []string{moveDownKey}
			}
			for _, k := range keys[:len(keys)-1] {
				m = press(m, k)
			}
			was := *m.card()
			now, err := was.MoveTo("work")
			if err != nil {
				t.Fatal(err)
			}
			if m = press(m, keys[len(keys)-1]); saysNow(m) != says {
				t.Errorf("the footer says %q, and not %q", saysNow(m), says)
			}
			if _, err := os.Stat(was.Dir); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the old folder is there again: %v", err)
			}
			if found, _ := filepath.Glob(filepath.Join(root, "*", "P-* b")); len(found) != 1 || found[0] != now.Dir {
				t.Errorf("the project is in %q, and not in %q alone", found, now.Dir)
			}
		})
	}
}
