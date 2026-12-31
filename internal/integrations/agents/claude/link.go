package claude

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Refs are the names that a message has an address for, on lines of their own such as "[1]: address".
type Refs map[string]bool

var refLine = regexp.MustCompile(`^ {0,3}\[([^\]]+)\]:\s*\S`)

// RefsOf returns the names that the lines of a message have addresses for, given their Fences.
func RefsOf(lines []string, fences []Fenced) Refs {
	var refs Refs
	for i, line := range lines {
		if fences[i] != Outside || !strings.Contains(line, "]:") {
			continue
		}
		if parts := refLine.FindStringSubmatch(line); parts != nil {
			if refs == nil {
				refs = Refs{}
			}
			refs[refName(parts[1])] = true
		}
	}
	return refs
}

// refName is a name as Markdown compares it.
func refName(text string) string { return strings.ToLower(strings.Join(strings.Fields(text), " ")) }

// linkAt reads the link that a line has at a place: "[text](address)", with a "!" before it for a
// picture, "[text][name]" where refs has the name, "<address>", or an address alone. It returns what
// the link shows, and how much of the line it takes, which is 0 where there is none.
//
// It differs from Markdown for an index in prose such as "row[0](x)": brackets that touch a word lead
// somewhere only when what is in the round ones looks like an address.
func linkAt(line string, at int, refs Refs) (shown []Run, size int) {
	rest := line[at:]
	before, _ := utf8.DecodeLastRuneInString(line[:at])
	afterWord := at > 0 && (unicode.IsLetter(before) || unicode.IsDigit(before))
	address := func(text string) []Run { return []Run{{Text: text, Link: true}} }
	switch rest[0] {
	case '<':
		end := strings.IndexAny(rest[1:], "<> ") + 1
		if end > 0 && rest[end] == '>' && (scheme(rest[1:end]) > 0 || strings.HasPrefix(rest[1:end], "mailto:")) {
			return address(rest[1:end]), end + 1
		}
	case 'h', 'H':
		if n := scheme(rest); n > 0 && !afterWord {
			if end := addressEnd(rest); end > n {
				return address(rest[:end]), end
			}
		}
	case '!':
		if len(rest) > 1 && rest[1] == '[' {
			if shown, size = linkAt(rest, 1, refs); size > 0 {
				size++
			}
		}
	case '[':
		text, size := inBrackets(rest)
		if size == 0 {
			return nil, 0
		}
		to, more := target(rest[size:])
		if more > 0 && (afterWord || at > 0 && strings.ContainsRune("_)]", before)) && !strings.ContainsAny(to, "/.#:@") {
			more = 0
		}
		if name, n := inBrackets(rest[size:]); more == 0 && n > 0 {
			if name == "" {
				name = text
			}
			if refs[refName(name)] {
				to, more = name, n
			}
		}
		if more == 0 {
			return nil, 0
		}
		if strings.TrimSpace(text) == "" {
			return address(to), size + more
		}
		shown = Inline(text, refs)
		for i := range shown {
			shown[i].Link = !shown[i].Break
		}
		return shown, size + more
	}
	return shown, size
}

// scheme returns how long the start of a web address is that a text begins with, such as "https://".
func scheme(text string) int {
	for _, s := range []string{"https://", "http://"} {
		if len(text) >= len(s) && strings.EqualFold(text[:len(s)], s) {
			return len(s)
		}
	}
	return 0
}

// addressEnd returns where the address ends that a text begins with: before a space, a quote or an
// angle bracket, and without the punctuation after it, such as a bracket that it does not open.
func addressEnd(text string) int {
	end := strings.IndexFunc(text, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("<>\"`", r) })
	if end < 0 {
		end = len(text)
	}
	open := func(a, b string) int { return strings.Count(text[:end], a) - strings.Count(text[:end], b) }
	round, square := open("(", ")"), open("[", "]")
	for end > 0 {
		switch last := text[end-1]; {
		case strings.IndexByte("?!.,:;*_~'|", last) >= 0:
		case last == ')' && round < 0:
			round++
		case last == ']' && square < 0:
			square++
		default:
			return end
		}
		end--
	}
	return 0
}

// maxNested is how many pairs of brackets can be in one another in a link. More of them is no text, and
// takes long to read.
const maxNested = 8

// inBrackets returns the text in the square brackets that a line starts with, and how much of the line
// they take, which is 0 where it starts with none. Brackets within the text are in pairs, and one after
// a backslash or in a code span is none.
func inBrackets(line string) (text string, size int) {
	if line == "" || line[0] != '[' {
		return "", 0
	}
	depth := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '`':
			n := len(line[i:]) - len(strings.TrimLeft(line[i:], "`"))
			_, span := spanOfCode(line[i:], n)
			i += max(span, n) - 1
		case '[':
			if depth++; depth > maxNested {
				return "", 0
			}
		case ']':
			if depth--; depth == 0 {
				return line[1:i], i + 1
			}
		}
	}
	return "", 0
}

var linkTitle = regexp.MustCompile(`^\s+(?:"[^"]*"|'[^']*'|\([^()]*\))\s*\)`)

// target returns the address in the round brackets that a line starts with, and how much of the line
// they take with the title that can follow the address. That is 0 where they hold anything else.
func target(line string) (address string, size int) {
	if line == "" || line[0] != '(' {
		return "", 0
	}
	from := 1 + len(line[1:]) - len(strings.TrimLeft(line[1:], " "))
	end := from
	if strings.HasPrefix(line[from:], "<") {
		n := strings.IndexAny(line[from+1:], "<>")
		if n < 0 || line[from+1+n] != '>' {
			return "", 0
		}
		address, end = line[from+1:from+1+n], from+n+2
	} else {
		for depth := 0; end < len(line) && line[end] != ' ' && (line[end] != ')' || depth > 0); end++ {
			switch line[end] {
			case '\\':
				end = min(end+1, len(line)-1)
			case '(':
				if depth++; depth > maxNested {
					return "", 0
				}
			case ')':
				depth--
			}
		}
		address = line[from:end]
	}
	if address == "" {
		return "", 0
	}
	if rest := strings.TrimLeft(line[end:], " "); strings.HasPrefix(rest, ")") {
		return address, len(line) - len(rest) + 1
	}
	if title := linkTitle.FindString(line[end:]); title != "" {
		return address, end + len(title)
	}
	return "", 0
}
