package claude

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The rules for a request without a question mark follow those of rex-wip
// (github.com/asilachev/rex-wip, MIT License, Copyright (c) 2026 Alex Silachev).

// lookBack is how many of a message's last lines can hold what it asks of the user. Claude
// often closes with a line or two after its question.
const lookBack = 4

// maxAsides is how many asides within one another heard takes out of a line. More of them is no
// text, and takes long to read.
const maxAsides = 32

var (
	codeSpan    = regexp.MustCompile("`[^`]*`")
	bracketed   = regexp.MustCompile(`\([^()]*\)`)
	slanted     = regexp.MustCompile(`(^|[\s(])(?:_[^_]+_|\*[^*]+\*)($|[\s).,;:!?])`)
	emptied     = regexp.MustCompile(`(^|\s)[*_~]{2,}($|\s)`) // marks whose text is gone
	sentenceEnd = regexp.MustCompile(`[.!?]["')]*\s+`)
	questioned  = regexp.MustCompile(`\?["')]*$`)
	waiting     = regexp.MustCompile(`^(.*?)waiting ([a-z]+) your?(?:[^a-z]|$)`)
	lastWord    = regexp.MustCompile(`([a-z']+) $`)
	stillOpen   = regexp.MustCompile(`questions? .*\bstill (?:open|stands?)`)
	firstWord   = regexp.MustCompile(`^[a-z]+`)
)

// heard is a line of a message as it is read for a request: without its Markdown, and without
// what Claude only says in passing or quotes. A question mark in code, in brackets or in
// slanted text asks nothing of the user.
func heard(line string) string {
	text := leading.ReplaceAllString(printable(line), "")
	text = codeSpan.ReplaceAllString(link.ReplaceAllString(text, "$1"), "")
	text = strings.ReplaceAll(text, "**", "")
	for range maxAsides {
		without := slanted.ReplaceAllString(bracketed.ReplaceAllString(text, ""), "$1$2")
		without = emptied.ReplaceAllString(without, "$1$2")
		if without == text {
			break
		}
		text = without
	}
	return strings.Join(strings.Fields(text), " ")
}

// gist picks one line out of a message: the one that asks of the user, or else its first line.
// A line of a fenced block counts only in a message that has no other.
func gist(message string) (line string, asks bool) {
	whole := slices.Collect(strings.Lines(message))
	fences := Fences(whole)
	// The last lines can ask, and of the others only the first counts.
	var lines, read []string
	for i := len(whole) - 1; i >= 0 && len(lines) < lookBack; i-- {
		if fences[i] != Outside {
			continue
		}
		if text := Plain(whole[i]); text != "" {
			lines, read = append(lines, text), append(read, heard(whole[i]))
		}
	}
	if len(lines) == 0 {
		return firstLine(whole, fences, Inside), false
	}
	slices.Reverse(lines)
	slices.Reverse(read)
	at, leads := request(read)
	switch {
	case at < 0:
		return firstLine(whole, fences, Outside), false
	case leads && at+1 < len(lines):
		return lines[at] + " " + lines[at+1], true
	}
	return lines[at], true
}

// firstLine returns the first line with text of those that stand to the fenced blocks in one way,
// without the Markdown that a line outside them has.
func firstLine(lines []string, fences []Fenced, at Fenced) string {
	read := Plain
	if at == Inside {
		read = printable
	}
	for i, line := range lines {
		if fences[i] != at {
			continue
		}
		if text := read(line); text != "" {
			return text
		}
	}
	return ""
}

// request finds what the last lines of a message ask of the user. It returns the index of
// the line that asks, or -1, and whether that line only announces what the next one names,
// as "Waiting for you:" does. A question wins over a request without a question mark, and
// of two alike the later one wins.
func request(lines []string) (at int, leads bool) {
	at = -1
	marked := false
	for i := max(0, len(lines)-lookBack); i < len(lines); i++ {
		for _, sentence := range sentences(lines[i]) {
			// One word, such as "Ready?", is more often a flourish than a question.
			if len(strings.Fields(sentence)) < 2 {
				continue
			}
			mark := questioned.MatchString(sentence)
			if mark || !marked && asks(sentence) {
				at, marked = i, mark
				leads = !mark && (strings.HasSuffix(sentence, ":") || strings.HasSuffix(strings.ToLower(sentence), " you"))
			}
		}
	}
	return at, leads
}

