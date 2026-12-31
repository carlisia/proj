package claude

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// Prompt is the box at the end of a screen of Claude Code that the user types in.
type Prompt struct {
	// Typed is what the user has in it, without any spaces. What Claude Code suggests there
	// is none of it.
	Typed string

	// Inserts is whether the screen says that a letter goes into the prompt. It says so only
	// for the keys of vim.
	Inserts bool
}

// Takes returns why text must not be typed in the prompt, or nil: it has text of the user's, or
// has the keys of vim and does not say that a letter is no command.
func (p Prompt) Takes() error {
	switch {
	case p.Typed != "":
		return errors.New("its prompt has text in it")
	case !p.Inserts && vimKeys():
		return errors.New("its prompt is not in insert mode")
	}
	return nil
}

// vimKeys reports whether the user has the keys of vim in the prompts of Claude Code.
func vimKeys() bool {
	config, _ := ConfigDir()
	state, _ := stateFile()
	return slices.ContainsFunc([]string{filepath.Join(config, "settings.json"), state}, func(file string) bool {
		var settings struct {
			Mode string `json:"editorMode"`
		}
		text, err := os.ReadFile(file)
		return err == nil && json.Unmarshal(text, &settings) == nil && settings.Mode == "vim"
	})
}

const (
	promptMark = '\u276f' // starts the prompt, unless it takes a shell command
	boxLine    = "\u2500" // the lines over and under the prompt are made of it
	insertMode = "-- INSERT --"
	maxUnder   = 8 // lines with text that can be under the prompt
)

// PromptOn finds the prompt on a screen, which is given with its escape sequences: the dim text
// in a prompt is a suggestion. It reports false for a screen that does not end with a prompt, as
// while Claude Code has the user choose an answer, or when it has ended.
func PromptOn(screen string) (Prompt, bool) {
	lines := screenCells(screen)
	end, under := len(lines)-1, 0
	inserts := false
	for ; end >= 0 && !isBoxLine(lines[end]); end-- {
		text := textOf(lines[end])
		inserts = inserts || strings.Contains(text, insertMode)
		if strings.TrimSpace(text) != "" {
			under++
		}
	}
	start := end - 1
	for ; start >= 0 && !isBoxLine(lines[start]); start-- {
	}
	if start < 0 || under > maxUnder || start+1 == end {
		return Prompt{}, false
	}
	rows := lines[start+1 : end]
	if len(rows[0]) == 0 || rows[0][0].text != promptMark {
		return Prompt{}, false
	}
	var typed strings.Builder
	for i, row := range rows {
		if i == 0 {
			row = row[1:]
		}
		for at, c := range row {
			// The cursor stands on the first letter of a suggestion, which is not dim then.
			suggested := c.dim || c.inverse && at+1 < len(row) && row[at+1].dim
			if !suggested && !unicode.IsSpace(c.text) {
				typed.WriteRune(c.text)
			}
		}
	}
	return Prompt{typed.String(), inserts}, true
}

// isBoxLine reports whether a line of a screen is one over or under a prompt. The one over it can
// have the name of the session in it.
func isBoxLine(line []cell) bool {
	text := strings.TrimRight(textOf(line), " ")
	return strings.HasPrefix(text, strings.Repeat(boxLine, 2)) && strings.HasSuffix(text, strings.Repeat(boxLine, 8))
}

// cell is a character of a screen.
type cell struct {
	text         rune
	dim, inverse bool
}

func textOf(line []cell) string {
	var text strings.Builder
	for _, c := range line {
		text.WriteRune(c.text)
	}
	return text.String()
}

// screenCells returns the lines of a screen. Of the escape sequences it reads those for colors and the
// like, and passes over the others.
func screenCells(screen string) [][]cell {
	lines := [][]cell{nil}
	var look cell
	for screen != "" {
		part, _, size, _ := ansi.DecodeSequence(screen, ansi.NormalState, nil)
		screen = screen[max(1, size):]
		if style, ok := strings.CutPrefix(part, "\x1b["); ok && strings.HasSuffix(style, "m") {
			look = look.styled(strings.TrimSuffix(style, "m"))
			continue
		}
		if part == "\n" {
			lines = append(lines, nil)
			continue
		}
		if strings.HasPrefix(part, "\x1b") {
			continue
		}
		for _, r := range part {
			if last := len(lines) - 1; !unicode.IsControl(r) {
				lines[last] = append(lines[last], cell{r, look.dim, look.inverse})
			}
		}
	}
	return lines
}

// styled returns the look of what follows an escape sequence with these parameters.
func (c cell) styled(params string) cell {
	codes := strings.Split(params, ";")
	for i := 0; i < len(codes); i++ {
		switch code, _ := strconv.Atoi(codes[i]); code {
		case 0:
			c.dim, c.inverse = false, false
		case 2:
			c.dim = true
		case 22:
			c.dim = false
		case 7:
			c.inverse = true
		case 27:
			c.inverse = false
		case 38, 48, 58: // a color, whose own numbers follow
			if i+1 < len(codes) && codes[i+1] == "5" {
				i += 2
			} else if i+1 < len(codes) && codes[i+1] == "2" {
				i += 4
			}
		}
	}
	return c
}
