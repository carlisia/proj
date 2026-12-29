package claude

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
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

// Untitled is the title of a commit whose command names none.
const Untitled = "git commit"

// Commit is a commit that Claude left for the user to make.
type Commit struct {
	Title string    // of its message as git log has it, on one line, or Untitled
	Dir   string    // where the session was when Claude offered it
	At    time.Time // when Claude offered it

	// Named has the directories that the fenced blocks of the message go to.
	Named []string

	// Worked has the other directories that Claude's steps name, from the offer to History
	// before it, latest first. The commit can belong to the repository of any of them.
	Worked []string
}

// worked takes into a commit the directories that an entry names, other than its own. past
// is whether the entry is one that a commit takes none from: any entry while there is no
// commit, and one from more than History before the commit was offered.
func (c *Commit) worked(e entry) (past bool) {
	if c.Title == "" || e.Timestamp.Before(c.At.Add(-History)) {
		return true
	}
	for _, part := range slices.Backward(e.Message.Content) {
		for _, dir := range part.dirs(e.Cwd) {
			if dir != c.Dir && !slices.Contains(c.Worked, dir) {
				c.Worked = append(c.Worked, dir)
			}
		}
	}
	return false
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
	if errors.Is(err, ErrNoTranscript) || errors.Is(err, fs.ErrNotExist) {
		last.path, last.size, last.modified = "", 0, time.Time{}
		last.activity, last.found = Activity{}, searched{}
		return Activity{}
	}
	if err != nil {
		return last.activity
	}
	if last.path != "" && info.Size() == last.size && info.ModTime().Equal(last.modified) {
		return last.activity
	}
	title, before := last.activity.Title, last.found
	if info.Size() < last.size {
		// A transcript only grows. A shorter one is another, with lines of its own.
		title, before = "", searched{}
	}
	activity, found, read := readActivity(path, info.Size(), before)
	if !read {
		return last.activity
	}
	activity.Title = cmp.Or(activity.Title, title)
	last.path, last.size, last.modified = path, info.Size(), info.ModTime()
	last.activity, last.found = activity, found
	return last.activity
}

// readActivity reads a transcript from its end, because transcripts grow to tens of
// megabytes. It goes back until it has a message and all that goes with it, and gives up
// on the older steps, but not on the message, after maxTail.
//
// The newest recap can be further back than any of that: what a session writes after one
// can be of any size. So a transcript whose end holds no recap is searched for one, and
// only once: before is what an earlier read found, and what the transcript has grown by
// since is all that is searched. The latest message of the user is searched for in the same
// way. What this read found goes with what Claude did, and read is false when the
// transcript cannot be read.
func readActivity(path string, size int64, before searched) (activity Activity, now searched, read bool) {
	f, err := os.Open(path)
	if err != nil {
		return Activity{}, before, false
	}
	defer f.Close()

	for length := int64(1 << 18); ; length *= 4 {
		start := max(0, size-length)
		tail := make([]byte, size-start)
		if _, err := f.ReadAt(tail, start); err != nil && err != io.EOF {
			return Activity{}, before, false
		}
		// A last line that does not end may be half of one: it is searched again.
		now.to = start + int64(bytes.LastIndexByte(tail, '\n')+1)
		if start > 0 {
			// The first line is most likely cut.
			whole := len(tail)
			_, tail, _ = bytes.Cut(tail, []byte("\n"))
			start += int64(whole - len(tail))
		}
		reached := false
		activity, now.newest, reached = parse(tail)
		if start > 0 && (activity.Text == "" || !reached && length < maxTail) {
			continue
		}
		if now.newest == (recap{}) {
			// What it says is next may be done by now, as for one from before the steps.
			if now.newest = recapBefore(f, before.to, start); now.newest == (recap{}) {
				now.newest = before.newest
			}
			activity.recapped(now.newest)
		}
		if now.sent = sentBefore(f, before.to, size); now.sent.IsZero() {
			now.sent = before.sent
		}
		activity.Sent = now.sent
		activity.Title = lastTitle(tail)
		return activity, now, true
	}
}

