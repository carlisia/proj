package board

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/text"
)

// session is an open session, with everything that the list, the detail and a card show of
// it: what draws one takes this value, and looks nothing up. The board makes its sessions
// anew at each look and when the projects change. A session that is open in two tabs is two
// of them, which share what Claude did.
type session struct {
	// id tells the open sessions apart. It is the ID of the Claude Code session, or that of
	// the pane where none is known and for every tab but the first of one session.
	id     string
	claude string // the ID of the Claude Code session, which two tabs can share
	pane   string // the pane that it is on, by its ID in Rex

	reported state // as the look found it
	state    state // the same, but for what the user has seen and cleared, see seen
	cleared  bool  // whether the user cleared what it waits for, see clearKey

	kind, message string // go with the state, as in sessions.OpenSession, see onlyWorkers
	since         time.Time
	active, front bool // whether its tab is up, as in sessions.OpenSession
	hidden        bool // whether its pane does not show in that tab, as there
	onBoard       bool // whether a board has the focus in that tab, as there

	workers          []sessions.Worker // what it started and that runs apart from its own turn
	running, waiting int               // how many of those are at work, and how many wait

	did claude.Activity

	open sessions.OpenSession // as the look found it

	// offer is the session as the look found it, with a commit ready, once the user cleared that
	// commit and its message asks something too: the session itself then asks that. Else it is nil.
	offer *session

	label            string // of its tab, or empty when nobody gave it one
	dir              string // where it runs, for one without a label, see sessions.OpenSession
	tab, name, title string // what it goes by, see of

	project project.Project // that has it on record, or the zero one
	target  project.Project // what a key that opens the session opens, see of
}

// onlyWorkers is the kind of a session at work whose own turn is over: only what it started
// in the background still runs.
//
// The hashes of the seen file have its text in them, so another text would make every session
// that was cleared while its workers ran an unread one.
const onlyWorkers = "background"

// claudeSession returns the Claude Code session ID of an open session that a look has under an
// ID. One that has no such ID goes by that one.
func claudeSession(id string, session sessions.OpenSession) string { return cmp.Or(session.Claude, id) }

// isNamed reports whether the Claude Code session ID is known. One without goes by its pane.
func (s session) isNamed() bool { return s.claude != s.pane }

// newSession returns the open session that a look has under an ID.
func newSession(id string, open sessions.OpenSession, did claude.Activity) session {
	return session{
		id: id, claude: claudeSession(id, open), pane: open.Pane,
		reported: state(open.State), state: state(open.State), kind: open.Kind, message: open.Message,
		since: open.Since, active: open.Active, front: open.Front, hidden: open.Hidden, onBoard: open.OnBoard, label: open.Label, dir: open.Dir,
		workers: open.Workers, running: open.Count(string(stateWorking)), waiting: open.Count(string(stateAsks)),
		did: did, open: open,
	}
}

// of returns the session as one of a project, or of none when that is the zero one.
//
// It goes by the position of its tab, when it has one, its name, and the title that a folder
// of the same name has no need to repeat. The name is that of its project, or else of its tab. For
// a tab that nobody named it is the title that Claude Code has, or else the name of the folder.
//
// A project leads to the first tab of its session. For another tab, and for a session of no
// project, the target is a stand-in: a project with a name and a session, but no folder.
func (s session) of(p project.Project) session {
	s.project, s.target = p, p
	s.tab, s.name = tabOf(s.label)
	if s.label == "" {
		s.name = cmp.Or(s.did.Title, folderOf(project.Project{Cwd: s.dir}, s.did))
	}
	if p.Session != s.id {
		s.target = project.Project{Name: cmp.Or(p.Name, s.label, s.name, "Claude session"), Category: p.Category, Session: s.id}
	}
	s.title = s.name
	if !isNoProject(p) {
		s.name = text.Shown(p.Name)
		s.title = s.name
		if parts := namePattern.FindStringSubmatch(s.name); parts != nil {
			s.title = parts[2]
		}
	}
	s.name = cmp.Or(s.name, s.target.Name)
	return s
}

