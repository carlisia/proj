package board

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/carlisia/rex-proj/internal/rex"
)

// The row of each session that works has a "|" that stays as it is, for one whose workers alone
// go on too. Nothing wakes the board for it: what comes after a look is the next one, which is when
// the times go on.
func TestTheRowOfAWorkingSessionIsStill(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, _ := listBoard(t)
		look, start := listLook(), time.Now()
		for id, open := range look.sessions {
			if id == "s4" {
				open.State, open.Kind, open.Workers = "working", onlyWorkers, atWork("fire")
			}
			open.Since = start
			look.sessions[id] = open
		}
		next, cmd := m.Update(look)
		m = next.(model)
		was := listText(m)
		for _, row := range []string{"Bread", "seed list  3 workers, 1 waits", "Kiln  1 worker"} {
			if !strings.Contains(was, "\n| "+row) {
				t.Errorf("no line is before %q:\n%s", row, was)
			}
		}

		var woken []string
		var one sync.Mutex
		var all sync.WaitGroup
		var run func(cmd tea.Cmd)
		run = func(cmd tea.Cmd) {
			if cmd == nil {
				return
			}
			all.Go(func() {
				msg := cmd()
				if batch, ok := msg.(tea.BatchMsg); ok {
					for _, cmd := range batch {
						run(cmd)
					}
					return
				}
				one.Lock()
				defer one.Unlock()
				if _, isReport := msg.(tea.RawMsg); msg != nil && !isReport {
					woken = append(woken, fmt.Sprintf("%T after %v", msg, time.Since(start)))
				}
			})
		}
		run(cmd)
		all.Wait()
		if want := []string{"board.loadSessionsMsg after " + lookEvery.String()}; !slices.Equal(woken, want) {
			t.Errorf("after a look with sessions at work the board is woken by %q, want %q", woken, want)
		}
		if now := listText(update(m, look)); now != strings.ReplaceAll(was, " 0s", " 3s") || now == was {
			t.Errorf("%v later the list is\n%s\nand was\n%s", lookEvery, now, was)
		}

		// It has the mark of its state again once it rests.
		look.sessions["s2"] = rex.OpenSession{Label: look.sessions["s2"].Label, State: "idle"}
		if now := listText(update(m, look)); !strings.Contains(now, "\no Bread") {
			t.Errorf("the session that rests has no mark:\n%s", now)
		}
	})
}
