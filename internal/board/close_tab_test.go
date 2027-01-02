package board

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/integrations/terminal/rex"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// rexTabs stands in for Rex on the board of twinBoard: its sessions, each in a tab of its own that is
// named after its pane, and what the board had closed and saved.
type rexTabs struct {
	open   map[string]sessions.OpenSession
	closed []string // the panes
	fails  error    // of CloseTab
	resume string
	saved  []string // the panes whose session saved a checkpoint
	save   func(context.Context) error
	unread error  // of Unsaved
	fresh  bool   // whether every checkpoint is up to date
	typed  string // what every prompt has, unsent
	blind  error  // of Unsent
}

// closeBoard returns twinBoard as one that can close tabs, and what stands in for Rex. The projects
// have a checkpoint each.
func closeBoard(t *testing.T) (model, *rexTabs) {
	t.Helper()
	m := twinBoard(t, new([]project.Project))
	r := &rexTabs{resume: "cd '/x' && claude --resume s3", save: func(context.Context) error { return nil }}
	r.open, _ = m.opts.Sessions()
	for id, s := range r.open {
		s.Tab = "w-" + s.Pane
		r.open[id] = s
	}
	m.opts.Sessions = func() (map[string]sessions.OpenSession, error) {
		now := map[string]sessions.OpenSession{}
		for id, s := range r.open {
			now[id] = s
		}
		return now, nil
	}
	m.opts.CloseTab = func(p sessions.OpenSession) (string, error) {
		if r.fails != nil {
			return "", r.fails
		}
		r.closed = append(r.closed, p.Pane)
		for id, s := range r.open {
			if s.Pane == p.Pane || s.Tab == p.Tab && len(p.Beside) == 0 {
				delete(r.open, id)
			}
		}
		return r.resume, nil
	}
	m.opts.Unsaved = func(sessions.OpenSession, project.Project) (bool, error) { return !r.fresh, r.unread }
	m.opts.Unsent = func(sessions.OpenSession) (string, error) { return r.typed, r.blind }
	m.opts.Save = func(ctx context.Context, p sessions.OpenSession, _ project.Project) error {
		r.saved = append(r.saved, p.Pane)
		return r.save(ctx)
	}
	m = withCheckpoints(m)
	return update(m, m.loadSessions()()), r
}

// change changes the session on a pane, for the board to find at its next look.
func (r *rexTabs) change(pane string, how func(*sessions.OpenSession)) {
	for id, s := range r.open {
		if s.Pane == pane {
			how(&s)
			r.open[id] = s
		}
	}
}

// pressed presses a key and does all that this leads to.
func pressed(t *testing.T, m model, press string) model {
	t.Helper()
	m, cmd := m.press(press)
	return carriedOut(m, cmd)
}

func carriedOut(m model, cmd tea.Cmd) model {
	if cmd == nil {
		m.settle()
		return m
	}
	return update(m, cmd())
}

func rowNames(m model) (names []string) {
	for _, s := range m.rows {
		names = append(names, s.tab)
	}
	return names
}

// The board asks, however d is pressed and as often as it is, and closes the tab only once the user
// says yes. Its row goes at once, and the one that took its place is selected.
func TestCloseAsksFirst(t *testing.T) {
	const asks = "close the tab B1 of P-001 Garden shed? It said more since its checkpoint: s saves one first."
	for name, start := range map[string]func(*testing.T, model) (model, tea.Cmd){
		"the key on a row":  func(_ *testing.T, m model) (model, tea.Cmd) { return m.press(closeKey) },
		"the key on a card": func(_ *testing.T, m model) (model, tea.Cmd) { return press(m, viewKey).press(closeKey) },
		"the button of the detail": func(t *testing.T, m model) (model, tea.Cmd) {
			return clickText(t, update(m, tea.WindowSizeMsg{Width: 200, Height: 30}), "d Close the tab")
		},
		"the hint under the list": func(t *testing.T, m model) (model, tea.Cmd) {
			return clickText(t, update(m, tea.WindowSizeMsg{Width: 170, Height: 30}), "d close the tab")
		},
	} {
		t.Run(name, func(t *testing.T) {
			board, r := closeBoard(t)
			m, cmd := start(t, onTab(t, board, "B1"))
			if said := overKeys(t, m); !strings.HasPrefix(said, "close the tab B1 of P-001 Garden shed?") {
				t.Fatalf("before it knows of the checkpoint the board says %q", said)
			}
			m = carriedOut(m, cmd)
			if said := overKeys(t, m); said != asks || helpLine(m) != "enter close the tab   esc leave it   s checkpoint first" {
				t.Fatalf("the board says %q with the keys %q", said, helpLine(m))
			}
			twice := pressed(t, m, closeKey)
			if overKeys(t, twice) != asks {
				t.Errorf("d again says %q", overKeys(t, twice))
			}
			for _, no := range []string{escKey, viewKey, moveToKey} {
				if left := pressed(t, m, no); left.aimed.tab != nil || len(left.closings) != 0 {
					t.Errorf("%s leaves %+v", no, left.aimed)
				}
			}
			if len(r.closed)+len(r.saved) != 0 {
				t.Fatalf("closed %q and saved %q without a yes", r.closed, r.saved)
			}
			m = pressed(t, m, openKey)
			if !slices.Equal(r.closed, []string{"b1"}) || len(r.saved) != 0 {
				t.Errorf("enter closed %q and saved %q", r.closed, r.saved)
			}
			if said := overKeys(t, m); said != "closed the tab of P-001 Garden shed; its session is still open in tab B2" {
				t.Errorf("after that the board says %q", said)
			}
			if got := rowNames(m); slices.Contains(got, "B1") || len(got) != 4 {
				t.Errorf("the rows are %q", got)
			}
		})
	}
}

