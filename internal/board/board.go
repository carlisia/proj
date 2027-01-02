// Package board shows projects as a kanban board in the terminal.
package board

import (
	"cmp"
	"context"
	"errors"
	"image/color"
	"maps"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/text"
	"github.com/carlisia/rex-proj/internal/usage"
)

const (
	lookEvery = 3 * time.Second
	spinEvery = 150 * time.Millisecond
)

// Options connects the board to the projects and to Rex.
type Options struct {
	// Load returns the projects. Those that come with an error are shown too.
	// It waits for no download: a project that is off the disk has Away, and a later call has the rest.
	Load func() ([]project.Project, error)

	// Categories returns the categories of the projects, in the order that the board goes
	// through them, with "" for the projects in none. When it is nil or returns none, the
	// projects view shows all projects and names no category.
	Categories func() ([]string, error)

	// CategoryFile is where the board keeps the category that it showed last, for later boards
	// to come up on. When it is empty, they come up on the first.
	CategoryFile string

	// Sessions finds the open Claude Code sessions. When it is nil, cards carry no badges
	// and there is no list of sessions. It may be called concurrently.
	Sessions func() (map[string]sessions.OpenSession, error)

	// Used returns when the user last used a key or the mouse while the Rex app was in front,
	// and the zero time when it was not or that cannot be known. A look waits for it, and
	// asks only when it can show that an unread session was read. When it is nil, or gives
	// nothing, a session is seen by the other signs alone. It is never called concurrently.
	Used func() time.Time

	// Activity returns what Claude did last in a session. Cards do not show it when it is
	// nil. It is called for several sessions at once.
	Activity func(session string) claude.Activity

	// Providers are those whose limits go at the top of the board. There can be none. They are
	// read along with the sessions, so a board without Sessions shows no limits. The user goes
	// through them by name, whatever their order here.
	Providers []Provider

	// ProviderFile is where the board keeps the name of the provider that the user went to
	// last, for later boards to come up on. When it is empty, or that provider is not among
	// those that have given their limits, the first of them in Providers is shown.
	ProviderFile string

	// Rounded gives the names that are lit in the header round ends, for a terminal that has the
	// characters for them, which few fonts have. Without it the ends are square.
	Rounded bool

	// Committed reports whether a commit that Claude left for the user has been made. When
	// it is nil, such a commit counts as ready until the session's next turn. It is called for
	// several commits at once.
	Committed func(claude.Commit) bool

	// Open opens a project while the board stays up, and returns lines to show. When it is
	// nil, the board closes and Run returns the choice instead. The last line is whole in the
	// footer wherever it fits, and the others give way to it.
	Open func(p project.Project, fresh bool) (string, error)

	// Create makes a project and links a session to it, and returns that project with lines to show,
	// of which the last is whole as that of Open. An error without a project means that nothing was
	// made, and one with a project that it is there without its session: the lines then say how to
	// link it. It is nil for a board that cannot make one. It is never called concurrently.
	Create func(New) (p project.Project, said string, err error)

	// CloseTab closes the tab of a session, or only its pane where others are beside it, and returns
	// the command that resumes it, or "" when there is nothing to resume. It closes nothing when that is no
	// longer the tab that the look found. When it is nil, the board cannot close a tab. It may be
	// called concurrently.
	CloseTab func(sessions.OpenSession) (resume string, err error)

	// Unsaved reports whether a session said more since the checkpoint of its project was saved. An
	// error says why the board cannot have it save one. It is nil for a board that cannot, and may
	// be called concurrently.
	Unsaved func(sessions.OpenSession, project.Project) (bool, error)

	// Unsent returns the text in the prompt of a session that the user did not send, or "" for none.
	// An error means that the prompt cannot be read. When it is nil, the board says nothing of such
	// text. It may be called concurrently.
	Unsent func(sessions.OpenSession) (text string, err error)

	// Save has a session save a checkpoint of its project, and returns nil only once that is saved
	// and the turn is over. It goes on for as long as that takes, or until the context ends. It is
	// there whenever Unsaved is, and may be called concurrently.
	Save func(context.Context, sessions.OpenSession, project.Project) error

	// Late gets what Open, Create or CloseTab returned that the board did not show, as it closed first.
	// Run calls it before it returns, one call at a time, and waits for what is under way for
	// callsEnd at most: an error then says that there was no answer. Where that takes longer than
	// callsSlow, Late gets a line first that says what Run waits for.
	Late func(text string, err error)

	// Hide hides the floating pane that the board is in, while the board goes on. It is nil for
	// a board that is in none: escKey then does nothing, and the listing of the keys does not
	// offer it for that. It is never called concurrently.
	Hide func() error

	// ViewFile is where a board that floats keeps the view that is up, and on the projects the
	// category and the selected card too, for the next one to come up on. When it is empty, or
	// the file is, the board comes up on the sessions if any is open.
	ViewFile string

	// From returns the pane that the user was in when they brought the board up, once for each
	// time that they do, and else nothing. A board with it asks as it starts and at each
	// SIGWINCH. It is nil for a board that is in no floating pane.
	From func() string

	// Copy puts text on the user's clipboard, and returns once it is there. When it is nil, the
	// board asks the terminal to do that, which does not say whether it did. An error has none of
	// the text. It may be called concurrently.
	Copy func(text string) error

	// Message returns the latest message of a session, whole and as Claude wrote it. When it is
	// nil, the board does not offer to copy one. It may be called concurrently.
	Message func(session string) (string, error)

	// Notify gives a notice outside the board, such as on a phone, when a session starts to
	// need the user. It can be nil. It may be called concurrently. ErrNotGiven leaves the notice to
	// another board: this one asks again, until that has given it or the session needs nobody.
	Notify func(Notice) error

	// Once closes the board after Open succeeds. A board with Hide hides instead after a fresh
	// start that replaced a session, and so still has what Open returned when it shows again. It
	// does so too while a tab closes, or is to close after a checkpoint, and has what became of that.
	Once bool

	// Mark has Rex mark the tab of a pane as unread or as read, as clearKey does with the session
	// there. When it is nil, or for a session on no pane, the mark is on the board alone. The mark
	// on the board never waits for it, nor depends on it. It is never called concurrently.
	Mark func(pane string, unread bool) error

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
	ctx, end := context.WithCancel(context.Background())
	// Closing the pane of the board hangs up, more than once at times. That ends the board as the
	// user does, and not before its refreshes have ended.
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGHUP)
	defer stop()
	shown := make(chan os.Signal, 1)
	if opts.From != nil {
		signal.Notify(shown, syscall.SIGWINCH)
		defer signal.Stop(shown)
	}
	m := newModel(opts)
	m.showSignals, m.refreshes.ctx = shown, ctx
	final, err := run(ctx, inMargins{model: m})
	end()
	m.refreshes.wait()
	m.marks.wait()
	m.calls.wait(opts.Late)
	if err != nil {
		return nil, err
	}
	return final.(inMargins).choice, nil
}

