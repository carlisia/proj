// Package project reads and writes project folders: numbered directories whose README.md
// frontmatter holds the project's status and the Claude Code session that works on it.
package project

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/carlisia/rex-proj/internal/lock"
)

const (
	// maxRank is above every rank that a project gets from its number or from moves.
	maxRank = 1e15

	readmeName  = "README.md"
	inactiveDir = "x_inActive"

	keyStatus     = "status"
	keyRank       = "rank"
	keySession    = "claude_session"
	keyCwd        = "claude_cwd"
	keyPrevious   = "claude_previous"
	keyCheckpoint = "checkpoint"
	keyFinished   = "finished"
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
	Cwd     string // directory the session was started in, as Where gives it, empty when unknown

	// Previous is the session that the current one replaced. It is the one to resume when the
	// current one turns out to have no transcript.
	Previous string

	// Checkpoint is the README a new session starts from. It is empty when there is none.
	Checkpoint string

	// Finished is when the project became done. It is zero for a project that is not done,
	// and for one that was done before its README.md said when.
	Finished time.Time

	// Changed is when the project's README.md was last written. It is zero without one.
	Changed time.Time
}

// Root returns the folder that holds the projects, below the vault that VAULT_MAIN names.
func Root() (string, error) {
	vault := os.Getenv("VAULT_MAIN")
	if vault == "" {
		return "", errors.New(`VAULT_MAIN is not set; it must name the directory that holds all your projects, as in: export VAULT_MAIN="$HOME/path/to/vault"`)
	}
	root, err := filepath.Abs(filepath.Join(vault, "01 Projects"))
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(root); errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Stat(vault); err != nil {
			return "", fmt.Errorf("the vault that VAULT_MAIN names is not there: %s", vault)
		}
		return "", fmt.Errorf("there are no projects in %s yet; proj new TITLE makes the first one", vault)
	} else if err != nil {
		return "", err
	} else if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", root)
	}
	return root, nil
}

// Titled returns the name of a project with this title, whatever its case, or "" if none has
// it. The project named but does not count.
func Titled(root, title, but string) (string, error) {
	dirs, err := folders(root)
	if err != nil {
		return "", err
	}
	for _, dir := range dirs {
		name := filepath.Base(dir)
		if _, its, _ := strings.Cut(name, " "); name != but && strings.EqualFold(strings.TrimSpace(its), strings.TrimSpace(title)) {
			return name, nil
		}
	}
	return "", nil
}

// NewRoot is Root for making a project: it first makes the projects folder in a vault that has
// none.
func NewRoot() (string, error) {
	vault := os.Getenv("VAULT_MAIN")
	if info, err := os.Stat(vault); err == nil && info.IsDir() {
		root := filepath.Join(vault, "01 Projects")
		if err := os.Mkdir(root, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", err
		} else if _, gone := os.Stat(root); err != nil && errors.Is(gone, fs.ErrNotExist) {
			return "", fmt.Errorf("%s is a link to a folder that is not there", root)
		}
	}
	return Root()
}

// Create makes the next numbered folder in root and returns its path. A lock on root covers
// both picking the number and making the folder, so concurrent calls get different numbers.
func Create(root, title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || strings.Contains(title, "/") || strings.ContainsFunc(title, unicode.IsControl) {
		return "", errors.New("the title must be one non-empty line without '/' or control characters")
	}
	held, err := lock.On(root)
	if err != nil {
		return "", err
	}
	defer held.Close()

	highest, err := highestNumber(root)
	if err != nil {
		return "", err
	}
	if highest == math.MaxInt {
		return "", fmt.Errorf("no number is left after P-%d; give that folder a lower one", highest)
	}
	dir := filepath.Join(root, fmt.Sprintf("P-%03d %s", highest+1, title))
	return dir, os.Mkdir(dir, 0o755)
}

// highestNumber returns the highest number of a folder in root or its inactive folder. A link
// counts wherever it leads, since a project on a disk that is away keeps its number.
//
// The two folders are read one after the other, so a project that leaves the inactive one in
// between is in neither reading. Its arrival changes root, and both are then read again. A
// number that any reading saw counts, so that a root which keeps changing ends the tries with
// the highest of them all.
func highestNumber(root string) (int, error) {
	highest := 0
	for range maxTries {
		before := changed(root)
		for _, parent := range []string{root, filepath.Join(root, inactiveDir)} {
			entries, err := os.ReadDir(parent)
			if errors.Is(err, fs.ErrNotExist) && parent != root {
				continue
			}
			if err != nil {
				return 0, err
			}
			for _, e := range entries {
				if e.IsDir() || e.Type()&fs.ModeSymlink != 0 {
					highest = max(highest, number(e.Name()))
				}
			}
			afterReading(parent)
		}
		if changed(root).Equal(before) {
			break
		}
	}
	return highest, nil
}

