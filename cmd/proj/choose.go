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
// its category, is none, unless something in the workspace is there by that path.
func isPath(arg string) bool {
	if arg == "." || arg == ".." || !strings.ContainsRune(arg, filepath.Separator) {
		return arg == "." || arg == ".."
	}
	root, err := project.Root()
	if err != nil {
		return true
	}
	if _, named := categoryOf(root, arg); !named {
		return true
	}
	_, err = os.Lstat(arg)
	return err == nil && project.Inside(root, arg) == nil
}

// completeProject offers the names of projects, without the archived ones, or after the first
// argument the words in the titles that are left. The shell narrows them down to what is typed.
// A project whose name alone can mean another one too is offered by its full name.
func completeProject(_ *cobra.Command, args []string, typed string) ([]string, cobra.ShellCompDirective) {
	if isPath(typed) {
		return nil, cobra.ShellCompDirectiveDefault
	}
	return completeAmong(func(project.Project) bool { return true }, args, typed)
}

// completeAmong is completeProject for some of the projects, and for a name that is no path. With
// categories it offers the projects of those alone.
func completeAmong(wanted func(project.Project) bool, args []string, typed string, categories ...string) ([]string, cobra.ShellCompDirective) {
	root, err := project.Root()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	project.WaitForCloud(false) // names are enough here
	defer project.WaitForCloud(true)
	var offers []string
	all, _ := find(root, args, categories...)
	found := slices.DeleteFunc(slices.Clone(all), func(p project.Project) bool { return !wanted(p) })
	if len(args) == 0 {
		// A shell offers only what starts as it was typed, so a category that is typed in another
		// letter case or spelling of its accents than its folder has is offered as typed.
		in, _, _ := strings.Cut(typed, "/")
		named, _ := categoryOf(root, typed)
		offer := func(p project.Project) string {
			if named != "" && p.Category == named {
				return in + "/" + p.Name
			}
			if strings.Contains(typed, "/") || slices.ContainsFunc(all, func(o project.Project) bool {
				return o.Dir != p.Dir && (o.Named(p.Name) || !p.Named(p.Name) && o.Matches([]string{p.Name}))
			}) {
				return p.FullName()
			}
			return p.Name
		}
		// Archived projects are offered too once what is typed is in no other name.
		if current := slices.DeleteFunc(slices.Clone(found), project.Project.Archived); slices.ContainsFunc(current, func(p project.Project) bool {
			return strings.Contains(strings.ToLower(p.FullName()), strings.ToLower(typed))
		}) {
			found = current
		}
		// Like on the board, the newest comes first unless a rank says otherwise.
		slices.SortStableFunc(found, func(a, b project.Project) int {
			return cmp.Or(cmp.Compare(b.Rank, a.Rank), cmp.Compare(b.Name, a.Name))
		})
		for _, p := range found {
			offers = append(offers, offer(p))
		}
	} else if len(found) > 1 {
		// Words from the title help only while they tell projects apart.
		for _, p := range found {
			offers = append(offers, strings.Fields(p.Name)[1:]...)
		}
	}
	return offers, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveKeepOrder
}

