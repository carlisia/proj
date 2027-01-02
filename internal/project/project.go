// Package project reads and writes project folders: numbered directories whose README.md
// frontmatter holds the project's status and the Claude Code session that works on it.
//
// They lie in the workspace, or in the categories there. A category is any folder right in the
// workspace that is not a project, not the archived folder and does not start with a dot or an
// underscore. Each category has numbers and an archived folder of its own, and so has the
// workspace for the projects in none.
// The functions that work in it are given its path as root.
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
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"

	"github.com/carlisia/rex-proj/internal/lock"
)

const (
	// maxRank is above every rank that a project gets from its number or from moves.
	maxRank = 1e15

	readmeName  = "README.md"
	archivedDir = "x_Archived"

	// oldArchivedDir is the folder of the archived projects as v0.2.0 documents it, see OldArchive.
	oldArchivedDir = "x_inActive"

	keyStatus     = "status"
	keyRank       = "rank"
	keySession    = "claude_session"
	keyCwd        = "claude_cwd"
	keyPrevious   = "claude_previous"
	keyCheckpoint = "checkpoint"
	keyFinished   = "finished"
)

// All stands for every category at once where one of them is named, such as in the file where
// the board keeps the category that it showed last. It is no category itself: Categories does
// not return it, and no folder can have this name.
const All = "/"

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

	Category string // the name of its category, empty for a project in none

	// folder is what the disk said about Dir, which stays the same when the folder is moved or
	// renamed. It is nil when that was not read.
	folder fs.FileInfo

	Status string // empty when the project has none

	// Rank orders projects, highest first. It is the project's number unless the README.md
	// sets one, so newer projects come first by default.
	Rank float64

	Session string // Claude Code session ID, empty when unknown
	Cwd     string // directory the session was started in, as Where gives it, empty when unknown

	// Previous is the session that the current one replaced. It is the one to resume when the
	// current one turns out to have no transcript.
	Previous string

	// Checkpoint is the README a fresh session reads first. It is empty when there is none.
	Checkpoint string

	// Finished is when the project became done. It is zero for a project that is not done,
	// and for one that was done before its README.md said when.
	Finished time.Time

	// Changed is when the project's README.md was last written. It is zero without one.
	Changed time.Time

	// Away is why nothing that the README.md holds is known: an InCloud for one on a cloud drive
	// and not here, a Conflict for one with a git conflict. Else nil.
	Away error
}

// Root returns the workspace, the folder that REXPROJ names, as an absolute path.
func Root() (string, error) {
	workspace := os.Getenv("REXPROJ")
	if workspace == "" {
		return "", errors.New(`REXPROJ is not set; it must name the folder that holds all your projects, as in: export REXPROJ="$HOME/path/to/workspace"`)
	}
	root, err := filepath.Abs(workspace)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(root); errors.Is(err, fs.ErrNotExist) {
		return "", absent(workspace)
	} else if err != nil {
		return "", err
	} else if !info.IsDir() {
		return "", fmt.Errorf("REXPROJ names %s, which is not a folder", workspace)
	}
	return root, nil
}

// absent says what to do about a workspace that is not there.
func absent(workspace string) error {
	if rest, home := strings.CutPrefix(workspace, "~/"); home {
		return fmt.Errorf(`REXPROJ is %q, and a shell keeps a ~ inside quotes as it is; write it as "$HOME/%s"`, workspace, rest)
	}
	if target, err := os.Readlink(filepath.Clean(workspace)); err == nil {
		return fmt.Errorf("REXPROJ names %s, a link to a folder that is not there: %s", workspace, target)
	}
	// A disk of a Mac is a folder in /Volumes for as long as it is connected.
	if rest, on := strings.CutPrefix(filepath.Clean(workspace), "/Volumes/"); on {
		disk, _, _ := strings.Cut(rest, "/")
		if _, err := os.Stat("/Volumes/" + disk); errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("the folder that REXPROJ names is on a disk that is not connected: %s; connect the disk, or name another folder", workspace)
		}
	}
	return fmt.Errorf("the folder that REXPROJ names is not there: %s; make it, or name another", workspace)
}

// Titled returns the full name of a project with this title, whatever its case, or "" if none
// has it. The folder but does not count, and one of the same category as that goes first.
func Titled(root, wanted, but string) (string, error) {
	all, err := folders(root)
	twin := ""
	for _, f := range all {
		if Same(f.dir, but) || !titled(f.dir, wanted) {
			continue
		}
		name := Project{Name: f.name(), Category: f.category}.FullName()
		if filepath.Join(root, f.category) == (Project{Dir: but}).sequence() {
			return name, nil
		}
		twin = cmp.Or(twin, name)
	}
	if twin != "" {
		return twin, nil
	}
	return "", err
}

