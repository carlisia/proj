package project

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/carlisia/rex-proj/internal/lock"
)

// A session that rewrites a checkpoint can take out a decision that the files had. So Begin keeps
// the entries of a checkpoint before the rewrite, and Finish names those that the files hold no
// more. The copy is a file in the cache folder of the user: nothing of it is among the projects.

const (
	// decisionsName is the file of a checkpoint whose list items are all entries.
	decisionsName = "01-decisions-and-dead-ends.md"
	// standingSection starts the heading in a README.md whose list items are entries too.
	standingSection = "Standing Instructions"

	// An entry is still there when one block holds this many of its words in a hundred, or two
	// blocks together that many. Below the first, sessions were seen to let a decision go that they
	// replaced. The second is for an entry of which one half stayed and the other moved to Dead Ends.
	inOneBlock  = 70
	inTwoBlocks = 95
)

// Entry is one item of a checkpoint that a rewrite has to keep: a list item of the decisions
// file, or a standing instruction of the README.md.
type Entry struct {
	File    string `json:"file"`    // such as "01-decisions-and-dead-ends.md"
	Section string `json:"section"` // the heading it stands under, such as "Dead Ends"
	Text    string `json:"text"`    // the item, with the lines that are indented under it
}

// Brief is what Begin says of the folder of a checkpoint.
type Brief struct {
	Dir     string   // the folder, without the links that lead to it
	Holds   []string // what it holds, by name, a folder with "/" after it
	Entries int      // how many entries the copy has

	// Held is whether the copy is of a checkpoint that began earlier and was never finished. By
	// is the session that began that one, "" when it gave none, and Since is when.
	Held  bool
	By    string
	Since time.Time

	// Unwatched is whether the folder has a README.md that gave no entry: nothing there is a list
	// item under the heading of the standing instructions.
	Unwatched bool

	// Lost are the entries that the last Finish named as gone and that the files still do not
	// hold. They are no part of the new copy, so Begin is the one to give them, once.
	Lost []Entry
}

// Compared is what Finish found.
type Compared struct {
	Kept    bool    // whether there was a copy to compare with
	Entries int     // how many entries the files were compared with
	Gone    []Entry // those that the files hold no more
}

// taken is the copy of a checkpoint, as its file has it.
type taken struct {
	Dir   string    `json:"dir"`
	Open  bool      `json:"open"` // whether no session has finished since it began
	By    string    `json:"by"`   // the session that began it
	Began time.Time `json:"began"`

	// Begun has every session that began or finished while this copy was the one: those are
	// compared with it. Entries are the entries as they were when it began, and Left those that
	// each session had in the files when it finished.
	Begun   []string           `json:"begun"`
	Entries []Entry            `json:"entries"`
	Left    map[string][]Entry `json:"left,omitempty"`

	// Lost are the entries that the last Finish found gone.
	Lost []Entry `json:"lost,omitempty"`
}

// Begin keeps a copy of the entries that the checkpoint in dir has, for Finish to compare with
// after the rewrite, and says what the folder holds. session is the one that is about to rewrite
// it, "" for one without an ID. While a checkpoint that began there was not finished, the copy
// from then stays, since the files can be half rewritten. Nothing in dir is written. A file of
// the checkpoint that cannot be read fails Begin: it is not a file without entries.
//
// The entries that the last Finish there named as gone, and that are still not back, are no
// entries of the new copy: Begin returns them, and the next Finish does not name them again.
func Begin(dir, session string) (Brief, error) {
	dir, file, err := copyOf(dir)
	if err != nil {
		return Brief{}, err
	}
	held, err := lock.On(dir)
	if err != nil {
		return Brief{}, err
	}
	defer held.Close()
	names, err := readDir(dir)
	if err != nil {
		return Brief{}, err
	}
	brief := Brief{Dir: dir}
	for _, e := range names {
		if name := e.Name(); !strings.HasPrefix(name, ".") {
			if isDir(dir, e) {
				name += "/"
			}
			brief.Holds = append(brief.Holds, name)
		}
	}
	now, err := readCopy(file)
	if err == nil && now.Open {
		brief.Entries, brief.Held, brief.By, brief.Since = len(now.Entries), true, now.By, now.Began
		if slices.Contains(now.Begun, session) {
			return brief, nil
		}
		now.Begun = append(now.Begun, session)
	} else {
		notes, err := notesIn(dir, decisionsName, readmeName)
		if err != nil {
			return Brief{}, err
		}
		if len(now.Lost) > 0 {
			// Without the other files, none of them can be seen to be back, and all are named.
			all, _ := notesIn(dir)
			brief.Lost = gone(now.Lost, all)
		}
		now = taken{Dir: dir, Open: true, By: session, Began: time.Now(), Begun: []string{session}, Entries: entriesOf(notes)}
		brief.Entries = len(now.Entries)
	}
	brief.Unwatched = slices.Contains(brief.Holds, readmeName) &&
		!slices.ContainsFunc(now.Entries, func(e Entry) bool { return e.File == readmeName })
	if err := writeCopy(file, now); err != nil {
		return Brief{}, fmt.Errorf("no copy of the checkpoint in %s could be kept, so rewrite nothing there yet: %w", dir, err)
	}
	return brief, nil
}