// Closing returns the end of a message when that end says a text and nothing else, for the
// lines that Activity.Said has and a text such as Activity.Text. It returns those last lines
// as one, with the Markdown of their words and without the mark of a heading or of a list
// item, and how many lines of the message they are, the empty ones among them included.
// What a message asks is one line of it, or two when the first only leads up to the second.
//
// A message that ends with anything else, be it one more line or a fenced block, has no
// such end: Closing then returns "" and 0.
func Closing(said []string, text string) (markdown string, lines int) {
	told := ""
	at := Fences(said)
	for i, found := len(said)-1, 0; i >= 0 && found < 2 && text != ""; i-- {
		line := strings.TrimSpace(said[i])
		switch {
		case line == "":
			continue
		case at[i] != Outside:
			return "", 0
		}
		words := Plain(line)
		if line = leading.ReplaceAllString(line, ""); found > 0 {
			line, words = line+" "+markdown, words+" "+told
		}
		if markdown, told, found = line, words, found+1; told == text {
			return markdown, len(said) - i
		}
	}
	return "", 0
}

// sentences splits a line after each sentence. The dot of "e.g.", "i.e." or "vs." ends none,
// and neither does a mark that a small letter follows, as after a quoted question.
func sentences(line string) []string {
	var found []string
	from := 0
	for _, end := range sentenceEnd.FindAllStringIndex(line, -1) {
		before := strings.ToLower(line[max(0, end[0]-len(" vs")) : end[0]+1])
		if strings.HasSuffix(before, "e.g.") || strings.HasSuffix(before, "i.e.") || strings.HasSuffix(before, " vs.") {
			continue
		}
		if next, _ := utf8.DecodeRuneInString(line[end[1]:]); unicode.IsLower(next) {
			continue
		}
		found = append(found, strings.TrimSpace(line[from:end[1]]))
		from = end[1]
	}
	if rest := strings.TrimSpace(line[from:]); rest != "" {
		found = append(found, rest)
	}
	return found
}

// asks reports whether a sentence without a question mark asks something of the user, as
// "Tell me which one you want." does. An offer does not: Claude is done without an answer to
// "Tell me if you'd rather have it in green."
func asks(sentence string) bool {
	s := strings.ToLower(strings.ReplaceAll(sentence, "’", "'"))
	return wantsWord(s) ||
		strings.HasPrefix(s, "if you agree") ||
		strings.HasPrefix(s, "if you're happy with") ||
		waits(s) ||
		stillOpen.MatchString(s)
}

// asked are the words after which Claude names what it wants to hear.
var asked = map[string]bool{
	"when": true, "once": true, "which": true, "what": true, "whether": true, "how": true, "where": true, "who": true,
}

// wantsWord reports whether a sentence asks for an answer in words: "Tell me when it's
// done", "Say yes and I'll start". It does not when the answer is optional ("Tell me if ..."),
// or when something else gives it ("The run will tell me whether it worked").
func wantsWord(s string) bool {
	if strings.HasPrefix(s, "if ") || strings.Contains(s, " if you tell me") || strings.Contains(s, " will tell me") {
		return false
	}
	for _, verb := range []string{"tell me", "let me know", "reply", "say"} {
		rest, found := afterWord(s, verb+" ")
		word := firstWord.FindString(rest)
		if !found || word == "" || word == "if" {
			continue
		}
		if strings.Contains(rest, "and i'll ") || asked[word] && verb != "reply" && verb != "say" {
			return true
		}
	}
	return false
}

// afterWord returns what follows the first place where words start in s, as a word and not
// as the end of a longer one.
func afterWord(s, words string) (rest string, found bool) {
	for from := 0; ; {
		i := strings.Index(s[from:], words)
		if i < 0 {
			return "", false
		}
		i += from
		if i == 0 || s[i-1] < 'a' || s[i-1] > 'z' {
			return s[i+len(words):], true
		}
		from = i + 1
	}
}

// waits reports whether a sentence says that something waits for the user: "Still waiting on
// you", "It's waiting for your approval". One that only describes waiting does not: "A row
// moves when it goes from running to waiting for you".
func waits(s string) bool {
	parts := waiting.FindStringSubmatch(s)
	if parts == nil || parts[2] != "on" && parts[2] != "for" {
		return false
	}
	verb := ""
	if last := lastWord.FindStringSubmatch(parts[1]); last != nil {
		verb = last[1]
	}
	return parts[1] == "" || verb == "still" || verb == "is" || verb == "are" || strings.HasSuffix(verb, "'s")
}
