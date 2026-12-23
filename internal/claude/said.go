package claude

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// Reader reads what Claude said in sessions, and reads a transcript again only after it
// changed. It is not safe for concurrent use.
type Reader struct {
	seen map[string]reading
}

type reading struct {
	path     string
	size     int64
	modified time.Time
	said     string
}

// Said returns a line from Claude's latest message in a session: the question it ends with,
// or else its first line. The result is empty when there is none.
func (r *Reader) Said(session string) string {
	last, known := r.seen[session]
	if !known {
		path, err := transcript(session)
		if err != nil {
			return ""
		}
		last.path = path
	}
	info, err := os.Stat(last.path)
	if err != nil {
		delete(r.seen, session)
		return ""
	}
	if known && info.Size() == last.size && info.ModTime().Equal(last.modified) {
		return last.said
	}
	last.size, last.modified = info.Size(), info.ModTime()
	last.said = readSaid(last.path, last.size)
	if r.seen == nil {
		r.seen = map[string]reading{}
	}
	r.seen[session] = last
	return last.said
}

// readSaid looks for the latest message from the end of a transcript, because transcripts
// grow to tens of megabytes.
func readSaid(path string, size int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	for length := int64(1 << 18); ; length *= 4 {
		start := max(0, size-length)
		tail := make([]byte, size-start)
		if _, err := f.ReadAt(tail, start); err != nil && err != io.EOF {
			return ""
		}
		if start > 0 {
			// The first line is most likely cut.
			_, tail, _ = bytes.Cut(tail, []byte("\n"))
		}
		said := latest(tail)
		if said != "" || start == 0 {
			return said
		}
	}
}

// latest finds the last text Claude wrote.
func latest(lines []byte) string {
	for len(lines) > 0 {
		var line []byte
		if i := bytes.LastIndexByte(lines, '\n'); i >= 0 {
			lines, line = lines[:i], lines[i+1:]
		} else {
			lines, line = nil, lines
		}
		if !bytes.Contains(line, []byte(`"assistant"`)) {
			continue
		}
		var entry struct {
			Type      string `json:"type"`
			Sidechain bool   `json:"isSidechain"`
			Message   struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &entry) != nil || entry.Type != "assistant" || entry.Sidechain {
			continue
		}
		for _, c := range slices.Backward(entry.Message.Content) {
			if text := gist(c.Text); c.Type == "text" && text != "" {
				return text
			}
		}
	}
	return ""
}

var (
	lineMarkup = regexp.MustCompile(`^(?:#+|>|[-*+]|\d+\.)\s+`)
	link       = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	emphasis   = strings.NewReplacer("**", "", "`", "")
)

// gist picks one line out of a message: the question it ends with, or else its first line.
func gist(message string) string {
	var lines []string
	fenced := false
	for line := range strings.Lines(message) {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if text := plain(line); text != "" && !fenced {
			lines = append(lines, text)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	if end := lines[len(lines)-1]; strings.HasSuffix(end, "?") {
		return end
	}
	return lines[0]
}

// plain strips Markdown, and everything a terminal would act on instead of showing.
func plain(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, ansi.Strip(text))
	text = lineMarkup.ReplaceAllString(strings.TrimSpace(text), "")
	text = emphasis.Replace(link.ReplaceAllString(text, "$1"))
	return strings.Join(strings.Fields(text), " ")
}
