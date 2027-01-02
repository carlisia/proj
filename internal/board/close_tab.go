package board

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/integrations/terminal/rex"
	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/text"
)

// closing is what the user is asked about a tab before it closes: the tab as it was when the
// question came up. The question stays as it is, and what changed since is looked up once more
// before the tab closes.
type closing struct {
	was  session
	name string // that the question gives the session

	// unsent is the text in the prompt that the user did not send, and isRead whether the prompt
	// could be read. Until the reading is back, both are as for a prompt that cannot be read.
	unsent string
	isRead bool

	// checkpoint is what the question says of the checkpoint of the project, or empty while that is
	// not known. For a session of no project it says that there is nowhere to save one, or is empty
	// where the board cannot make a project. offers is whether saveKey saves a checkpoint first, and
	// makes whether newKey makes a project first.
	checkpoint    string
	offers, makes bool

	tried New // the project that newKey could not make, with what the user typed, else zero
}

// tabClosing is a tab that closes, or that does once its session has saved a checkpoint. For a
// session with other panes beside it, it is the pane of the session.
type tabClosing struct {
	name   string
	what   string             // that closes: "tab" or "pane"
	cancel context.CancelFunc // calls off the wait for a checkpoint, or nil where there is none
}

type (
	// closedMsg is the end of Options.CloseTab, or of the wait before it.
	closedMsg struct {
		tab    *tabClosing
		was    session
		of     *call
		closed bool // whether the tab is gone, else of says why it is not
	}
	// unsavedMsg is what Options.Unsent and Options.Unsaved returned for a session.
	unsavedMsg struct {
		asked   *closing
		unsent  string
		isRead  bool
		isAway  bool // whether another program has the keys, so that CloseTab refuses
		checked bool // whether Options.Unsaved was asked
		unsaved bool
		err     error
	}
)

// askClose asks whether to close the tab of the selected session, or says why there is none to
// close. While its session saves a checkpoint first, it calls that off instead.
func (m model) askClose() (model, tea.Cmd) {
	if m.opts.CloseTab == nil {
		m.report("this board cannot close a tab", nil)
		return m, nil
	}
	p := m.selected()
	if p == nil {
		return m, nil
	}
	if m.looked == nil {
		m.report("the board does not know the open sessions yet", nil)
		return m, nil
	}
	s, isOpen := m.session(*p)
	if !isOpen {
		m.report(m.name(*p)+" has no open session, so it has no tab to close", nil)
		return m, nil
	}
	if tab := m.closings[s.pane]; tab != nil {
		if tab.cancel == nil {
			m.report("closing the "+tab.what+" of "+tab.name+"...", nil)
			return m, nil
		}
		tab.cancel()
		m.forget(s.pane)
		m.report("called off: the "+tab.what+" of "+tab.name+" stays open; a checkpoint that has begun goes on", nil)
		return m, nil
	}
	asked := &closing{was: s, name: s.name}
	if !isNoProject(s.project) {
		asked.name = m.name(s.project)
	} else if m.canName(s) {
		asked.checkpoint, asked.makes = "It has no project to save a checkpoint in: "+newKey+" makes one first.", true
	}
	m.aimed = aim{key: key(*p), tab: asked}
	return m, m.unsavedOf(asked)
}

// askAgain puts the question about a tab back up, once the user has left the one for the title of a
// project or that has made one. It asks as askClose does, of what the session is now. It asks nothing
// once the session has left that tab, which the footer then says, nor over anything that began
// meanwhile. said and err are what became of the project, for the footer.
func (m model) askAgain(asked *closing, said string, err error) (model, tea.Cmd) {
	was := asked.was
	at := slices.IndexFunc(m.sessions, func(s session) bool {
		return s.pane == was.pane && s.claude == was.claude && s.open.Tab == was.open.Tab
	})
	if at < 0 {
		gone := asked.name + " is not in that tab any more, so there is no tab to close"
		if err != nil {
			err = fmt.Errorf("%w; %s", err, gone)
		}
		m.report(strings.TrimPrefix(said+"\n"+gone, "\n"), err)
		return m, nil
	}
	if said != "" || err != nil {
		m.report(said, err)
	}
	p := m.selected()
	if m.input() != viewInput || m.view != sessionsView || p == nil || key(*p) != key(m.sessions[at].target) {
		return m, nil
	}
	return m.askClose()
}