// parse reads the end of a transcript, and reports whether it goes back maxSteps, and to
// History before the commit it offers.
//
// newest is the newest recap in what it reads, and is zero where that holds none.
//
// It is the scan alone, from the last line back and from the last part of an entry back.
// What a line says about a fact is taken by the function of that fact.
func parse(lines []byte) (activity Activity, newest recap, reached bool) {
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
			continue
		}
		activity.model(e)
		activity.place(e)
		for _, c := range slices.Backward(e.Message.Content) {
			step := c.step()
			if step.Text == "" {
				continue
			}
			activity.step(step)
			if c.Type != "text" || activity.Text != "" {
				continue
			}
			activity.message(c.Text, step.Text, e.Timestamp)
			if len(activity.Steps) == 1 {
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

// entry is a line of a transcript that records what Claude said or did in the session itself.
type entry struct {
	Type      string    `json:"type"`
	Cwd       string    `json:"cwd"`
	Branch    string    `json:"gitBranch"`
	Sidechain bool      `json:"isSidechain"`
	Timestamp time.Time `json:"timestamp"`
	Message   struct {
		Model   string    `json:"model"`
		Content []content `json:"content"`
	} `json:"message"`
}

// readEntry reads a line of a transcript as an entry. ok is false for a line that is none:
// one of another type, one of a subagent, and one that is damaged. A field of a type that is
// not the expected one is passed over, as the input of a tool can have any.
func readEntry(line []byte) (_ entry, ok bool) {
	if !bytes.Contains(line, []byte(`"type":"assistant"`)) {
		return entry{}, false
	}
	// Declared after the lines of another type are gone: it is on the heap, for the decoder.
	var e entry
	if err := json.Unmarshal(line, &e); err != nil && !errors.As(err, new(*json.UnmarshalTypeError)) {
		return entry{}, false
	}
	return e, e.Type == "assistant" && !e.Sidechain
}

type content struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	Name  string `json:"name"`
	Input struct {
		Command     string `json:"command"`
		FilePath    string `json:"file_path"`
		Description string `json:"description"`
	} `json:"input"`
}

// stage matches what a shell command can start with that only sets the stage for the rest: a
// comment, a cd, a set or an export up to what ends it, and an assignment, which can also be
// right before a command. It knows quotes, and $(...) with one more pair of brackets inside,
// and no more of the language of the shell: what it cannot read stays in the command.
var stage = func() *regexp.Regexp {
	const (
		output = `\$\((?:[^()]|\([^()]*\))*\)`
		part   = `(?:"(?:[^"\\$]|\\.|` + output + `|\$)*"|'[^']*'|` + output + `|\\.|[^\s;&|<>()"'\\])`
		end    = `[ \t]*(?:&&|;|\n|$)`
	)
	return regexp.MustCompile(`(?s)^(?:#[^\n]*|(?:cd|set|export)(?:[ \t]+` + part + `+)*` + end +
		`|[A-Za-z_]\w*=` + part + `*(?:` + end + `|[ \t]+))\s*`)
}()

// commandLine is the line that a shell command shows as: its first one, from the first command
// on that does more than set the stage. A command that does nothing else shows its first line
// as it is.
func commandLine(command string) string {
	command = strings.TrimSpace(continued.ReplaceAllString(command, " "))
	rest := command
	for rest != "" {
		at := stage.FindStringIndex(rest)
		if at == nil {
			break
		}
		rest = rest[at[1]:]
	}
	line, _, _ := strings.Cut(cmp.Or(rest, command), "\n")
	return printable(line)
}

func (c content) step() Step {
	switch {
	case c.Type == "text":
		text, _ := gist(c.Text)
		return Step{Said: true, Text: text}
	case c.Type != "tool_use":
		return Step{}
	case c.Input.Command != "":
		note, _, _ := strings.Cut(strings.TrimSpace(c.Input.Description), "\n")
		return Step{Command: true, Note: printable(note), Text: commandLine(c.Input.Command)}
	case c.Input.FilePath != "":
		return Step{Text: printable(c.Name + " " + filepath.Base(c.Input.FilePath))}
	}
	return Step{Text: printable(c.Name + " " + c.Input.Description)}
}

// branchName is the name of a branch as Claude Code records it, or nothing for "HEAD", which
// it records where there is no branch to name.
func branchName(recorded string) string {
	if recorded == "HEAD" {
		return ""
	}
	return printable(recorded)
}

var modelID = regexp.MustCompile(`^claude-([a-z]+)-(\d+)(?:-(\d{1,2}))?(?:-|$)`)

// modelName turns "claude-opus-5-6" into "Opus 5.6". It is empty for other names.
func modelName(id string) string {
	parts := modelID.FindStringSubmatch(id)
	if parts == nil {
		return ""
	}
	name := strings.ToUpper(parts[1][:1]) + parts[1][1:] + " " + parts[2]
	if parts[3] != "" {
		name += "." + parts[3]
	}
	return name
}

var (
	lineMarkup = regexp.MustCompile(`^(?:#+|>|[-*+]|\d+\.)\s+`)
	link       = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)

	// leading is all that a line can have of those marks before its words, as "> - [x] " has
	// three. picture is what sets a link to a picture apart, and strong and struck are the
	// marks around text that Inline leaves, as around a path. Those of a glob touch a slash
	// inside: "**/" before a name, or "/**" after one.
	leading = regexp.MustCompile(`^(?:(?:#+|>|[-*+]|\d+[.)])\s+)+(?:\[[ xX]\]\s+)?`)
	picture = regexp.MustCompile(`!(\[[^\]]+\]\()`)
	strong  = regexp.MustCompile(`(^|[\s([{"'])\*\*([^\s*](?:[^*]*[^\s*/])?)\*\*`)
	struck  = regexp.MustCompile(`~~([^\s~](?:[^~]*[^\s~])?)~~`)
)

