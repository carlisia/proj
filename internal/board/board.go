// Package board shows projects as a kanban board in the terminal.
package board

import (
	"image/color"
	"maps"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/rex"
)

const (
	refreshEvery = 3 * time.Second
	spinEvery    = 150 * time.Millisecond
)

// Options connects the board to the projects and to Rex.
type Options struct {
	// Load returns the projects. Those that come with an error are shown too.
	Load func() ([]project.Project, error)

	// Panes finds the running Claude Code sessions. When it is nil, cards carry no badges
	// and there is no list of sessions.
	Panes func() (map[string]rex.Pane, error)

	// Activity returns what Claude did last in a session. Cards do not show it when it is
	// nil. It is never called concurrently.
	Activity func(session string) claude.Activity

	// Limits returns what is used of the user's plan, which goes at the top of the board. It
	// can be nil. It gets the age from which limits count as old.
	Limits func(old time.Duration) claude.Limits

	// RefreshLimits makes Limits return new ones. It can be nil. It is called when they are
	// old, in the background, and never concurrently.
	RefreshLimits func() error

	// Committed reports whether a commit that Claude left for the user has been made. When
	// it is nil, such a commit counts as ready until the session's next turn. It is never
	// called concurrently.
	Committed func(claude.Commit) bool

	// Open opens a project while the board stays up, and returns a line to show. When it is
	// nil, the board closes and Run returns the choice instead.
	Open func(p project.Project, fresh bool) (string, error)

	// Notify gives a notice outside the board, such as on a phone, when a session starts to
	// need the user. It can be nil. It may be called concurrently.
	Notify func(Notice) error

	// Once closes the board after Open succeeds.
	Once bool

	// SeenFile is where the board keeps what the user has looked at and what they cleared, for
	// other boards and later ones. When it is empty, the board alone knows.
	SeenFile string
}

// Choice is a project picked for opening.
type Choice struct {
	Project project.Project
	Fresh   bool
}

// Run shows the board until the user leaves it. The choice is nil unless one is left for
// the caller to open.
func Run(opts Options) (*Choice, error) {
	final, err := tea.NewProgram(newModel(opts)).Run()
	if err != nil {
		return nil, err
	}
	return final.(model).choice, nil
}

type model struct {
	opts          Options
	width, height int
	background    color.Color        // nil until the terminal reports it
	foreground    color.Color        // of the terminal's text; nil until the terminal reports it
	reported      string             // the status that the terminal was last told, see statusReport
	told          map[string]bool    // what needed the user at the last look, see notify; nil before it
	seen          *seen              // what the user has looked at, and what they cleared
	drawn         *drawn             // the board as View last returned it
	retries       map[string]attempt // the notices whose command failed, by their key in told

	all    []project.Project
	loose  []project.Project // stand-ins for sessions of no project, see looseSessions
	filter filter
	cards  [][]project.Project        // those the filter lets through, one slice per column
	older  int                        // how many more are done, and not among the cards, see maxDone
	panes  map[string]rex.Pane        // by Claude Code session ID
	raw    map[string]rex.Pane        // the same, as they were before seen changed their states
	set    map[string]bool            // the sessions whose wait the user cleared, see clearKey
	did    map[string]claude.Activity // the same
	limits claude.Limits

	// said is when the last message of each session on record was said, by its ID. It is the
	// zero time for a session that does not tell. It has the sessions of the cards that
	// are in the order of activity.
	said    map[string]time.Time
	reading *sync.Mutex // held while Options.Activity is called

	asked      time.Time // when the limits were last refreshed
	refreshing bool      // whether they are being refreshed

	first  []int // topmost visible card of each column
	column int
	from   int      // leftmost column on screen
	picked string   // key of the selected card, empty in an empty column
	left   []string // key of the card that was selected last in each column

	view   view              // the one that is up
	came   string            // key of what was selected in that view when it came up
	rows   []project.Project // the open sessions, in the order of the list, see listed
	chosen string            // key of the selected row of the list, empty in an empty list
	top    int               // topmost visible row of the list

	// was holds the status of each card that was moved out of Unsorted, by its key, for when
	// it is moved back.
	was map[string]string

	// held is the card under the pressed mouse button. Releasing the button there opens the
	// card if opens is set, and moves it if the pointer has left it.
	held struct {
		key          string
		opens, moved bool
	}

	// The cards to select on the way into a filter and back out of it.
	home, landed string

	loaded bool

	// finding tells that keys go into query, which then picks the cards in place of the filter.
	finding bool
	query   string

	// started tells that the view to start with is settled, by the first look at the
	// sessions or by the user. It is the list of the sessions when any of them is open, or
	// else the projects.
	started bool

	// edits counts changes to cards. A load that began before the latest one is out of date.
	edits int

	frame    int // of the spinner
	spinning bool

	message string
	failed  bool

	// The last error of each kind of refresh. It leaves the status bar when the next refresh
	// of that kind succeeds.
	loadError, panesError string

	// opening is the key of the card that is being opened, until that has succeeded or failed.
	opening string

	choice *Choice
}