// titled reports whether a project folder has this title, whatever its case. A disk that takes two
// spellings of an accent for one name, as that of a Mac does, makes them one title.
func titled(dir, wanted string) bool {
	// Of a folder, title leaves out a dash at the start, as in "P-029 --help".
	has, wanted := title(filepath.Base(dir)), strings.TrimLeft(strings.TrimSpace(wanted), " -")
	return strings.EqualFold(strings.TrimSpace(has), wanted) || Same(strings.TrimSuffix(dir, has)+wanted, dir)
}

// Categories returns the names of the categories in root, in the order of a dictionary. When
// root itself has projects too, "" comes before them, for those. The result is empty for a
// root without a category.
func Categories(root string) ([]string, error) {
	names, loose, err := categories(root)
	if loose && len(names) > 0 {
		names = slices.Insert(names, 0, "")
	}
	return names, err
}

// Tally is how many projects a category has.
type Tally struct {
	Category string // as in Project

	Projects int // without the archived ones
	Archived int
}

// Tallies counts the projects of each category in root, in the order of Categories. The ones in
// none are there too when all of them are archived, which Categories leaves out. The error names
// what cannot be read, whose count is too low, and the tallies are returned all the same.
func Tallies(root string) ([]Tally, error) {
	names, err := Categories(root)
	if err != nil {
		return nil, err
	}
	all, unreadable := folders(root)
	loose := slices.ContainsFunc(all, func(f folder) bool { return f.category == "" })
	if loose && len(names) > 0 && names[0] != "" {
		names = slices.Insert(names, 0, "")
	}
	var tallies []Tally
	for _, name := range names {
		tally := Tally{Category: name}
		for _, f := range all {
			switch {
			case f.category != name:
			case f.archived:
				tally.Archived++
			default:
				tally.Projects++
			}
		}
		tallies = append(tallies, tally)
	}
	return tallies, unreadable
}

// categories returns the names of the categories in root, and whether root has projects that
// are in none. A link that cannot be followed is a category too, since its disk can be away, unless
// it has the name of a file.
func categories(root string) (names []string, loose bool, err error) {
	entries, err := readDir(root)
	for _, e := range entries {
		switch {
		case !isCategory(e.Name()) && !numberPattern.MatchString(e.Name()), !isDir(root, e):
		case isCategory(e.Name()) && filepath.Ext(e.Name()) != "" && away(filepath.Join(root, e.Name())) != nil:
		case isCategory(e.Name()):
			names = append(names, e.Name())
		default:
			loose = true
		}
	}
	// A dictionary has a letter with an accent beside the plain one, in either letter case.
	order := collate.New(language.Und)
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Or(order.CompareString(a, b), cmp.Compare(a, b)) })
	return names, loose, err
}

// isCategory reports whether a folder with this name, right in the workspace, is a category.
func isCategory(name string) bool {
	return !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_") && !isArchive(name) && !numberPattern.MatchString(strings.ToUpper(name))
}

// isArchive reports whether this is the name of an archived folder, or the one that it had in v0.2.0,
// in whatever letter case.
func isArchive(name string) bool {
	return strings.EqualFold(name, archivedDir) || strings.EqualFold(name, oldArchivedDir)
}

// NewCategory makes a category in root, and returns its name. One that is there already does
// as well.
func NewCategory(root, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.Contains(name, "/") || strings.ContainsFunc(name, unicode.IsControl) || !isCategory(name) {
		return "", fmt.Errorf("%q cannot name a category: that takes one line without '/' that does not start with a dot, an underscore or as a project does", name)
	}
	dir := filepath.Join(root, name)
	if err := os.Mkdir(dir, 0o755); err != nil && !isFolder(dir) {
		return "", err
	}
	return name, nil
}

// CheckTitle returns the error with which Create refuses a title.
func CheckTitle(title string) error {
	if strings.TrimSpace(title) == "" || strings.Contains(title, "/") || strings.ContainsFunc(title, unicode.IsControl) {
		return errors.New("the title must be one non-empty line without '/' or control characters")
	}
	return nil
}

// Create makes the next numbered folder in root, or a category, and returns its path. A title that
// another project there has gets a number at its end: "nvim" becomes "nvim 2", or the first after it
// that is free. A lock covers picking both numbers and making the folder, so concurrent calls get
// different ones.
func Create(root, title string) (string, error) {
	dir, _, err := create(root, title, false)
	return dir, err
}

