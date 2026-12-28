package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/carlisia/rex-proj/internal/lock"
)

// field is one top-level frontmatter property with a plain string value.
type field struct{ key, value string }

// splitFrontmatter separates the lines between a leading pair of "---" lines from the
// rest of the text. ok is false when the text has no frontmatter, and body is then the
// whole text. Line ends can be "\r\n", which the lines come without, and a byte order mark is
// dropped.
func splitFrontmatter(text string) (lines []string, body string, ok bool) {
	text = strings.TrimPrefix(text, "\ufeff")
	first, rest, _ := strings.Cut(text, "\n")
	if strings.TrimSuffix(first, "\r") != "---" || rest == "" {
		return nil, text, false
	}
	for {
		line, after, more := strings.Cut(rest, "\n")
		if strings.TrimRight(line, " \t\r") == "---" {
			return lines, after, true
		}
		if !more {
			return nil, text, false
		}
		lines = append(lines, strings.TrimSuffix(line, "\r"))
		rest = after
	}
}

// getField returns the value of a top-level property, or "" when it is absent.
func getField(lines []string, key string) string {
	for _, line := range lines {
		if raw, ok := valueOf(line, key); ok {
			return decodeScalar(strings.TrimSpace(raw))
		}
	}
	return ""
}

// valueOf returns what follows the colon in a line that sets a top-level property. The name
// can be in quotes, and spaces can come before the colon, as YAML allows.
func valueOf(line, key string) (raw string, ok bool) {
	for _, name := range []string{key, `"` + key + `"`, "'" + key + "'"} {
		if rest, found := strings.CutPrefix(line, name); found {
			return strings.CutPrefix(strings.TrimLeft(rest, " \t"), ":")
		}
	}
	return "", false
}

// setField replaces a top-level property where it stands, along with any indented or list
// lines that belonged to its old value, or appends it. Every other line is kept as it is.
func setField(lines []string, f field) []string {
	entry := strings.TrimSpace(f.key + ": " + encodeScalar(f.value))
	for i, line := range lines {
		if _, ok := valueOf(line, f.key); !ok {
			continue
		}
		end := i + 1
		for end < len(lines) && (strings.HasPrefix(lines[end], " ") || strings.HasPrefix(lines[end], "-")) {
			end++
		}
		out := append([]string{}, lines[:i]...)
		out = append(out, entry)
		return append(out, lines[end:]...)
	}
	return append(lines, entry)
}

// encodeScalar writes a value as plain YAML when that is unambiguous, and double-quoted
// otherwise. An empty value stays empty, which is how Obsidian writes a blank property.
func encodeScalar(v string) string {
	if v == "" {
		return ""
	}
	plain := !strings.ContainsAny(v, "\"'\n\t\\") &&
		!strings.Contains(v, ": ") && !strings.Contains(v, " #") && !strings.HasSuffix(v, ":") &&
		v == strings.TrimSpace(v) && !strings.ContainsAny(v[:1], "!&*-?|>@`%{}[],#:=~")
	if plain {
		return v
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // a string always encodes
	return strings.TrimSpace(buf.String())
}

func decodeScalar(raw string) string {
	if strings.HasPrefix(raw, `"`) {
		var v string
		if json.NewDecoder(strings.NewReader(raw)).Decode(&v) == nil {
			return v
		}
		return raw
	}
	if strings.HasPrefix(raw, "'") {
		if end := strings.LastIndex(raw, "'"); end > 0 {
			return strings.ReplaceAll(raw[1:end], "''", "'")
		}
		return raw
	}
	if strings.HasPrefix(raw, "#") {
		return ""
	}
	value, _, _ := strings.Cut(raw, " #")
	return strings.TrimSpace(value)
}

// only returns a change that sets fixed properties.
func only(fields ...field) func([]string, string) []field {
	return func([]string, string) []field { return fields }
}

// maxTries is how often writeFields starts over because something else wrote the file.
const maxTries = 10

// writeFields sets properties in a Markdown file, creating the file when it is missing.
// change picks them, from the frontmatter lines and the body as they are at that moment. The
// body and all other properties keep their exact text. Runs of proj take turns, and a change
// that another program saves in the meantime is kept too.
func writeFields(path string, change func(lines []string, body string) []field) error {
	return writeFieldsUnder(lock.On, path, change)
}

// writeFieldsUnder is writeFields with the way to take the lock on the note's folder.
func writeFieldsUnder(take func(dir string) (*os.File, error), path string, change func(lines []string, body string) []field) error {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	} else if info, linked := os.Lstat(path); linked == nil && info.Mode()&fs.ModeSymlink != 0 {
		// Writing here would put a file in the place of the link, and cut the note off.
		return fmt.Errorf("%s is a link to a note that is not there", path)
	}
	held, err := take(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer held.Close()
	for range maxTries {
		if done, err := tryWriteFields(path, change); done || err != nil {
			return err
		}
	}
	return fmt.Errorf("%s keeps changing; try again", path)
}

// tryWriteFields reports false when the file changed before it could be replaced.
func tryWriteFields(path string, change func(lines []string, body string) []field) (done bool, err error) {
	mode := fs.FileMode(0o644)
	var data []byte
	was, err := os.Open(path)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return false, err
	}
	if !missing {
		defer was.Close()
		if data, err = io.ReadAll(was); err != nil {
			return false, err
		}
	}
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}

	lines, body, had := splitFrontmatter(string(data))
	for _, f := range change(lines, body) {
		lines = setField(lines, f)
	}
	if !had && body != "" {
		body = "\n" + body
	}
	end := "\n"
	if had && bytes.Contains(data[:bytes.IndexByte(data, '\n')], []byte("\r")) {
		end = "\r\n"
	}
	text := "---" + end + strings.Join(lines, end) + end + "---" + end + body

	// Rename makes the replacement atomic, so Obsidian never reads a half-written note. The
	// name is fixed, so that the next write replaces what an interrupted one left behind.
	tmp := filepath.Join(filepath.Dir(path), ".proj-tmp")
	defer os.Remove(tmp)
	if err := replaceFile(tmp, []byte(text), mode); err != nil {
		return false, err
	}
	now, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) != missing || !bytes.Equal(now, data) {
		return false, nil
	}
	beforeRename()
	if !missing {
		keepSigns(path, tmp)
	}
	if err := os.Rename(tmp, path); err != nil || missing {
		return err == nil, err
	}
	// A program that writes the note in place can have done so since the comparison. Its text
	// is in the file that was replaced, and goes back to the path for the next try.
	late, err := io.ReadAll(io.NewSectionReader(was, 0, 1<<62))
	if err != nil || bytes.Equal(late, data) {
		return err == nil, err
	}
	if err := replaceFile(tmp, late, mode); err != nil {
		return false, err
	}
	keepSigns(path, tmp)
	return false, os.Rename(tmp, path)
}

// beforeRename runs when a write is about to replace the file, for a test to edit it then.
var beforeRename = func() {}

// replaceFile writes a file anew with this mode, also over one that may not be written.
func replaceFile(path string, data []byte, mode fs.FileMode) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}