type (
	projectsMsg struct {
		projects []project.Project
		err      error
		edits    int
		said     map[string]time.Time // see model.said
	}
	panesMsg struct {
		panes  map[string]rex.Pane
		did    map[string]claude.Activity
		limits claude.Limits
		err    error
	}
	openedMsg struct {
		key  string // of the card
		text string
		err  error
	}
	loadProjectsMsg struct{}
	loadPanesMsg    struct{}
	refreshedMsg    struct{}
	spinMsg         struct{}
)

func newModel(opts Options) model {
	return model{opts: opts, seen: &seen{file: opts.SeenFile}, drawn: &drawn{}, reading: new(sync.Mutex), cards: make([][]project.Project, len(columns)), column: active, first: make([]int, len(columns)), left: make([]string, len(columns))}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.loadProjects(), m.loadPanes(), tea.RequestBackgroundColor, tea.RequestForegroundColor)
}

func (m model) loadProjects() tea.Cmd {
	load, edits, read, known, open := m.opts.Load, m.edits, m.reader(), m.said, m.raw
	return func() tea.Msg {
		projects, err := load()
		said := map[string]time.Time{}
		// The sessions on record tell when their projects were last worked on, for the order
		// of the cards, whether they are open or not.
		for _, p := range projects {
			// A session that did not tell is asked again only while it is open: it has
			// nothing new to tell before that.
			at, asked := known[p.Session]
			if _, isOpen := open[p.Session]; read == nil || p.Session == "" || !byActivity(p) || asked && at.IsZero() && !isOpen {
				continue
			}
			said[p.Session] = read(p.Session).SaidAt
		}
		return projectsMsg{projects, err, edits, said}
	}
}

// reader returns Options.Activity for one call at a time, whichever command makes it. It is
// nil when the board has none.
func (m model) reader() func(session string) claude.Activity {
	read, one := m.opts.Activity, m.reading
	if read == nil {
		return nil
	}
	return func(session string) claude.Activity {
		one.Lock()
		defer one.Unlock()
		return read(session)
	}
}

func (m model) loadPanes() tea.Cmd {
	find, read, committed, left := m.opts.Panes, m.reader(), m.opts.Committed, m.opts.Limits
	if find == nil {
		return nil
	}
	return func() tea.Msg {
		panes, err := find()
		did := map[string]claude.Activity{}
		if read != nil {
			for session := range panes {
				did[session] = read(session)
				pane := panes[session]
				// A question or a command in plain text ends the turn, so Rex only knows
				// that the turn is over. The question goes first: its answer can change
				// what there is to commit.
				switch {
				case !isOver(pane.State):
				case did[session].Asks:
					pane.State, pane.Kind, pane.Message = "blocked", "question", did[session].Text
				case did[session].Commit.Title == "":
				case committed == nil || !committed(did[session].Commit):
					pane.State, pane.Message = commitReady, did[session].Commit.Title
				}
				panes[session] = pane
			}
		}
		// A session whose turn is over is still at work while something that it started
		// runs. What it waits for from the user counts for more, and is settled above.
		for session, pane := range panes {
			if isOver(pane.State) && pane.Count("working") > 0 {
				pane.State, pane.Kind = "working", background
				panes[session] = pane
			}
		}
		var limits claude.Limits
		if left != nil {
			limits = left(oldLimits)
		}
		return panesMsg{panes, did, limits, err}
	}
}

func spin() tea.Cmd {
	return tea.Tick(spinEvery, func(time.Time) tea.Msg { return spinMsg{} })
}

// moves reports whether a mark of the board moves: the spinner of a session at work, or the
// pulse of one that rests while what it started works.
func (m model) moves() bool {
	if m.running(working) > 0 {
		return true
	}
	for _, pane := range m.panes {
		if rests(pane) {
			return true
		}
	}
	return false
}