// Reuse is Create, unless a project there has the title. It then returns the folder of that one, and
// true: of several the one with the lowest number, and an archived one only when all of them are.
func Reuse(root, title string) (dir string, found bool, err error) {
	return create(root, title, true)
}

func create(root, title string, reuse bool) (dir string, found bool, err error) {
	title = strings.TrimSpace(title)
	if err := CheckTitle(title); err != nil {
		return "", false, err
	}
	if err := away(root); err != nil {
		return "", false, err
	}
	held, err := lock.On(root)
	if err != nil {
		return "", false, err
	}
	defer held.Close()

	highest, there, err := numbered(root)
	if err != nil {
		return "", false, err
	}
	free := title
	has := func(dir string) bool { return titled(dir, free) }
	if twins := slices.DeleteFunc(slices.Clone(there), func(dir string) bool { return !has(dir) }); reuse && len(twins) > 0 {
		return slices.MinFunc(twins, func(a, b string) int {
			if was := (Project{Dir: a}).Archived(); was != (Project{Dir: b}).Archived() {
				return map[bool]int{false: -1, true: 1}[was]
			}
			return cmp.Compare(number(filepath.Base(a)), number(filepath.Base(b)))
		}), true, nil
	}
	for n := 2; slices.ContainsFunc(there, has); n++ {
		free = fmt.Sprintf("%s %d", title, n)
	}
	name, err := nextName(highest, free)
	if err != nil {
		return "", false, err
	}
	dir = filepath.Join(root, name)
	return dir, false, os.Mkdir(dir, 0o755)
}

// nextName returns the name of a project folder with this title and the number after the highest.
func nextName(highest int, title string) (string, error) {
	if highest == math.MaxInt {
		return "", fmt.Errorf("no number is left after P-%d; give that folder a lower one", highest)
	}
	return strings.TrimSpace(fmt.Sprintf("P-%03d %s", highest+1, title)), nil
}

// MoveTo files the project under another category, and returns it as it is there: with the next
// free number of that category, and archived if it was. A project in no category yet is left
// for the user to move into one, which keeps its number.
func (p Project) MoveTo(category string) (Project, error) {
	if err := p.CanMoveTo(category); err != nil {
		return p, err
	}
	to := filepath.Join(p.root(), category)
	// The board moves a project between two keys, so a lock that is held is not waited out.
	held, err := lock.OnBriefly(to)
	if err != nil {
		return p, err
	}
	defer held.Close()
	highest, _, err := numbered(to)
	if err != nil {
		return p, err
	}
	name, err := nextName(highest, title(p.Name))
	if err != nil {
		return p, err
	}
	if p.Archived() {
		to = filepath.Join(to, archivedDir)
	}
	return p.moved(filepath.Join(to, name), category)
}

// CanMoveTo returns the error with which MoveTo refuses the project as it lies on the disk, for a
// caller that has something to say or to ask before a move. It changes nothing.
func (p Project) CanMoveTo(category string) error {
	to := filepath.Join(p.root(), category)
	if err := away(p.Dir); err != nil {
		return err
	}
	gone := away(to)
	switch {
	case !p.Numbered():
		return fmt.Errorf("%s is not a numbered project", p.FullName())
	case p.Category == "":
		return fmt.Errorf("%s is in no category yet; move its folder into one yourself, which keeps its number (in a notes app that updates links, the links to its notes keep working too)", p.FullName())
	case isCategory(category) && filepath.Dir(to) == p.root() && gone != nil:
		return gone
	case !isCategory(category) || filepath.Dir(to) != p.root() || !isFolder(to):
		return fmt.Errorf("there is no category %q", category)
	case Same(to, p.sequence()):
		return fmt.Errorf("%s is in %s already", p.FullName(), category)
	}
	target, err := os.Readlink(p.Dir)
	if err != nil || filepath.IsAbs(target) {
		return nil
	}
	if p.Archived() {
		// The move makes a missing archived folder, and only a ".." leads out of a new one.
		archived := filepath.Join(to, archivedDir)
		if up, out := strings.CutPrefix(strings.TrimPrefix(target, "./"), "../"); out && !isFolder(archived) {
			target = up
		} else {
			to = archived
		}
	}
	// Joined as text, so that the ".." of the target go up from where the new parent really is.
	if !Same(to+"/"+target, p.Dir) {
		return fmt.Errorf("%s is a link that would not lead to its folder from there; move it by hand", p.FullName())
	}
	return nil
}