// joined returns the sessions that the last look found, each with its project: first those
// that the projects lead to, in the order of the projects, and then the others, in the order
// of their names.
func (m model) joined() []session {
	sessions := make([]session, 0, len(m.looked))
	owners := map[string]project.Project{} // by the session that they have on record
	for _, p := range m.all {
		if p.Session == "" {
			continue
		}
		if _, taken := owners[p.Session]; !taken {
			owners[p.Session] = p
		}
		if s, isOpen := m.looked[p.Session]; isOpen {
			sessions = append(sessions, s.of(p))
		}
	}
	led := len(sessions)
	for id, s := range m.looked {
		if _, owned := owners[id]; !owned {
			sessions = append(sessions, s.of(owners[s.claude]))
		}
	}
	slices.SortFunc(sessions[led:], func(a, b session) int {
		return cmp.Or(cmp.Compare(a.target.Name, b.target.Name), cmp.Compare(a.id, b.id))
	})
	return sessions
}

// session returns the open session that a project leads to, which can be a stand-in.
func (m model) session(p project.Project) (s session, isOpen bool) { return m.sessionAt(key(p)) }

// sessionAt returns the open session whose target has a key.
func (m model) sessionAt(at string) (s session, isOpen bool) {
	for i := range m.sessions { // by index, since a session is large to copy
		if key(m.sessions[i].target) == at {
			return m.sessions[i], true
		}
	}
	return session{}, false
}

// isNoProject reports whether a project is the zero one or a stand-in, see session.of.
func isNoProject(p project.Project) bool { return p.Dir == "" }

// key tells cards apart.
func key(p project.Project) string { return cmp.Or(p.Dir, p.Session) }

// asks is what a session that waits asks for: the message of its report, or else what Claude
// said last.
func (s session) asks() string { return cmp.Or(strings.TrimPrefix(s.message, "answer: "), s.did.Text) }

// approval matches the message of a session that waits for a command to be approved, or for
// another tool: what it asks for, and what the tool is to do.
var approval = regexp.MustCompile(`^(approve [^:]+:) (.+)$`)

// preview is what the session asks as a row and a card have it: without Markdown, unless it
// is a command to approve, whose marks are its own.
func (s session) preview() string {
	if asks := s.asks(); approval.MatchString(asks) {
		return asks
	}
	return claude.Plain(s.asks())
}

// showsWorkers reports whether the board shows what the session started and still runs. It does
// where an agent is among that. Shell commands alone show only where they are why the session
// counts as working, its own turn being over.
func (s session) showsWorkers() bool {
	return slices.ContainsFunc(s.workers, func(w sessions.Worker) bool { return !w.Shell || s.state == stateWorking && !s.busy() })
}

// idle is how many workers of the session neither work nor wait.
func (s session) idle() int { return len(s.workers) - s.running - s.waiting }

// busy reports whether the session's own turn is at work, and not only what it started.
func (s session) busy() bool { return s.state == stateWorking && s.kind != onlyWorkers }

// offers reports whether what the session needs the user for is in its last message: a commit
// to make, or a question in plain text. Its turn is over then.
func (s session) offers() bool {
	return s.reported == stateCommit || s.reported == stateAsks && s.did.Asks && s.message == s.did.Text
}

// behind returns the session as it is once the user cleared the commit that it has ready: it asks
// what its message asks beside that commit, just as when the commit is made.
func (s session) behind() session {
	offer := s
	s.offer = &offer
	s.reported, s.state, s.kind, s.message = stateAsks, stateAsks, kindQuestion, s.did.Text
	return s
}

// inTurn reports whether the session is in a turn of its own: at work, or waiting for something
// that Claude Code reports, such as an approval, whether or not the user cleared that.
func (s session) inTurn() bool { return s.busy() || s.reported == stateAsks && !s.offers() }

// button returns the button of a session's card, or nothing for a session that does not wait.
func (s session) button() string {
	if label, known := asked[s.kind]; known && s.state == stateAsks {
		return label
	}
	return s.state.traits().button
}

// called is what the session goes by on its row and over its detail: its title, without the
// number of its project.
func (s session) called() string { return cmp.Or(s.title, s.name) }

// location is where the session works, see locationOf.
func (s session) location(title string) string { return locationOf(s.project, s.did, title) }