func after(msg tea.Msg) tea.Cmd {
	return tea.Tick(refreshEvery, func(time.Time) tea.Msg { return msg })
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.handle(msg)
	switch msg.(type) {
	case spinMsg:
		// A turn of the spinner moves no column and changes nothing that the board reports.
		if next.loaded {
			cmd = tea.Batch(cmd, next.notify())
		}
		return next, cmd
	case loadProjectsMsg, loadPanesMsg:
		// These start a look, and leave what the board shows as it is.
	default:
		if next.drawn != nil {
			next.drawn.changed()
		}
	}
	next.settle()
	// The terminal hears of it only when what the board reports changes.
	if report := next.statusReport(); next.loaded && report != next.reported {
		next.reported = report
		cmd = tea.Batch(cmd, tea.Raw(report))
	}
	if next.loaded {
		cmd = tea.Batch(cmd, next.notify())
	}
	return next, cmd
}

func (m model) handle(msg tea.Msg) (model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.background = msg.Color
	case tea.ForegroundColorMsg:
		m.foreground = msg.Color
	case loadProjectsMsg:
		return m, m.loadProjects()
	case loadPanesMsg:
		return m, m.loadPanes()
	case projectsMsg:
		m.refreshed(&m.loadError, msg.err)
		if len(msg.said) > 0 {
			said := make(map[string]time.Time, len(m.said)+len(msg.said))
			maps.Copy(said, m.said)
			maps.Copy(said, msg.said)
			m.said = said
		}
		if msg.edits == m.edits && (msg.err == nil || msg.projects != nil) {
			m.place(msg.projects)
		}
		return m, after(loadProjectsMsg{})
	case panesMsg:
		m.refreshed(&m.panesError, msg.err)
		m.limits = msg.limits
		if msg.err == nil {
			var was rex.Pane
			var wasOpen bool
			if p := m.card(); p != nil {
				was, wasOpen = m.pane(*p)
			}
			m.raw, m.did = msg.panes, msg.did
			m.look()
			m.follow(was.State, wasOpen)
		}
		if m.loaded {
			m.place(m.all)
		}
		next := tea.Batch(after(loadPanesMsg{}), m.refreshLimits())
		if !m.spinning && m.moves() {
			m.spinning = true
			next = tea.Batch(next, spin())
		}
		return m, next
	case spinMsg:
		m.frame++
		if m.spinning = m.moves(); m.spinning {
			return m, spin()
		}
	case refreshedMsg:
		m.refreshing = false
	case notifiedMsg:
		m.notified(msg)
		if msg.err != nil {
			m.report("", msg.err)
		}
	case openedMsg:
		if msg.key == m.opening {
			m.opening = ""
		}
		m.report(msg.text, msg.err)
		if msg.err == nil {
			for _, p := range m.everyone() {
				if key(p) == msg.key {
					m.seen.opened(p.Session)
				}
			}
		}
		if msg.err == nil && m.opts.Once {
			return m, tea.Quit
		}
	case tea.KeyPressMsg:
		m.started = true
		if m.finding {
			return m.find(msg)
		}
		return m.press(msg.String())
	case tea.MouseClickMsg:
		m.started = true
		if msg.Button == tea.MouseLeft {
			// A click on a key of the help line presses that key.
			if key, tapped := m.tapped(msg.X, msg.Y); tapped {
				m.held.key = ""
				if m.finding {
					return m.find(key)
				}
				return m.press(key.String())
			}
			return m.click(msg.X, msg.Y)
		}
	case tea.MouseMotionMsg:
		m.drag(msg.X, msg.Y)
	case tea.MouseReleaseMsg:
		return m.release(msg.X, msg.Y)
	case tea.MouseWheelMsg:
		m.started = true
		switch msg.Button {
		case tea.MouseWheelUp:
			m.wheel(msg.X, msg.Y, -1)
		case tea.MouseWheelDown:
			m.wheel(msg.X, msg.Y, 1)
		}
	}
	return m, nil
}