// Archive moves the project into the archived folder of its category, and returns it as it is
// there, with the number that it has.
func (p Project) Archive() (Project, error) {
	if err := p.CanArchive(); err != nil {
		return p, err
	}
	return p.moved(filepath.Join(p.sequence(), archivedDir, p.Name), p.Category)
}

// CanArchive returns the error with which Archive refuses the project as it lies on the
// disk, as CanMoveTo does for MoveTo.
func (p Project) CanArchive() error {
	switch {
	case !p.Numbered():
		return fmt.Errorf("%s is not a numbered project", p.FullName())
	case p.Archived():
		return fmt.Errorf("%s is archived already", p.FullName())
	}
	if err := away(filepath.Join(p.sequence(), archivedDir)); err != nil {
		return err
	}
	return p.isNoLink()
}

// Unarchive moves an archived project back beside the other projects of its category, and returns
// it as it is there, with the number that it has.
func (p Project) Unarchive() (Project, error) {
	if err := p.CanUnarchive(); err != nil {
		return p, err
	}
	return p.moved(filepath.Join(p.sequence(), p.Name), p.Category)
}

// CanUnarchive returns the error with which Unarchive refuses the project as it lies on the disk,
// as CanMoveTo does for MoveTo.
func (p Project) CanUnarchive() error {
	switch {
	case !p.Numbered():
		return fmt.Errorf("%s is not a numbered project", p.FullName())
	case !p.Archived():
		return fmt.Errorf("%s is not archived", p.FullName())
	}
	if err := p.isNoLink(); err != nil {
		return err
	}
	parent := p.sequence()
	if _, err := os.Lstat(filepath.Join(parent, p.Name)); err == nil {
		return fmt.Errorf("another %s is in %s already; rename one of the two folders, or put them together, by hand", p.FullName(), parent)
	}
	return p.keepsNote(parent)
}

// keepsNote returns an error for a project whose README.md is a link that finds its note now, and
// that would find another or none with the project in this parent folder.
func (p Project) keepsNote(parent string) error {
	readme := filepath.Join(p.Dir, readmeName)
	target, err := os.Readlink(readme)
	// Joined as text, so that the ".." of the target go up from where the parent really is.
	up, out := strings.CutPrefix(filepath.Clean(target), "../")
	if err != nil || !out || Same(readme, parent+"/"+up) {
		return nil
	}
	if _, err := os.Stat(readme); err != nil {
		return nil // it finds none as it is
	}
	return fmt.Errorf("the README.md of %s is a link that would not lead to its note from there; give the link a full path first", p.FullName())
}

// isNoLink returns an error for a project that is a link: one with a relative path would lead
// elsewhere from a folder one level up or down.
func (p Project) isNoLink() error {
	if info, err := os.Lstat(p.Dir); err != nil {
		return err
	} else if info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%s is a link; move it by hand", p.FullName())
	}
	return nil
}

// moved gives the project's folder another path, which is in a category. It makes the parent of
// that path when it is missing.
func (p Project) moved(dir, category string) (Project, error) {
	// Whoever writes the README.md holds this lock, and is done with it first.
	held, err := lock.OnBriefly(p.Dir)
	if err != nil {
		return p, err
	}
	defer held.Close()
	if err := os.Mkdir(filepath.Dir(dir), 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return p, err
	}
	// This never goes over a folder that is there.
	if err := rename(p.Dir, dir); errors.Is(err, syscall.EXDEV) {
		return p, fmt.Errorf("%s is on another disk than %s; move its folder there by hand, as %q",
			p.FullName(), filepath.Base(filepath.Dir(dir)), filepath.Base(dir))
	} else if err != nil {
		return p, err
	}
	// The move is done, so a README.md that cannot be read is no failure of it.
	return folder{dir: dir, category: category}.found(), nil
}

// rename is os.Rename, for a test to have a folder on another disk.
var rename = os.Rename

// sequence returns the folder whose numbers the project's is one of: that of its category, or
// the workspace.
func (p Project) sequence() string {
	if p.Archived() {
		return filepath.Dir(filepath.Dir(p.Dir))
	}
	return filepath.Dir(p.Dir)
}

// root returns the folder that has the project's category, or the project when it is in none.
func (p Project) root() string {
	if p.Category == "" {
		return p.sequence()
	}
	return filepath.Dir(p.sequence())
}

