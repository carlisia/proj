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
	"syscall"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
)

// field is one top-level frontmatter property with a plain string value.
type field struct{ key, value string }

// byteOrderMark is the character that some editors put at the start of a file.
const byteOrderMark = "\ufeff"

// splitFrontmatter separates the lines between a leading pair of "---" lines from the
// rest of the text. ok is false when the text has no frontmatter, and body is then the
// whole text. Line ends can be "\r\n", which the lines come without, and a byte order mark is
// dropped.
func splitFrontmatter(text string) (lines []string, body string, ok bool) {
	text = strings.TrimPrefix(text, byteOrderMark)
	first, rest, _ := strings.Cut(text, "\n")
	if strings.TrimRight(first, " \t\r") != "---" || rest == "" {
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

// Conflict is the error for a README.md in which git left a conflict where its frontmatter
// stands. Which side holds there is for the user to say, so nothing of the note is read as
// the project's, and nothing is written to it.
type Conflict struct {
	Readme string // the path of the README.md
}

func (c Conflict) Error() string {
	return fmt.Sprintf("%s of %s has a git conflict: resolve it first", filepath.Base(c.Readme), filepath.Base(filepath.Dir(c.Readme)))
}

// conflictMark returns the character that one of git's lines around the sides of a conflict
// is made of, or 0 for any other line: "<" before the first side, "|" before what both sides
// started from, "=" between two sides, ">" after the last. Git writes seven of it or more, and
// then the end of the line or a space.
func conflictMark(line string) byte {
	line = strings.TrimSuffix(line, "\r")
	if line == "" || !strings.Contains("<|=>", line[:1]) {
		return 0
	}
	if n := len(line) - len(strings.TrimLeft(line, line[:1])); n >= 7 && (n == len(line) || line[n] == ' ') {
		return line[0]
	}
	return 0
}

// conflicted reports whether git left a conflict where the frontmatter of a note stands: one
// of its lines between the two "---", or a conflict from the first line on in which a side
// starts with "---", as when both sides added the frontmatter. One in the body alone is none.
func conflicted(text string) bool {
	first := true
	front := false  // whether the note starts with "---"
	found := false  // whether a line of git's stands in the frontmatter that this opens
	marked := false // whether the line before was git's, where a conflict starts the note
	for line := range strings.SplitSeq(strings.TrimPrefix(text, byteOrderMark), "\n") {
		mark := conflictMark(line)
		// A side that git put after one of its lines can start with the byte order mark of its note.
		opens := strings.TrimRight(strings.TrimPrefix(line, byteOrderMark), " \t\r") == "---"
		switch {
		case first && !opens && mark != '<':
			return false
		case first:
			first, front, marked = false, opens, !opens
		case front && opens:
			return found
		case front:
			found = found || mark != 0
		case marked && opens:
			return true
		case mark == '>':
			return false
		default:
			marked = mark != 0
		}
	}
	return false // no second "---", so no frontmatter, or no side that starts with one
}

// getField returns the value of a top-level property, or "" when it is absent.
func getField(lines []string, key string) string {
	for _, line := range lines {
		if raw, ok := valueOf(line, key); ok {
			value, _ := scalar(raw)
			return value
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
// So is the comment after the old value. A property that stands on two lines is replaced on
// both, so that a program that takes the last of them reads what rex-proj reads from the first.
func setField(lines []string, f field) []string {
	entry := strings.TrimSpace(f.key + ": " + encodeScalar(f.value))
	out := make([]string, 0, len(lines)+1)
	found := false
	for i := 0; i < len(lines); i++ {
		raw, ok := valueOf(lines[i], f.key)
		if !ok {
			out = append(out, lines[i])
			continue
		}
		found = true
		_, comment := scalar(raw)
		out = append(out, strings.TrimSpace(entry+" "+comment))
		for i+1 < len(lines) && (strings.HasPrefix(lines[i+1], " ") || strings.HasPrefix(lines[i+1], "-")) {
			i++
		}
	}
	if !found {
		out = append(out, entry)
	}
	return out
}

// encodeScalar writes a value as plain YAML when that is unambiguous, and double-quoted
// otherwise. An empty value stays empty, since a blank property is a key without one.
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

// scalar reads a value as it stands after its colon: plain, or in quotes of either kind.
// comment is what follows the value from its "#" on, and "" when nothing does. A value whose
// quotes never close is taken as it stands, quotes and all.
func scalar(raw string) (value, comment string) {
	raw = strings.TrimSpace(raw)
	rest := ""
	switch {
	case strings.HasPrefix(raw, `"`):
		dec := json.NewDecoder(strings.NewReader(raw))
		if dec.Decode(&value) != nil {
			return raw, ""
		}
		rest = raw[dec.InputOffset():]
	case strings.HasPrefix(raw, "'"):
		// A doubled quote is one quote of the value, so the first that stands alone ends it.
		end := strings.Index(strings.ReplaceAll(raw[1:], "''", "\x00\x00"), "'") + 1
		if end == 0 {
			return raw, ""
		}
		value, rest = strings.ReplaceAll(raw[1:end], "''", "'"), raw[end+1:]
	default:
		// A plain value ends where a comment starts, which can be right after the colon.
		at := strings.Index(" "+raw, " #")
		if at < 0 {
			return raw, ""
		}
		value, rest = strings.TrimSpace(raw[:at]), raw[at:]
	}
	if rest = strings.TrimSpace(rest); strings.HasPrefix(rest, "#") {
		comment = rest
	}
	return value, comment
}

// only returns a change that sets fixed properties.
func only(fields ...field) func([]string, string) []field {
	return func([]string, string) []field { return fields }
}

// maxTries is how often writeFields starts over because something else wrote the file.
const maxTries = 10

// flushTries is how many tries with a flush come before those. A flush gives another program time
// to write, and it is worse to refuse a save than to risk it in a power cut.
const flushTries = 3

// writeFields sets properties in a Markdown file, creating the file when it is missing.
// change picks them, from the frontmatter lines and the body as they are at that moment. The
// body and all other properties keep their exact text. Runs of proj take turns, and a change
// that another program saves in the meantime is kept too.
func writeFields(path string, change func(lines []string, body string) []field) error {
	return writeFieldsUnder(lock.On, path, change)
}

// writeFieldsUnder is writeFields with the way to take the lock on the note's folder.
func writeFieldsUnder(take func(dir string) (*lock.Held, error), path string, change func(lines []string, body string) []field) error {
	// Before the lock, which nothing else should have to wait for as long as a download takes.
	note := path
	if err := onDisk(note); err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		// A note that is a link is a note elsewhere, so it is written only where it leads to one. The
		// path itself ends in .md, so any other ending is that of a link's target, whatever a
		// program has put at the path since.
		if !strings.EqualFold(filepath.Ext(resolved), ".md") {
			return fmt.Errorf("%s is a link to %s, and a link is written through only to a file whose name ends in .md; nothing was written", path, resolved)
		}
		path = resolved
	} else if info, linked := os.Lstat(path); linked == nil && info.Mode()&fs.ModeSymlink != 0 {
		// Writing here would put a file in the place of the link, and cut the note off.
		return fmt.Errorf("%s is a link to a note that is not there", path)
	}
	if err := away(filepath.Dir(path)); err != nil {
		return err
	}
	held, err := take(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer held.Close()
	for try := range flushTries + maxTries {
		if done, err := tryWriteFields(path, change, try < flushTries); done || err != nil {
			return inCloud(note, err)
		}
	}
	return fmt.Errorf("%s keeps changing; try again", path)
}

// tryWriteFields reports false when the file changed before it could be replaced. flush is as in
// replaceFile.
func tryWriteFields(path string, change func(lines []string, body string) []field, flush bool) (done bool, err error) {
	mode := fs.FileMode(0o644)
	var data []byte
	was, err := os.Open(path)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return false, err
	}
	if !missing {
		defer was.Close()
		if data, err = readFilled(was); err != nil {
			return false, err
		}
	}
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}

	if conflicted(string(data)) {
		return false, Conflict{path}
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
	if bytes.HasPrefix(data, []byte(byteOrderMark)) {
		text = byteOrderMark + text
	}

	// Rename makes the replacement atomic, so no program reads a half-written note. The
	// name is fixed, so that the next write replaces what an interrupted one left behind.
	tmp := filepath.Join(filepath.Dir(path), ".proj-tmp")
	defer func() {
		if left, ok := errors.AsType[unsaved](err); !ok || left.at != tmp {
			os.Remove(tmp)
		}
	}()
	if err := replaceFile(tmp, []byte(text), mode, flush); err != nil {
		return false, err
	}
	now, err := Cloud.Read(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if errors.Is(err, fs.ErrNotExist) != missing || !bytes.Equal(now, data) {
		return false, nil
	}
	beforeRename()
	if !missing {
		keepSigns(path, tmp)
	}
	if missing {
		return putNew(tmp, path)
	}
	// Swapped, and not only renamed, the note that is replaced stays at tmp. When that is not the
	// one that was read, a program has put another in its place since the comparison, as many
	// editors save. It goes back to the path for the next try.
	ours, err := os.Stat(tmp)
	if err != nil {
		return false, err
	}
	swapped := swap(tmp, path)
	switch {
	case errors.Is(swapped, fs.ErrNotExist):
		return false, nil // somebody took the note away
	case offDisk(path, swapped):
		return false, swapped // a cloud drive did, and a rename would go over what it has
	case swapped != nil:
		// A disk that offers no swap takes the rename, which goes over such a save.
		if err := os.Rename(tmp, path); err != nil {
			return false, err
		}
	case !sameFile(tmp, was):
		return false, swapBack(tmp, path, ours)
	}
	// A program that writes the note in place can have done so since the comparison. Its text
	// is in the file that was replaced, and goes back to the path for the next try.
	awaitLate()
	late, err := readFilled(was)
	if err != nil && swapped == nil {
		// What the replaced note holds by now is not known, so it goes back.
		return false, errors.Join(err, swapBack(tmp, path, ours))
	}
	if err != nil || bytes.Equal(late, data) {
		return err == nil, err
	}
	// What was added at the end goes to the end of the new note, which can have more by now.
	// To an empty one nothing is added: that is a save which had only emptied the note by then.
	if added, only := bytes.CutPrefix(late, data); only && len(data) > 0 && appendTo(path, added) == nil {
		return true, nil
	}
	if swapped == nil {
		return false, swapBack(tmp, path, ours)
	}
	if err = replaceFile(tmp, late, mode, flush); err == nil {
		keepSigns(path, tmp)
		if err = os.Rename(tmp, path); err == nil {
			return false, nil
		}
	} else if replaceFile(tmp, late, mode, false) != nil {
		return false, fmt.Errorf("%w; what another program saved in %s at that moment could not be kept", err, path)
	}
	return false, keepBeside(tmp, path, err)
}

// unsaved is the error of a write that met the save of another program and could not put it back
// at the path of the note. The text of that save is in the file at.
type unsaved struct {
	error
	at string
}

func (u unsaved) Unwrap() error { return u.error }

// keepBeside gives such a save, which is at tmp, a name beside the note that no write clears away.
// In a folder that refuses this too it stays at tmp. err is why the note could not take it.
func keepBeside(tmp, path string, err error) error {
	kept := strings.TrimSuffix(path, ".md") + ".kept-" + time.Now().Format("20060102-150405.000") + ".md"
	until := ""
	if os.Rename(tmp, kept) != nil {
		kept, until = tmp, ", until rex-proj next writes the note"
	}
	if _, gone := os.Lstat(kept); gone != nil {
		return err
	}
	return unsaved{fmt.Errorf("%w; what another program saved in the note at that moment is in %s%s", err, kept, until), kept}
}

// fillTime is how long an empty note gets to fill.
const fillTime = 100 * time.Millisecond

// readFilled reads a note from its start. Many editors empty a note and then write it, so one that
// is empty gets fillTime.
//
// shortcut: an editor that writes a note in several parts can be read between two, read it until it
// stays the same if one does.
func readFilled(note *os.File) ([]byte, error) {
	for end := time.Now().Add(fillTime); ; time.Sleep(fillTime / 20) {
		text, err := readOpen(io.NewSectionReader(note, 0, 1<<62))
		if err != nil || len(text) > 0 || time.Now().After(end) {
			return text, err
		}
	}
}

// swap is swapFiles, for a test to have a disk that does not offer it.
var swap = swapFiles

// putNew puts the file at tmp where there was no note. A hard link, unlike a rename, never goes
// over one that a program has made meanwhile, and false then says so.
func putNew(tmp, path string) (done bool, err error) {
	if os.Link(tmp, path) == nil {
		return true, nil
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	// A disk without hard links takes the rename.
	err = os.Rename(tmp, path)
	return err == nil, err
}

// swapBack undoes a swap that put a file, ours, at the path and took the save of another program
// to tmp. When a program has saved again since, the swap back takes that later save away, and so
// on: it is over once what comes back to tmp is the file that the last swap put at the path. A path
// that has no file by then, or a swap that fails, leaves the save to a rename, so it is not lost.
// When that fails too, keepBeside has the save.
func swapBack(tmp, path string, ours fs.FileInfo) error {
	for put := ours; ; {
		save, err := os.Stat(tmp)
		if err != nil {
			return err
		}
		if swap(tmp, path) != nil {
			if err := os.Rename(tmp, path); err != nil {
				return keepBeside(tmp, path, err)
			}
			return nil
		}
		if back, err := os.Stat(tmp); err != nil || os.SameFile(back, put) {
			return err
		}
		put = save
	}
}

// sameFile reports whether an open file is the one at a path.
func sameFile(path string, f *os.File) bool {
	at, err := os.Stat(path)
	held, errHeld := f.Stat()
	return err == nil && errHeld == nil && os.SameFile(at, held)
}

// beforeRename runs when a write is about to replace the file, for a test to edit it then.
var beforeRename = func() {}

// awaitLate gives a program that opened the note before it was replaced the time to write to it.
// A shell opens the file of "command >> README.md" some milliseconds before the command writes.
//
// shortcut: what a command writes later than this is lost, ask macOS who has the file open if that
// is seen.
var awaitLate = func() { time.Sleep(10 * time.Millisecond) }

// appendTo adds to the end of a file that is there.
func appendTo(path string, text []byte) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = f.Write(text)
	return errors.Join(err, f.Close())
}

// replaceFile writes a file anew with this mode, also over one that may not be written. With flush
// its text is on the disk after that, so that it can take the place of a note.
func replaceFile(path string, data []byte, mode fs.FileMode, flush bool) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	// The file is this call's own: where another writer has put one or a link since, it fails.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	err = errors.Join(err, f.Chmod(mode))
	if flush {
		err = errors.Join(err, Flush(f))
	}
	return errors.Join(err, f.Close())
}

// syncFile is what Flush asks of the disk, for a test to watch it or to make it fail.
var syncFile = (*os.File).Sync

// Flush puts the text of a file on the disk. A file needs that before it takes the place of
// another: a power cut can otherwise keep the new name and lose the text, and the old file is
// gone. It fails when the disk could not take the text. Any other error is of a disk that offers
// no flush, as a network folder may not, and that is no reason to refuse a save.
func Flush(f *os.File) error {
	err := syncFile(f)
	if errors.Is(err, syscall.EIO) || errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
		return err
	}
	return nil
}