// run runs a model in the terminal until it quits or ctx ends. Bubble Tea reads the size of the
// terminal before it listens for changes of it, and Rex can give a new pane its size in between.
// The first change since before that reading makes it read the size again.
func run(ctx context.Context, m tea.Model, opts ...tea.ProgramOption) (tea.Model, error) {
	resized := make(chan os.Signal, 1)
	signal.Notify(resized, syscall.SIGWINCH)
	defer signal.Stop(resized)
	program := tea.NewProgram(m, append(opts, tea.WithContext(ctx))...)
	go func() {
		select {
		case <-resized:
			program.Send(tea.RequestWindowSize())
		case <-ctx.Done():
		}
	}()
	return program.Run()
}

type model struct {
	opts          Options
	width, height int
	background    color.Color          // nil until the terminal reports it
	reported      string               // the status that the terminal was last sent, see statusReport
	told          map[string]bool      // what needed the user at the last look, see notify; nil before it
	since         map[string]time.Time // when each need that was in told was reported, by its key there
	seen          *seen                // what the user has looked at, and what they cleared
	drawn         *drawn               // the board as View last returned it
	padding       int                  // the room for a pill beside a name of the header, see spaced
	retries       map[string]*attempt  // the notices whose command runs or failed, by their key in told

	all    []project.Project // those of every category
	filter filter
	cards  [][]project.Project // those of the category that the filter lets through, one slice per column
	older  int                 // how many more are done, and not among the cards, see lastDone

	providers []provider // as in Options.Providers
	refreshes *refreshes // of their limits
	calls     *calls     // of Options.Open and Options.Create
	marks     *marks     // for Options.Mark
	shown     string     // the name of the one that the user went to last, see cycle

	zone *time.Location // of the computer at the last look, or nil before it, see now

	// clock is the time that the board is drawn for, see draw. The zero one is the time that it is.
	clock time.Time

	categories []string          // as in Options.Categories
	category   string            // the one that the projects view shows, or project.All
	picks      map[string]string // the picked of each category that was left
	aimed      aim
	naming     naming

	closings map[string]*tabClosing // by the pane of the session
	gone     map[string]bool        // the tabs and panes that this board closed: a look from before still finds them

	// The open sessions as the last look found them, by their IDs, and with their projects, see
	// joined. The first are nil before that look, and the second while no project is loaded.
	// What draws a session takes it from the second.
	looked   map[string]session
	sessions []session

	// said is when the last message of each session on record was said, by its ID. It is the
	// zero time for a session that does not say. It has the sessions of the cards that
	// are in the order of activity.
	said    map[string]time.Time
	reading chan struct{} // has one for each call of Options.Activity that goes on

	first  []int // topmost visible card of each column
	column int
	from   int      // leftmost column on screen
	picked string   // key of the selected card, empty in an empty column
	left   []string // key of the card that was selected last in each column

	view   view      // the one that is up
	came   string    // key of what was selected in that view when it came up
	rows   []session // the open sessions, in the order of the list, see listed
	chosen string    // key of the selected row of the list, empty in an empty list
	top    int       // topmost visible row of the list

	// scrolled is where in the last message of the selected session the user scrolled to. It is
	// the zero value at the end of the message, where every message comes up.
	scrolled scrolled

	// copying is the text of the detail or of a card that the user selects with the pointer, from
	// the press of the mouse button to its release, else nil. What it points to does not change.
	copying *selection
	pulling bool // whether a pullMsg is on its way

	// revealsIdle means that the detail names the idle workers of every session, not only counts them.
	revealsIdle bool

	// was holds the status of each card that was moved out of Unsorted, by its key, for when
	// it is moved back.
	was map[string]string

	// held is the card or the row that a release opens, by its key: the one that was selected before
	// the press on it, until the pointer leaves the cell of that press.
	held struct {
		key  string
		x, y int
	}

	// The cards to select on the way into a filter and back out of it.
	home, landed string

	loaded bool

	// finding means that keys go into query, which then picks the cards in place of the filter.
	finding  bool
	query    string
	searched string // the query that the rows and cards are of, see place
	before   string // key of what was selected when the search began

	// helping means that the listing of the keys is over the board, which then takes no key
	// itself. helpTop is the topmost line of the listing that shows.
	helping bool
	helpTop int

	// started means that the view to start with is settled, by the first look at the
	// sessions or by the user. It is the list of the sessions when any of them is open, or
	// else the projects.
	started bool

	// wanted means that the user asked who needs them before the first look could tell.
	wanted bool

	// last is where the board before this one was left, and noted what ViewFile has of this one.
	last  lastView
	noted string

	// cameFrom is the pane that the user was in when they brought the board up, at the time shownAt,
	// until its session is selected or that is settled in another way, see land.
	cameFrom    string
	shownAt     time.Time
	showSignals <-chan os.Signal // has one when Options.From may have a pane

	// edits counts changes to cards. A load that began before the latest one is out of date.
	edits int

	frame    int // of the spinner
	spinning bool

	message string
	failed  bool
	covers  bool // whether that is an error which no key led to, see cover

	// covered is the message that such an error stands in place of, and coveredFailed whether that
	// is an error too.
	covered       string
	coveredFailed bool

	// The last error of reading the projects, and of a look. It leaves the status bar when the
	// next one of its kind succeeds.
	loadError, sessionsError string
	// When the look at the projects and the one at the sessions began that have no answer yet.
	loading, looking time.Time

	// cloud says what the last reading of the projects found to be off the disk, or is empty.
	cloud string

	// hiding means that Options.Hide is under way.
	hiding bool

	// opening is the key of the card that is being opened, until that has succeeded or failed.
	// The user can open another one meanwhile: opens is how many are under way.
	opening string
	opens   int

	choice *Choice
}

