package main

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/text"
)

// isPath reports whether an argument is a path. One such as "work/26", which names a project by
// its category, is none, unless something is there by that path.
func isPath(arg string) bool {
	if arg == "." || arg == ".." || !strings.ContainsRune(arg, filepath.Separator) {
		return arg == "." || arg == ".."
	}
	if _, err := os.Lstat(arg); err == nil {
		return true
	}
	root, err := project.Root()
	if err != nil {
		return true
	}
	_, named := categoryOf(root, arg)
	return !named
}

// completeProject offers the names of projects, without the inactive ones, or after the first
// argument the words in the titles that are left. The shell narrows them down to what is typed.
// A project that its name alone does not find, see find, is offered by its full name.
func completeProject(_ *cobra.Command, args []string, typed string) ([]string, cobra.ShellCompDirective) {
	if isPath(typed) {
		return nil, cobra.ShellCompDirectiveDefault
	}
	root, err := project.Root()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	project.WaitForCloud(false) // names are enough here
	defer project.WaitForCloud(true)
	var offers []string
	if len(args) == 0 {
		found, _ := project.Current(root)
		_, elsewhere, _, _ := find(root, nil)
		// A shell offers only what starts as it was typed, so a category that is typed in another
		// letter case or spelling of its accents than its folder has is offered as typed.
		in, _, _ := strings.Cut(typed, "/")
		named, _ := categoryOf(root, typed)
		offer := func(p project.Project) string {
			if named != "" && p.Category == named {
				return in + "/" + p.Name
			}
			if strings.Contains(typed, "/") || slices.ContainsFunc(elsewhere, func(e project.Project) bool { return e.Dir == p.Dir }) {
				return p.FullName()
			}
			return p.Name
		}
		// Inactive projects are offered too once what is typed is in no other name.
		if !slices.ContainsFunc(found, func(p project.Project) bool {
			return strings.Contains(strings.ToLower(p.FullName()), strings.ToLower(typed))
		}) {
			found, _ = project.Find(root, nil)
		}
		// Like on the board, the newest comes first unless a rank says otherwise.
		slices.SortStableFunc(found, func(a, b project.Project) int {
			return cmp.Or(cmp.Compare(b.Rank, a.Rank), cmp.Compare(b.Name, a.Name))
		})
		for _, p := range found {
			offers = append(offers, offer(p))
		}
	} else {
		// Words from the title help only while they tell projects apart.
		if found, _, _, _ := find(root, args); len(found) > 1 {
			for _, p := range found {
				offers = append(offers, strings.Fields(p.Name)[1:]...)
			}
		}
	}
	return offers, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveKeepOrder
}

// there returns an error for a path that leads nowhere. One such as "wrok/26" can be meant for a
// category, so the error then names the ones there are.
func there(path string) error {
	_, err := os.Stat(path)
	if _, link := os.Lstat(path); err != nil && link == nil {
		// A link is there whatever it leads to, and Load says where one leads that cannot
		// be followed.
		if _, away := project.Load(path); away != nil {
			return away
		}
	}
	first, _, _ := strings.Cut(path, "/")
	if !errors.Is(err, fs.ErrNotExist) || first == "" || strings.ContainsAny(first[:1], ".~") {
		return err
	}
	root, badRoot := project.Root()
	categories, unread := project.Categories(root)
	if badRoot != nil || unread != nil && len(categories) == 0 {
		return err
	}
	if len(categories) == 0 {
		return fmt.Errorf("there is no file or folder %q, and %w", path, noCategory(root))
	}
	return fmt.Errorf("there is no file or folder %q, and no category %q; there is %s", path, first, strings.Join(named(categories), ", "))
}

// named returns the categories that have a name: all but the empty one, of the projects in none.
func named(categories []string) []string {
	return slices.DeleteFunc(slices.Clone(categories), func(c string) bool { return c == "" })
}