// afterReading runs when highestNumber has read a folder, for a test to move a project then.
var afterReading = func(dir string) {}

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
// A project whose README.md cannot be read is found all the same, as its folder alone, with
// nothing of what the README.md holds: Load gives the error to whoever goes on to read it.
func Find(root string, terms []string) ([]Project, error) {
	dirs, err := folders(root)
	if err != nil {
		return nil, err
	}
	var found []Project
	for _, dir := range dirs {
		name := filepath.Base(dir)
		if !matches(name, terms) {
			continue
		}
		p, err := Load(dir)
		if err != nil {
			p = Project{Name: name, Dir: dir, Rank: float64(number(name))}
		}
		found = append(found, p)
	}
	return found, nil
}

// Numbered reports whether this is a numbered project, and not some other folder.
func (p Project) Numbered() bool { return p.Dir != "" && number(p.Name) > 0 }

// Renamed returns the project that a folder has become, when it is gone and just one other in
// its place has the same number.
func (p Project) Renamed() (Project, bool) {
	if _, err := os.Stat(p.Dir); !p.Numbered() || !errors.Is(err, fs.ErrNotExist) {
		return p, false
	}
	found, err := Find(filepath.Dir(p.Dir), []string{strconv.Itoa(number(p.Name))})
	if err != nil || len(found) != 1 {
		return p, false
	}
	return found[0], true
}

// Where returns where a directory of one of the project's sessions is now. That is the same
// one, unless it is gone and was in the folder that the project had before it was moved or
// renamed: a folder with the project's number or its title. Then it is the directory in the
// folder that the project has now, if that one is there.
func (p Project) Where(dir string) string {
	if dir == "" || p.Dir == "" {
		return dir
	}
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		return dir
	}
	for home := dir; home != filepath.Dir(home); home = filepath.Dir(home) {
		name := filepath.Base(home)
		if n := number(name); n == 0 || n != number(p.Name) && !strings.EqualFold(title(name), title(p.Name)) {
			continue
		}
		within, err := filepath.Rel(home, dir)
		if now := filepath.Join(p.Dir, within); err == nil && isFolder(now) {
			return now
		}
	}
	return dir
}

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

	p.Changed = changed(readme)
	lines, body, _ := splitFrontmatter(string(data))
	p.Status = getField(lines, keyStatus)
	if strings.EqualFold(p.Status, Done) {
		p.Finished = moment(getField(lines, keyFinished))
	}
	// A rank that is no number, or so large that adding one to it changes nothing, would go
	// into the note of every card that is moved next to this one.
	if rank, err := strconv.ParseFloat(getField(lines, keyRank), 64); err == nil && math.Abs(rank) < maxRank {
		p.Rank = rank
	}
	p.Session = recorded(lines, body)
	p.Cwd = p.Where(getField(lines, keyCwd))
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
// status becomes active. The session that it replaces stays known as the previous one, if it
// is resumable. Record returns the path of the file it wrote.
func Record(root, dir, session, cwd string, resumable func(session string) bool) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(dir); err != nil {
		return "", err
	} else if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}

	home, checkpoint := owner(root, dir)
	if checkpoint != "." {
		// A new session could not start from a checkpoint without this file.
		if _, err := os.Stat(filepath.Join(dir, readmeName)); err != nil {
			return "", fmt.Errorf("a checkpoint needs a README.md, so write that first: %w", err)
		}
	}
	readme := filepath.Join(home, readmeName)
	return readme, writeFields(readme, func(lines []string, body string) []field {
		return append(noted(lines, body, session, cwd, resumable), field{keyCheckpoint, checkpoint})
	})
}

// noted returns what a README.md gets for a session that is recorded in it, all but the
// checkpoint: a status when it has none, the session that this one replaces as the previous
// one when that is resumable, and the session with the directory it was started in.
func noted(lines []string, body, session, cwd string, resumable func(session string) bool) []field {
	var fields []field
	if getField(lines, keyStatus) == "" {
		fields = append(fields, field{keyStatus, Active})
	}
	if old := recorded(lines, body); old != "" && old != session && resumable(old) {
		fields = append(fields, field{keyPrevious, old})
	}
	return append(fields, field{keySession, session}, field{keyCwd, cwd})
}

// SetCheckpoint makes the README.md in dir the checkpoint of the numbered project that it lies
// in, and returns that project.
func SetCheckpoint(root, dir string) (Project, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Project{}, err
	}
	home, checkpoint := owner(root, dir)
	if number(filepath.Base(home)) == 0 {
		return Project{}, fmt.Errorf("%s is not in a numbered project", dir)
	}
	if _, err := os.Stat(filepath.Join(dir, readmeName)); err != nil {
		return Project{}, fmt.Errorf("a checkpoint needs a README.md, so write that first: %w", err)
	}
	if err := writeFields(filepath.Join(home, readmeName), only(field{keyCheckpoint, checkpoint})); err != nil {
		return Project{}, err
	}
	return Load(home)
}

// SetSession notes a session as Record does, and leaves a checkpoint that is set as it is. It
// returns the path of the file it wrote.
func (p *Project) SetSession(session, cwd string, resumable func(session string) bool) (string, error) {
	readme := filepath.Join(p.Dir, readmeName)
	return readme, writeFields(readme, func(lines []string, body string) []field {
		fields := noted(lines, body, session, cwd, resumable)
		if getField(lines, keyCheckpoint) == "" {
			fields = append(fields, field{keyCheckpoint, "."})
		}
		return fields
	})
}