type (
	projectsMsg struct {
		projects   []project.Project
		categories []string
		err        error
		edits      int
		said       map[string]time.Time // see model.said
	}
	sessionsMsg struct {
		sessions map[string]sessions.OpenSession // as in Options.Sessions
		did      map[string]claude.Activity      // by Claude Code session ID
		limits   []usage.Limits                  // in the order of Options.Providers
		began    time.Time                       // when Options.Sessions was called
		at       time.Time                       // when Options.Sessions returned
		used     time.Time                       // as in Options.Used, or zero when it was not asked
		zone     *time.Location                  // of the computer
		err      error
	}
	openedMsg struct {
		key      string // of the card
		text     string
		err      error
		replaced bool // whether it is a fresh start, of a project that had a session
		of       *call
	}
	hiddenMsg       struct{ err error }   // what Options.Hide returned
	shownMsg        struct{ from string } // what Options.From returned for a board that was hidden
	loadProjectsMsg struct{}
	loadSessionsMsg struct{}
	refreshedMsg    struct{ provider int } // its place in Options.Providers
	copiedMsg       struct {
		text string // what the footer says of it
		err  error
	}
	// createdMsg is the end of Options.Create. The project is zero when nothing was made.
	createdMsg struct {
		key     string // of the session, as in naming
		project project.Project
		said    string
		err     error
		of      *call
	}
	unmarkedMsg struct{ err error } // an error of Options.Mark that the user has yet to see
	// notifiedMsg is the end of Options.Notify.
	notifiedMsg struct {
		key  string // of the notice, as in needing
		of   *attempt
		err  error
		name string // of the session, as its notice has it
	}
	pullMsg struct{} // scrolls the message while the pointer is held past an end of it
	spinMsg struct{}
	// slowMsg comes every slowLook/3, and has the board drawn while no look answers.
	slowMsg struct{}
)

func newModel(opts Options) model {
	m := model{opts: opts, providers: providersOf(opts.Providers), refreshes: &refreshes{ctx: context.Background()}, calls: &calls{}, marks: &marks{}, shown: lastProvider(opts.ProviderFile), seen: newSeen(opts), drawn: &drawn{}, reading: make(chan struct{}, readers), cards: make([][]project.Project, len(columns)), column: active, first: make([]int, len(columns)), left: make([]string, len(columns)), last: readView(opts.ViewFile)}
	m.picked = m.last.card
	// Init starts the first look at each, and has no way to note when.
	if m.loading = time.Now(); opts.Sessions != nil {
		m.looking = m.loading
	}
	if opts.From != nil {
		m.cameFrom = opts.From()
	}
	return m
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.loadProjects(), m.loadSessions(), tea.RequestBackgroundColor, m.awaitShow(), watchLooks())
}

// slowLook is how long a look can go without an answer before the footer says so.
const slowLook = 30 * time.Second

func watchLooks() tea.Cmd {
	return tea.Tick(slowLook/3, func(time.Time) tea.Msg { return slowMsg{} })
}

