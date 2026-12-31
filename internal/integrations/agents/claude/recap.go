package claude

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The marks of a recap's next step follow those of rex-wip (github.com/asilachev/rex-wip,
// MIT License, Copyright (c) 2026 Alex Silachev).

// recapMark is in the line of a transcript that holds a recap: what Claude Code writes of a
// session, for its user to read on coming back to it.
var recapMark = []byte(`"subtype":"away_summary"`)

// typedMark is in the line that holds a recap the user asked for by typing /recap. It is in
// the line of what any other command of Claude Code's own printed too, which readRecap
// tells from a recap.
var typedMark = []byte(`"subtype":"local_command"`)

// markStart is what both marks start with, so that a text is searched for them once.
var markStart = []byte(`"subtype":"`)

// lastMark is where the last mark of a recap starts in a text, and -1 when it has none.
func lastMark(text []byte) int {
	for at := lastIndex(text, markStart); at >= 0; at = lastIndex(text[:at], markStart) {
		if rest := text[at:]; bytes.HasPrefix(rest, recapMark) || bytes.HasPrefix(rest, typedMark) {
			return at
		}
	}
	return -1
}

var (
	// recapNote is what Claude Code adds to a recap about its own settings.
	recapNote = regexp.MustCompile(`\s*\([^()]*/config[^()]*\)\s*$`)
	nextStep  = regexp.MustCompile(`\bNext[:,]\s*`)
	nextIDo   = regexp.MustCompile(`\bNext (I )`)
	nextSteps = []*regexp.Regexp{
		regexp.MustCompile(`; next[:,]\s*`),
		regexp.MustCompile(`\bNext is `),
		regexp.MustCompile(`\bNext step is `),
		regexp.MustCompile(`\bNext step: `),
		regexp.MustCompile(`\b[Yy]our next step is `),
		regexp.MustCompile(`\b[Tt]he next step is yours: `),
		regexp.MustCompile(`\b[Tt]he next step is `),
	}
	// waitsOn is how a sentence of a recap starts that says what the session waits on.
	waitsOn = regexp.MustCompile(`^(?i)(?:still |now |currently )?(?:awaiting|waiting (?:on|for))\s+`)
)

// recap is what a recap says, as readRecap reads it. The zero value is no recap.
type recap struct{ goal, next string }

// searched is how far a transcript was searched: up to a byte that starts a line, with the
// newest recap before it, and when the user sent the latest message before it. It has the last
// message of Claude too, as Activity does. The zero value is a transcript not searched at all.
type searched struct {
	to     int64
	end    []byte // what the transcript has right before to, at most keptEnd of it
	newest recap
	sent   time.Time
	title  string

	text    string
	saidAt  time.Time
	said    []string
	earlier int

	started    time.Time // as startedAt has it, once knowsStart is true
	knowsStart bool

	failed bool // whether a part of the transcript could not be read for the search
}

// keptEnd is how much a searched keeps of a transcript. Lines can end alike, but hardly for so long
// and at the same place.
const keptEnd = 1 << 10

// holds reports whether a transcript still has what was searched. Claude Code adds lines to a
// transcript, and can also take out a message that it wrote, so one can have grown since and be
// another all the same.
func (s searched) holds(f io.ReaderAt) (bool, error) {
	if len(s.end) == 0 {
		return false, nil
	}
	end := make([]byte, len(s.end))
	if _, err := f.ReadAt(end, s.to-int64(len(end))); err != nil && err != io.EOF {
		return false, err
	}
	return bytes.Equal(end, s.end), nil
}

// searchBlock is how much of a transcript searchBack reads at a time, and lineBlock how much
// lineAt does.
const (
	searchBlock = 1 << 20
	lineBlock   = 1 << 16
)

// faultyReader keeps the error of a read that failed. searchBack ends at one as it does when it finds
// nothing, and what cannot be read can have what it was to find.
type faultyReader struct {
	io.ReaderAt
	err error
}

func (r *faultyReader) ReadAt(to []byte, at int64) (int, error) {
	n, err := r.ReaderAt.ReadAt(to, at)
	if err != nil && err != io.EOF {
		r.err = err
	}
	return n, err
}

// recapBefore reads the newest recap of a transcript whose mark is in the bytes from start
// to end, where end is the start of a line. It reads back from end and stops at the first
// one that it finds. The result is zero when there is none, and when start is not before end.
func recapBefore(f io.ReaderAt, start, end int64) (newest recap) {
	searchBack(f, start, end, max(len(recapMark), len(typedMark)), lastMark, func(line []byte) bool {
		newest.goal, newest.next = readRecap(line)
		return newest != (recap{})
	})
	return newest
}

// searchBack goes through the lines of a transcript that have a mark in the bytes from start
// to end, the last one first, until take is done with one. last is where the last mark starts
// in a text, or -1, and longest is how long a mark can be.
func searchBack(f io.ReaderAt, start, end int64, longest int, last func([]byte) int, take func(line []byte) (done bool)) {
	// A mark that the edge of a block cuts in two is whole in the next block.
	overlap := int64(longest - 1)
	read := make([]byte, min(searchBlock, max(0, end-start)))
	for to := end; to > start; {
		from := max(start, to-searchBlock)
		block := read[:to-from]
		if _, err := f.ReadAt(block, from); err != nil && err != io.EOF {
			return
		}
		for at := last(block); at >= 0; at = last(block[:at]) {
			if take(lineAt(f, from+int64(at))) {
				return
			}
		}
		if from == start {
			return
		}
		to = from + overlap
	}
}