// ClearSession leaves a project without a session.
func (p *Project) ClearSession() error {
	return writeFields(filepath.Join(p.Dir, readmeName), only(field{keySession, ""}, field{keyCwd, ""}, field{keyPrevious, ""}))
}

// recorded returns the session a README.md names, or "".
func recorded(lines []string, body string) string {
	return cmp.Or(getField(lines, keySession), lastListedSession(body))
}

// SetRank writes a project's rank to its README.md, creating the file when the project has
// none.
func (p *Project) SetRank(rank float64) error {
	value := strconv.FormatFloat(rank, 'f', -1, 64)
	// The board writes this between two keys, so a lock that is held is not waited out.
	readme := filepath.Join(p.Dir, readmeName)
	if err := writeFieldsUnder(lock.OnBriefly, readme, only(field{keyRank, value})); err != nil {
		return err
	}
	p.Rank, p.Changed = rank, changed(readme)
	return nil
}

// SetStatus writes a project's status to its README.md, creating the file when the project
// has none. An empty status leaves the property blank.
//
// A project that becomes done gets the time of that as its finished property, and one that
// leaves done has that property blanked. The property of any other project stays as it is,
// so a project that never was done has none.
func (p *Project) SetStatus(status string) error {
	var finished time.Time
	readme := filepath.Join(p.Dir, readmeName)
	// The board writes this between two keys, so a lock that is held is not waited out.
	err := writeFieldsUnder(lock.OnBriefly, readme, func(lines []string, _ string) []field {
		fields := []field{{keyStatus, status}}
		noted := getField(lines, keyFinished)
		switch finished = moment(noted); {
		case !strings.EqualFold(status, Done):
			if finished = (time.Time{}); noted != "" {
				fields = append(fields, field{keyFinished, ""})
			}
		case finished.IsZero() || !strings.EqualFold(getField(lines, keyStatus), Done):
			finished = time.Now().Truncate(time.Second)
			fields = append(fields, field{keyFinished, finished.Format(time.RFC3339)})
		}
		return fields
	})
	if err != nil {
		return err
	}
	p.Status, p.Finished, p.Changed = status, finished, changed(readme)
	return nil
}

// moments are the ways a time can be written in a README.md: as SetStatus writes it, and as
// a hand would, down to a day alone.
var moments = []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04", time.DateOnly}

// moment reads a time of a README.md. One that names no zone is taken as local time. It is
// the zero time for a text that is none.
func moment(text string) time.Time {
	for _, layout := range moments {
		if at, err := time.ParseInLocation(layout, text, time.Local); err == nil {
			return at
		}
	}
	return time.Time{}
}

// changed returns when a file was last written, or the zero time when it cannot be told.
func changed(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// owner returns the numbered project folder below root that contains dir, or dir itself
// when there is none, and where dir lies in it, "." for the folder itself. The project has
// its name as the disk spells it, also when dir is typed in another letter case.
func owner(root, dir string) (home, within string) {
	for d := dir; ; d = filepath.Dir(d) {
		parent := filepath.Dir(d)
		if Same(parent, root) || Same(parent, filepath.Join(root, inactiveDir)) {
			if name := spelled(parent, d); number(name) > 0 {
				if within, err := filepath.Rel(d, dir); err == nil {
					return filepath.Join(parent, name), within
				}
			}
		}
		if parent == d {
			return dir, "."
		}
	}
}

// spelled returns the name that parent lists for the folder at path, which can differ in its
// letter case from the last name of path. That name is returned when parent cannot tell.
func spelled(parent, path string) string {
	typed := filepath.Base(path)
	entries, err := os.ReadDir(parent)
	target, gone := os.Stat(path)
	if err != nil || gone != nil {
		return typed
	}
	found := typed
	for _, e := range entries {
		if e.Name() == typed {
			return typed
		}
		if info, err := os.Stat(filepath.Join(parent, e.Name())); err == nil && os.SameFile(info, target) {
			found = e.Name()
		}
	}
	return found
}

// Containing returns the numbered project that a folder lies in, or p itself when there is
// none.
func Containing(p Project) (Project, error) {
	root, err := Root()
	if err != nil {
		return p, nil // a path needs no vault
	}
	if home, _ := owner(root, p.Dir); home != p.Dir {
		return Load(home)
	}
	return p, nil
}

// Same reports whether two paths lead to one directory, whatever links or letter case they
// go through.
func Same(a, b string) bool {
	if a == b {
		return true
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// isDir reports whether an entry is a directory or a link to one.
func isDir(parent string, e fs.DirEntry) bool {
	if e.Type()&fs.ModeSymlink == 0 {
		return e.IsDir()
	}
	return isFolder(filepath.Join(parent, e.Name()))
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

// title returns what follows the number in a project folder's name.
func title(name string) string {
	return strings.TrimLeft(strings.TrimPrefix(name, numberPattern.FindString(name)), " -")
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