// unanswered says in one line which look has had no answer for slowLook or longer, and for how long:
// what the board shows of that is from before it. It is empty while the looks answer.
func (m model) unanswered() string {
	for _, look := range []struct {
		of    string
		began time.Time
	}{{"projects", m.loading}, {"sessions", m.looking}} {
		if waited := time.Since(look.began); !look.began.IsZero() && waited >= slowLook {
			return look.of + " not read for " + age(waited)
		}
	}
	return ""
}

func (m model) loadProjects() tea.Cmd {
	load, edits, read, known, open := m.opts.Load, m.edits, m.reader(), m.said, m.looked
	list, categories, all := m.opts.Categories, m.categories, m.all
	return func() tea.Msg {
		projects, err := load()
		if err != nil && projects != nil {
			projects = append(projects, unlisted(all, projects)...)
		}
		// What keeps the categories from being read keeps the projects too, whose error says so.
		if list != nil {
			if now, err := list(); err == nil {
				categories = now
			}
		}
		ask := map[string]bool{}
		// The sessions on record show when their projects were last worked on, for the order
		// of the cards, whether they are open or not.
		for _, p := range projects {
			// A session that did not say is asked again only while it is open: it has
			// nothing new to say before that.
			at, asked := known[p.Session]
			if _, isOpen := open[p.Session]; read == nil || p.Session == "" || !byActivity(p) || asked && at.IsZero() && !isOpen {
				continue
			}
			ask[p.Session] = true
		}
		said := map[string]time.Time{}
		if read != nil {
			for session, did := range read(ask) {
				said[session] = did.SaidAt
			}
		}
		return projectsMsg{projects, categories, err, edits, said}
	}
}

// readers is how many calls of Options.Activity go on at a time: a transcript takes a processor
// while it is read, and up to tens of megabytes of memory.
const readers = 8

// reader returns what asks Options.Activity about sessions, side by side and readers at a time,
// whichever commands do so. It is nil when the board has none.
func (m model) reader() func(sessions map[string]bool) map[string]claude.Activity {
	read, reading := m.opts.Activity, m.reading
	if read == nil {
		return nil
	}
	return func(sessions map[string]bool) map[string]claude.Activity {
		did := make(map[string]claude.Activity, len(sessions))
		var all sync.WaitGroup
		var one sync.Mutex // held while did is written
		for session := range sessions {
			reading <- struct{}{}
			all.Go(func() {
				defer func() { <-reading }()
				activity := read(session)
				one.Lock()
				defer one.Unlock()
				did[session] = activity
			})
		}
		all.Wait()
		return did
	}
}

func (m model) loadSessions() tea.Cmd {
	find, providers := m.finder(), m.providers
	lastUse, known := m.opts.Used, m.looked
	if find == nil {
		return nil
	}
	return func() tea.Msg {
		began := time.Now()
		found := find()
		var used time.Time
		for id, open := range found.sessions {
			if lastUse != nil && mayBeRead(open, known[id]) {
				used = lastUse()
				break
			}
		}
		limits := make([]usage.Limits, len(providers))
		for i, p := range providers {
			limits[i] = p.Read(oldLimits)
		}
		return sessionsMsg{found.sessions, found.did, limits, began, found.at, used, zoneNow(), found.err}
	}
}

// finder returns what finds the open sessions, or nil for a board without Options.Sessions.
func (m model) finder() func() lookedUp {
	find, read, committed := m.opts.Sessions, m.reader(), m.opts.Committed
	if find == nil {
		return nil
	}
	return func() lookedUp {
		sessions, err := find()
		at := time.Now()
		did := map[string]claude.Activity{}
		if read != nil {
			ask := map[string]bool{}
			for id, open := range sessions {
				ask[claudeSession(id, open)] = true
			}
			did = read(ask)
			ready := readyCommits(sessions, did, committed)
			for id, open := range sessions {
				session := claudeSession(id, open)
				// A question or a command in plain text ends the turn, so Rex only knows
				// that the turn is over. The commit goes first: it is known only until the
				// next turn, which an answer starts, and the question outlasts the commit.
				commit := did[session].Commit
				switch {
				case !state(open.State).isOver():
				case ready[id]:
					open.State, open.Message = string(stateCommit), commit.Title
					if commit.Title == claude.Untitled {
						open.Message = did[session].Text
					}
				case did[session].Asks:
					open.State, open.Kind, open.Message = string(stateAsks), kindQuestion, did[session].Text
				}
				sessions[id] = open
			}
		}
		// A session whose turn is over is still at work while something that it started
		// runs. What it waits for from the user counts for more, and is settled above.
		for id, open := range sessions {
			if state(open.State).isOver() && open.Count(string(stateWorking)) > 0 {
				open.State, open.Kind = string(stateWorking), onlyWorkers
				sessions[id] = open
			}
		}
		return lookedUp{sessions, did, at, err}
	}
}

