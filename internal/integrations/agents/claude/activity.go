package claude

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"sync"
	"time"
)

// History is how far back Commit.Worked goes.
const History = 40 * time.Minute

const (
	maxSteps = 8
	maxTail  = 1 << 23
	maxSaid  = 1000 // lines of the latest message
	maxLine  = 4000 // bytes of one of them
)

// Activity is what Claude did last in a session.
type Activity struct {
	// Text is a line from Claude's latest message: what it asks of the user, or else its
	// first line.
	Text string
	Asks bool // whether that message is the last step, and asks something of the user

	// Said is that message line by line, the last maxSaid of them. A line keeps its indent
	// and its Markdown, such as the mark of a list, the bars of a table and what Inline
	// reads, and has nothing that a terminal would act on. An empty line is an empty string.
	// One longer than maxLine has its start and its end, with dots between them, see IsCut. A
	// line in a fenced block is as Claude wrote it but for that, its tabs included.
	Said []string

	// SaidAt is when Claude said that message. It is zero when the transcript does not say.
	SaidAt time.Time

	// Earlier is how many lines of the message come before those of Said. A fenced block
	// that starts among them is opened again by a line that Said has first.
	Earlier int

	// Commit is the commit that the message gives a command for, in a fenced block, when
	// that message is the last step. It is zero when the message has no such command.
	Commit Commit

	Steps []Step // the latest ones, oldest first
	Model string // such as "Opus 5.6"
	Dir   string // where the session was at its latest step, empty when unknown; see Shown

	// Branch is the git branch that Dir was on at that step. It is empty when Claude Code
	// names none, as it does outside a repository.
	Branch string

	// Goal is what the session's work is: the first sentence of the newest recap that
	// Claude Code wrote of it, however far back. It is empty when the transcript holds
	// no recap at all.
	Goal string

	// Next is the next step that the recap names. It is empty when the recap names none,
	// and when Claude has said or done something since: the step may be taken by then.
	Next string

	// StaleNext is that step where Claude has said or done something since the recap, for
	// a reader that says so. Next is empty then.
	StaleNext string

	// Stale is whether Claude has said or done something since that recap, so that the goal
	// may be out of date as well.
	Stale bool

	// Title is what Claude Code calls the session: the name that the user gave it there, or else the
	// title that Claude Code made up. It is empty when the end of the transcript has neither.
	Title string

	// Sent is when the user sent the session its latest message, however far back. It is zero
	// when the transcript holds none, as for a session that only a program wrote to.
	Sent time.Time

	// Started is when the session started, see startedAt. It is zero when the transcript does not say.
	Started time.Time
}

// recapped takes into an activity what a recap says. The steps that the activity has by
// then are those that come after the recap: with any, the step that the recap names may be
// taken.
func (a *Activity) recapped(r recap) {
	a.Goal, a.Stale = r.goal, r != (recap{}) && len(a.Steps) > 0
	if len(a.Steps) == 0 {
		a.Next = r.next
		return
	}
	a.StaleNext = r.next
}

// model takes into an activity the model that an entry names, where it has none so far.
func (a *Activity) model(e entry) {
	if a.Model == "" {
		a.Model = modelName(e.Message.Model)
	}
}

// place takes into an activity where an entry says the session was, and on which branch,
// where it has no place so far.
func (a *Activity) place(e entry) {
	if a.Dir == "" && e.Cwd != "" {
		a.Dir, a.Branch = e.Cwd, branchName(e.Branch)
	}
}

// step takes a step into an activity that has fewer than maxSteps.
func (a *Activity) step(s Step) {
	if len(a.Steps) < maxSteps {
		a.Steps = append(a.Steps, s)
	}
}

// message takes into an activity a message that Claude said at a time: the line of it that
// gist picked, and its lines.
func (a *Activity) message(text, line string, at time.Time) {
	a.Text, a.SaidAt = line, at
	a.Said, a.Earlier = said(text)
}

// asked takes into an activity whether a message asks something of the user. It is for a
// message that is the last step.
func (a *Activity) asked(message string) {
	_, a.Asks = gist(message)
}

// offered takes into an activity the commit that a message of an entry gives a command for,
// when it gives one. It is for a message that is the last step.
func (a *Activity) offered(message string, e entry) {
	if title := commitTitle(message); title != "" {
		a.Commit = Commit{Title: title, Dir: e.Cwd, At: e.Timestamp}
		for _, block := range blocks(message) {
			a.Commit.Named = append(a.Commit.Named, dirsIn(block, e.Cwd)...)
		}
	}
}