// unsavedOf finds out what the question says of the prompt and of the checkpoint. The question is
// up meanwhile.
func (m model) unsavedOf(asked *closing) tea.Cmd {
	unsent, unsaved, s := m.opts.Unsent, m.opts.Unsaved, asked.was
	if isNoProject(s.project) {
		unsaved = nil
	}
	if unsaved != nil {
		if why := s.takesNothing(); why != "" {
			asked.checkpoint, unsaved = byHand(why), nil
		}
	}
	if unsent == nil && unsaved == nil {
		return nil
	}
	return func() tea.Msg {
		msg := unsavedMsg{asked: asked}
		if unsent != nil {
			text, err := unsent(s.open)
			msg.unsent, msg.isRead = text, err == nil
			msg.isAway = s.open.PID > 0 && errors.Is(err, rex.ErrAway)
		}
		if unsaved != nil {
			msg.checked = true
			msg.unsaved, msg.err = unsaved(s.open, s.project)
		}
		return msg
	}
}

// saveCommand is the command that saves a checkpoint, in a question, which keeps it on one line.
const saveCommand = "/rex" + hyphen + "proj" + hyphen + "checkpoint"

func byHand(why string) string {
	return "To save a checkpoint first, run " + saveCommand + " there yourself: " + why + "."
}

// takesNothing says why nothing may be typed in a session, or is empty for one whose turn is over.
// What it started still reports to it, so it counts as at work until that is over too.
func (s session) takesNothing() string {
	switch {
	case s.reported == stateWorking || s.running+s.waiting > 0:
		return "it is at work"
	case s.reported == stateAsks && !s.offers():
		return "it waits for your answer"
	case s.reported == stateFailed:
		return "its last turn failed"
	case s.reported.traits().group == groupUnknown:
		return "the board does not know what it does"
	}
	return ""
}

// unsaved puts what is not saved in the question that it was looked up for. The question goes where the
// tab cannot close, and where the user has asked for a checkpoint first already, which begins then.
func (m model) unsaved(msg unsavedMsg) (model, tea.Cmd) {
	if m.aimed.tab != msg.asked {
		return m, nil
	}
	if msg.isAway {
		m.aimed = aim{}
		m.report("", fmt.Errorf("the %s of %s was not closed: %w", msg.asked.was.place(), msg.asked.name, rex.ErrAway))
		return m, nil
	}
	now := *msg.asked
	now.unsent, now.isRead = msg.unsent, msg.isRead
	switch {
	case !msg.checked:
	case msg.err != nil && msg.unsent != "":
		now.checkpoint = "To save a checkpoint first, send or clear that text and run " + saveCommand + " there yourself."
	case msg.err != nil:
		now.checkpoint = byHand(text.OneLine(msg.err.Error()))
	case !msg.unsaved:
		now.checkpoint = "Its checkpoint is up to date."
	case now.was.project.Checkpoint == "":
		now.checkpoint, now.offers = "It has no checkpoint: "+saveKey+" saves one first.", true
	default:
		now.checkpoint, now.offers = "It said more since its checkpoint: "+saveKey+" saves one first.", true
	}
	aimed := m.aimed
	aimed.tab, aimed.saves = &now, false
	if m.aimed.saves && now.offers {
		m.aimed = aim{}
		return m.closeAsked(aimed, true)
	}
	m.aimed = aimed
	return m, nil
}