// What the board says once a tab is closed is how to go back to its session.
func TestCloseSaysTheWayBack(t *testing.T) {
	for tab, tt := range map[string]struct {
		resume string
		drop   string // another tab of the session, closed before
		want   string
	}{
		"A1": {"any", "", "closed the tab of P-002 Bread; enter on its card resumes the session"},
		"C1": {"cd '/x' && claude --resume s3", "b3", "closed the tab of seed list; to resume its session: cd '/x' && claude --resume s3"},
		"C2": {"any", "", "closed the tab of seeds again; its session is still open in tab C1"},
		"B2": {"", "s1", "closed the tab of P-001 Garden shed; nothing was said in its session, so there is nothing to resume"},
	} {
		board, r := closeBoard(t)
		m := onTab(t, board, tab)
		delete(r.open, tt.drop)
		r.resume = tt.resume
		m = pressed(t, pressed(t, m, closeKey), openKey)
		if said := overKeys(t, m); said != tt.want {
			t.Errorf("%s: the board says %q, want %q", tab, said, tt.want)
		}
		if tab == "C1" && !strings.HasSuffix(strings.Join(footerSays(m), "\n"), "\n"+tt.resume) {
			t.Errorf("the command is not on a line of its own: %q", footerSays(m))
		}
	}
}

// The row of a closed tab does not come back with a look that began before, and the selection goes to
// the row beside it, down to the last one.
func TestTheRowOfAClosedTabGoesAtOnce(t *testing.T) {
	board, r := closeBoard(t)
	m := onTab(t, board, "B1")
	late := m.loadSessions()()
	at := m.row()
	next := m.rows[at+1].pane
	m = pressed(t, pressed(t, m, closeKey), openKey)
	if s, _ := m.chosenRow(); s.pane != next {
		t.Errorf("%s is selected, want %s", s.pane, next)
	}
	if m = update(m, late); slices.Contains(rowNames(m), "B1") {
		t.Error("a look that began before brings the row back")
	}
	for len(m.rows) > 0 {
		before := len(m.rows)
		if m = pressed(t, pressed(t, m, closeKey), openKey); len(m.rows) != before-1 {
			t.Fatalf("%d rows are left of %d, and the board says %q", len(m.rows), before, overKeys(t, m))
		}
	}
	if m = pressed(t, m, closeKey); m.aimed.tab != nil || len(r.closed) != 5 {
		t.Errorf("without a session the board asks %+v; it closed %q", m.aimed, r.closed)
	}
}

// The question says what closes along with the tab, and only what holds. Beside other panes it is
// the pane of the session that closes, and the board with them stays.
func TestCloseSaysWhatIsLost(t *testing.T) {
	const at, pane = "close the tab C1 of seed list?", "close the pane of seed list in the tab C1? The rest of the tab stays."
	working, shell := sessions.Worker{Name: "a", State: "working"}, sessions.Worker{Name: "b", State: "working", Shell: true}
	for name, tt := range map[string]struct {
		change func(*sessions.OpenSession)
		want   string
	}{
		"nothing":           {func(*sessions.OpenSession) {}, at},
		"at work":           {func(s *sessions.OpenSession) { s.State = "working" }, at + " It is at work."},
		"workers":           {func(s *sessions.OpenSession) { s.Workers = []sessions.Worker{working, working, shell, {State: "done"}} }, at + " It still runs 2 workers and 1 shell."},
		"a worker, at work": {func(s *sessions.OpenSession) { s.State, s.Workers = "working", []sessions.Worker{working} }, at + " It is at work. It still runs 1 worker."},
		"another pane":      {func(s *sessions.OpenSession) { s.Beside = []string{"x"} }, pane},
		"panes, the board":  {func(s *sessions.OpenSession) { s.Beside, s.WithBoard = []string{"x", "y"}, true }, pane},
		"a question":        {func(s *sessions.OpenSession) { s.State, s.Kind = "blocked", "permission" }, at + " It asks you something."},
		"the board":         {func(s *sessions.OpenSession) { s.WithBoard = true }, at + " This board closes too."},
	} {
		board, r := closeBoard(t)
		r.change("c1", tt.change)
		m := pressed(t, onTab(t, update(board, board.loadSessions()()), "C1"), closeKey)
		what := m.aimed.tab.was.place()
		keys := "enter close the " + what + "   esc leave it"
		if said := overKeys(t, m); said != tt.want || !strings.Contains(helpLine(m), keys) {
			t.Errorf("%s: the board says %q with the keys %q, want %q with %q", name, said, helpLine(m), tt.want, keys)
		}
		if m = pressed(t, m, openKey); !strings.HasPrefix(m.message, "closed the "+what+" of seed list") {
			t.Errorf("%s: enter says %q", name, m.message)
		}
	}
	board, _ := closeBoard(t)
	board.opts.Activity = func(string) claude.Activity {
		return claude.Activity{Commit: claude.Commit{Title: "add the roof"}, Text: "Ready."}
	}
	m := pressed(t, onTab(t, update(board, board.loadSessions()()), "C1"), closeKey)
	if said := overKeys(t, m); said != at+" Its commit is not made yet." {
		t.Errorf("with a commit ready the board says %q", said)
	}
	m = pressed(t, press(m, escKey, clearKey), closeKey)
	if said := overKeys(t, m); said != at {
		t.Errorf("with a commit that was cleared the board says %q", said)
	}
	if m = pressed(t, m, openKey); !strings.HasPrefix(m.message, "closed the tab") {
		t.Errorf("with a commit that was cleared enter says %q", m.message)
	}
}

