package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/term"

	"github.com/carlisia/rex-proj/internal/project"
)

// categoryFile is where the board notes the category that it showed last, or project.All.
func categoryFile() (string, error) {
	cache, err := os.UserCacheDir()
	return filepath.Join(cache, "proj", "category"), err
}

// lastCategory returns the one of these categories that the board showed last, or project.All
// when it showed all of them, which it does with two or more. When it showed none of them, that
// is the first, which is also where the board then comes up.
func lastCategory(categories []string) string {
	if path, err := categoryFile(); err == nil {
		last, err := os.ReadFile(path)
		known := slices.Contains(categories, string(last)) || string(last) == project.All && len(categories) > 1
		if err == nil && known {
			return string(last)
		}
	}
	if len(categories) == 0 {
		return ""
	}
	return categories[0]
}

// categoryOf returns the category that an argument such as "work/26" names, as its folder
// spells it.
func categoryOf(root, arg string) (string, bool) {
	name, _, found := strings.Cut(arg, "/")
	if !found || name == "" {
		return "", false
	}
	categories, _ := project.Categories(root)
	return spelled(root, categories, name)
}

// spelled finds a category by its name, in any letter case when none has it as typed.
// A name that neither finds means the category whose folder the disk has under it: Finder and
// some disks keep a letter and its accent as two characters, where a keyboard types one.
func spelled(root string, categories []string, name string) (string, bool) {
	if slices.Contains(categories, name) {
		return name, true
	}
	i := slices.IndexFunc(categories, func(c string) bool { return strings.EqualFold(c, name) })
	if i < 0 && name != "" && !strings.ContainsRune(name, filepath.Separator) {
		i = slices.IndexFunc(categories, func(c string) bool {
			return c != "" && project.Same(filepath.Join(root, name), filepath.Join(root, c))
		})
	}
	if i < 0 {
		return "", false
	}
	return categories[i], true
}

// find returns the projects that match every term, as project.Find does. Terms that name no
// category look in the one that the board showed last, and among the projects in none: what
// matches in the other categories is elsewhere. When the board showed all of them, nothing is.
//
// unread is a category that the terms look in and that cannot be read, or nil. With one, another
// project than those found can be the one that is meant.
func find(root string, terms []string) (found, elsewhere []project.Project, unread *project.Unread, err error) {
	// A category is looked for as its folder spells it, see spelled.
	terms = slices.Clone(terms)
	for i, term := range terms {
		if category, known := categoryOf(root, term); known {
			_, rest, _ := strings.Cut(term, "/")
			terms[i] = category + "/" + rest
		}
	}
	all, missed := project.Search(root, terms)
	if len(all) == 0 && missed != nil {
		return nil, nil, nil, missed
	}
	categories, err := project.Categories(root)
	if err != nil {
		return nil, nil, nil, err
	}
	var named []string
	for _, term := range terms {
		if name, _, filed := strings.Cut(term, "/"); filed && name != "" {
			named = append(named, name)
		}
	}
	last := lastCategory(categories)
	looksIn := func(category string) bool {
		if len(named) > 0 {
			return !slices.ContainsFunc(named, func(name string) bool { return !strings.EqualFold(name, category) })
		}
		return last == project.All || category == "" || category == last
	}
	for _, p := range all {
		if looksIn(p.Category) {
			found = append(found, p)
		} else {
			elsewhere = append(elsewhere, p)
		}
	}
	if each, ok := missed.(interface{ Unwrap() []error }); ok {
		for _, err := range each.Unwrap() {
			if one, is := errors.AsType[project.Unread](err); is && looksIn(one.Category) {
				unread = &one
				break
			}
		}
	}
	return found, elsewhere, unread, nil
}

// someNames returns the full names of projects for a message, and counts those past the first
// few.
func someNames(projects []project.Project) string {
	const most = 3
	var names []string
	for i, p := range projects {
		if i == most {
			names = append(names, fmt.Sprintf("%d more", len(projects)-most))
			break
		}
		names = append(names, p.FullName())
	}
	return strings.Join(names, ", ")
}

// newIn returns the folder that a new project goes into: the root of a workspace without
// categories, and else that of the category with this name. With no name it asks for one.
func newIn(in io.Reader, out io.Writer, root, name string) (string, error) {
	categories, err := project.Categories(root)
	if err != nil {
		return "", err
	}
	categories = slices.DeleteFunc(categories, func(c string) bool { return c == "" })
	list := strings.Join(categories, ", ")
	switch {
	case name != "":
		category, known := spelled(root, categories, strings.TrimSuffix(name, "/"))
		if !known && list == "" {
			return "", noneOf(root, name)
		}
		if !known {
			return "", fmt.Errorf("there is no category %q; there is %s", name, list)
		}
		return filepath.Join(root, category), nil
	case len(categories) == 0:
		return root, nil
	case !term.IsTerminal(int(os.Stdin.Fd())):
		return "", fmt.Errorf("say which category the project goes into, with --category: %s", list)
	}
	category, err := askCategory(in, out, root, categories)
	return filepath.Join(root, category), err
}

// askCategory has the user pick a category from a numbered list, which ends with a new one.
func askCategory(in io.Reader, out io.Writer, root string, categories []string) (string, error) {
	lines := bufio.NewReader(in)
	ask := func(question string) (string, error) {
		fmt.Fprint(out, question)
		line, err := answered(lines)
		return strings.TrimSpace(line), err
	}
	for {
		fmt.Fprintln(out, "Categories:")
		for i, category := range append(slices.Clone(categories), "a new category") {
			fmt.Fprintf(out, "  %d) %s\n", i+1, category)
		}
		answer, err := ask("Which one? ")
		if err != nil {
			return "", err
		}
		// A category can have a number for a name. The place in the list goes first.
		n, err := strconv.Atoi(answer)
		if err == nil && n >= 1 && n <= len(categories) {
			return categories[n-1], nil
		}
		if err != nil || n != len(categories)+1 {
			if category, known := spelled(root, categories, answer); known {
				return category, nil
			}
			continue
		}
		name, err := ask("Its name? ")
		if err != nil {
			return "", err
		}
		category, err := project.NewCategory(root, name)
		if err == nil {
			return category, nil
		}
		fmt.Fprintln(out, err)
	}
}

// noCategory is the advice for a workspace without categories.
func noCategory(root string) error {
	return fmt.Errorf("there are no categories; %s", makesCategory(root))
}

// noneOf is the error for a category that is named in such a workspace.
func noneOf(root, name string) error {
	return fmt.Errorf("there is no category %q, and no other; %s", name, makesCategory(root))
}

func makesCategory(root string) string {
	return fmt.Sprintf("a folder in %s makes one, unless its name starts with a dot or an underscore", root)
}
