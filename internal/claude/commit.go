package claude

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"
)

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