// numbered returns the project folders in root and its archived folder, also under the name that
// this had in v0.2.0, and the highest number of them. A link counts wherever it leads, since a
// project on a disk that is away keeps its number.
//
// The folders are read one after the other, so a project that leaves the archived one in
// between is in no reading. Its arrival changes root, and all are then read again. A
// number that any reading saw counts, so that a root which keeps changing ends the tries with
// the highest of them all.
func numbered(root string) (highest int, there []string, err error) {
	for range maxTries {
		before := changed(root)
		there = nil
		for _, parent := range []string{root, filepath.Join(root, archivedDir), filepath.Join(root, oldArchivedDir)} {
			entries, err := readDir(parent)
			if errors.Is(err, fs.ErrNotExist) && parent != root {
				if _, err := os.Lstat(parent); err == nil {
					return 0, nil, fmt.Errorf("%s is a link to a folder that is not there, so its numbers are not known", parent)
				}
				continue
			}
			if err != nil {
				return 0, nil, err
			}
			for _, e := range entries {
				if numberPattern.MatchString(e.Name()) && (e.IsDir() || e.Type()&fs.ModeSymlink != 0) {
					highest = max(highest, number(e.Name()))
					there = append(there, filepath.Join(parent, e.Name()))
				}
			}
			afterReading(parent)
		}
		if changed(root).Equal(before) {
			break
		}
	}
	return highest, there, nil
}

// afterReading runs when numbered has read a folder, for a test to move a project then.
var afterReading = func(dir string) {}

// Current returns the projects in root and in its categories, without the archived ones. The
// error names what cannot be read, and the projects that can be are returned all the same.
// One whose README.md is off the disk or has a git conflict is among them, with Away.
func Current(root string) ([]Project, error) { return current(root, folder.load) }

// current is Current with the function that loads the project of a folder.
func current(root string, load func(folder) (Project, error)) ([]Project, error) {
	// The archived projects can be on a disk that is seldom connected, and none of them is missed.
	places := slices.DeleteFunc(homes(root), func(home folder) bool {
		return home.archived && (away(home.dir) != nil || Cloud.Missing(home.dir))
	})
	all, err := foldersIn(root, places)
	if err != nil && all == nil {
		return nil, err
	}
	var found []Project
	unreadable := []error{err}
	for _, f := range all {
		if f.archived {
			continue
		}
		if p, err := load(f); err == nil {
			found = append(found, p)
		} else if p = f.unread(err); p.Away != nil {
			found = append(found, p)
		} else {
			unreadable = append(unreadable, err)
		}
	}
	return found, errors.Join(unreadable...)
}

// Find returns the projects that match every term. A term such as "26" or "P-026" matches
// the project number, and any other term matches part of the folder name, ignoring case.
// A term with a category before it, such as "work/26", matches in that category alone, and one
// that is only that, such as "work/", matches all of it.
// One term that is the whole name of a project, with its category or without, matches no project
// whose name only starts with it.
// A project whose README.md cannot be read is found all the same, as its folder alone, with
// nothing of what the README.md holds: Load gives the error to whoever goes on to read it.
func Find(root string, terms []string) ([]Project, error) {
	found, err := Search(root, terms)
	if len(found) > 0 {
		return found, nil
	}
	return nil, err
}

// Search is Find for a caller that has to know what it could not look through: the error names what
// cannot be read where a match can lie, a category as an Unread, and the projects that match are
// returned all the same. With categories it looks in those alone.
func Search(root string, terms []string, categories ...string) ([]Project, error) {
	in := func(category string) bool { return len(categories) == 0 || slices.Contains(categories, category) }
	all, err := foldersIn(root, slices.DeleteFunc(homes(root), func(home folder) bool {
		return home.dir != root && (!in(home.category) || !admits(home.category, terms))
	}))
	all = slices.DeleteFunc(all, func(f folder) bool { return !in(f.category) || !matches(f.category, f.name(), terms) })
	// Those that iCloud has are asked for side by side, so that one limit is enough for them all.
	for _, f := range all {
		if readme := filepath.Join(f.dir, readmeName); Cloud.Missing(readme) {
			request(readme)
		}
	}
	var found []Project
	for _, f := range all {
		found = append(found, f.found())
	}
	if len(terms) == 1 {
		whole := func(p Project) bool { return p.Named(terms[0]) }
		if slices.ContainsFunc(found, whole) {
			found = slices.DeleteFunc(found, func(p Project) bool { return !whole(p) })
		}
	}
	return found, err
}

// Named reports whether a term is the whole name of the project, with its category or without. A
// bare number such as "P-026" can be a whole name too, and still means each project with that number.
func (p Project) Named(term string) bool {
	term = norm.NFC.String(term)
	return title(p.Name) != "" && (strings.EqualFold(term, norm.NFC.String(p.Name)) || strings.EqualFold(term, norm.NFC.String(p.FullName())))
}

