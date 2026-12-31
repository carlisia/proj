package claude

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	word     = `(?:"(?:[^"\\]|\\.)*"|'[^']*'|\\.|[^\s;&|()<>"'\\])+`
	variable = `[A-Za-z_]\w*`
	gives    = variable + `\+?=(?:` + word + `)?`
	starts   = `(?:^|[;&|({\n]|\b(?:begin|and|or|not|then|do|else|export)\s)[ \t]*`
)

var (
	// naming matches what dirs reads in a command, each in a group of its own: the directory
	// that a cd or a git -C goes to, the variable of a loop, the flags, the variable and the
	// values of a set, and assignments one after the other, as in "A=/a B=/b".
	naming = regexp.MustCompile(`(?s)(?:^|[\s;&|(])(?:cd|git\s+-C)\s+(` + word + `)` +
		`|` + starts + `(?:for[ \t]+(` + variable + `)` +
		`|set((?:[ \t]+-[\w-]+)*)[ \t]+(` + variable + `)((?:[ \t]+` + word + `)*)` +
		`|(` + gives + `(?:[ \t]+` + gives + `)*))`)

	words = regexp.MustCompile(`(?s)` + word)
	given = regexp.MustCompile(`(?s)(` + variable + `)(\+?)=(` + word + `)?`)

	// The flags of a set that only asks about a variable, and of one that adds to a list.
	queries = regexp.MustCompile(`[ \t]-(?:\w*q\w*|-query)`)
	adds    = regexp.MustCompile(`[ \t]-(?:\w*[ap]\w*|-append|-prepend)`)

	// aside matches what the shell does not run, with what stands before it: a comment, and
	// text in quotes, such as the message of a commit.
	aside = regexp.MustCompile(`(?s)(?:^|[\s;&|(=])(?:#[^\n]*|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')`)

	pieces = regexp.MustCompile(`(?s)"(?:[^"\\]|\\.)*"|'[^']*'|\\.|[^"'\\]+`)
	filled = regexp.MustCompile(`(?s)\\.|\$` + variable + `|\$\{` + variable + `\}`)
)

// dirs lists the directories that a step in cwd names: those its commands go to, and that of
// the file it touches.
func (c content) dirs(cwd string) []string {
	dirs := dirsIn(c.Input.Command, cwd)
	for _, part := range sections(c.Text) {
		dirs = append(dirs, dirsIn(part, cwd)...)
	}
	if c.Input.FilePath != "" {
		dirs = appendDir(dirs, filepath.Dir(c.Input.FilePath), cwd)
	}
	return dirs
}

// maxPath is how long a path can be on a Mac, in bytes and with the zero that ends it.
const maxPath = 1024

// appendDir adds a directory that something in cwd names, and nothing where the two together
// are no whole path, or one that is too long to be of any directory.
func appendDir(dirs []string, dir, cwd string) []string {
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(cwd, dir)
	}
	if dir = filepath.Clean(dir); !filepath.IsAbs(dir) || len(dir) >= maxPath {
		return dirs
	}
	return append(dirs, dir)
}