// readyCommits returns the sessions whose turn ended with a commit that the user has yet to make.
// committed is Options.Committed, and answers about all of them side by side.
func readyCommits(sessions map[string]sessions.OpenSession, did map[string]claude.Activity, committed func(claude.Commit) bool) map[string]bool {
	ready := map[string]bool{}
	var all sync.WaitGroup
	var one sync.Mutex // held while ready is written
	for id, open := range sessions {
		commit := did[claudeSession(id, open)].Commit
		if commit.Title == "" || !state(open.State).isOver() {
			continue
		}
		all.Go(func() {
			if committed == nil || !committed(commit) {
				one.Lock()
				defer one.Unlock()
				ready[id] = true
			}
		})
	}
	all.Wait()
	return ready
}

func spin() tea.Cmd {
	return tea.Tick(spinEvery, func(time.Time) tea.Msg { return spinMsg{} })
}

// moves reports whether a mark of the board moves: the spinner of a session at work, or of one that
// saves a checkpoint before its tab closes.
func (m model) moves() bool {
	if len(m.saving()) > 0 {
		return true
	}
	for _, s := range m.looked {
		if m.loaded && s.state == stateWorking {
			return true
		}
	}
	return false
}

func after(msg tea.Msg) tea.Cmd {
	return tea.Tick(lookEvery, func(time.Time) tea.Msg { return msg })
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.handle(msg)
	switch msg.(type) {
	case spinMsg:
		// A turn of the spinner moves no column and changes nothing that the board reports.
		cmd = tea.Batch(cmd, next.notify())
		return next, cmd
	case loadProjectsMsg, loadSessionsMsg:
		// These start a look, and leave what the board shows as it is.
	default:
		// A wait changes the board only once the footer says how long it has been.
		if _, waits := msg.(slowMsg); next.drawn != nil && (!waits || next.unanswered() != "") {
			next.drawn.changed()
		}
	}
	if !next.spinning && len(next.saving()) > 0 { // which does not wait for the next look
		next.spinning = true
		cmd = tea.Batch(cmd, spin())
	}
	next.settle()
	next.noteView()
	// The terminal hears of it only when what the board reports changes.
	if report := next.statusReport(); next.loaded && report != next.reported {
		next.reported = report
		cmd = tea.Batch(cmd, tea.Raw(report))
	}
	cmd = tea.Batch(cmd, next.notify())
	return next, cmd
}

func (m model) handle(msg tea.Msg) (model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height, m.copying = msg.Width, msg.Height, nil
	case tea.BackgroundColorMsg:
		m.background = msg.Color
	case loadProjectsMsg:
		m.loading = time.Now()
		return m, m.loadProjects()
	case loadSessionsMsg:
		m.looking = time.Now()
		return m, m.loadSessions()
	case slowMsg:
		return m, watchLooks()
	case projectsMsg:
		m.loading = time.Time{}
		folders, err := foldersAway(msg.err)
		closed, err := closedCategories(err)
		m.outcome(&m.loadError, err)
		// shortcut: a category that cannot be read has this line to itself; say both once that is met.
		m.cloud = cmp.Or(closed, m.inCloud(msg.projects, folders))
		if len(msg.said) > 0 {
			said := make(map[string]time.Time, len(m.said)+len(msg.said))
			maps.Copy(said, m.said)
			maps.Copy(said, msg.said)
			m.said = said
		}
		if msg.edits == m.edits && (msg.err == nil || msg.projects != nil) {
			m.categories = msg.categories
			m.place(m.recalled(msg.projects))
		}
		return m, after(loadProjectsMsg{})
	case sessionsMsg:
		m.looking = time.Time{}
		maps.DeleteFunc(msg.sessions, func(_ string, open sessions.OpenSession) bool { return m.gone[open.Tab] || m.gone[open.Pane] })
		m.outcome(&m.sessionsError, msg.err)
		m.learn(msg.limits)
		m.zone = msg.zone
		if msg.err == nil || msg.sessions != nil {
			var was session
			var wasOpen bool
			if p := m.card(); p != nil {
				was, wasOpen = m.session(*p)
			}
			m.seen.latest, m.seen.began = use{msg.at, msg.used}, msg.began
			m.meet(msg.sessions, msg.did)
			m.follow(was.state, wasOpen)
		}
		if m.loaded {
			m.place(m.all)
		}
		m.landAt(msg.began)
		m.needed()
		next := tea.Batch(after(loadSessionsMsg{}), m.refreshLimits())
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
		m.refreshed(msg)
	case notifiedMsg:
		if again, in := m.notified(msg); msg.err != nil && !errors.Is(msg.err, ErrNotGiven) {
			m.cover(unalerted(msg, again, in))
			if msg.of != nil {
				msg.of.said = m.message
			}
		}
	case unmarkedMsg:
		m.cover(msg.err)
	case hiddenMsg:
		m.hiding = false
		if msg.err != nil {
			m.cover(msg.err)
		}
	case shownMsg:
		m.cameFrom, m.shownAt = msg.from, time.Now()
		m.land()
		return m, m.awaitShow()
	case copiedMsg:
		if msg.err != nil {
			m.cover(msg.err) // a message that was to be copied comes back at the next key
			break
		}
		m.report(msg.text, nil)
	case pullMsg:
		return m.pull()
	case openedMsg:
		m.opens = max(0, m.opens-1)
		if msg.key == m.opening {
			m.opening = ""
		}
		m.report(msg.text, msg.err)
		if s, isOpen := m.sessionAt(msg.key); isOpen && msg.err == nil {
			m.seen.opened(s)
		}
		// The end of the board would cut off what is still being opened, and what a closing tab says.
		closes := msg.err == nil && m.opts.Once && m.opens == 0
		if closes && (!msg.replaced && len(m.closings) == 0 || m.opts.Hide == nil) {
			return m, tea.Quit // which takes the footer with it, so what it says goes to Late
		}
		m.calls.shown(msg.of)
		if closes {
			return m.hide()
		}
	case createdMsg:
		m, cmd := m.created(msg)
		m.calls.shown(msg.of)
		return m, cmd
	case unsavedMsg:
		return m.unsaved(msg)
	case closedMsg:
		m.closed(msg)
		m.calls.shown(msg.of)
	case tea.KeyPressMsg:
		m.started, m.cameFrom, m.copying = true, "", nil
		return m.take(msg)
	case tea.PasteMsg:
		switch m.input() {
		case namingInput:
			if !m.naming.making {
				m.naming.title, m.naming.refused = pasted(m.naming.title, msg.Content), ""
			}
		case findInput:
			m.paste(msg.Content)
		}
	case tea.MouseClickMsg:
		m.started, m.cameFrom = true, ""
		if msg.Button == tea.MouseLeft {
			m.copying = nil
			// A click on a key of the help line presses that key.
			if key, tapped := m.tapped(msg.X, msg.Y); tapped {
				m.held.key = ""
				return m.take(key)
			}
			if on := m.input(); on == helpInput || on == namingInput {
				return m, nil // what the user typed stays
			}
			return m.click(msg.X, msg.Y)
		}
	case tea.MouseMotionMsg:
		if m.copying != nil {
			m.reach(msg.X, msg.Y)
			return m, m.pulls()
		}
		if msg.X != m.held.x || msg.Y != m.held.y {
			m.strayed()
		}
	case tea.MouseReleaseMsg:
		return m.release(msg.X, msg.Y)
	case tea.MouseWheelMsg:
		if m.started, m.cameFrom = true, ""; m.copying != nil && m.copying.card != nil {
			return m, nil // the cards stay where they are
		}
		wheel := m.wheel
		switch m.input() {
		case namingInput:
			return m, nil
		case helpInput:
			wheel = func(_, _, by int) { m.scrollHelp(by) }
		}
		switch msg.Button {
		case tea.MouseWheelUp:
			wheel(msg.X, msg.Y, -1)
		case tea.MouseWheelDown:
			wheel(msg.X, msg.Y, 1)
		}
		if m.copying != nil {
			m.reach(msg.X, msg.Y)
		}
	}
	return m, nil
}