// Finish compares the checkpoint in dir with the copy that Begin kept, and returns the entries of
// the copy that the files hold no more. It may run again and again: a session is compared with
// the entries as they were when the checkpoint began, so each one stays named until it is back.
// With them go the entries that any other session left when it finished, so that of two sessions
// which rewrite one checkpoint, the second hears what it wiped of the first. Nothing in dir is
// written.
//
// There is nothing to compare with, and Kept is false, without a copy, and for a session that did
// not begin once another has finished: what the files lost since then can be the user's doing.
// An error with Kept means that the comparison is done and could not be noted in the copy.
func Finish(dir, session string) (Compared, error) {
	dir, file, err := copyOf(dir)
	if err != nil {
		return Compared{}, err
	}
	held, err := lock.On(dir)
	if err != nil {
		return Compared{}, err
	}
	defer held.Close()
	was, err := readCopy(file)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !was.Open && !slices.Contains(was.Begun, session) {
		return Compared{}, nil
	}
	if err != nil {
		return Compared{}, fmt.Errorf("the copy of the checkpoint in %s cannot be read: %w", dir, err)
	}
	notes, err := notesIn(dir)
	if err != nil {
		return Compared{}, err
	}
	before := slices.Clone(was.Entries)
	for _, other := range slices.Sorted(maps.Keys(was.Left)) {
		for _, e := range was.Left[other] {
			if other != session && !slices.Contains(before, e) {
				before = append(before, e)
			}
		}
	}
	found := Compared{Kept: true, Entries: len(before), Gone: gone(before, notes)}
	if was.Open = false; !slices.Contains(was.Begun, session) {
		was.Begun = append(was.Begun, session)
	}
	if was.Left == nil {
		was.Left = map[string][]Entry{}
	}
	was.Left[session], was.Lost = entriesOf(notes), found.Gone
	if err := writeCopy(file, was); err != nil {
		return found, fmt.Errorf("the copy of the checkpoint in %s could not be kept anew: %w", dir, err)
	}
	return found, nil
}

// copyOf returns a folder without the links that lead to it, and the file that has the copy of
// its checkpoint.
//
// shortcut: a folder that was renamed, or is typed in another letter case, has no copy under
// its new name; name the file by the folder's number on the disk if that is seen.
func copyOf(dir string) (folder, file string, err error) {
	if dir, err = filepath.Abs(dir); err != nil {
		return "", "", err
	}
	if folder, err = filepath.EvalSymlinks(dir); err != nil {
		return "", "", fmt.Errorf("a checkpoint needs its folder, so make that first: %w", err)
	}
	if !isFolder(folder) {
		return "", "", fmt.Errorf("%s is not a folder", dir)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", "", err
	}
	return folder, filepath.Join(cache, "proj", "checkpoints", fmt.Sprintf("%x.json", sha256.Sum256([]byte(folder)))), nil
}

func readCopy(file string) (taken, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return taken{}, err
	}
	var was taken
	if err := json.Unmarshal(data, &was); err != nil {
		return taken{}, err
	}
	if was.Dir == "" {
		return taken{}, errors.New("it names no folder")
	}
	return was, nil
}