func (m model) press(key string) (model, tea.Cmd) {
	m.report("", nil)
	if m.view == sessionsView && m.listKey(key) {
		return m, nil
	}
	switch key {
	case "q", "esc", "ctrl+c":
		return m, tea.Quit
	case "h", "left":
		m.selectColumn(-1)
	case "l", "right":
		m.selectColumn(1)
	case "k", "up":
		m.selectCard(m.index() - 1)
	case "j", "down":
		m.selectCard(m.index() + 1)
	case "g", "home":
		m.selectCard(0)
	case "G", "shift+g", "end":
		m.selectCard(len(m.cards[m.column]) - 1)
	case "H", "shift+h", "shift+left":
		m.move(-1)
	case "L", "shift+l", "shift+right":
		m.move(1)
	case "K", "shift+k", "shift+up":
		m.reorder(-1, m.index()-1)
	case "J", "shift+j", "shift+down":
		m.reorder(1, m.index()+1)
	case "tab":
		m.nextFilter(1)
	case "shift+tab":
		m.nextFilter(-1)
	case "/":
		m.finding, m.query = true, ""
	case "n":
		m.nextWaiting()
	case clearKey:
		m.clear()
	case viewKey:
		m.show(m.other())
	case "enter":
		return m.open(false)
	case freshKey:
		return m.open(true)
	}
	return m, nil
}

// click selects what is under the pointer. A card selected before opens on the release.
func (m model) click(x, y int) (model, tea.Cmd) {
	m.report("", nil)
	m.held.key = ""
	if y == m.tabRow() && !m.short() && m.headerHeight() > 0 {
		for _, tab := range m.viewTabs() {
			if x >= tab.x && x < tab.x+lipgloss.Width(tab.text) {
				m.show(tab.view)
				return m, nil
			}
		}
	}
	if m.view == sessionsView {
		return m.clickList(x, y)
	}
	if m.headerHeight() > 0 && y == m.chipRow() {
		for _, c := range m.chips() {
			if x >= c.x && x < c.x+lipgloss.Width(c.text) {
				m.setFilter(c.filter)
			}
		}
		return m, nil
	}
	if y == m.headerHeight() {
		before, after := m.beyond()
		lanes := m.lanes()
		last := lanes[len(lanes)-1]
		switch {
		case before >= 0 && x < lipgloss.Width(moreLeft):
			m.column = before
			m.selectCard(m.first[before])
			return m, nil
		case after >= 0 && x >= last.x+lipgloss.Width(m.heading(last.column)):
			m.column = after
			m.selectCard(m.first[after])
			return m, nil
		}
	}
	column, card, button := m.at(x, y)
	if column < 0 {
		return m, nil
	}
	if by := m.hidden(x, y); by != 0 {
		m.scroll(x, y, by)
		return m, nil
	}
	if card < 0 && column == m.column {
		return m, nil
	}
	opens := button || card >= 0 && column == m.column && card == m.index()
	m.column = column
	m.selectCard(max(card, m.first[column]))
	if card >= 0 {
		m.held.key, m.held.opens, m.held.moved = m.picked, opens, false
	}
	return m, nil
}

// release ends what click and drag began with a card.
func (m model) release(x, y int) (model, tea.Cmd) {
	held := m.held
	m.held.key = ""
	if held.key == "" || held.key != m.current() {
		return m, nil
	}
	if !held.moved {
		if held.opens {
			return m.open(false)
		}
		return m, nil
	}
	m.report("", nil)
	column, card, _ := m.at(x, y)
	switch {
	case column < 0:
	case column != m.column:
		m.move(column - m.column)
	case card > m.index():
		m.reorder(1, card)
	case card >= 0 && card < m.index():
		m.reorder(-1, card)
	}
	return m, nil
}

// look takes in the panes as they were read, with what the user has seen and cleared.
func (m *model) look() {
	panes := maps.Clone(m.raw)
	m.set = m.seen.look(panes)
	m.panes = panes
}

// follows are the filters that the view goes to with the selected card, the narrowest first.
var follows = []filter{working, finished, blocked, open}

// follow keeps the selected card in view when a look finds its session in another state than
// it was in, or open when it was not, and the filter no longer lets the card through: the
// filter becomes the narrowest one that does, and the card stays selected. With no such
// filter, as for a session that closed, the filter stays. So it does while all cards show,
// and during a search, which goes by its words.
func (m *model) follow(was string, wasOpen bool) {
	p := m.card()
	if p == nil || m.filter == everything || m.finding || m.query != "" {
		return
	}
	pane, isOpen := m.pane(*p)
	if isOpen == wasOpen && pane.State == was || m.passes(*p, m.filter) {
		return
	}
	m.goWith(*p)
}

