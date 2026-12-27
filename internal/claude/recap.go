package claude

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The marks of a recap's next step follow those of rex-wip (github.com/asilachev/rex-wip,
// MIT License, Copyright (c) 2026 Alex Silachev).

// recapMark is in the line of a transcript that holds a recap: what Claude Code writes of a
// session, for its user to read on coming back to it.
var recapMark = []byte(`"subtype":"away_summary"`)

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

// lastRecap reads the newest recap in the lines of a transcript, as readRecap does. Both
// results are empty when the lines hold none.
func lastRecap(lines []byte) (about, next string) {
	for at := bytes.LastIndex(lines, recapMark); at >= 0; at = bytes.LastIndex(lines[:at], recapMark) {
		from := bytes.LastIndexByte(lines[:at], '\n') + 1
		to := len(lines)
		if end := bytes.IndexByte(lines[at:], '\n'); end >= 0 {
			to = at + end
		}
		if about, next = readRecap(lines[from:to]); about != "" || next != "" {
			return about, next
		}
	}
	return "", ""
}

// readRecap reads the line of a transcript that holds a recap: what the session is about,
// in the recap's first sentence, and the next step that it names. Both are empty for any
// other line.
func readRecap(line []byte) (about, next string) {
	var entry struct {
		Type      string `json:"type"`
		Subtype   string `json:"subtype"`
		Sidechain bool   `json:"isSidechain"`
		Content   string `json:"content"`
	}
	if json.Unmarshal(line, &entry) != nil || entry.Type != "system" || entry.Subtype != "away_summary" || entry.Sidechain {
		return "", ""
	}
	about, next = splitRecap(entry.Content)
	if first := sentences(about); len(first) > 0 {
		about = first[0]
	}
	return about, next
}

// splitRecap splits "What this is. Next: what is left to do." in two. A recap can name the
// next step in other words, such as "Next I check ...", "Your next step is to ..." or
// "...; next, ...". The next step is empty when the recap names none.
func splitRecap(recap string) (about, next string) {
	text := recapNote.ReplaceAllString(plain(recap), "")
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
// and what the session waits on. A recap tells the second from a sentence on that starts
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