// Step is one thing that Claude said or did, as a line of text.
type Step struct {
	Said    bool   // Claude's own words, and not something it did
	Command bool   // a shell command
	Note    string // what a shell command is for, in Claude's words, when it said so
	Text    string // of a shell command its first line, without what only sets the stage for it
}

// Reader reads what Claude did in sessions, and reads a transcript again only after it
// changed. It is safe for concurrent use, and reads the transcripts of several sessions at once.
type Reader struct {
	mu   sync.Mutex // held for seen alone, and not while a transcript is read
	seen map[string]*reading
}

type reading struct {
	mu       sync.Mutex // held while the session's transcript is read
	path     string     // empty when the session had no transcript
	size     int64
	modified time.Time
	activity Activity
	found    searched
}

// of returns the reading of a session, which is a new one at first.
func (r *Reader) of(session string) *reading {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seen == nil {
		r.seen = map[string]*reading{}
	}
	if r.seen[session] == nil {
		r.seen[session] = new(reading)
	}
	return r.seen[session]
}

// Activity returns what Claude did last in a session. It is empty when the session has no
// transcript, and what it was before when the transcript is there and cannot be read.
func (r *Reader) Activity(session string) Activity {
	last := r.of(session)
	last.mu.Lock()
	defer last.mu.Unlock()
	path := last.path
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		// Claude Code moves the transcript of a session that goes on in another directory.
		if path, err = transcript(session); err == nil {
			info, err = os.Stat(path)
		}
	}
	if errors.Is(err, ErrNoTranscript) {
		last.path, last.size, last.modified = "", 0, time.Time{}
		last.activity, last.found = Activity{}, searched{}
		return Activity{}
	}
	if err != nil {
		return last.activity
	}
	if last.path != "" && !last.found.failed && info.Size() == last.size && info.ModTime().Equal(last.modified) {
		return last.activity
	}
	f, err := os.Open(path)
	if err != nil {
		return last.activity
	}
	defer f.Close()
	activity, found, read := readActivity(f, info.Size(), last.found)
	if !read {
		return last.activity
	}
	last.path, last.size, last.modified = path, info.Size(), info.ModTime()
	last.activity, last.found = activity, found
	return last.activity
}

// readActivity reads a transcript from its end, because transcripts grow to tens of
// megabytes. It goes back until it has a message and all that goes with it, and gives up
// on the older steps, but not on the message, after maxTail: see saidBefore.
//
// The newest recap can be further back than any of that: what a session writes after one
// can be of any size. So a transcript whose end holds no recap is searched for one, and
// only once: before is what an earlier read found, and what the transcript has grown by
// since is all that is searched. The latest message of the user is searched for in the same
// way, and so is what Claude said last, which can be as far back while a session works. What
// this read found goes with what Claude did, and read is false when the transcript cannot be
// read.
func readActivity(f io.ReaderAt, size int64, before searched) (activity Activity, now searched, read bool) {
	if holds, err := before.holds(f); err != nil {
		return Activity{}, before, false
	} else if !holds {
		before = searched{}
	}
	if now.started, now.knowsStart = before.started, before.knowsStart; !now.knowsStart {
		now.started, now.knowsStart = startedAt(io.NewSectionReader(f, 0, size))
	}
	far := &faultyReader{ReaderAt: f}
	for length := int64(1 << 18); ; length *= 4 {
		start := max(0, size-length)
		tail := make([]byte, size-start)
		if _, err := f.ReadAt(tail, start); err != nil && err != io.EOF {
			return Activity{}, before, false
		}
		// A last line that does not end may be half of one: it is searched again.
		whole := bytes.LastIndexByte(tail, '\n') + 1
		now.to, now.end = start+int64(whole), bytes.Clone(tail[max(0, whole-keptEnd):whole])
		if start > 0 {
			// The first line is most likely cut.
			_, tail, _ = bytes.Cut(tail, []byte("\n"))
			start = size - int64(len(tail))
		}
		reached := false
		activity, now.newest, reached = parse(tail)
		// A message from before the last read is known already. It is not the last step, so it asks
		// and offers nothing, only where there is a step since.
		known := start <= before.to && len(activity.Steps) > 0
		if start > 0 && length < maxTail && (activity.Text == "" && !known || !reached) {
			continue
		}
		if start > 0 && activity.Text == "" && !known {
			activity.saidBefore(far, before.to, start)
		}
		if now.newest == (recap{}) {
			// What it says is next may be done by now, as for one from before the steps.
			if now.newest = recapBefore(far, before.to, start); now.newest == (recap{}) {
				now.newest = before.newest
			}
			activity.recapped(now.newest)
		}
		if now.sent = sentBefore(far, before.to, size); now.sent.IsZero() {
			now.sent = before.sent
		}
		if now.failed = far.err != nil; now.failed {
			now.to, now.end = before.to, before.end // the next look searches the same again
		}
		activity.Sent, activity.Started = now.sent, now.started
		if activity.Text == "" {
			activity.Text, activity.SaidAt, activity.Said, activity.Earlier = before.text, before.saidAt, before.said, before.earlier
		}
		now.text, now.saidAt, now.said, now.earlier = activity.Text, activity.SaidAt, activity.Said, activity.Earlier
		activity.Title = cmp.Or(lastTitle(tail), before.title)
		now.title = activity.Title
		return activity, now, true
	}
}