// gist picks one line out of a message: the one that asks of the user, or else its first line.
// A line of a fenced block counts only in a message that has no other.
func gist(message string) (line string, asks bool) {
	var lines, read []string
	block := ""
	whole := slices.Collect(strings.Lines(message))
	for i, at := range Fences(whole) {
		if at == Inside {
			block = cmp.Or(block, printable(whole[i]))
		} else if text := Plain(whole[i]); at == Outside && text != "" {
			lines, read = append(lines, text), append(read, heard(whole[i]))
		}
	}
	if len(lines) == 0 {
		return block, false
	}
	at, leads := request(read)
	switch {
	case at < 0:
		return lines[0], false
	case leads && at+1 < len(lines):
		return lines[at] + " " + lines[at+1], true
	}
	return lines[at], true
}

var (
	continued = regexp.MustCompile(`\\\r?\n`)
	commits   = regexp.MustCompile(`(?:^|[\s;&|(])git\s+(?:-C\s+(?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|\S+)\s+)?commit(?:\s|$)`)
	titled    = regexp.MustCompile(`(?:^|\s)(?:-m|--message)[\s=]*(?:"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)')([^\s;&|)]?)`)
	escaped   = regexp.MustCompile("\\\\([\\\\\"$`])") // what a backslash stands before in double quotes
	quoted    = regexp.MustCompile(`\\([\\'])`)        // and in single quotes
	filledIn  = regexp.MustCompile(`(?:^|[^\\])(?:\\\\)*\$[\w({]`)
	paragraph = regexp.MustCompile(`\n\s*\n`)
)

