// Package board shows projects as a kanban board in the terminal.
package board

import (
	"cmp"
	"image/color"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/carlisia/proj/internal/project"
	"github.com/carlisia/proj/internal/rex"
)

const refreshEvery = 3 * time.Second

// columns lists the statuses from left to right. The first column holds the projects whose
// status is missing or is not one of the others.
var columns = []string{"", project.Backlog, project.Active, project.Waiting, project.Done}

// Options connects the board to the projects and to Rex.
type Options struct {
	Load func() ([]project.Project, error)

	// Panes finds the running Claude Code sessions. Cards carry no badges when it is nil.
	Panes func() (map[string]rex.Pane, error)

	// Open opens a project while the board stays up, and returns a line to show. When it is
	// nil, the board closes and Run returns the choice instead.
	Open func(p project.Project, fresh bool) (string, error)

	// Once closes the board after Open succeeds.
	Once bool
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
	tint          color.Color // fill of the selected card, nil until the terminal reports its background

	cards  [][]project.Project // one slice per column
	panes  map[string]rex.Pane // by Claude Code session ID
	column int
	picked string // Dir of the selected project, empty in an empty column
	loaded bool

	// edits counts changes to cards. A load that began before the latest one is out of date.
	edits int

	message string
	failed  bool
	choice  *Choice
}

type (
	projectsMsg struct {
		projects []project.Project
		err      error
		edits    int
	}
	panesMsg struct {
		panes map[string]rex.Pane
		err   error
	}
	openedMsg struct {
		text string
		err  error
	}
	loadProjectsMsg struct{}
	loadPanesMsg    struct{}
)

func newModel(opts Options) model {
	return model{opts: opts, cards: make([][]project.Project, len(columns)), column: 2}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.loadProjects(), m.loadPanes(), tea.RequestBackgroundColor)
}

func (m model) loadProjects() tea.Cmd {
	load, edits := m.opts.Load, m.edits
	return func() tea.Msg {
		projects, err := load()
		return projectsMsg{projects, err, edits}
	}
}

func (m model) loadPanes() tea.Cmd {
	find := m.opts.Panes
	if find == nil {
		return nil
	}
	return func() tea.Msg {
		panes, err := find()
		return panesMsg{panes, err}
	}
}

func after(msg tea.Msg) tea.Cmd {
	return tea.Tick(refreshEvery, func(time.Time) tea.Msg { return msg })
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.tint = tintOf(msg.Color)
	case loadProjectsMsg:
		return m, m.loadProjects()
	case loadPanesMsg:
		return m, m.loadPanes()
	case projectsMsg:
		if msg.err != nil {
			m.report("", msg.err)
		} else if msg.edits == m.edits {
			m.place(msg.projects)
		}
		return m, after(loadProjectsMsg{})
	case panesMsg:
		if msg.err != nil {
			m.report("", msg.err)
		}
		m.panes = msg.panes
		return m, after(loadPanesMsg{})
	case openedMsg:
		m.report(msg.text, msg.err)
		if msg.err == nil && m.opts.Once {
			return m, tea.Quit
		}
	case tea.KeyPressMsg:
		return m.press(msg.String())
	}
	return m, nil
}

func (m model) press(key string) (tea.Model, tea.Cmd) {
	m.report("", nil)
	switch key {
	case "q", "esc", "ctrl+c":
		return m, tea.Quit
	case "h", "left":
		m.selectColumn(m.column - 1)
	case "l", "right":
		m.selectColumn(m.column + 1)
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
		m.reorder(-1)
	case "J", "shift+j", "shift+down":
		m.reorder(1)
	case "enter":
		return m.open(false)
	case "f":
		return m.open(true)
	}
	return m, nil
}