// dirsIn lists the directories that a command in cwd goes to. A variable stands for the plain
// value that the command gave it before, as sh or fish writes that. A directory that only a
// shell could work out is left out: one with a glob, with the output of a command, or with a
// variable that has a list or a value that is not known, a relative one after a cd to any of
// those or to "-", and a relative one in quotes, where "cd" is most often a word.
func dirsIn(command, cwd string) []string {
	if !strings.Contains(command, "cd") && !strings.Contains(command, "-C") {
		return nil // most commands go nowhere, which is much faster to see so
	}
	var dirs []string
	values := map[string]string{}
	home, err := os.UserHomeDir()
	if err == nil {
		values["HOME"] = home
	}
	give := func(name, to string, plain bool) {
		value, known := valueOf(to, values)
		if !plain || !known || value == "" {
			delete(values, name)
			return
		}
		values[name] = value
	}
	command = aside.ReplaceAllStringFunc(continued.ReplaceAllString(command, " "), func(part string) string {
		if strings.HasPrefix(strings.TrimLeft(part, "\t\r\n ;&|(="), "#") {
			return "\n"
		}
		return part
	})
	// bare is the command with quotation marks for all that is in quotes.
	bare := aside.ReplaceAllStringFunc(command, func(part string) string { return strings.Repeat("\"", len(part)) })
	// here is where a cd has led, or empty when that is not known, and outside is where each
	// open bracket was reached: a cd in brackets holds up to the end of them.
	here, outside, done := cwd, []string(nil), 0
	for _, at := range naming.FindAllStringSubmatchIndex(command, -1) {
		for _, c := range bare[done:max(at[2], at[0])] {
			if c == '(' {
				outside = append(outside, here)
			} else if n := len(outside); c == ')' && n > 0 {
				here, outside = outside[n-1], outside[:n-1]
			}
		}
		done = max(at[2], at[0])
		group := func(n int) string {
			if at[2*n] < 0 {
				return ""
			}
			return command[at[2*n]:at[2*n+1]]
		}
		// A value goes on in brackets where fish puts the output of a command there.
		plain := !strings.HasPrefix(strings.TrimLeft(command[at[1]:], " \t"), "(")
		dir, loop, flags, set := group(1), group(2), group(3), group(4)
		switch {
		case dir != "":
			dir, known := valueOf(dir, values)
			if rest, ok := strings.CutPrefix(dir, "~"); ok && (rest == "" || rest[0] == '/') {
				dir, known = home+rest, known && home != ""
			}
			from, before, runs := here, len(dirs), bare[at[0]] != '"'
			if !runs {
				from = ""
			}
			if known && dir != "" && dir != "-" {
				dirs = appendDir(dirs, dir, from)
			}
			if runs && strings.HasSuffix(strings.TrimSpace(command[at[0]:at[2]]), "cd") {
				here = strings.Join(dirs[before:], "")
			}
		case loop != "":
			delete(values, loop)
		case set != "" && !queries.MatchString(flags):
			list := words.FindAllString(group(5), -1)
			give(set, strings.Join(list, " "), plain && len(list) == 1 && !adds.MatchString(flags))
		default:
			for _, one := range given.FindAllStringSubmatch(group(6), -1) {
				give(one[1], one[3], plain && one[2] == "")
			}
		}
	}
	return dirs
}

// valueOf reads a word of a command without its quotes and with its variables filled in. known
// is false when only a shell could work it out.
func valueOf(word string, values map[string]string) (value string, known bool) {
	known = true
	for _, piece := range pieces.FindAllString(word, -1) {
		if piece[0] == '\'' {
			value += piece[1 : len(piece)-1]
			continue
		}
		shells := "$`*?[{"
		if piece[0] == '"' {
			piece, shells = piece[1:len(piece)-1], "$`"
		}
		if strings.ContainsAny(filled.ReplaceAllString(piece, ""), shells) {
			return "", false
		}
		value += filled.ReplaceAllStringFunc(piece, func(part string) string {
			if part[0] == '\\' {
				return part[1:]
			}
			has, ok := values[strings.Trim(part, "${}")]
			known = known && ok
			return has
		})
	}
	return value, known
}

// sections splits a message at the lines that start or end a fenced block. Every second one is
// a block, and the last one of all is a block that does not end where it is one.
func sections(message string) []string {
	var parts []string
	lines, from := slices.Collect(strings.Lines(message)), 0
	for i, at := range Fences(lines) {
		if at == Opens || at == Closes {
			parts = append(parts, strings.Join(lines[from:i], ""))
			from = i + 1
		}
	}
	return append(parts, strings.Join(lines[from:], ""))
}

// blocks returns the fenced blocks of a message.
//
// A block that shows others, as a document does, is without them: a command in one of those is
// part of the document.
func blocks(message string) []string {
	var found []string
	parts := sections(message)
	for i := 1; i < len(parts)-1; i += 2 {
		own := ""
		for j, part := range sections(parts[i]) {
			if j%2 == 0 {
				own += part
			}
		}
		found = append(found, own)
	}
	return found
}