// commitTitle finds the command that commits in the fenced blocks of a message, the last
// block that has one, and returns the title it gives the commit. It is Untitled when the
// command gives none, and empty when no block commits.
//
// A title in single quotes is read as the fish shell reads it, where \' is a quote. One
// that only a shell could work out is not read, and the commit is Untitled: a title that
// goes on after its quotes, as 'Don'"'"'t' does, and one with a variable or with what a
// command prints.
func commitTitle(message string) string {
	title := ""
	for _, block := range blocks(message) {
		command := continued.ReplaceAllString(block, " ")
		at := commits.FindStringIndex(command)
		if at == nil {
			continue
		}
		title = Untitled
		// The title in double quotes, the one in single quotes, and what follows its quotes.
		rest := command[at[1]-1:]
		parts := titled.FindStringSubmatch(rest)
		if parts == nil || parts[3] != "" || filledIn.MatchString(parts[1]) {
			continue
		}
		if before, _, _ := strings.Cut(rest, parts[0]); strings.ContainsAny(before, ";&|\n") {
			continue // the title is that of a later command, such as a git tag
		}
		text := escaped.ReplaceAllString(parts[1], "$1") + quoted.ReplaceAllString(parts[2], "$1")
		title = cmp.Or(printable(paragraph.Split(strings.TrimSpace(text), 2)[0]), title)
	}
	return title
}

// said returns a message line by line, for Activity.Said. Empty lines are left out where they
// come first, last, or after another.
//
// Of a message longer than maxSaid lines it returns the last ones, and how many come earlier.
func said(message string) (lines []string, earlier int) {
	whole := slices.Collect(strings.Lines(message))
	for i, line := range whole {
		if len(line) <= maxLine {
			continue
		}
		// What is cut is longer than maxLine still, also without the halves of two characters.
		if line = written(line); len(line) > maxLine {
			const half = maxLine/2 + 2
			line = strings.ToValidUTF8(line[:half], "") + " ... " + strings.ToValidUTF8(line[len(line)-half:], "")
		}
		whole[i] = line
	}
	for i, at := range Fences(whole) {
		line := whole[i]
		if at == Inside {
			// Code keeps all of its empty lines.
			lines = append(lines, written(line))
			continue
		}
		text := printable(line)
		if at == Outside {
			// Where a link leads goes. In a fenced block it is the block's own text.
			text = link.ReplaceAllString(text, "$1")
		}
		if text == "" && (len(lines) == 0 || lines[len(lines)-1] == "") {
			continue
		}
		if text != "" {
			indent := strings.TrimRight(line, "\r\n")
			indent = indent[:len(indent)-len(strings.TrimLeft(indent, " \t"))]
			text = strings.ReplaceAll(indent, "\t", "    ") + text
		}
		lines = append(lines, text)
	}
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	if earlier = len(lines) - maxSaid; earlier <= 0 {
		return lines, 0
	}
	if lines[earlier] == "" {
		earlier++
	}
	last := lines[earlier:]
	if at := Fences(lines); at[earlier] == Inside || at[earlier] == Closes {
		start := earlier
		for at[start] != Opens {
			start--
		}
		block := readFence(lines[start])
		last = slices.Insert(last, 0, strings.Repeat(" ", block.indent)+block.marks)
	}
	return last, earlier
}

// IsCut reports whether a line of Activity.Said lacks what was between its start and its end.
func IsCut(line string) bool { return len(line) > maxLine }

// Plain is text on one line without its Markdown and without anything a terminal would act
// on. An asterisk or an underscore that belongs to a name or to a glob stays.
func Plain(text string) string {
	text = picture.ReplaceAllString(leading.ReplaceAllString(printable(text), ""), "$1")
	text = undressed(link.ReplaceAllString(text, "$1"))
	return struck.ReplaceAllString(strong.ReplaceAllString(text, "$1$2"), "$1")
}

// Shown is a path that a transcript names, as text to show: without control characters and the
// marks that reorder text. The path itself is for finding the folder and telling it apart.
func Shown(path string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, path)
}

// written is a line of a message as it is, without its end and without anything that a terminal
// would act on but tabs.
func written(line string) string {
	const joiner = '\u200d' // makes one character of several
	return strings.Map(func(r rune) rune {
		if r != '\t' && r != joiner && (unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)) {
			return -1
		}
		return r
	}, ansi.Strip(line))
}

// printable puts text on one line, without anything a terminal would act on.
func printable(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, ansi.Strip(text))
	return strings.Join(strings.Fields(text), " ")
}