// FullName returns the project's name with its category before it, as in "work/P-026 Gaps
// skill", which tells it from one with the same number in another category. A project in no
// category has its name alone.
func (p Project) FullName() string {
	if p.Category == "" {
		return p.Name
	}
	return p.Category + "/" + p.Name
}

// Numbered reports whether this is a numbered project, and not some other folder.
func (p Project) Numbered() bool { return p.Dir != "" && number(p.Name) > 0 }

// Renamed returns the project that a folder has become, when it is gone and just one other in
// the workspace can be that project.
func (p Project) Renamed() (Project, bool) {
	if _, err := os.Stat(p.Dir); !p.Numbered() || !errors.Is(err, fs.ErrNotExist) {
		return p, false
	}
	all, _ := folders(p.root())
	// The folder itself decides, whatever its name is now and wherever it lies.
	is := func(f folder) bool {
		info, err := os.Stat(f.dir)
		return err == nil && p.folder != nil && os.SameFile(info, p.folder)
	}
	if !slices.ContainsFunc(all, is) {
		is = func(f folder) bool { return f.category == p.Category && number(f.name()) == number(p.Name) }
	}
	all = slices.DeleteFunc(all, func(f folder) bool { return !is(f) })
	if len(all) != 1 {
		return p, false
	}
	now, err := all[0].load()
	return now, err == nil
}

// Where returns where a directory of one of the project's sessions is now. That is the same
// one, unless it is gone and was in the folder that the project had before it was moved or
// renamed: one in the workspace with the same number or title. Then it is the directory in
// the folder that the project has now, if that one is there.
func (p Project) Where(dir string) string {
	if dir == "" || p.Dir == "" {
		return dir
	}
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		return dir
	}
	root, err := Root()
	if err != nil {
		return dir
	}
	for home := dir; home != filepath.Dir(home); home = filepath.Dir(home) {
		name := filepath.Base(home)
		if n := number(name); n == 0 || n != number(p.Name) && !strings.EqualFold(title(name), title(p.Name)) {
			continue
		}
		if in := (Project{Dir: home}).sequence(); !Same(in, root) && categoryOf(home) == "" {
			continue // such as a worktree that is named after the project
		}
		within, err := filepath.Rel(home, dir)
		if now := filepath.Join(p.Dir, within); err == nil && isFolder(now) {
			return now
		}
	}
	return dir
}

// Matches reports whether a project matches every term, as in Find.
func (p Project) Matches(terms []string) bool { return matches(p.Category, p.Name, terms) }

// Archived reports whether a project is in the folder for archived ones, in whatever letter case
// that is spelled: a path has the spelling of whoever typed it or made the folder.
func (p Project) Archived() bool {
	return isArchive(filepath.Base(filepath.Dir(p.Dir)))
}

// Load reads the project in dir. A folder without a README.md is a valid project, and one that is
// a link to nothing, or has such a README.md, is an error: what it holds is not known.
func Load(dir string) (Project, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Project{}, err
	}
	return folder{dir: dir, category: categoryOf(dir)}.load()
}

func (f folder) load() (Project, error) {
	p, cwd, err := f.read()
	p.Cwd = p.Where(cwd)
	return p, err
}