// goWith puts the narrowest filter on that lets a card through, when the one in view does
// not. With no such filter, and while all cards show or a search is on, the filter stays.
func (m *model) goWith(p project.Project) {
	if m.filter == everything || m.finding || m.query != "" || m.passes(p, m.filter) {
		return
	}
	for _, f := range follows {
		if m.passes(p, f) {
			// The card is not the one that the filter was entered on, so it stays selected
			// on the way back to all cards.
			m.filter, m.landed = f, ""
			return
		}
	}
}

// clear clears what the selected card's session waits for: the card stays, and shows what
// is asked, but no longer counts as one that needs the user. On a card that was cleared, it
// takes that back.
func (m *model) clear() {
	p := m.selected()
	if p == nil {
		return
	}
	pane, isOpen := m.pane(*p)
	switch {
	case isOpen && m.set[p.Session]:
		m.seen.restore(p.Session)
		// The user sees it on the board, so it is not news to give a notice of.
		if m.told != nil {
			m.told = maps.Clone(m.told)
			m.told[p.Session+"/"+m.raw[p.Session].State] = true
		}
		m.report(p.Name+" needs you again", nil)
	case isOpen && clearable(pane.State):
		m.seen.clear(p.Session, pane)
		m.report(p.Name+" cleared until it says something new; "+clearKey+" takes that back", nil)
	default:
		m.report("only a "+m.thing()+" that needs you can be cleared", nil)
		return
	}
	m.look()
	// The view stays with the other cards of the filter while there are any, for the user to
	// go on with them. A filter that the key emptied would give way to all cards: the view
	// goes with the card instead.
	if m.view == projectsView && m.count(m.filter) == 0 {
		m.goWith(*p)
	}
	m.place(m.all)
}

func (m model) open(fresh bool) (model, tea.Cmd) {
	if m.finding {
		m.endFind()
	}
	p := m.selected()
	if p == nil {
		return m, nil
	}
	if fresh && isLoose(*p) {
		m.report("only a project can start fresh", nil)
		return m, nil
	}
	if key(*p) == m.opening {
		m.report("opening "+p.Name+"...", nil)
		return m, nil
	}
	choice := Choice{*p, fresh}
	if m.opts.Open == nil {
		m.choice = &choice
		return m, tea.Quit
	}
	m.report("opening "+p.Name+"...", nil)
	m.opening = key(*p)
	open := m.opts.Open
	return m, func() tea.Msg {
		text, err := open(choice.Project, choice.Fresh)
		return openedMsg{key(choice.Project), text, err}
	}
}

func (m *model) report(text string, err error) {
	m.failed = err != nil
	if err != nil {
		text = err.Error()
	}
	m.message = strings.Join(strings.Fields(text), " ")
}

// refreshed shows the error of a refresh, or takes down the last one of its kind.
func (m *model) refreshed(last *string, err error) {
	if err != nil {
		m.report("", err)
		*last = m.message
		return
	}
	if m.failed && m.message == *last {
		m.report("", nil)
	}
	*last = ""
}

// selected returns what is selected in the view that is up: a card of the projects, or the
// session of a row of the list, which is a card too. It is nil when that view has nothing.
func (m model) selected() *project.Project {
	if m.view == sessionsView {
		if len(m.rows) == 0 {
			return nil
		}
		return &m.rows[m.row()]
	}
	return m.card()
}

// commitReady is the state of a session whose turn ended with a command that commits its
// work, for the user to run. Rex has no such state: the board tells it from the transcript.
const commitReady = "commit"

// background is the kind of a session at work whose own turn is over: only what it started
// in the background still runs.
const background = "background"

// cleared is the state that a session shows while the user has cleared what it waits for.
const cleared = "done"

// clearKey is the key that clears what the selected card's session waits for.
const clearKey = "c"

// freshKey is the key that starts a new session of the selected project, from its checkpoint.
const freshKey = "f"

// clearable reports whether a state is a wait that the user can clear: for an answer or an
// approval, but not a commit to make or a failure.
func clearable(state string) bool { return state == "blocked" }

// waits reports whether a state means that the session can go no further without the user.
func waits(state string) bool { return state == "blocked" || state == commitReady || state == "error" }

// isOver reports whether a state means that Claude's turn has ended.
func isOver(state string) bool { return state == "done" || state == "idle" || state == "" }
