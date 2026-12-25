// Package project reads and writes project folders: numbered directories whose README.md
// frontmatter holds the project's status and the Claude Code session that works on it.
package project

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/carlisia/proj/internal/lock"
)

const (
	readmeName  = "README.md"
	inactiveDir = "x_inActive"

	keyStatus     = "status"
	keyRank       = "rank"
	keySession    = "claude_session"
	keyCwd        = "claude_cwd"
	keyPrevious   = "claude_previous"
	keyCheckpoint = "checkpoint"
)

// The statuses a project moves through.
const (
	Backlog = "backlog"
	Active  = "active"
	Waiting = "waiting"
	Done    = "done"
)

var (
	numberPattern = regexp.MustCompile(`^P-(\d+)`)

	// datedSession matches an entry of a README's Sessions list that opens with a date.
	// Entries for sessions that only supplied material carry no leading date.
	datedSession = regexp.MustCompile(
		`(?m)^- \d{4}-\d{2}-\d{2}\b.*?\b([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})\b`)
)

// Project is one project folder.
type Project struct {
	Name string // folder name, such as "P-026 Gaps skill"
	Dir  string // absolute path

	Status string // empty when the project has none

	// Rank orders projects, highest first. It is the project's number unless the README.md
	// sets one, so newer projects come first by default.
	Rank float64

	Session string // Claude Code session ID, empty when unknown
	Cwd     string // directory the session was started in, empty when unknown

	// Previous is the session before the one that "proj open --fresh" started. It is the one
	// to resume when that start came to nothing.
	Previous string

	// Checkpoint is the README a new session starts from. It is empty when there is none.
	Checkpoint string
}

// Root returns the folder that holds the projects, below the vault that VAULT_MAIN names.
func Root() (string, error) {
	vault := os.Getenv("VAULT_MAIN")
	if vault == "" {
		return "", errors.New("VAULT_MAIN is not set; it must name the Obsidian vault")
	}
	root, err := filepath.Abs(filepath.Join(vault, "01 Projects"))
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(root); err != nil {
		return "", err
	} else if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", root)
	}
	return root, nil
}

// Create makes the next numbered folder in root and returns its path. A lock on root covers
// both picking the number and making the folder, so concurrent calls get different numbers.
func Create(root, title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || strings.ContainsAny(title, "/\n") {
		return "", errors.New("the title must be one non-empty line without '/'")
	}
	held, err := lock.On(root)
	if err != nil {
		return "", err
	}
	defer held.Close()

	dirs, err := folders(root)
	if err != nil {
		return "", err
	}
	highest := 0
	for _, dir := range dirs {
		highest = max(highest, number(filepath.Base(dir)))
	}
	dir := filepath.Join(root, fmt.Sprintf("P-%03d %s", highest+1, title))
	return dir, os.Mkdir(dir, 0o755)
}

// Current returns the projects in root, leaving out the inactive folder. The error names
// projects that cannot be read, and the others are returned all the same.
func Current(root string) ([]Project, error) {
	dirs, err := folders(root)
	if err != nil {
		return nil, err
	}
	var found []Project
	var unreadable []error
	for _, dir := range dirs {
		if filepath.Dir(dir) != root {
			continue
		}
		if p, err := Load(dir); err != nil {
			unreadable = append(unreadable, err)
		} else {
			found = append(found, p)
		}
	}
	return found, errors.Join(unreadable...)
}

// Find returns the projects that match every term. A term such as "26" or "P-026" matches
// the project number, and any other term matches part of the folder name, ignoring case.
func Find(root string, terms []string) ([]Project, error) {
	dirs, err := folders(root)
	if err != nil {
		return nil, err
	}
	var found []Project
	for _, dir := range dirs {
		if !matches(filepath.Base(dir), terms) {
			continue
		}
		p, err := Load(dir)
		if err != nil {
			return nil, err
		}
		found = append(found, p)
	}
	return found, nil
}

// Numbered reports whether this is a numbered project, and not some other folder.
func (p Project) Numbered() bool { return p.Dir != "" && number(p.Name) > 0 }

// Matches reports whether a project matches every term, as in Find.
func (p Project) Matches(terms []string) bool { return matches(p.Name, terms) }

// Inactive reports whether a project is in the folder for inactive ones.
func (p Project) Inactive() bool { return filepath.Base(filepath.Dir(p.Dir)) == inactiveDir }

// Load reads the project in dir. A folder without a README.md is a valid project.
func Load(dir string) (Project, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Project{}, err
	}
	p := Project{Name: filepath.Base(dir), Dir: dir}
	p.Rank = float64(number(p.Name))
	readme := filepath.Join(dir, readmeName)
	data, err := os.ReadFile(readme)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return Project{}, err
	}

	lines, body, _ := splitFrontmatter(string(data))
	p.Status = getField(lines, keyStatus)
	if rank, err := strconv.ParseFloat(getField(lines, keyRank), 64); err == nil {
		p.Rank = rank
	}
	p.Session = recorded(lines, body)
	p.Cwd = getField(lines, keyCwd)
	p.Previous = getField(lines, keyPrevious)
	if sub := getField(lines, keyCheckpoint); sub != "" && sub != "." {
		p.Checkpoint = filepath.Join(dir, sub, readmeName)
	} else if strings.TrimSpace(body) != "" {
		p.Checkpoint = readme
	}
	return p, nil
}

// Record notes in a project's README.md which session wrote the checkpoint in dir, and the
// directory that session was started in. When dir lies inside a numbered project below
// root, that project's own README.md gets the entry and points at dir. A project without a
// status becomes active. Record returns the path of the file it wrote.
func Record(root, dir, session, cwd string) (string, error) {
	return record(root, dir, session, cwd, func(string) bool { return false })
}

