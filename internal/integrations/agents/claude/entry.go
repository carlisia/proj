package claude

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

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
	case !strings.HasSuffix(c.Type, "tool_use"): // a tool that the model's server runs has a type of its own
		return Step{}
	case c.Input.Command != "":
		note, _, _ := strings.Cut(strings.TrimSpace(c.Input.Description), "\n")
		return Step{Command: true, Note: printable(note), Text: commandLine(c.Input.Command)}
	case c.Input.FilePath != "":
		return Step{Text: printable(c.Name + " " + filepath.Base(c.Input.FilePath))}
	}
	return Step{Text: printable(c.Name + " " + c.Input.Description)}
}

// quiet reports whether a part of an entry that makes no step leaves the one before it as the last:
// Claude thinking, or a text without words.
func (c content) quiet() bool {
	return c.Type == "text" || c.Type == "thinking" || c.Type == "redacted_thinking"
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

// modelName is the name of a model as the board shows it, from the name that Claude Code saves.
// It turns "claude-opus-5-6" into "Opus 5.6". Any other name is kept as it was saved, made plain
// for the screen. It is empty for "<synthetic>", which Claude Code saves for a message that it
// makes up itself.
func modelName(id string) string {
	if id == "<synthetic>" {
		return ""
	}
	parts := modelID.FindStringSubmatch(id)
	if parts == nil {
		return printable(id)
	}
	name := strings.ToUpper(parts[1][:1]) + parts[1][1:] + " " + parts[2]
	if parts[3] != "" {
		name += "." + parts[3]
	}
	return name
}