// Of two sessions in one tab, the pane of one closes, and the other keeps its row.
func TestCloseTakesOnePaneOfATab(t *testing.T) {
	board, r := closeBoard(t)
	r.change("b1", func(s *sessions.OpenSession) { s.Beside = []string{"c1"} })
	r.change("c1", func(s *sessions.OpenSession) { s.Tab, s.Beside = "w-b1", []string{"b1"} })
	m := onTab(t, update(board, board.loadSessions()()), "C1")
	before := len(m.rows)
	if does := m.closes(); does != "close the pane" {
		t.Errorf("the key is said to %q", does)
	}
	m = pressed(t, pressed(t, m, closeKey), openKey)
	if len(m.rows) != before-1 || !slices.Equal(r.closed, []string{"c1"}) || !strings.HasPrefix(m.message, "closed the pane of seed list") {
		t.Errorf("%d rows are left of %d, closed %q, and the board says %q", len(m.rows), before, r.closed, m.message)
	}
}

// On a small terminal the name gives way, and then what matters least.
func TestTheCloseQuestionOnASmallTerminal(t *testing.T) {
	board, r := closeBoard(t)
	r.change("b1", func(s *sessions.OpenSession) {
		s.State, s.Label = "working", "B1 - "+strings.Repeat("Garden shed and ", 9)
		s.WithBoard = true
	})
	for _, width := range []int{170, 80, 60, 40, 30} {
		m := update(board, tea.WindowSizeMsg{Width: width, Height: 24})
		m = pressed(t, onTab(t, update(m, m.loadSessions()()), "B1"), closeKey)
		said := overKeys(t, m)
		if !strings.HasPrefix(said, "close the tab B1 of P-001") || !strings.Contains(said, "It is at work.") {
			t.Errorf("at %d columns the board says %q", width, said)
		}
		if width >= 60 && !strings.Contains(said, "It is at work. This board closes too.") {
			t.Errorf("at %d columns the board leaves out what closes: %q", width, said)
		}
		if keys := helpLine(m); width >= 40 && !strings.Contains(keys, "enter close the tab   esc leave it") {
			t.Errorf("at %d columns the keys are %q", width, keys)
		}
	}
}

// Between the question and the yes a session goes on. What the user was not told keeps its tab open.
func TestCloseLooksAgain(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(*rexTabs)
		want   string
	}{
		"at work": {func(r *rexTabs) { r.change("a1", func(s *sessions.OpenSession) { s.State = "working" }) }, "P-002 Bread is at work now, so its tab stays open; d asks again"},
		"asks":    {func(r *rexTabs) { r.change("a1", func(s *sessions.OpenSession) { s.State = "blocked" }) }, "P-002 Bread asks you something now, so its tab stays open; d asks again"},
		"a worker": {func(r *rexTabs) {
			r.change("a1", func(s *sessions.OpenSession) { s.Workers = []sessions.Worker{{State: "working"}} })
		}, "P-002 Bread runs 1 worker now, so its tab stays open; d asks again"},
		"the board":       {func(r *rexTabs) { r.change("a1", func(s *sessions.OpenSession) { s.WithBoard = true }) }, "P-002 Bread has this board in its tab now, so its tab stays open; d asks again"},
		"gone":            {func(r *rexTabs) { delete(r.open, "s2") }, "P-002 Bread is not in that tab any more, so nothing was closed"},
		"another session": {func(r *rexTabs) { r.change("a1", func(s *sessions.OpenSession) { s.Claude = "s9" }) }, "P-002 Bread is not in that tab any more, so nothing was closed"},
		"moved":           {func(r *rexTabs) { r.fails = rex.ErrMoved }, "the tab of P-002 Bread was not closed: it is in another tab now"},
		"joined":          {func(r *rexTabs) { r.fails = rex.ErrJoined }, "the tab of P-002 Bread was not closed: its tab has another pane now"},
	} {
		board, r := closeBoard(t)
		m := pressed(t, onTab(t, board, "A1"), closeKey)
		tt.change(r)
		m = pressed(t, m, openKey)
		if said := overKeys(t, m); said != tt.want || len(r.closed) != 0 || !m.failed {
			t.Errorf("%s: the board says %q and closed %q; want %q", name, said, r.closed, tt.want)
		}
		if !slices.Contains(rowNames(m), "A1") {
			t.Errorf("%s: the row is gone", name)
		}
		if len(m.closings) != 0 {
			t.Errorf("%s: the board still closes %v", name, m.closings)
		}
	}
	board, r := closeBoard(t)
	r.fails = rex.ErrClosed
	if m := pressed(t, pressed(t, onTab(t, board, "A1"), closeKey), openKey); m.failed || overKeys(t, m) != "the tab of P-002 Bread was closed already" {
		t.Errorf("a tab that is gone: %q", overKeys(t, m))
	}
	// Yes is for the session that was asked about, and no other.
	board, r = closeBoard(t)
	m := pressed(t, onTab(t, board, "A1"), closeKey)
	delete(r.open, "s2")
	m = update(m, m.loadSessions()())
	if m = pressed(t, m, openKey); len(r.closed) != 0 || !strings.Contains(m.message, "nothing was closed") {
		t.Errorf("with its row gone, enter closed %q and says %q", r.closed, m.message)
	}
}

