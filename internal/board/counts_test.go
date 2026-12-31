package board

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// The row, the detail and the card of a session say the same number of workers, for every mix of up
// to three of each kind, shell commands among them, in each state. Idle workers change neither the
// state nor the mark of a row.
func TestTheCountsOfWorkersAgree(t *testing.T) {
	m, _ := newBoard(t, nil, Options{})
	numbers, more := regexp.MustCompile(`\d+`), regexp.MustCompile(`(\d+) more workers`)
	of := func(n int, w sessions.Worker) (all []sessions.Worker) {
		for range n {
			all = append(all, w)
		}
		return all
	}
	counted, onCards := 0, 0
	for mix := range 4 * 4 * 4 * 3 * 3 {
		runs, waits, idles, shells, asking := mix%4, mix/4%4, mix/16%4, mix/64%3, mix/192%3
		workers := of(runs, sessions.Worker{Name: "r", State: "working"})
		workers = append(workers, of(waits, sessions.Worker{Name: "w", State: "blocked"})...)
		workers = append(workers, of(idles, sessions.Worker{Name: "i", State: "idle"})...)
		workers = append(workers, of(shells, sessions.Worker{Name: "s", State: "working", Shell: true})...)
		workers = append(workers, of(asking, sessions.Worker{Name: "q", State: "blocked", Shell: true})...)
		for _, state := range []string{"idle", "working", "blocked", "done", ""} {
			name := fmt.Sprintf("%d run, %d wait, %d idle, %d and %d shells, %q", runs, waits, idles, shells, asking, state)
			s := newSession("s1", sessions.OpenSession{State: state, Workers: workers}, claude.Activity{})
			row, sum := textOf(m.beside(s, false)), 0
			if s.showsWorkers() {
				for _, n := range numbers.FindAllString(textOf(m.workerCount(s)), -1) {
					add, _ := strconv.Atoi(n)
					sum += add
				}
			}
			said := 0
			if found := numbers.FindString(row); found != "" {
				said, _ = strconv.Atoi(found)
				counted++
			}
			if said != sum || s.showsWorkers() && said != len(workers) {
				t.Fatalf("%s: the row says %q, and the detail counts %d", name, row, sum)
			}
			if has := waits + asking; has > 0 && said > 0 && !strings.Contains(row, fmt.Sprintf(", %d wait", has)) {
				t.Fatalf("%s: the row says %q", name, row)
			}
			lines := m.workerLines(s, 60)
			if found := more.FindStringSubmatch(textOf(lastOf(lines))); found != nil {
				onCards++
				if rest, _ := strconv.Atoi(found[1]); rest+len(lines)-1 != said {
					t.Fatalf("%s: the row says %q, and the card names %d and %d more", name, row, len(lines)-1, rest)
				}
			}
			without := newSession("s1", sessions.OpenSession{State: state, Workers: append(workers[:runs+waits:runs+waits], workers[runs+waits+idles:]...)}, claude.Activity{})
			if s.state != without.state || s.kind != without.kind {
				t.Fatalf("%s: the idle workers take the session from %v to %v", name, without.state, s.state)
			}
		}
	}
	if counted == 0 || onCards == 0 {
		t.Errorf("%d rows and %d cards had a number", counted, onCards)
	}
}

// lastOf returns the last of some lines, nil for none.
func lastOf(lines [][]span) []span {
	if len(lines) == 0 {
		return nil
	}
	return lines[len(lines)-1]
}