// read is load without Cwd. It returns the directory that the README.md names for the session
// in its place, which Where looks for on the disk and the README.md does not decide alone.
func (f folder) read() (_ Project, cwd string, _ error) {
	dir := f.dir
	p := Project{Name: f.name(), Dir: dir, Category: f.category}
	p.folder, _ = os.Stat(dir)
	p.Rank = float64(number(p.Name))
	readme := filepath.Join(dir, readmeName)
	data, err := ReadNote(readme)
	if errors.Is(err, fs.ErrNotExist) {
		if err := cmp.Or(away(dir), away(readme)); err != nil {
			return Project{}, "", err
		}
		return p, "", nil
	}
	if err != nil {
		return Project{}, "", err
	}
	if conflicted(string(data)) {
		return Project{}, "", Conflict{readme}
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
	p.Previous = getField(lines, keyPrevious)
	if sub := getField(lines, keyCheckpoint); sub != "" && sub != "." {
		p.Checkpoint = filepath.Join(dir, sub, readmeName)
	} else if strings.TrimSpace(body) != "" {
		p.Checkpoint = readme
	}
	return p, getField(lines, keyCwd), nil
}

// Record notes in a project's README.md which session wrote the checkpoint in dir, and the
// directory that session was started in. When dir lies inside a numbered project below
// root, that project's own README.md gets the entry and points at dir. A project without a
// status becomes active. The session that it replaces stays known as the previous one, but for
// one without a transcript here that would take the place of one that is resumable. Record
// returns the path of the file it wrote.
func Record(root, dir, session, cwd string, resumable func(session string) bool) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(dir); err != nil {
		return "", err
	} else if !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder", dir)
	}

	home, checkpoint, err := owner(root, dir)
	if err != nil {
		return "", err
	}
	if checkpoint != "." {
		// A fresh session could not read a checkpoint without this file.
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
// one, and the session with the directory it was started in.
//
// A session that is not resumable here can be so elsewhere: on another computer that has the
// same workspace, or under another CLAUDE_CONFIG_DIR. Its ID is the only way back to it, so it is
// dropped only to keep a previous one that is resumable.
func noted(lines []string, body, session, cwd string, resumable func(session string) bool) []field {
	var fields []field
	if getField(lines, keyStatus) == "" {
		fields = append(fields, field{keyStatus, Active})
	}
	previous := getField(lines, keyPrevious)
	spare := previous == "" || previous == session || !resumable(previous)
	if old := recorded(lines, body); old != "" && old != session && (spare || resumable(old)) {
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
	home, checkpoint, err := owner(root, dir)
	if err != nil {
		return Project{}, err
	}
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

// changed returns when a file was last written, or the zero time when it cannot be known.
func changed(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// owner returns the numbered project folder below root that contains dir, or dir itself
// when there is none, and where dir lies in it, "." for the folder itself. The project has
// its name as the disk spells it, also when dir is typed in another letter case. It is an error
// for a dir in a root that cannot be listed, whose categories are not known.
func owner(root, dir string) (home, within string, err error) {
	_, _, unlisted := categories(root)
	places := homes(root)
	for d := dir; ; d = filepath.Dir(d) {
		if unlisted != nil && Same(d, root) {
			return "", "", unlisted
		}
		parent := filepath.Dir(d)
		if slices.ContainsFunc(places, func(f folder) bool { return Same(parent, f.dir) }) {
			if name := spelled(parent, d); number(name) > 0 {
				if within, err := filepath.Rel(d, dir); err == nil {
					return filepath.Join(parent, name), within, nil
				}
			}
		}
		if parent == d {
			return dir, ".", nil
		}
	}
}

// spelled returns the name that parent lists for the folder at path, which can differ in its
// letter case from the last name of path. That name is returned when there is no match.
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
		return p, err
	}
	home, _, err := owner(root, p.Dir)
	if err != nil {
		return p, err
	}
	if home != p.Dir {
		return Load(home)
	}
	return p, nil
}

// Inside returns an error for a path that is not in the workspace. What a link in the workspace leads
// to is in it, also by its own path: a category or a project can be a link to another disk.
func Inside(root, path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	linked, _ := folders(root) // one that cannot be read has no path that leads into it
	places := append(homes(root), linked...)
	for dir := path; ; dir = filepath.Dir(dir) {
		if slices.ContainsFunc(places, func(f folder) bool { return Same(dir, f.dir) }) {
			return nil
		}
		if dir == filepath.Dir(dir) {
			return fmt.Errorf("%s is not in your workspace, %s, and proj works only on projects in there", path, root)
		}
	}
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

// isDir reports whether an entry is a directory or a link to one. A link that cannot be followed
// counts, since it can lead to a directory on a disk that is away.
func isDir(parent string, e fs.DirEntry) bool {
	if e.Type()&fs.ModeSymlink == 0 {
		return e.IsDir()
	}
	path := filepath.Join(parent, e.Name())
	return isFolder(path) || away(path) != nil
}

// away returns an error for a link that cannot be followed, such as one to a disk that is not
// connected or may not be read, and nil for any other path.
func away(path string) error {
	to, err := os.Readlink(path)
	if err != nil {
		return nil
	}
	switch _, err := os.Stat(path); {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s is a link to %s, which is not there", path, to)
	default:
		return fmt.Errorf("%s is a link to %s, which cannot be read: %w", path, to, err)
	}
}

// folder is a folder in the workspace, with what its place there shows.
type folder struct {
	dir, category string
	archived      bool // whether it is an archived folder, or in one
}

func (f folder) name() string { return filepath.Base(f.dir) }

// found is load for a caller that needs no more than the folder: when the README.md cannot be
// read, the project has nothing of what that holds.
func (f folder) found() Project {
	p, err := f.load()
	if err != nil {
		return f.unread(err)
	}
	return p
}

// unread is the project of a folder whose README.md could not be read, with what the folder shows.
func (f folder) unread(err error) Project {
	p := Project{Name: f.name(), Dir: f.dir, Category: f.category, Rank: float64(number(f.name()))}
	if away, is := errors.AsType[InCloud](err); is {
		p.Away = away
	} else if unmerged, is := errors.AsType[Conflict](err); is {
		p.Away = unmerged
	}
	return p
}

// homes lists the folders that projects lie in: root and each category, each with its archived
// folder, which need not be there. A root that cannot be read has only its own two.
func homes(root string) []folder {
	names, _, _ := categories(root)
	var all []folder
	for _, category := range append([]string{""}, names...) {
		dir := filepath.Join(root, category)
		all = append(all, folder{dir, category, false}, folder{filepath.Join(dir, archivedDir), category, true})
	}
	return all
}

// Unread is the error for a category that cannot be read, so what lies in it is not known. An
// archived folder is none: it can be on a disk that is seldom connected.
type Unread struct {
	Category string
	error
}

func (u Unread) Unwrap() error { return u.error }

// OldArchive is the error for archived folders that still have the name of v0.2.0. What lies in one
// is not read until the user renames it.
type OldArchive struct{ error }

// oldArchive is the OldArchive for these folders, each with its category, such as "work/x_inActive".
func oldArchive(root string, old []string) OldArchive {
	do := "rename it to " + archivedDir
	if isFolder(filepath.Join(root, filepath.Dir(old[0]), archivedDir)) {
		do = "move its projects into " + archivedDir
	}
	if len(old) > 1 {
		do += fmt.Sprintf(" (%d more like it)", len(old)-1)
	}
	return OldArchive{fmt.Errorf("rex-proj does not read %s: %s", old[0], do)}
}

// folders lists the numbered project folders in root and its archived folder, and in those of
// each category. The error names one but root that cannot be read, and the folders of the others
// are returned all the same.
func folders(root string) ([]folder, error) { return foldersIn(root, homes(root)) }

// foldersIn is folders for some of the homes of root.
func foldersIn(root string, places []folder) ([]folder, error) {
	var all []folder
	var unreadable []error
	var old []string
	closed := "" // the folder of the last category that could not be read
	for _, home := range places {
		entries, err := readDir(home.dir)
		if err != nil && home.dir == root {
			return nil, err
		}
		if errors.Is(err, fs.ErrNotExist) {
			err = away(home.dir)
		}
		if err != nil && !home.archived {
			err, closed = Unread{home.category, err}, home.dir
		}
		// The archived folder of a category that cannot be read has nothing to add to that.
		if err != nil && filepath.Dir(home.dir) != closed {
			unreadable = append(unreadable, err)
		}
		for _, e := range entries {
			if isDir(home.dir, e) && numberPattern.MatchString(e.Name()) {
				all = append(all, folder{filepath.Join(home.dir, e.Name()), home.category, home.archived})
			} else if !home.archived && strings.EqualFold(e.Name(), oldArchivedDir) && isDir(home.dir, e) {
				old = append(old, filepath.Join(home.category, e.Name()))
			}
		}
	}
	if old != nil {
		unreadable = append(unreadable, oldArchive(root, old))
	}
	return all, errors.Join(unreadable...)
}

// categoryOf returns the category of the numbered project in dir, which its place in the
// workspace gives, or "".
func categoryOf(dir string) string {
	home := Project{Dir: dir}.sequence()
	name := filepath.Base(home)
	if number(filepath.Base(dir)) == 0 || !isCategory(name) {
		return ""
	}
	if root, err := Root(); err != nil || !Same(filepath.Dir(home), root) {
		return ""
	}
	return name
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

// admits reports whether a project in this category can match the terms, as far as they name one.
func admits(category string, terms []string) bool {
	return !slices.ContainsFunc(terms, func(term string) bool {
		in, _, filed := strings.Cut(term, "/")
		return filed && in != "" && !strings.EqualFold(norm.NFC.String(in), norm.NFC.String(category))
	})
}

// matches compares names with each accented letter as one character, as a keyboard types it. A disk
// can list a name with the accent as a character of its own.
func matches(category, name string, terms []string) bool {
	if !admits(category, terms) {
		return false
	}
	name = norm.NFC.String(name)
	for _, term := range terms {
		term = norm.NFC.String(term)
		if in, rest, filed := strings.Cut(term, "/"); filed && in != "" {
			if term = rest; term == "" {
				continue
			}
		}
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