func (m model) open(fresh bool) (tea.Model, tea.Cmd) {
	p := m.selected()
	if p == nil {
		return m, nil
	}
	choice := Choice{*p, fresh}
	if m.opts.Open == nil {
		m.choice = &choice
		return m, tea.Quit
	}
	m.report("opening "+p.Name+"...", nil)
	open := m.opts.Open
	return m, func() tea.Msg {
		text, err := open(choice.Project, choice.Fresh)
		return openedMsg{text, err}
	}
}

func (m *model) report(text string, err error) {
	m.message, m.failed = text, err != nil
	if err != nil {
		// The status bar is one line.
		m.message = strings.Join(strings.Fields(err.Error()), " ")
	}
}

// place sorts the projects into columns, highest rank first, and keeps the selection on
// the same project, following it when its status changed.
func (m *model) place(projects []project.Project) {
	m.cards = make([][]project.Project, len(columns))
	for _, p := range projects {
		c := columnOf(p.Status)
		m.cards[c] = append(m.cards[c], p)
	}
	for _, cards := range m.cards {
		slices.SortFunc(cards, func(a, b project.Project) int {
			return cmp.Or(cmp.Compare(b.Rank, a.Rank), cmp.Compare(b.Name, a.Name))
		})
	}
	if !m.loaded {
		m.loaded = true
		// Start on a column that has something in it.
		if len(m.cards[m.column]) == 0 {
			m.column = max(0, slices.IndexFunc(m.cards, func(c []project.Project) bool { return len(c) > 0 }))
		}
	}
	for c, cards := range m.cards {
		if slices.ContainsFunc(cards, func(p project.Project) bool { return p.Dir == m.picked }) {
			m.column = c
			return
		}
	}
	m.selectCard(0)
}

func columnOf(status string) int {
	return max(0, slices.Index(columns, strings.ToLower(status)))
}

func (m *model) selectColumn(c int) {
	if c < 0 || c >= len(columns) {
		return
	}
	row := m.index()
	m.column = c
	m.selectCard(row)
}

// selectCard selects a card of the current column, or the nearest one there is.
func (m *model) selectCard(i int) {
	cards := m.cards[m.column]
	if len(cards) == 0 {
		m.picked = ""
		return
	}
	m.picked = cards[min(max(i, 0), len(cards)-1)].Dir
}

func (m model) index() int {
	return max(0, slices.IndexFunc(m.cards[m.column], func(p project.Project) bool { return p.Dir == m.picked }))
}

func (m model) selected() *project.Project {
	cards := m.cards[m.column]
	if len(cards) == 0 {
		return nil
	}
	return &cards[m.index()]
}

// move changes the selected project's status to that of a neighboring column.
func (m *model) move(by int) {
	p, to := m.selected(), m.column+by
	if p == nil || to < 0 || to >= len(columns) {
		return
	}
	moved := *p
	if err := moved.SetStatus(columns[to]); err != nil {
		m.report("", err)
		return
	}
	m.replace(p, moved)
	m.report(moved.Name+" -> "+cmp.Or(columns[to], "unsorted"), nil)
}

// reorder moves the selected card past its neighbor above (-1) or below (1), by giving it a
// rank between those of its new neighbors. Cards of equal rank leave no room between them,
// so the card then goes past all of them.
func (m *model) reorder(by int) {
	p := m.selected()
	if p == nil {
		return
	}
	cards := m.cards[m.column]
	for near := m.index() + by; near >= 0 && near < len(cards); near += by {
		// Ranks fall from top to bottom, so moving up means a higher one.
		from := cards[near].Rank
		rank := from - float64(by)
		if far := near + by; far >= 0 && far < len(cards) {
			rank = (from + cards[far].Rank) / 2
			if rank == from || rank == cards[far].Rank {
				continue
			}
		}
		moved := *p
		if err := moved.SetRank(rank); err != nil {
			m.report("", err)
			return
		}
		m.replace(p, moved)
		return
	}
}

// replace swaps a card for its edited version and puts it where it now belongs.
func (m *model) replace(card *project.Project, edited project.Project) {
	m.edits++
	*card = edited
	m.place(slices.Concat(m.cards...))
}