// there returns an error for a path that leads nowhere, or out of the workspace. One such as "wrok/26"
// can be meant for a category, so the error then names the ones there are.
func there(path string) error {
	_, err := os.Stat(path)
	if err == nil {
		return inside(path)
	}
	if _, link := os.Lstat(path); link == nil {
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

// inside returns an error for a path that is not in the workspace.
func inside(path string) error {
	root, err := project.Root()
	if err != nil {
		return err
	}
	return project.Inside(root, path)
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

// noProjects is the advice for a workspace that has none.
func noProjects(root string) error {
	return fmt.Errorf("no projects in %s; \"proj new TITLE\" makes one", root)
}

// nothing returns the error for arguments that name no project, which says how to go on.
func nothing(root string, args []string) error {
	project.WaitForCloud(false) // names are enough here
	defer project.WaitForCloud(true)
	if all, err := project.Find(root, nil); err != nil {
		return err
	} else if len(all) == 0 {
		return noProjects(root)
	}
	switch {
	case len(args) == 0:
		return fmt.Errorf("every project in %s is archived; name one to open it", root)
	case len(args) == 1 && isFolder(args[0]) && isCategory(root, args[0]):
		// With the slash alone it is the path of that folder.
		return fmt.Errorf("no project matches %q; %q is a category, so write %q and a number or a word from the title", args[0], args[0], args[0]+"/")
	case len(args) == 1 && isFolder(args[0]):
		return fmt.Errorf("no project matches %q; for the folder of that name here, write %q", args[0], "./"+args[0])
	}
	if i := slices.IndexFunc(args, func(arg string) bool { return isCategory(root, arg) }); i >= 0 {
		rest := slices.Concat(args[:i], args[i+1:])
		return fmt.Errorf("no project matches %q; %q is a category, so write %q", strings.Join(args, " "), args[i], args[i]+"/"+strings.Join(rest, " "))
	}
	return fmt.Errorf("no project matches %q; \"proj list\" lists them", strings.Join(args, " "))
}

// meant returns the projects that the arguments name: the one at a path, or else each that matches, and
// without arguments each that is not archived. None is an error, and so is an empty name, which is what
// a script passes for a variable that is not set and which would match every project. missed is as in
// find.
func meant(args []string) (found []project.Project, missed, err error) {
	if len(args) == 1 && isPath(args[0]) {
		if err := there(args[0]); err != nil {
			return nil, nil, err
		}
		p, err := project.Load(args[0])
		return []project.Project{p}, nil, err
	}
	root, err := project.Root()
	if err != nil {
		return nil, nil, err
	}
	found, missed = find(root, args)
	if len(args) == 0 {
		found = slices.DeleteFunc(found, project.Project.Archived)
	}
	switch {
	case len(args) > 0 && strings.TrimSpace(strings.Join(args, "")) == "":
		return nil, nil, errors.New("the name of the project is empty; \"proj list\" lists them")
	case len(found) > 0:
		return found, missed, nil
	case missed == nil:
		return nil, nil, nothing(root, args)
	case len(args) == 0:
		return nil, nil, missed
	}
	return nil, nil, noMatch(args, missed)
}

// noMatch is the error for arguments that match nothing where all could not be looked through.
func noMatch(args []string, missed error) error {
	return fmt.Errorf("no project matches %q: %w", strings.Join(args, " "), missed)
}

// unsure returns an error when the arguments can mean another project than those found: one in a category
// that cannot be read. The whole name of a project means that one.
func unsure(args []string, found []project.Project, missed error) error {
	unread, is := errors.AsType[project.Unread](missed)
	if !is || len(args) == 1 && found[0].Named(args[0]) {
		return nil
	}
	root, err := project.Root()
	return cmp.Or(err, fmt.Errorf("%q can mean a project in %q, and that category cannot be read: %w; if you mean %s, write %s",
		strings.Join(args, " "), unread.Category, unread, found[0].FullName(), quoted(argument(root, found[0]))))
}

// choose finds the project the arguments name, and asks when several match, see meant and one.
func choose(in io.Reader, out io.Writer, args []string) (project.Project, error) {
	found, missed, err := meant(args)
	if err != nil {
		return project.Project{}, err
	}
	return one(in, out, args, found, missed, "")
}

// one returns the only project of those that the arguments name, or has the user pick one. Where nobody
// can answer, the error says what to add to the arguments, and or ends it. A project that is off the
// disk comes with the error that says so.
func one(in io.Reader, out io.Writer, args []string, found []project.Project, missed error, or string) (project.Project, error) {
	question := fmt.Sprintf("%d projects match %q:", len(found), strings.Join(args, " "))
	if len(args) == 0 {
		question = "Projects:"
	} else if len(found) == 1 {
		return found[0], cmp.Or(unsure(args, found, missed), found[0].Away)
	}
	root, err := project.Root()
	if err != nil {
		return project.Project{}, err
	}
	// The ones that the user saw last are the likely ones.
	categories, _ := project.Categories(root)
	last := lastCategory(categories)
	seen := slices.Clone(found)
	found = append(slices.DeleteFunc(seen, func(p project.Project) bool { return p.Category != last }),
		slices.DeleteFunc(slices.Clone(found), func(p project.Project) bool { return p.Category == last })...)

	lines := bufio.NewReader(in)
	for {
		fmt.Fprintln(out, question)
		list(out, found)
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			add := "a word from the title"
			if i := slices.IndexFunc(found, func(p project.Project) bool { return p.Category != "" && p.Category != found[0].Category }); i >= 0 {
				add = fmt.Sprintf("the category, as in %s, or a word from the title", quoted(argument(root, found[i])))
			}
			return project.Project{}, fmt.Errorf("to pick one, add %s%s", add, or)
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
		if p.Archived() {
			line += " (archived)"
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