// lineAt returns the line of a transcript that has the byte at a place, however long it is.
func lineAt(f io.ReaderAt, at int64) []byte {
	var line []byte
	for from := at; from > 0; {
		begin := max(0, from-lineBlock)
		part := make([]byte, from-begin)
		if _, err := f.ReadAt(part, begin); err != nil && err != io.EOF {
			return nil
		}
		if i := bytes.LastIndexByte(part, '\n'); i >= 0 {
			line = append(part[i+1:], line...)
			break
		}
		line, from = append(part, line...), begin
	}
	for to := at; ; {
		part := make([]byte, lineBlock)
		n, err := f.ReadAt(part, to)
		if i := bytes.IndexByte(part[:n], '\n'); i >= 0 {
			return append(line, part[:i]...)
		}
		if line, to = append(line, part[:n]...), to+int64(n); err != nil || n == 0 {
			return line
		}
	}
}

// lastPart is how much of a text lastIndex searches at a time.
const lastPart = 1 << 12

// seldom has the bytes that a transcript has least of, the rarest first.
const seldom = "zqjxkybwv"

// lastIndex returns what bytes.LastIndex does, for a mark of up to 32 bytes. That function
// compares a byte at a time, and bytes.Index as many as the processor can. So this one goes
// back through a text in parts, and forward through each. It looks for the mark from its rarest
// byte on, since bytes.Index stops at each byte that is as the first, and quotes are everywhere.
func lastIndex(text, mark []byte) int {
	rare := 0
	for i := range len(seldom) {
		if at := bytes.IndexByte(mark, seldom[i]); at >= 0 {
			rare = at
			break
		}
	}
	for end := len(text); end >= len(mark); {
		start := max(0, end-lastPart)
		last := -1
		for from := start + rare; ; from++ {
			at := bytes.Index(text[from:end], mark[rare:])
			if at < 0 {
				break
			}
			from += at
			if bytes.HasSuffix(text[start:from], mark[:rare]) {
				last = from - rare
			}
		}
		if last >= 0 || start == 0 {
			return last
		}
		// A mark that the edge of a part cuts in two is whole in the next part.
		end = start + len(mark) - 1
	}
	return -1
}

// lastRecap reads the newest recap in the lines of a transcript, as readRecap does. Both
// results are empty when the lines hold none.
func lastRecap(lines []byte) (goal, next string) {
	for at := lastMark(lines); at >= 0; at = lastMark(lines[:at]) {
		from := bytes.LastIndexByte(lines[:at], '\n') + 1
		to := len(lines)
		if end := bytes.IndexByte(lines[at:], '\n'); end >= 0 {
			to = at + end
		}
		if goal, next = readRecap(lines[from:to]); goal != "" || next != "" {
			return goal, next
		}
	}
	return "", ""
}

// readRecap reads the line of a transcript that holds a recap: the goal of the session,
// in the recap's first sentence, and the next step that it names. Both are empty for any
// other line.
//
// A recap is the one that Claude Code writes by itself, and the one that /recap printed: the
// line of a command names it, and has what it printed between two tags. What another
// command printed is no recap, nor is what a line that names no command holds.
func readRecap(line []byte) (goal, next string) {
	var entry struct {
		Type      string `json:"type"`
		Subtype   string `json:"subtype"`
		Sidechain bool   `json:"isSidechain"`
		Content   string `json:"content"`
		Run       struct {
			Command string `json:"command"`
		} `json:"commandRun"`
	}
	if json.Unmarshal(line, &entry) != nil || entry.Type != "system" || entry.Sidechain {
		return "", ""
	}
	text := entry.Content
	if entry.Subtype == "local_command" && entry.Run.Command == "recap" {
		var opened, closed bool
		text, opened = strings.CutPrefix(text, "<local-command-stdout>")
		if text, closed = strings.CutSuffix(text, "</local-command-stdout>"); !opened || !closed {
			return "", ""
		}
	} else if entry.Subtype != "away_summary" {
		return "", ""
	}
	goal, next = splitRecap(text)
	if first := sentences(goal); len(first) > 0 {
		goal = first[0]
	}
	return goal, next
}

// splitRecap splits "What this is. Next: what is left to do." in two. A recap can name the
// next step in other words, such as "Next I check ...", "Your next step is to ..." or
// "...; next, ...". The next step is empty when the recap names none.
func splitRecap(recap string) (goal, next string) {
	text := recapNote.ReplaceAllString(Plain(recap), "")
	at := nextStep.FindStringIndex(text)
	if at == nil {
		// "Next I check the logs" keeps its "I".
		if found := nextIDo.FindStringSubmatchIndex(text); found != nil {
			at = []int{found[0], found[2]}
		}
	}
	for _, mark := range nextSteps {
		if at != nil {
			break
		}
		at = mark.FindStringIndex(text)
	}
	if at == nil {
		return text, ""
	}
	return strings.TrimSpace(text[:at[0]]), capital(strings.TrimPrefix(text[at[1]:], "to "))
}

// capital is a text with a capital for its first letter.
func capital(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	if size == 0 {
		return text
	}
	return string(unicode.ToUpper(first)) + text[size:]
}

// SplitNext splits what a recap says is next, as Activity.Next has it, into the step to take
// and what the session waits on. A recap gives the second from a sentence on that starts
// with "Awaiting", "Waiting on" or "Waiting for", as "Awaiting your answer on the colour."
// does, and it is returned without those words. It is empty when no sentence starts so.
func SplitNext(next string) (step, wait string) {
	said := sentences(next)
	for i, sentence := range said {
		if lead := waitsOn.FindString(sentence); lead != "" {
			said[i] = capital(sentence[len(lead):])
			return strings.Join(said[:i], " "), strings.Join(said[i:], " ")
		}
	}
	return next, ""
}
