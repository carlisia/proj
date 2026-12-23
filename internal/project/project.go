// Package project reads and writes project folders: numbered directories whose README.md
// frontmatter holds the project's status and the Claude Code session that works on it.
package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

const (
	readmeName  = "README.md"
	inactiveDir = "x_inActive"

	keyStatus     = "status"
	keyRank       = "rank"
	keySession    = "claude_session"
	keyCwd        = "claude_cwd"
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

	// Checkpoint is the README a new session starts from. It is empty when there is none.
	Checkpoint string
}

// Root returns the folder that holds the projects, below the vault that VAULT_MAIN names.
func Root() (string, error) {
	vault := os.Getenv("VAULT_MAIN")
	if vault == "" {
		return "", errors.New("VAULT_MAIN is not set; it must name the Obsidian vault")
	}
	root := filepath.Join(vault, "01 Projects")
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
	lock, err := os.Open(root)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return "", fmt.Errorf("lock %s: %w", root, err)
	}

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

// Current returns the projects in root, leaving out the inactive folder.
func Current(root string) ([]Project, error) {
	all, err := Find(root, nil)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(p Project) bool { return filepath.Dir(p.Dir) != root }), nil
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
	p.Session = getField(lines, keySession)
	p.Cwd = getField(lines, keyCwd)
	if p.Session == "" {
		p.Session = lastListedSession(body)
	}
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
	p, err := Load(home)
	if err != nil {
		return "", err
	}
	fields := []field{{keySession, session}, {keyCwd, cwd}, {keyCheckpoint, checkpoint}}
	if p.Status == "" {
		fields = append([]field{{keyStatus, Active}}, fields...)
	}
	readme := filepath.Join(home, readmeName)
	return readme, writeFields(readme, fields)
}

// SetRank writes a project's rank to its README.md, creating the file when the project has
// none.
func (p *Project) SetRank(rank float64) error {
	value := strconv.FormatFloat(rank, 'f', -1, 64)
	if err := writeFields(filepath.Join(p.Dir, readmeName), []field{{keyRank, value}}); err != nil {
		return err
	}
	p.Rank = rank
	return nil
}

// SetStatus writes a project's status to its README.md, creating the file when the project
// has none. An empty status leaves the property blank.
func (p *Project) SetStatus(status string) error {
	if err := writeFields(filepath.Join(p.Dir, readmeName), []field{{keyStatus, status}}); err != nil {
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
		if number(filepath.Base(d)) > 0 && (parent == root || parent == filepath.Join(root, inactiveDir)) {
			return d
		}
		if parent == d {
			return dir
		}
	}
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
			if e.IsDir() && numberPattern.MatchString(e.Name()) {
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
	n, _ := strconv.Atoi(m[1])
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