// Text in the prompt that was not sent goes with the tab only once the question has named it, for a
// session of a project (A1) and of none (C1).
func TestCloseKeepsUnsentText(t *testing.T) {
	const lost = " The unsent text in its prompt is lost."
	away := errors.New("another program takes the keys in its tab")
	for name, tt := range map[string]struct {
		typed, now   string
		blind, after error
		early        bool // enter comes before the prompt was read
		stays        string
	}{
		"named":                   {typed: "and", now: "and"},
		"none":                    {},
		"sent or cleared since":   {typed: "and"},
		"typed since":             {now: "and", stays: "has unsent text in its prompt now"},
		"more typed since":        {typed: "and", now: "and then", stays: "has unsent text in its prompt now"},
		"not read yet":            {typed: "and", now: "and", early: true, stays: "has unsent text in its prompt now"},
		"not read yet, and empty": {early: true},
		"never readable":          {blind: away, after: away},
		"readable only now":       {blind: away, now: "and", stays: "has unsent text in its prompt now"},
		"not readable any more":   {after: away, stays: "does not show its prompt any more"},
		"closed since":            {after: rex.ErrClosed},
		"moved since":             {after: rex.ErrMoved}, // CloseTab says so
	} {
		for tab, title := range map[string]string{"A1": "P-002 Bread", "C1": "seed list"} {
			board, r := closeBoard(t)
			r.fresh, r.typed, r.blind = true, tt.typed, tt.blind
			m, cmd := onTab(t, board, tab).press(closeKey)
			if said := overKeys(t, m); said != "close the tab "+tab+" of "+title+"?" {
				t.Errorf("%s, %s: before the prompt was read the board says %q", name, tab, said)
			}
			if !tt.early {
				m = carriedOut(m, cmd)
				if said := overKeys(t, m); strings.Contains(said, lost) != (tt.typed != "") || strings.Count(said, "text") > 1 {
					t.Errorf("%s, %s: the board says %q", name, tab, said)
				}
			}
			r.typed, r.blind = tt.now, tt.after
			m = pressed(t, m, openKey)
			if tt.stays == "" {
				if len(r.closed) != 1 {
					t.Errorf("%s, %s: the tab stays, and the board says %q", name, tab, overKeys(t, m))
				}
				continue
			}
			if said := overKeys(t, m); len(r.closed) != 0 || said != title+" "+tt.stays+", so its tab stays open; d asks again" {
				t.Errorf("%s, %s: closed %q, and the board says %q", name, tab, r.closed, said)
			}
		}
	}
	// The same goes for text that came while a checkpoint was saved.
	board, r := closeBoard(t)
	r.save = func(context.Context) error { r.typed = "and"; return nil }
	m := pressed(t, pressed(t, onTab(t, board, "A1"), closeKey), saveKey)
	if len(r.closed) != 0 || !strings.Contains(m.message, "has unsent text in its prompt now") {
		t.Errorf("after a checkpoint: closed %q, and the board says %q", r.closed, m.message)
	}
}

// Where there is no tab to close, the board says so and asks nothing.
func TestCloseWithoutATab(t *testing.T) {
	board, r := closeBoard(t)
	delete(r.open, "s2")
	board = update(board, board.loadSessions()())
	m := onProjects(board)
	for i, p := range m.all {
		if p.Session == "s2" {
			m.picked = key(m.all[i])
		}
	}
	m.settle()
	if m = pressed(t, m, closeKey); m.aimed.tab != nil || overKeys(t, m) != "P-002 Bread has no open session, so it has no tab to close" {
		t.Errorf("a card without an open session: %q", overKeys(t, m))
	}
	board.opts.CloseTab = nil
	if m = pressed(t, board, closeKey); m.aimed.tab != nil || overKeys(t, m) != "this board cannot close a tab" {
		t.Errorf("a board without Rex: %q", overKeys(t, m))
	}
	if screen := m.render(); strings.Contains(screen, "lose the tab") {
		t.Error("a board that cannot close a tab offers it")
	}
}