// question is what the board asks about a tab: its name first, and then what closing it takes away,
// in the order of what matters most, for the end is what a small terminal has no room for. The name
// is cut to a room.
func (c closing) question(room int) (asks, loses string) {
	s := c.was
	asks = "close the " + s.place() + " of " + ansi.Truncate(c.name, room, cutMark) + "?"
	switch {
	case s.tab == "":
	case s.place() == "pane":
		asks = "close the pane of " + ansi.Truncate(c.name, room, cutMark) + " in the tab " + s.tab + "?"
	default:
		asks = "close the tab " + s.tab + " of " + ansi.Truncate(c.name, room, cutMark) + "?"
	}
	var says []string
	if c.unsent != "" { // first, as nothing brings it back
		says = append(says, "The unsent text in its prompt is lost.")
	}
	if s.busy() {
		says = append(says, "It is at work.")
	}
	if runs := s.runs(); runs != "" {
		says = append(says, "It still runs "+runs+".")
	}
	if s.place() == "pane" {
		says = append(says, "The rest of the tab stays.")
	}
	switch {
	case s.cleared:
	case s.reported == stateAsks:
		says = append(says, "It asks you something.")
	case s.reported == stateCommit:
		says = append(says, "Its commit is not made yet.")
	}
	if s.open.WithBoard && s.place() == "tab" {
		says = append(says, "This board closes too.")
	}
	if c.checkpoint != "" {
		says = append(says, c.checkpoint)
	}
	for _, one := range says {
		loses += " " + one
	}
	return asks, loses
}

// runs counts the workers and the shells of a session that have not ended, or is empty for none.
func (s session) runs() string {
	count := func(n int, what string) string {
		switch n {
		case 0:
			return ""
		case 1:
			return "1 " + what
		}
		return fmt.Sprintf("%d %ss", n, what)
	}
	workers, shells := s.unended()
	return strings.Join(slices.DeleteFunc([]string{count(workers, "worker"), count(shells, "shell")}, func(one string) bool { return one == "" }), " and ")
}

func (s session) unended() (workers, shells int) {
	for _, w := range s.workers {
		switch {
		case workerState(w) == stateIdle:
		case w.Shell:
			shells++
		default:
			workers++
		}
	}
	return workers, shells
}

// place is what closeKey closes for a session: its pane where the tab has other panes, which stay,
// and else its tab.
func (s session) place() string {
	if len(s.open.Beside) > 0 {
		return "pane"
	}
	return "tab"
}

// lines are the question as the footer has it.
func (c closing) lines(m model) []string {
	width, most := max(1, m.width), m.mostLines()
	const least = 12 // columns that the name keeps
	var wrapped [][]span
	for room := width; ; room = max(least, room-4) {
		asks, loses := c.question(room)
		wrapped = wrapSpans([]span{{asks, bold}, {loses, normal}}, width)
		if len(wrapped) <= most || room == least {
			break
		}
	}
	return m.fitted(wrapped)
}

// gains says what a session has now that closing its tab would take away and that the question did
// not name, or is empty.
func (s session) gains(now session) string {
	workers, shells := s.unended()
	nowWorkers, nowShells := now.unended()
	switch {
	case now.busy() && (!s.busy() || s.open.State != now.open.State):
		return "is at work now"
	case state(now.open.State) == stateAsks && state(s.open.State) != stateAsks:
		return "asks you something now"
	case state(now.open.State) == stateCommit && state(s.open.State) != stateCommit:
		return "has a commit ready now"
	case nowWorkers > workers || nowShells > shells:
		return "runs " + now.runs() + " now"
	case now.open.WithBoard && !s.open.WithBoard && s.place() == "tab":
		return "has this board in its tab now"
	}
	return ""
}

// gainsText is gains for the prompt of the session, which it reads once more. Text that is there
// before the question could name it counts as well.
func (c closing) gainsText(unsent func(sessions.OpenSession) (string, error)) string {
	if unsent == nil {
		return ""
	}
	switch text, err := unsent(c.was.open); {
	case errors.Is(err, rex.ErrClosed), errors.Is(err, rex.ErrMoved): // which closing it says too
		return ""
	case err != nil && c.isRead:
		return "does not show its prompt any more"
	case err == nil && text != "" && text != c.unsent:
		return "has unsent text in its prompt now"
	}
	return ""
}