// isCategory reports whether a word is the name of a category.
func isCategory(root, word string) bool {
	categories, _ := project.Categories(root)
	name, known := spelled(root, categories, word)
	return known && name != ""
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// nothing returns the error for arguments that name no project here, which says how to go on.
// Projects can match elsewhere, see find.
func nothing(root string, args []string, elsewhere []project.Project) error {
	project.WaitForCloud(false) // names are enough here
	defer project.WaitForCloud(true)
	if len(elsewhere) == 0 {
		if all, err := project.Find(root, nil); err != nil {
			return err
		} else if len(all) == 0 {
			return fmt.Errorf("no projects in %s; \"proj new TITLE\" makes one", root)
		}
	}
	if len(elsewhere) > 0 {
		if err := lastAway(root); err != nil {
			return fmt.Errorf("%w; in another category there is %s", err, someNames(elsewhere))
		}
	}
	switch {
	case len(elsewhere) > 0 && len(args) == 0:
		return fmt.Errorf("the category that the board showed last has no projects to pick from; there is %s", someNames(elsewhere))
	case len(elsewhere) > 0:
		return fmt.Errorf("no project matches %q in the category that the board showed last; there is %s", strings.Join(args, " "), someNames(elsewhere))
	case len(args) == 0:
		return fmt.Errorf("every project in %s is inactive; name one to open it", root)
	case len(args) == 1 && isFolder(args[0]):
		return fmt.Errorf("no project matches %q; for the folder of that name here, write %q", args[0], "./"+args[0])
	}
	if i := slices.IndexFunc(args, func(arg string) bool { return isCategory(root, arg) }); i >= 0 {
		rest := slices.Concat(args[:i], args[i+1:])
		return fmt.Errorf("no project matches %q; %q is a category, so write %q", strings.Join(args, " "), args[i], args[i]+"/"+strings.Join(rest, " "))
	}
	return fmt.Errorf("no project matches %q; \"proj list\" lists them", strings.Join(args, " "))
}

// lastAway returns the error for a category that the board showed last and that cannot be read, such
// as one on a disk that is not connected.
func lastAway(root string) error {
	categories, _ := project.Categories(root)
	last := lastCategory(categories)
	if _, err := os.ReadDir(filepath.Join(root, last)); err == nil {
		return nil
	}
	_, err := project.Find(root, []string{last + "/"})
	return err
}

// matchToo is the note on projects that match elsewhere, see find.
func matchToo(elsewhere []project.Project) string {
	if len(elsewhere) == 1 {
		return fmt.Sprintf("note: %s matches too", someNames(elsewhere))
	}
	return fmt.Sprintf("note: %s match too", someNames(elsewhere))
}

// choose finds the project the arguments name, and asks when several match. An empty name, which
// is what a script passes for a variable that is not set, would match every project, and is refused.
// A project that is off the disk comes with the error that says so. One that was found while a
// category that the arguments look in cannot be read is not taken, unless they are its whole name.
func choose(in io.Reader, out io.Writer, args []string) (project.Project, error) {
	if len(args) == 1 && isPath(args[0]) {
		if err := there(args[0]); err != nil {
			return project.Project{}, err
		}
		return project.Load(args[0])
	}
	root, err := project.Root()
	if err != nil {
		return project.Project{}, err
	}
	found, elsewhere, unread, err := find(root, args)
	if err != nil {
		return project.Project{}, err
	}
	if len(args) > 0 && strings.TrimSpace(strings.Join(args, "")) == "" {
		return project.Project{}, errors.New("the name of the project is empty; \"proj list\" lists them")
	}
	question := fmt.Sprintf("%d projects match %q:", len(found), strings.Join(args, " "))
	if len(args) == 0 {
		question = "Projects:"
		found = slices.DeleteFunc(found, project.Project.Inactive)
		elsewhere = slices.DeleteFunc(elsewhere, project.Project.Inactive)
	}
	if len(found) == 0 {
		return project.Project{}, nothing(root, args, elsewhere)
	}
	if len(found) == 1 && len(args) > 0 {
		if unread != nil && (len(args) > 1 || !found[0].Named(args[0])) {
			return project.Project{}, fmt.Errorf("%q can mean a project in %q, and that category cannot be read: %w; if you mean %s, write %s",
				strings.Join(args, " "), unread.Category, *unread, found[0].FullName(), quoted(argument(root, found[0])))
		}
		// The board that ran last decides which one is here, so the user can mean another.
		if len(elsewhere) > 0 {
			fmt.Fprintln(out, matchToo(elsewhere))
		}
		return found[0], found[0].Away
	}

	lines := bufio.NewReader(in)
	for {
		fmt.Fprintln(out, question)
		list(out, found)
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return project.Project{}, errors.New("add a word from the title to pick one")
		}
		fmt.Fprint(out, "Which one? ")
		line, err := answered(lines)
		if err != nil {
			return project.Project{}, err
		}
		picked := pick(found, strings.Fields(line))
		if len(picked) == 1 {
			return picked[0], picked[0].Away
		}
		question = "Answer with a number or a word from the title:"
		if len(picked) > 1 {
			found = picked
		}
	}
}

// answered reads the answer to a question. Ctrl-D, which ends the input, picks nothing.
func answered(lines *bufio.Reader) (string, error) {
	line, err := lines.ReadString('\n')
	if errors.Is(err, io.EOF) {
		return "", errors.New("nothing was picked")
	}
	return line, err
}

// Up to this many projects are listed with their place, which one digit then picks.
const places = 9

func list(out io.Writer, found []project.Project) {
	for i, p := range found {
		line := "  " + p.FullName()
		if len(found) <= places {
			line = fmt.Sprintf("  %d) %s", i+1, p.FullName())
		}
		if p.Inactive() {
			line += " (inactive)"
		}
		fmt.Fprintln(out, line)
	}
}

// pick returns the listed projects that an answer names, by place, number or words.
func pick(found []project.Project, answer []string) []project.Project {
	if len(answer) == 0 {
		return nil
	}
	if n, err := strconv.Atoi(answer[0]); err == nil && len(answer) == 1 && len(found) <= places && n >= 1 && n <= len(found) {
		return found[n-1 : n]
	}
	var picked []project.Project
	for _, p := range found {
		if p.Matches(answer) {
			picked = append(picked, p)
		}
	}
	return picked
}

// quoted is a name as one word of a command that the user pastes into sh, zsh or fish. In single
// quotes none of them acts on a "$" or a backtick. A quote and a backslash, which fish acts on there
// too, go in double ones.
func quoted(name string) string {
	return "'" + strings.NewReplacer("'", `'"'"'`, `\`, `'"\\"'`).Replace(text.Shown(name)) + "'"
}