// RecordFresh is Record for a session that is about to start. The session it replaces stays
// known as the previous one, if it is resumable.
func RecordFresh(root, dir, session, cwd string, resumable func(session string) bool) (string, error) {
	return record(root, dir, session, cwd, resumable)
}

func record(root, dir, session, cwd string, keep func(session string) bool) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(dir); err != nil {
		return "", err
	} else if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}

	home := owner(root, dir)
	checkpoint, err := filepath.Rel(home, dir)
	if err != nil {
		return "", err
	}
	if home != dir {
		// A new session could not start from a checkpoint without this file.
		if _, err := os.Stat(filepath.Join(dir, readmeName)); err != nil {
			return "", fmt.Errorf("not a checkpoint: %w", err)
		}
	}
	readme := filepath.Join(home, readmeName)
	return readme, writeFields(readme, func(lines []string, body string) []field {
		var fields []field
		if getField(lines, keyStatus) == "" {
			fields = append(fields, field{keyStatus, Active})
		}
		if old := recorded(lines, body); old != "" && old != session && keep(old) {
			fields = append(fields, field{keyPrevious, old})
		}
		return append(fields, field{keySession, session}, field{keyCwd, cwd}, field{keyCheckpoint, checkpoint})
	})
}

// SetSession notes a session as Record does, and leaves a checkpoint that is set as it is. It
// returns the path of the file it wrote.
func (p *Project) SetSession(session, cwd string) (string, error) {
	readme := filepath.Join(p.Dir, readmeName)
	return readme, writeFields(readme, func(lines []string, _ string) []field {
		fields := []field{{keySession, session}, {keyCwd, cwd}}
		if getField(lines, keyStatus) == "" {
			fields = append([]field{{keyStatus, Active}}, fields...)
		}
		if getField(lines, keyCheckpoint) == "" {
			fields = append(fields, field{keyCheckpoint, "."})
		}
		return fields
	})
}

// recorded returns the session a README.md names, or "".
func recorded(lines []string, body string) string {
	return cmp.Or(getField(lines, keySession), lastListedSession(body))
}

// SetRank writes a project's rank to its README.md, creating the file when the project has
// none.
func (p *Project) SetRank(rank float64) error {
	value := strconv.FormatFloat(rank, 'f', -1, 64)
	if err := writeFields(filepath.Join(p.Dir, readmeName), only(field{keyRank, value})); err != nil {
		return err
	}
	p.Rank = rank
	return nil
}

// SetStatus writes a project's status to its README.md, creating the file when the project
// has none. An empty status leaves the property blank.
func (p *Project) SetStatus(status string) error {
	if err := writeFields(filepath.Join(p.Dir, readmeName), only(field{keyStatus, status})); err != nil {
		return err
	}
	p.Status = status
	return nil
}

// owner returns the numbered project folder below root that contains dir, or dir itself
// when there is none.
func owner(root, dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		parent := filepath.Dir(d)
		if number(filepath.Base(d)) > 0 && (same(parent, root) || same(parent, filepath.Join(root, inactiveDir))) {
			return d
		}
		if parent == d {
			return dir
		}
	}
}

// Containing returns the numbered project that a folder lies in, or p itself when there is
// none.
func Containing(p Project) (Project, error) {
	root, err := Root()
	if err != nil {
		return p, nil // a path needs no vault
	}
	if home := owner(root, p.Dir); home != p.Dir {
		return Load(home)
	}
	return p, nil
}

// same reports whether two paths lead to one directory, whatever links or letter case they
// go through.
func same(a, b string) bool {
	if a == b {
		return true
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// isDir reports whether an entry is a directory or a link to one.
func isDir(parent string, e fs.DirEntry) bool {
	if e.Type()&fs.ModeSymlink == 0 {
		return e.IsDir()
	}
	info, err := os.Stat(filepath.Join(parent, e.Name()))
	return err == nil && info.IsDir()
}

// folders lists the numbered project folders in root and its inactive folder.
func folders(root string) ([]string, error) {
	var dirs []string
	for _, parent := range []string{root, filepath.Join(root, inactiveDir)} {
		entries, err := os.ReadDir(parent)
		if errors.Is(err, fs.ErrNotExist) && parent != root {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if isDir(parent, e) && numberPattern.MatchString(e.Name()) {
				dirs = append(dirs, filepath.Join(parent, e.Name()))
			}
		}
	}
	return dirs, nil
}

// number returns the number in a project folder's name, or 0 when it has none.
func number(name string) int {
	m := numberPattern.FindStringSubmatch(name)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0 // too many digits
	}
	return n
}

func matches(name string, terms []string) bool {
	for _, term := range terms {
		digits := strings.TrimPrefix(strings.ToUpper(term), "P-")
		if n, err := strconv.Atoi(digits); err == nil {
			if number(name) != n {
				return false
			}
		} else if !strings.Contains(strings.ToLower(name), strings.ToLower(term)) {
			return false
		}
	}
	return true
}

// lastListedSession returns the session ID in the last dated entry of a README's Sessions
// section, or "".
func lastListedSession(body string) string {
	_, section, ok := strings.Cut(body, "\n## Sessions")
	if !ok {
		return ""
	}
	section, _, _ = strings.Cut(section, "\n## ")
	all := datedSession.FindAllStringSubmatch(section, -1)
	if len(all) == 0 {
		return ""
	}
	return all[len(all)-1][1]
}