// The question says how the checkpoint stands, and offers one only where the board can have it saved.
func TestCloseOffersACheckpoint(t *testing.T) {
	const at = "close the tab A1 of P-002 Bread?"
	for name, tt := range map[string]struct {
		change func(*model, *rexTabs)
		want   string
		offers bool
	}{
		"older":      {func(*model, *rexTabs) {}, " It said more since its checkpoint: s saves one first.", true},
		"none":       {func(m *model, _ *rexTabs) { m.all[1].Checkpoint, m.all[0].Checkpoint = "", "" }, " It has no checkpoint: s saves one first.", true},
		"up to date": {func(_ *model, r *rexTabs) { r.fresh = true }, " Its checkpoint is up to date.", false},
		"a half-written prompt": {
			func(_ *model, r *rexTabs) { r.typed, r.unread = "and", errors.New("its prompt has text in it") },
			" The unsent text in its prompt is lost. To save a checkpoint first, send or clear that text and run /rex-proj-checkpoint there yourself.", false,
		},
		"up to date, with a half-written prompt": {
			func(_ *model, r *rexTabs) { r.typed, r.fresh = "and", true },
			" The unsent text in its prompt is lost. Its checkpoint is up to date.", false,
		},
		"at work, with a half-written prompt": {
			func(_ *model, r *rexTabs) {
				r.typed = "and"
				r.change("a1", func(s *sessions.OpenSession) { s.State = "working" })
			},
			" The unsent text in its prompt is lost. It is at work. To save a checkpoint first, run /rex-proj-checkpoint there yourself: it is at work.", false,
		},
		"a prompt that cannot be read": {
			func(_ *model, r *rexTabs) {
				r.blind = errors.New("away")
				r.unread = errors.New("its prompt cannot be read")
			},
			" To save a checkpoint first, run /rex-proj-checkpoint there yourself: its prompt cannot be read.", false,
		},
		"at work": {
			func(_ *model, r *rexTabs) { r.change("a1", func(s *sessions.OpenSession) { s.State = "working" }) },
			" It is at work. To save a checkpoint first, run /rex-proj-checkpoint there yourself: it is at work.", false,
		},
		"asks": {
			func(_ *model, r *rexTabs) {
				r.change("a1", func(s *sessions.OpenSession) { s.State, s.Kind = "blocked", "permission" })
			},
			" It asks you something. To save a checkpoint first, run /rex-proj-checkpoint there yourself: it waits for your answer.", false,
		},
		"no report": {
			func(_ *model, r *rexTabs) { r.change("a1", func(s *sessions.OpenSession) { s.State = "" }) },
			" To save a checkpoint first, run /rex-proj-checkpoint there yourself: the board does not know what it does.", false,
		},
	} {
		m, r := closeBoard(t)
		tt.change(&m, r)
		m = pressed(t, onTab(t, update(m, m.loadSessions()()), "A1"), closeKey)
		if said := overKeys(t, m); said != at+tt.want || strings.Contains(helpLine(m), "s checkpoint first") != tt.offers {
			t.Errorf("%s: the board says %q with the keys %q, want %q", name, said, helpLine(m), at+tt.want)
		}
		if tt.offers {
			continue
		}
		if m = pressed(t, m, saveKey); len(r.saved)+len(r.closed) != 0 || m.aimed.tab == nil {
			t.Errorf("%s: s saved %q, closed %q and leaves %+v", name, r.saved, r.closed, m.aimed)
		}
	}
	// An answer that comes after the question is gone says nothing.
	m, _ := closeBoard(t)
	m, cmd := onTab(t, m, "A1").press(closeKey)
	if m = carriedOut(press(m, escKey), cmd); m.aimed.tab != nil || m.footerHeight() > 2 && len(footerSays(m)) > 0 {
		t.Errorf("a late answer asks %+v", m.aimed)
	}
}

// The tab closes once the checkpoint is saved. Meanwhile the board says that it waits and takes keys, d
// calls the wait off, and nothing begins it a second time.
func TestCloseAfterACheckpoint(t *testing.T) {
	ask := func(t *testing.T) (model, *rexTabs) {
		m, r := closeBoard(t)
		return pressed(t, onTab(t, m, "A1"), closeKey), r
	}
	t.Run("saved", func(t *testing.T) {
		m, r := ask(t)
		m, cmd := update(m, tea.WindowSizeMsg{Width: 200, Height: 30}).press(saveKey)
		const says = "| saving a checkpoint of P-002 Bread... then its tab closes; d on it keeps it"
		if said := overKeys(t, m); said != says {
			t.Errorf("the board says %q", said)
		}
		if screen := m.render(); !strings.Contains(screen, savesNote) || !strings.Contains(screen, "Keep the tab") || strings.Contains(screen, "Close the tab") {
			t.Errorf("the row and the detail do not say that it waits:\n%s", screen)
		}
		if on := onProjects(m); !strings.Contains(on.render(), closesNote+"  ") {
			t.Error("the card does not say that it waits")
		}
		if at, _ := m.Update(nil); !at.(model).spinning {
			t.Error("the spinner waits for the next look")
		}
		// It stays while the user goes on, beside what else there is to say, and turns.
		m = press(m, downKey, upKey)
		m.report("a word", nil)
		m.frame++
		if said := overKeys(t, m); said != "a word /"+says[1:] {
			t.Errorf("after two keys the board says %q", said)
		}
		for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 60, Height: 24}, {Width: 42, Height: 9}, {Width: 42, Height: 14}} {
			overKeys(t, onProjects(update(m, size))) // fails where the board is not as large as the terminal
			if said := overKeys(t, update(m, size)); size.Width == 80 && !strings.HasSuffix(said, "keeps it") {
				t.Errorf("80 columns cut the line to %q", said)
			}
		}
		if m = carriedOut(m, cmd); strings.Contains(m.render(), "saving a checkpoint") || !slices.Equal(r.saved, []string{"a1"}) || !slices.Equal(r.closed, []string{"a1"}) || !strings.HasPrefix(m.message, "closed the tab of P-002 Bread;") {
			t.Errorf("saved %q, closed %q, and the board says %q", r.saved, r.closed, m.message)
		}
	})
	t.Run("not saved", func(t *testing.T) {
		m, r := ask(t)
		r.save = func(context.Context) error { return errors.New("it asks you something") }
		m = pressed(t, m, saveKey)
		if said := overKeys(t, m); said != "the tab of P-002 Bread stays open: it asks you something" || len(r.closed) != 0 || len(m.closings) != 0 {
			t.Errorf("closed %q, and the board says %q", r.closed, said)
		}
	})
	t.Run("asks in the end", func(t *testing.T) {
		m, r := ask(t)
		r.save = func(context.Context) error {
			r.change("a1", func(s *sessions.OpenSession) { s.State = "blocked" })
			return nil
		}
		if m = pressed(t, m, saveKey); len(r.closed) != 0 || !strings.Contains(m.message, "asks you something now") {
			t.Errorf("closed %q, and the board says %q", r.closed, m.message)
		}
	})
	t.Run("called off", func(t *testing.T) {
		m, r := ask(t)
		r.save = func(ctx context.Context) error { return ctx.Err() }
		m, cmd := m.press(saveKey)
		m = press(m, closeKey)
		const says = "called off: the tab of P-002 Bread stays open; a checkpoint that has begun goes on"
		if said := overKeys(t, m); said != says || len(m.closings) != 0 || m.aimed.tab != nil {
			t.Errorf("the board says %q", said)
		}
		if m = carriedOut(m, cmd); len(r.closed) != 0 || overKeys(t, m) != says {
			t.Errorf("closed %q, and the board says %q", r.closed, overKeys(t, m))
		}
	})
	t.Run("the board quits", func(t *testing.T) {
		m, r := ask(t)
		ctx, quit := context.WithCancel(context.Background())
		m.refreshes.ctx = ctx
		r.save = func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
		m, cmd := m.press(saveKey)
		over := make(chan tea.Msg)
		go func() { over <- cmd() }()
		quit()
		<-over
		var late []string
		m.calls.wait(func(text string, err error) {
			if err != nil {
				t.Error(err)
			}
			late = append(late, text)
		})
		if len(r.closed) != 0 || !slices.Equal(late, []string{"the tab of P-002 Bread stays open; a checkpoint that has begun goes on"}) {
			t.Errorf("closed %q, and says %q", r.closed, late)
		}
	})
}