// writeCopy puts a copy in the place of the one before it, whole or not at all.
func writeCopy(file string, now taken) error {
	data, err := json.Marshal(now)
	if err != nil {
		return err
	}
	// The copies have text of the user's notes, so their folder is the user's alone. The one above
	// it has nothing of the kind.
	if err := os.MkdirAll(filepath.Dir(filepath.Dir(file)), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Dir(file), 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	tmp := filepath.Join(filepath.Dir(file), fmt.Sprintf(".put-%d", os.Getpid()))
	if err = replaceFile(tmp, data, 0o600, true); err == nil {
		err = os.Rename(tmp, file)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// notesIn returns the text of each Markdown file in a folder, by name and without frontmatter, or
// of those with the names in only. Among all of them a link that leads nowhere has no text. One
// that is asked for by name is an error: a checkpoint cannot be written through it.
func notesIn(dir string, only ...string) (map[string]string, error) {
	names, err := readDir(dir)
	if err != nil {
		return nil, err
	}
	notes := map[string]string{}
	for _, e := range names {
		path := filepath.Join(dir, e.Name())
		if filepath.Ext(path) != ".md" || isFolder(path) || len(only) > 0 && !slices.Contains(only, e.Name()) {
			continue
		}
		if err := away(path); err != nil {
			if len(only) > 0 {
				return nil, err
			}
			continue
		}
		text, err := ReadNote(path)
		if err != nil {
			return nil, err
		}
		_, body, had := splitFrontmatter(string(text))
		if !had {
			body = strings.TrimPrefix(string(text), byteOrderMark)
		}
		notes[e.Name()] = body
	}
	return notes, nil
}

// entriesOf returns the entries of a checkpoint: every list item of its decisions file, and the
// standing instructions of its README.md.
func entriesOf(notes map[string]string) []Entry {
	var entries []Entry
	for _, name := range []string{decisionsName, readmeName} {
		for _, b := range blocksOf(notes[name]) {
			if listItem.MatchString(b.text) && (name == decisionsName || isStanding(b.section)) {
				entries = append(entries, Entry{File: name, Section: b.section, Text: b.text})
			}
		}
	}
	return entries
}

// isStanding reports whether a heading is that of the standing instructions. Sessions write it in
// either letter case, and with words after it, such as "Standing Instructions (my words)".
func isStanding(section string) bool {
	return len(section) >= len(standingSection) && strings.EqualFold(section[:len(standingSection)], standingSection)
}

// gone returns the entries that the notes hold no more.
func gone(entries []Entry, notes map[string]string) []Entry {
	var blocks []string
	whole := map[string]bool{} // the blocks, by their text
	for _, name := range slices.Sorted(maps.Keys(notes)) {
		for _, b := range blocksOf(notes[name]) {
			blocks = append(blocks, b.text)
			whole[b.text] = true
		}
	}
	var there []map[string]bool // the words of each block, once an entry needs them
	var missing []Entry
	for _, e := range entries {
		// A block with the text of the entry has all its words, which most entries find: a
		// rewrite leaves them as they were. Counting words takes an entry times a block.
		if whole[e.Text] {
			continue
		}
		if there == nil {
			for _, text := range blocks {
				there = append(there, wordsOf(text))
			}
		}
		if !heldIn(wordsOf(e.Text), there) {
			missing = append(missing, e)
		}
	}
	return missing
}

// heldIn reports whether one block has enough of the words of an entry, or two blocks together.
func heldIn(entry map[string]bool, blocks []map[string]bool) bool {
	most, best := 0, -1
	for i, b := range blocks {
		if n := shared(entry, b, nil); n > most {
			most, best = n, i
		}
	}
	if most*100 >= inOneBlock*len(entry) {
		return true
	}
	if best < 0 {
		return false
	}
	rest := 0
	for _, b := range blocks {
		rest = max(rest, shared(entry, b, blocks[best]))
	}
	return (most+rest)*100 >= inTwoBlocks*len(entry)
}

// shared counts the words of an entry that block has and but has not.
func shared(entry, block, but map[string]bool) (n int) {
	for word := range entry {
		if block[word] && !but[word] {
			n++
		}
	}
	return n
}

// block is a list item with the lines that are indented under it, a paragraph, or a row of a
// table, with the "## " heading that it stands under.
type block struct{ section, text string }

var listItem = regexp.MustCompile(`^(?:[-*+] |\d+[.)] )`)

func blocksOf(text string) []block {
	var blocks []block
	var section string
	var lines []string
	fenced := false
	end := func() {
		if len(lines) > 0 {
			blocks = append(blocks, block{section, strings.Join(lines, "\n")})
			lines = nil
		}
	}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		switch {
		case strings.HasPrefix(strings.TrimSpace(line), "```"):
			fenced = !fenced
			lines = append(lines, line)
		case fenced:
			lines = append(lines, line)
		case strings.HasPrefix(line, "#"):
			end()
			if heading, ok := strings.CutPrefix(line, "## "); ok {
				section = strings.TrimSpace(heading)
			}
		case strings.TrimSpace(line) == "":
			end()
		case listItem.MatchString(line) || strings.HasPrefix(line, "|"):
			end()
			lines = append(lines, line)
		default:
			lines = append(lines, line) // more of a paragraph, or what is indented under an item
		}
	}
	end()
	return blocks
}

var (
	word = regexp.MustCompile(`[\p{L}\p{N}][\p{L}\p{N}_.\-]*[\p{L}\p{N}]|[\p{L}\p{N}]`)

	// smallWords are in most sentences, so they say nothing of whether one is still there.
	smallWords = strings.Fields("the and not are for was its that with this from into has have had one you they them then than when " +
		"what which who will would can could should also but nor yet all any each every per via out off")
)

// wordsOf returns the words of a text that an entry is known by: those of three letters or more
// and the numbers, in small letters, without the small words.
func wordsOf(text string) map[string]bool {
	text = strings.ToLower(text)
	var plain strings.Builder
	for i := range len(text) {
		// 5,000 is 5000.
		if text[i] == ',' && i > 0 && i+1 < len(text) && isDigit(text[i-1]) && isDigit(text[i+1]) {
			continue
		}
		plain.WriteByte(text[i])
	}
	words := map[string]bool{}
	for _, w := range word.FindAllString(plain.String(), -1) {
		if (utf8.RuneCountInString(w) >= 3 || strings.Trim(w, "0123456789") == "") && !slices.Contains(smallWords, w) {
			words[w] = true
		}
	}
	return words
}

func isDigit(b byte) bool { return '0' <= b && b <= '9' }