// entryMark is in each line of a transcript that readEntry reads.
var entryMark = []byte(`"type":"assistant"`)

// saidBefore takes into an activity what Claude said last in the bytes of a transcript from
// start to end, where end is the start of a line, and the steps that it took after that. It
// reads one line at a time, so that a message far back costs no more memory than a near one.
//
// shortcut: a message this far back asks and offers nothing, as one that is not the last step;
// parse would have to go on from one line to the next to know that it is the last.
func (a *Activity) saidBefore(f io.ReaderAt, start, end int64) {
	last := func(text []byte) int { return lastIndex(text, entryMark) }
	searchBack(f, start, end, len(entryMark), last, func(line []byte) bool {
		older, _, _ := parse(line)
		a.Steps = append(older.Steps[max(0, len(older.Steps)+len(a.Steps)-maxSteps):], a.Steps...)
		a.Model, a.Dir, a.Branch = cmp.Or(a.Model, older.Model), cmp.Or(a.Dir, older.Dir), cmp.Or(a.Branch, older.Branch)
		a.Text, a.SaidAt, a.Said, a.Earlier = older.Text, older.SaidAt, older.Said, older.Earlier
		return a.Text != ""
	})
}

// parse reads the end of a transcript, and reports whether it goes back maxSteps, and to
// History before the commit it offers.
//
// newest is the newest recap in what it reads, and is zero where that holds none.
//
// It is the scan alone, from the last line back and from the last part of an entry back.
// What a line says about a fact is taken by the function of that fact.
func parse(lines []byte) (activity Activity, newest recap, reached bool) {
	// Whether something that is no step came after the message: an answer of the user, or what
	// Claude did in a form that is not known. The message is not the last step then.
	later := false
	for len(lines) > 0 && (!reached || activity.Text == "") {
		var line []byte
		if i := bytes.LastIndexByte(lines, '\n'); i >= 0 {
			lines, line = lines[:i], lines[i+1:]
		} else {
			lines, line = nil, lines
		}
		if newest == (recap{}) && lastMark(line) >= 0 {
			newest.goal, newest.next = readRecap(line)
			activity.recapped(newest)
			continue
		}
		e, ok := readEntry(line)
		if !ok {
			later = later || len(activity.Steps) == 0 && bytes.Contains(line, sentMark) && !readSent(line).IsZero()
			continue
		}
		later = later || len(e.Message.Content) == 0
		activity.model(e)
		activity.place(e)
		for _, c := range slices.Backward(e.Message.Content) {
			step := c.step()
			if step.Text == "" {
				later = later || !c.quiet()
				continue
			}
			activity.step(step)
			if c.Type != "text" || activity.Text != "" {
				continue
			}
			activity.message(c.Text, step.Text, e.Timestamp)
			if len(activity.Steps) == 1 && !later {
				activity.asked(c.Text)
				activity.offered(c.Text, e)
			}
		}
		if activity.Commit.worked(e) {
			reached = len(activity.Steps) == maxSteps
		}
	}
	if newest == (recap{}) {
		// A recap from before the steps: what it says is next may be done by now.
		newest.goal, newest.next = lastRecap(lines)
		activity.recapped(newest)
	}
	slices.Reverse(activity.Steps)
	return activity, newest, reached
}

// lastTitle returns the newest title in the lines of a transcript. One that the user gave goes before
// one that Claude Code made up, whichever is newer.
func lastTitle(lines []byte) string {
	for _, kind := range []string{"custom-title", "ai-title"} {
		mark := []byte(`"type":"` + kind + `"`)
		for end := lastIndex(lines, mark); end >= 0; end = lastIndex(lines[:end], mark) {
			line, _, _ := bytes.Cut(lines[bytes.LastIndexByte(lines[:end], '\n')+1:], []byte("\n"))
			var entry struct {
				Type   string `json:"type"`
				Custom string `json:"customTitle"`
				Made   string `json:"aiTitle"`
			}
			if json.Unmarshal(line, &entry) != nil || entry.Type != kind {
				continue
			}
			if title := printable(cmp.Or(entry.Custom, entry.Made)); title != "" {
				return title
			}
		}
	}
	return ""
}