// Enter pressed twice on the question does not open the session whose tab is closing.
func TestCloseIsNotUndoneByASecondEnter(t *testing.T) {
	for name, start := range map[string]func(model) model{
		"a row":  func(m model) model { return m },
		"a card": func(m model) model { return press(m, viewKey) },
	} {
		m, r := closeBoard(t)
		m = pressed(t, start(onTab(t, m, "A1")), closeKey)
		m, closes := m.press(openKey)
		m, again := m.press(openKey)
		if again != nil || m.opens != 0 || overKeys(t, m) != "closing the tab of P-002 Bread..." {
			t.Errorf("%s: a second enter opens %d, and the board says %q", name, m.opens, overKeys(t, m))
		}
		if m = carriedOut(m, closes); !slices.Equal(r.closed, []string{"a1"}) {
			t.Errorf("%s: closed %q", name, r.closed)
		}
		// Once the session saves a checkpoint, there is something to see in its tab.
		m.show(sessionsView)
		m = pressed(t, onTab(t, m, "B1"), closeKey)
		m, _ = m.press(saveKey)
		if m, _ = m.press(openKey); m.opens != 1 {
			t.Errorf("%s: enter does not lead to a session that saves its checkpoint: %q", name, m.message)
		}
	}
}

// A floating board that closes after it opened something hides instead while a tab closes, or is to
// once its session has saved a checkpoint: its end would take along why the tab stays open.
func TestAFloatingBoardWaitsForACloseToEnd(t *testing.T) {
	for name, tt := range map[string]struct {
		answer string // to the question about the tab
		waits  bool
	}{
		"a checkpoint first": {saveKey, true},
		"a close":            {openKey, true},
		"left open":          {escKey, false},
	} {
		m, r := closeBoard(t)
		hidden := 0
		m.opts.Once, m.opts.Hide = true, func() error { hidden++; return nil }
		m = pressed(t, onTab(t, m, "A1"), closeKey)
		m, closes := m.press(tt.answer)
		m, opens := onTab(t, m, "C1").press(openKey)
		m, ends := m.handle(opens())
		if quit := quits(ends); quit == tt.waits || tt.waits != (hidden == 1) {
			t.Errorf("%s: the board quits %v, and hides %d times", name, quit, hidden)
		}
		if !tt.waits {
			continue
		}
		r.fails = errors.New("another program takes the keys in its tab")
		if after := carriedOut(m, closes); !strings.Contains(after.message, "another program takes the keys") {
			t.Errorf("%s: a tab that stays open leaves %q", name, after.message)
		}
	}
}