// closeAsked closes the tab that the user was asked about, as long as its session is still the one
// that is selected. With first, the session saves a checkpoint before that.
func (m model) closeAsked(aimed aim, first bool) (model, tea.Cmd) {
	asked := aimed.tab
	if p := m.selected(); p == nil || key(*p) != aimed.key {
		m.report(m.missed(aimed), nil)
		return m, nil
	}
	was, tab := asked.was, &tabClosing{name: asked.name, what: asked.was.place()}
	ctx := context.Background()
	if first {
		ctx, tab.cancel = context.WithCancel(m.refreshes.ctx)
		m.report("", nil) // savingLine says it, for as long as it lasts
	} else {
		m.report("closing the "+tab.what+" of "+asked.name+"...", nil)
	}
	m.closings = maps.Clone(m.closings)
	if m.closings == nil {
		m.closings = map[string]*tabClosing{}
	}
	m.closings[was.pane] = tab
	find, unsent, save, shut, all := m.finder(), m.opts.Unsent, m.opts.Save, m.opts.CloseTab, m.calls
	return m, func() tea.Msg {
		closed := false
		one := all.do(func() (said string, err error) {
			if first {
				if err := save(ctx, was.open, was.project); ctx.Err() != nil {
					return "the " + tab.what + " of " + tab.name + " stays open; a checkpoint that has begun goes on", nil
				} else if err != nil {
					return "", fmt.Errorf("the %s of %s stays open: %w", tab.what, tab.name, err)
				}
				// The question that it asked, and the commit that it had ready, came before the
				// checkpoint. What it asks since is news.
				was.open.State = string(stateIdle)
			}
			asked := *asked
			asked.was = was
			said, closed, err = closeTab(ctx, asked, find, unsent, shut)
			return said, err
		})
		if one == nil {
			return nil
		}
		return closedMsg{tab, was, one, closed}
	}
}

// closeTab looks at a session once more, closes its tab when that takes away nothing that the user
// was not told, and returns what to say and whether the tab is gone.
func closeTab(ctx context.Context, asked closing, find func() lookedUp, unsent func(sessions.OpenSession) (string, error), shut func(sessions.OpenSession) (string, error)) (said string, closed bool, err error) {
	was, name, what := asked.was, asked.name, asked.was.place()
	found := find()
	if found.err != nil && found.sessions == nil {
		return "", false, fmt.Errorf("the %s of %s stays open: %w", what, name, found.err)
	}
	var now session
	twin := ""
	for id, open := range found.sessions {
		switch claude := claudeSession(id, open); {
		case open.Pane == was.pane && claude == was.claude:
			now = newSession(id, open, found.did[claude])
		case claude == was.claude && open.Tab != was.open.Tab:
			twin = "another tab"
			if at, _ := tabOf(open.Label); at != "" {
				twin = "tab " + at
			}
		}
	}
	if now.pane == "" {
		return "", false, errors.New(name + " is not in that tab any more, so nothing was closed")
	}
	if gains := cmp.Or(was.gains(now), asked.gainsText(unsent)); gains != "" {
		return "", false, fmt.Errorf("%s %s, so its %s stays open; %s asks again", name, gains, what, closeKey)
	}
	if ctx.Err() != nil {
		return "the " + what + " of " + name + " stays open", false, nil
	}
	resume, err := shut(was.open)
	refused := errors.Is(err, rex.ErrAway) || errors.Is(err, rex.ErrMoved) || errors.Is(err, rex.ErrJoined)
	if err != nil && !errors.Is(err, rex.ErrClosed) && !refused {
		gone, known := isGone(was, find, unsent)
		if !known {
			return "", false, fmt.Errorf("it is not known whether the %s of %s closed: %w", what, name, err)
		}
		if gone {
			err = nil // Rex closed it, and did not say so in time
		}
	}
	switch {
	case errors.Is(err, rex.ErrClosed):
		return "the " + what + " of " + name + " was closed already", true, nil
	case err != nil:
		return "", false, fmt.Errorf("the %s of %s was not closed: %w", what, name, err)
	}
	said = "closed the " + what + " of " + name + "; "
	switch {
	case twin != "":
		return said + "its session is still open in " + twin, true, nil
	case resume == "":
		return said + "nothing was said in its session, so there is nothing to resume", true, nil
	case !isNoProject(was.project):
		return said + openKey + " on its card resumes the session", true, nil
	}
	return said + "to resume its session:\n" + resume, true, nil
}

