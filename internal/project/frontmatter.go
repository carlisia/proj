package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// field is one top-level frontmatter property with a plain string value.
type field struct{ key, value string }

// splitFrontmatter separates the lines between a leading pair of "---" lines from the
// rest of the text. ok is false when the text has no frontmatter, and body is then the
// whole text.
func splitFrontmatter(text string) (lines []string, body string, ok bool) {
	rest, found := strings.CutPrefix(text, "---\n")
	if !found {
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
		lines = append(lines, line)
		rest = after
	}
}

// getField returns the value of a top-level property, or "" when it is absent.
func getField(lines []string, key string) string {
	for _, line := range lines {
		if raw, ok := strings.CutPrefix(line, key+":"); ok {
			return decodeScalar(strings.TrimSpace(raw))
		}
	}
	return ""
}

// setField replaces a top-level property where it stands, along with any indented or list
// lines that belonged to its old value, or appends it. Every other line is kept as it is.
func setField(lines []string, f field) []string {
	entry := strings.TrimSpace(f.key + ": " + encodeScalar(f.value))
	for i, line := range lines {
		if !strings.HasPrefix(line, f.key+":") {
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

// writeFields sets properties in a Markdown file, creating the file when it is missing.
// The body and all other properties keep their exact text.
func writeFields(path string, fields []field) error {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	mode := fs.FileMode(0o644)
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		mode = info.Mode().Perm()
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}

	lines, body, had := splitFrontmatter(string(data))
	for _, f := range fields {
		lines = setField(lines, f)
	}
	if !had && body != "" {
		body = "\n" + body
	}
	text := "---\n" + strings.Join(lines, "\n") + "\n---\n" + body

	// Rename makes the replacement atomic, so Obsidian never reads a half-written note.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".proj-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(text)
	if err = errors.Join(err, tmp.Chmod(mode), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