// Rex can close a tab and give no answer in time. The board then says that it closed, as long as both
// a look and Rex have its pane no more. Where these cannot tell either, it says that nobody knows.
func TestATabThatClosedWithoutAnAnswer(t *testing.T) {
	const closed, stays = "closed the tab of P-002 Bread; enter on its card resumes the session", "the tab of P-002 Bread was not closed: no answer in 20s"
	const nobodyKnows = "it is not known whether the tab of P-002 Bread closed: no answer in 20s"
	elsewhere := func(r *rexTabs) { r.change("a1", func(s *sessions.OpenSession) { s.Pane, s.Tab = "a9", "w-a9" }) }
	leaves := func(r *rexTabs) {
		for id, s := range r.open {
			if s.Pane == "a1" {
				delete(r.open, id)
			}
		}
	}
	for name, tt := range map[string]struct {
		does   func(*rexTabs) // what the call did all the same
		unsent error          // what Rex says of the pane after that
		silent bool           // whether a look fails after that
		says   string
	}{
		"it closed":                            {leaves, rex.ErrClosed, false, closed},
		"it did not":                           {func(*rexTabs) {}, nil, false, stays},
		"Claude Code left the pane":            {leaves, rex.ErrAway, false, stays},
		"the pane is in another Rex session":   {func(*rexTabs) {}, rex.ErrMoved, false, stays},
		"it is there, and Claude Code left it": {leaves, rex.ErrMoved, false, stays},
		"a look fails too":                     {leaves, rex.ErrClosed, true, nobodyKnows},
		"Rex does not answer for the pane":     {leaves, errors.New("no answer"), false, nobodyKnows},
		"the session went on in another place": {elsewhere, rex.ErrAway, false, stays},
	} {
		m, r := closeBoard(t)
		m = pressed(t, onTab(t, m, "A1"), closeKey)
		find, over := m.opts.Sessions, false
		m.opts.Sessions = func() (map[string]sessions.OpenSession, error) {
			if over && tt.silent {
				found, _ := find()
				return found, errors.New("no answer") // what it has can be a part of them
			}
			return find()
		}
		m.opts.Unsent = func(sessions.OpenSession) (string, error) {
			if over {
				return "", tt.unsent
			}
			return "", nil
		}
		m.opts.CloseTab = func(sessions.OpenSession) (string, error) {
			tt.does(r)
			over = true
			return "claude --resume s1", errors.New("no answer in 20s")
		}
		m = pressed(t, m, openKey)
		if m.message != tt.says || m.failed != (tt.says != closed) || slices.Contains(rowNames(m), "A1") != (tt.says != closed) {
			t.Errorf("%s: the board says %q (an error: %v), with the rows %q", name, m.message, m.failed, rowNames(m))
		}
	}
}

// Why a checkpoint cannot be saved comes from outside, and does nothing to the terminal.
func TestTheCloseQuestionHasNothingForATerminal(t *testing.T) {
	m, r := closeBoard(t)
	r.unread = errors.New("no\nanswer\x1b[2J\a here")
	m = pressed(t, onTab(t, m, "A1"), closeKey)
	if drawn := m.render(); strings.Contains(drawn, "\x1b[2J") || strings.Contains(drawn, "\a") || !strings.Contains(overKeys(t, m), "no answer here") {
		t.Errorf("the question is %q", overKeys(t, m))
	}
}

// saveKey is offered once the board knows of the checkpoint. No other key moves for that, so a click
// that was on its way to one of them does not save a checkpoint.
func TestTheOfferOfACheckpointMovesNoKey(t *testing.T) {
	for width := 30; width <= 200; width++ {
		board, _ := closeBoard(t)
		m, cmd := onTab(t, update(board, tea.WindowSizeMsg{Width: width, Height: 24}), "A1").press(closeKey)
		before := m.hints()
		m = carriedOut(m, cmd)
		after := m.hints()
		for i, h := range before {
			if after[i] != h {
				t.Errorf("at %d columns %q is at %d, and then %q at %d", width, h.press, h.x, after[i].press, after[i].x)
			}
		}
		if offers := len(after) > len(before); !offers && width > 60 || offers && after[len(after)-1].press != saveKey {
			t.Errorf("at %d columns the keys are %q", width, helpLine(m))
		}
	}
}

// saveKey right after closeKey saves a checkpoint too: it waits until the board knows whether to offer
// that. The tab does not close without the checkpoint meanwhile, and another key takes it back.
func TestSaveKeyBeforeTheOffer(t *testing.T) {
	ask := func(t *testing.T, tab string, change func(*model, *rexTabs)) (model, *rexTabs, tea.Cmd) {
		m, r := closeBoard(t)
		if change != nil {
			change(&m, r)
		}
		m, looks := onTab(t, m, tab).press(closeKey)
		return m, r, looks
	}
	t.Run("saves", func(t *testing.T) {
		m, r, looks := ask(t, "A1", nil)
		m = press(m, saveKey, saveKey, openKey)
		if len(r.closed)+len(r.saved) != 0 || m.aimed.tab == nil {
			t.Fatalf("before the offer it saved %q and closed %q, with the question %+v", r.saved, r.closed, m.aimed)
		}
		after, cmd := m.Update(looks())
		m = after.(model)
		if said := overKeys(t, m); !strings.Contains(said, "saving a checkpoint of P-002 Bread") {
			t.Fatalf("with the offer the board says %q", said)
		}
		if drained(m, cmd); !slices.Equal(r.saved, []string{"a1"}) || !slices.Equal(r.closed, []string{"a1"}) {
			t.Errorf("it saved %q and closed %q", r.saved, r.closed)
		}
	})
	t.Run("taken back", func(t *testing.T) {
		m, r, looks := ask(t, "A1", nil)
		if m = update(press(m, saveKey, escKey), looks()); len(r.saved)+len(r.closed)+len(m.closings) != 0 || m.aimed.key != "" {
			t.Errorf("after esc it saved %q and closed %q, with the question %+v", r.saved, r.closed, m.aimed)
		}
		if m = pressed(t, m, closeKey); len(r.saved) != 0 || m.aimed.tab == nil {
			t.Errorf("the next question saved %q by itself", r.saved)
		}
	})
	// Where there is no offer, the question says why, and openKey answers it.
	for name, tt := range map[string]struct {
		tab    string
		change func(*model, *rexTabs)
	}{
		"up to date":                          {"A1", func(_ *model, r *rexTabs) { r.fresh = true }},
		"cannot be sent /rex-proj-checkpoint": {"A1", func(_ *model, r *rexTabs) { r.unread = errors.New("it has no number") }},
		"no way to save":                      {"A1", func(m *model, _ *rexTabs) { m.opts.Unsaved = nil }},
		"a session of no project":             {"C1", nil},
	} {
		t.Run(name, func(t *testing.T) {
			m, r, looks := ask(t, tt.tab, tt.change)
			if m = update(press(m, saveKey), looks()); len(r.saved)+len(r.closed) != 0 || m.aimed.tab == nil {
				t.Fatalf("it saved %q and closed %q, with the question %+v", r.saved, r.closed, m.aimed)
			}
			if pressed(t, m, openKey); len(r.saved) != 0 || len(r.closed) != 1 {
				t.Errorf("enter saved %q and closed %q", r.saved, r.closed)
			}
		})
	}
}