// clickViews takes a click on the row of the views, and reports whether something is there. A name
// puts its view up, and that of the projects takes the filter off when they are up already. A count
// puts up its view, with its group or its filter. The counts of the projects are of every category,
// so one that is clicked from the sessions puts them all up.
func (m *model) clickViews(x int) bool {
	row := m.headRow()
	for _, name := range row.names {
		if x < name.x || x >= name.x+lipgloss.Width(name.text) {
			continue
		}
		if name.view == m.view && m.view == projectsView {
			m.setFilter(everything)
		}
		m.show(name.view)
		return true
	}
	for _, c := range row.chips {
		if x < c.x || x >= c.end() {
			continue
		}
		from := m.view
		if m.show(c.view); c.view == sessionsView {
			m.goToGroup(c.group)
			return true
		}
		if c.count == 0 {
			return true // no card has it, so place would put another filter on in its place
		}
		if from == sessionsView && len(m.stops()) > 1 && !m.showsAll() {
			picked := m.picked
			m.showCategory(project.All)
			m.picked = picked
		}
		m.setFilter(c.filter)
		return true
	}
	return false
}

// click selects what is under the pointer. A card selected before opens on the release, and so do
// the buttons of the detail what they do, since a press there can begin a selection of its text.
//
// One in the footer leaves a question or a message there as it is: a drag copies text of the message,
// and a second click on a hint is where the first one put a question up.
func (m model) click(x, y int) (model, tea.Cmd) {
	if y >= m.height-m.footerHeight() {
		m.held.key = ""
		m.grabMessage(x, y)
		return m, nil
	}
	if m.grab(x, y) || m.grabCard(x, y) {
		return m, nil
	}
	shown := m // what is under the pointer, before the footer gives up the lines of its message
	m.hush()
	m.held.key, m.held.x, m.held.y, m.aimed = "", x, y, aim{}
	if shown.onNextHint(x, y) {
		m.nextProvider()
		return m, nil
	}
	if name := shown.warnedAt(x, y); name != "" {
		m.showProvider(name)
		return m, nil
	}
	onViews := m.onNames(y, viewRow)
	if onViews && m.clickViews(x) {
		return m, nil
	}
	if m.view == sessionsView {
		if onViews {
			return m, nil
		}
		return m.clickList(shown.rowAt(x, y))
	}
	if category, found := m.categoryAt(x, y); found {
		m.goToCategory(category)
		return m, nil
	}
	if onViews {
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
		case after >= 0 && x >= last.x+len(edgeGap)+lipgloss.Width(m.heading(last.column)):
			m.column = after
			m.selectCard(m.first[after])
			return m, nil
		}
	}
	column, card := shown.at(x, y)
	if column < 0 {
		return m, nil
	}
	if card < 0 {
		if by := shown.hidden(x, y); by != 0 {
			m.scroll(x, y, by)
			return m, nil
		}
		if column == m.column {
			return m, nil
		}
	}
	if card >= 0 && column == m.column && card == m.index() {
		m.held.key = m.picked
	}
	m.column = column
	m.selectCard(max(card, m.first[column]))
	return m, nil
}