// isGone reports whether the pane of a session is there no more, once closing it failed. It takes both
// signs: a look does not have a pane that Claude Code has left, and one that a look missed is still
// there for Rex. known is false when neither can tell.
func isGone(was session, find func() lookedUp, unsent func(sessions.OpenSession) (string, error)) (gone, known bool) {
	found := find()
	for _, open := range found.sessions {
		if open.Pane == was.pane {
			return false, true
		}
	}
	if found.err != nil || unsent == nil {
		return false, false
	}
	_, err := unsent(was.open)
	gone = errors.Is(err, rex.ErrClosed)
	return gone, gone || err == nil || errors.Is(err, rex.ErrAway) || errors.Is(err, rex.ErrMoved)
}

// closed takes the row of a tab that closed off the board, without waiting for the next look. A
// tab that stays open keeps its row, and the footer says why it does.
func (m *model) closed(msg closedMsg) {
	waits := m.closings[msg.was.pane] == msg.tab // or the user called it off, which the board told them
	if waits {
		m.forget(msg.was.pane)
	}
	switch {
	case msg.closed:
		m.report(msg.of.text, nil)
	case !waits:
		return
	case msg.tab.cancel == nil:
		m.report(msg.of.text, msg.of.err)
		return
	default:
		m.cover(cmp.Or(msg.of.err, errors.New(msg.of.text)))
		return
	}
	m.gone = maps.Clone(m.gone)
	if m.gone == nil {
		m.gone = map[string]bool{}
	}
	if msg.tab.what == "pane" {
		m.gone[msg.was.pane] = true
	} else {
		m.gone[msg.was.open.Tab] = true
	}
	m.looked = maps.Clone(m.looked)
	maps.DeleteFunc(m.looked, func(_ string, s session) bool { return m.gone[s.open.Tab] || m.gone[s.pane] })
	if m.loaded {
		m.place(m.all)
	}
}

// forget drops what the board knows of the closing of the tab that a pane is in.
func (m *model) forget(pane string) {
	m.closings = maps.Clone(m.closings)
	delete(m.closings, pane)
}

// saving returns the closings that wait for a checkpoint.
func (m model) saving() (all []*tabClosing) {
	for _, tab := range m.closings {
		if tab.cancel != nil {
			all = append(all, tab)
		}
	}
	return all
}

// savingLine is the line of the footer about the sessions that save a checkpoint before their tab
// closes. It stays until the last one is done, whatever else the footer says. It is empty while there
// is none, and where the footer has no room for it. The name is cut first.
func (m model) savingLine() string {
	saving := m.saving()
	if len(saving) == 0 || max(1, len(m.footerLines())) >= m.mostLines() {
		return ""
	}
	start, name := "saving a checkpoint of ", saving[0].name
	end := "... then its " + saving[0].what + " closes; " + closeKey + " on it keeps it"
	if n := len(saving); n > 1 {
		start, name = fmt.Sprintf("saving %d checkpoints", n), ""
		end = "... then each tab or pane closes; " + closeKey + " on one keeps it"
	}
	const least = 12 // columns that the name keeps
	start = spinner[m.frame%len(spinner)] + " " + start
	name = ansi.Truncate(name, max(least, m.width-len(start)-len(end)), "") // end begins with the mark
	return ansi.Truncate(start+name+end, m.width, cutMark)
}

// saves reports whether the tab of a session closes once the session has saved a checkpoint.
func (m model) saves(s session) bool {
	tab := m.closings[s.pane]
	return tab != nil && tab.cancel != nil
}

// closes says what closeKey does to what is selected, or is empty where that has nothing to close.
func (m model) closes() string {
	p := m.selected()
	if p == nil || m.opts.CloseTab == nil {
		return ""
	}
	s, isOpen := m.session(*p)
	switch {
	case !isOpen:
		return ""
	case m.saves(s):
		return "keep the " + s.place()
	}
	return "close the " + s.place()
}

// lookedUp is what a look finds of the open sessions.
type lookedUp struct {
	sessions map[string]sessions.OpenSession // as in Options.Sessions, with what the board makes of their states
	did      map[string]claude.Activity      // by Claude Code session ID
	at       time.Time                       // when Options.Sessions returned
	err      error
}