// A name that is cut shares its mark with the words after it.
func TestTheSavingLineCutsTheNameOnce(t *testing.T) {
	m, _ := closeBoard(t)
	m.all[slices.IndexFunc(m.all, func(p project.Project) bool { return strings.HasPrefix(p.Name, "P-002") })].Name = "P-002 Bread for the whole winter"
	m.place(m.all)
	m, _ = pressed(t, onTab(t, update(m, tea.WindowSizeMsg{Width: 80, Height: 24}), "A1"), closeKey).press(saveKey)
	const want = "| saving a checkpoint of P-002 Bread fo... then its tab closes; d on it keeps it"
	if said := overKeys(t, m); !strings.HasSuffix(said, want) {
		t.Errorf("the board says %q, want %q", said, want)
	}
}

// Rex refuses to close the tab of a session that is stopped, so the board says so and asks nothing. For
// a session without a process ID it cannot know, and asks.
func TestNoQuestionForASessionThatIsStopped(t *testing.T) {
	const refuses = "the tab of P-001 Garden shed was not closed: another program takes the keys in its tab"
	for name, pid := range map[string]int{"stopped": 7, "without a process ID": 0} {
		m, r := closeBoard(t)
		r.blind = rex.ErrAway
		r.change("b1", func(s *sessions.OpenSession) { s.PID = pid })
		m = pressed(t, onTab(t, update(m, m.loadSessions()()), "B1"), closeKey)
		if asks := m.input() == aimInput; asks != (pid == 0) {
			t.Errorf("%s: the board asks %t: %q", name, asks, overKeys(t, m))
		}
		if pid != 0 && (overKeys(t, m) != refuses || !m.failed) {
			t.Errorf("%s: the board says %q", name, overKeys(t, m))
		}
	}
}

// Another session takes the project of a tab while its question is up. The question was about the tab
// of that project, so it goes, and its key closes nothing.
func TestCloseAfterAnotherSessionTookTheProject(t *testing.T) {
	m, r := closeBoard(t)
	r.fresh = true
	m = press(onTab(t, m, "A1"), closeKey)
	linked := slices.Clone(m.all)
	for i := range linked {
		if linked[i].Name == "P-002 Bread" {
			linked[i].Session = "s3"
		}
	}
	m = update(m, projectsMsg{projects: linked, edits: m.edits})
	if asks := m.asking(); len(asks) > 0 {
		t.Errorf("the board still asks %q", asks)
	}
	if next, cmd := m.press(openKey); cmd != nil || len(r.closed) > 0 || chosenTab(next) != "A1" {
		t.Errorf("closed %v with %s selected, and the board says %q", r.closed, chosenTab(next), next.message)
	}
}

// A save outlasts a search, which can begin after it. What the save ended with is not on screen during
// the search, and shows after it. The board fits its terminal all the while.
func TestASaveThatEndsDuringASearchIsToldAfterIt(t *testing.T) {
	for _, tt := range []struct {
		why string
		how func(model) model
	}{
		{"it asks you something", func(m model) model { return typed(m, "bre") }},
		{"it asks you something", func(m model) model { return update(m, tea.PasteMsg{Content: "bre"}) }},
		{strings.TrimSpace(strings.Repeat("no answer from the terminal ", 20)), func(m model) model { return typed(m, "bre") }},
	} {
		m, r := closeBoard(t)
		r.save = func(context.Context) error { return errors.New(tt.why) }
		m, cmd := pressed(t, onTab(t, m, "A1"), closeKey).press(saveKey)
		m = tt.how(update(typed(m, findKey), cmd()))
		if said := overKeys(t, m); !strings.HasPrefix(said, "search: bre_") {
			t.Errorf("during the search the footer says %q", said)
		}
		m = update(m, tea.KeyPressMsg{Code: tea.KeyEscape})
		if said := strings.Join(footerSays(m), " "); !strings.HasPrefix(said, "the tab of P-002 Bread stays open: "+tt.why[:10]) {
			t.Errorf("after the search the footer says %q", said)
		}
		if m = press(m, downKey); m.message != "" {
			t.Errorf("a key after that leaves %q", m.message)
		}
	}
}