// strayed notes that the pointer has left the cell that the button was pressed on: the release is no
// click then, wherever it is.
func (m *model) strayed() {
	m.held.key = ""
	if m.copying != nil {
		next := *m.copying
		next.moved = true
		m.copying = &next
	}
}

// release ends what click and grab have begun.
func (m model) release(x, y int) (model, tea.Cmd) {
	if m.copying != nil {
		return m.letGo(x, y)
	}
	held := m.held
	m.held.key = ""
	if held.key == "" || held.key != m.current() || x != held.x || y != held.y {
		return m, nil
	}
	return m.open(false)
}

// meet takes in what a look found: the open sessions, and what Claude did in them.
func (m *model) meet(sessions map[string]sessions.OpenSession, did map[string]claude.Activity) {
	m.looked = nil
	if sessions != nil {
		m.looked = make(map[string]session, len(sessions))
	}
	for id, open := range sessions {
		m.looked[id] = newSession(id, open, did[claudeSession(id, open)])
	}
	m.look()
}

// look takes in the sessions as the last look found them, with what the user has seen and
// cleared.
func (m *model) look() {
	m.looked = maps.Clone(m.looked)
	for id, s := range m.looked {
		if s.offer != nil {
			s = *s.offer
		}
		s.state, s.cleared = s.reported, false
		m.looked[id] = s
	}
	m.seen.look(m.looked)
	if m.loaded {
		m.sessions = m.joined()
	}
}

// follow keeps the selected card in view when a look finds its session in another state than
// it was in, or open when it was not, and the filter no longer lets the card through: the
// filter becomes the one that does, and the card stays selected. With no such filter, as for
// a session that closed, the filter stays. So it does while all cards show, and during a
// search, which goes by its words.
func (m *model) follow(was state, wasOpen bool) {
	p := m.card()
	if p == nil || m.filter == everything || m.finding || m.query != "" {
		return
	}
	s, isOpen := m.session(*p)
	if isOpen == wasOpen && s.state == was || m.passes(*p, m.filter) {
		return
	}
	m.goWith(*p)
}

// goWith puts the filter on that lets a card through, when the one in view does not. With no
// such filter, and while all cards show or a search is on, the filter stays.
func (m *model) goWith(p project.Project) {
	if m.filter == everything || m.finding || m.query != "" || m.passes(p, m.filter) {
		return
	}
	for f := needsYou; f < filters; f++ {
		if m.passes(p, f) {
			// The card is not the one that the filter was entered on, so it stays selected
			// on the way back to all cards.
			m.filter, m.landed = f, ""
			return
		}
	}
}

// clear clears what the session that is selected waits for: the card stays, and shows what
// is asked, but no longer counts as one that needs the user. On a card that was cleared, it
// takes that back. Either goes for each tab that waits for the same.
//
// A session whose message asks something beside its commit then waits for that. Once both are
// cleared, both are taken back.
//
// A session that waits for nothing and does nothing is marked: an unread one as read, and an idle one
// as unread. That goes for the selected one alone, and not for another tab of it.
//
// The command that it returns has Rex mark the panes of these tabs alike: as unread what needs the
// user again, and as read what no longer does.
func (m *model) clear() tea.Cmd {
	p := m.selected()
	if p == nil {
		return nil
	}
	var tabs []session // those to mark in Rex
	var needs bool     // whether as unread
	s, isOpen := m.session(*p)
	switch {
	case isOpen && s.cleared:
		tabs, needs = m.sharing(s), true
		for _, tab := range tabs {
			m.seen.restore(tab)
		}
		// The user sees it on the board, so it is not news to give a notice of.
		if m.told != nil {
			back := s
			if s.offer != nil {
				back = *s.offer
			}
			m.told = maps.Clone(m.told)
			m.told[m.need(back)] = true
		}
		m.report(m.name(*p)+" needs you again", nil)
	case isOpen && s.state.clearable():
		tabs = m.sharing(s)
		for _, tab := range tabs {
			m.seen.clear(tab)
		}
		if s.state == stateCommit && s.did.Asks {
			tabs = nil // they still need the user
			m.report("the commit of "+m.name(*p)+" is cleared, and now it asks something; "+clearKey+" clears that too", nil)
			break
		}
		m.report(m.name(*p)+" cleared until it says something new; "+clearKey+" takes that back", nil)
	case isOpen && s.state == stateUnread:
		tabs = []session{s}
		m.seen.mark(s, true)
		m.report(m.name(*p)+" marked as read; "+clearKey+" marks it as unread", nil)
	case isOpen && s.state == stateIdle:
		tabs, needs = []session{s}, true
		m.seen.mark(s, false)
		m.report(m.name(*p)+" marked as unread until you look at it; "+clearKey+" marks it as read", nil)
	default:
		m.report(m.name(*p)+" "+s.unmarked(isOpen), nil)
		return nil
	}
	m.look()
	// The view stays with the other cards of the filter while there are any, for the user to
	// go on with them. A filter that the key emptied would give way to all cards: the view
	// goes with the card instead.
	if m.view == projectsView && m.countHere(m.filter) == 0 {
		m.goWith(*p)
	}
	m.place(m.all)
	return m.marks.owe(m.opts.Mark, tabs, needs)
}

// unmarked says why clearKey does nothing to a session.
func (s session) unmarked(isOpen bool) string {
	switch {
	case !isOpen:
		return "has no open session to clear or to mark as read or unread"
	case s.state == stateFailed:
		return "failed, so it needs you until it goes on; it cannot be cleared or marked as read"
	case s.state == stateWorking:
		return "is working; it can be marked as read or unread once that is over"
	}
	return "gives no report that the board knows, so it cannot be marked as read or unread"
}

// sharing returns the open sessions that need the user for the same as one of them does, that
// one included.
func (m model) sharing(one session) []session {
	var all []session
	for _, s := range m.sessions {
		if m.need(s) == m.need(one) {
			all = append(all, s)
		}
	}
	return all
}

func (m model) open(fresh bool) (model, tea.Cmd) {
	if m.finding {
		m.endFind()
	}
	p := m.selected()
	if p == nil {
		return m, nil
	}
	if fresh {
		p = m.starts()
	}
	if fresh && isNoProject(*p) {
		m.report("only a project can start fresh", nil)
		return m, nil
	}
	if key(*p) == m.opening {
		m.report("opening "+m.name(*p)+"...", nil)
		return m, nil
	}
	// Its tab would come to the front only to go, or the session would be resumed in another one.
	if s, isOpen := m.session(*p); isOpen && !fresh {
		if tab := m.closings[s.pane]; tab != nil && tab.cancel == nil {
			m.report("closing the "+tab.what+" of "+tab.name+"...", nil)
			return m, nil
		}
	}
	if fresh && p.Session != "" && p.Checkpoint == "" {
		m.aimed = aim{key: key(*p), name: text.Shown(p.FullName()), fresh: true}
		return m, nil
	}
	return m.start(*p, fresh)
}

// starts returns the project that freshKey starts: that of the selected card or row. Another tab
// of a project's session leads to that project too.
func (m model) starts() *project.Project {
	if s, listed := m.chosenRow(); listed {
		return &s.project
	}
	return m.selected()
}

// start opens a project, or leaves it to the caller of Run.
func (m model) start(p project.Project, fresh bool) (model, tea.Cmd) {
	choice := Choice{p, fresh}
	if m.opts.Open == nil {
		m.choice = &choice
		return m, tea.Quit
	}
	m.report("opening "+m.name(p)+"...", nil)
	m.opening = key(p)
	m.opens++
	open, all := m.opts.Open, m.calls
	return m, func() tea.Msg {
		one := all.do(func() (string, error) { return open(choice.Project, choice.Fresh) })
		if one == nil {
			return nil
		}
		return openedMsg{key(choice.Project), one.text, one.err, choice.Fresh && choice.Project.Session != "", one}
	}
}

// hide hides the board. A press while the last one is under way does nothing more.
func (m model) hide() (model, tea.Cmd) {
	hide := m.opts.Hide
	if hide == nil || m.hiding {
		return m, nil
	}
	m.hiding = true
	if m.opts.Sessions != nil && m.looked == nil {
		m.started = false // the user saw no view yet, so the first look settles that
	}
	return m, func() tea.Msg { return hiddenMsg{hide()} }
}

// report shows a message, which can have several lines, or an error, which is put on one.
func (m *model) report(said string, err error) {
	m.failed, m.covers, m.covered, m.coveredFailed = err != nil, false, "", false
	if err != nil {
		said = strings.ReplaceAll(err.Error(), "\n", " ")
	}
	var lines []string
	for line := range strings.Lines(said) {
		// An error can name a folder that a transcript names.
		lines = append(lines, text.Shown(strings.Join(strings.Fields(line), " ")))
	}
	m.message = strings.Join(lines, "\n")
}

// cover shows an error that no key led to in place of the message, which comes back once the
// error is taken down: the user may not have seen it yet. A message that is itself an error comes
// back as one. An error that cover shows gives way to the next one for good.
func (m *model) cover(err error) {
	under, failed := m.covered, m.coveredFailed
	if !m.covers {
		under, failed = m.message, m.failed
	}
	m.report("", err)
	m.covers, m.covered, m.coveredFailed = true, under, failed
}

// uncover takes down the message, and shows the one that it covered, if any.
func (m *model) uncover() {
	m.message, m.failed = m.covered, m.coveredFailed
	m.covers, m.covered, m.coveredFailed = false, "", false
}

// hush takes down the message, which the user has seen. One that came during a question was
// not on screen, so it stays, and shows once that is answered.
func (m *model) hush() {
	if m.aimed.key == "" {
		m.uncover()
	}
}

// outcome shows the error of a reading, or takes down the last one of its kind.
func (m *model) outcome(last *string, err error) {
	if err != nil {
		m.cover(err)
		*last = m.message
		return
	}
	if m.covers && m.message == *last {
		m.uncover()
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
		return &m.rows[m.row()].target
	}
	return m.card()
}
