package main

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/carlisia/rex-proj/internal/project"
)

func isPath(arg string) bool {
	return arg == "." || arg == ".." || strings.ContainsRune(arg, filepath.Separator)
}

// completeProject offers the names of projects, without the inactive ones, or after the first
// argument the words in the titles that are left. The shell narrows them down to what is typed.
func completeProject(_ *cobra.Command, args []string, typed string) ([]string, cobra.ShellCompDirective) {
	if isPath(typed) {
		return nil, cobra.ShellCompDirectiveDefault
	}
	root, err := project.Root()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var offers []string
	if len(args) == 0 {
		found, _ := project.Current(root)
		// Inactive projects are offered too once what is typed is in no other name.
		if !slices.ContainsFunc(found, func(p project.Project) bool {
			return strings.Contains(strings.ToLower(p.Name), strings.ToLower(typed))
		}) {
			found, _ = project.Find(root, nil)
		}
		// Like on the board, the newest comes first unless a rank says otherwise.
		slices.SortStableFunc(found, func(a, b project.Project) int {
			return cmp.Or(cmp.Compare(b.Rank, a.Rank), cmp.Compare(b.Name, a.Name))
		})
		for _, p := range found {
			offers = append(offers, p.Name)
		}
	} else {
		// Words from the title help only while they tell projects apart.
		if found, _ := project.Find(root, args); len(found) > 1 {
			for _, p := range found {
				offers = append(offers, strings.Fields(p.Name)[1:]...)
			}
		}
	}
	return offers, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveKeepOrder
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// choose finds the project the arguments name, and asks when several match.
func choose(in io.Reader, out io.Writer, args []string) (project.Project, error) {
	if len(args) == 1 && isPath(args[0]) {
		if _, err := os.Stat(args[0]); err != nil {
			return project.Project{}, err
		}
		return project.Load(args[0])
	}
	root, err := project.Root()
	if err != nil {
		return project.Project{}, err
	}
	found, err := project.Find(root, args)
	if err != nil {
		return project.Project{}, err
	}
	question := fmt.Sprintf("%d projects match %q:", len(found), strings.Join(args, " "))
	if len(args) == 0 {
		question = "Projects:"
		found = slices.DeleteFunc(found, project.Project.Inactive)
	}
	all, err := project.Find(root, nil)
	if err != nil {
		return project.Project{}, err
	}
	switch {
	case len(all) == 0:
		return project.Project{}, fmt.Errorf("no projects in %s; \"proj new TITLE\" makes one", root)
	case len(found) == 0 && len(args) == 0:
		return project.Project{}, fmt.Errorf("every project in %s is inactive; name one to open it", root)
	case len(found) == 0 && len(args) == 1 && isFolder(args[0]):
		return project.Project{}, fmt.Errorf("no project matches %q; for the folder of that name here, write %q", args[0], "./"+args[0])
	case len(found) == 0:
		return project.Project{}, fmt.Errorf("no project matches %q; \"proj open\" lists them", strings.Join(args, " "))
	case len(found) == 1 && len(args) > 0:
		return found[0], nil
	}

	lines := bufio.NewReader(in)
	for {
		fmt.Fprintln(out, question)
		list(out, found)
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return project.Project{}, errors.New("add a word from the title to pick one")
		}
		fmt.Fprint(out, "Which one? ")
		line, err := lines.ReadString('\n')
		if err != nil {
			return project.Project{}, err
		}
		picked := pick(found, strings.Fields(line))
		if len(picked) == 1 {
			return picked[0], nil
		}
		question = "Answer with a number or a word from the title:"
		if len(picked) > 1 {
			found = picked
		}
	}
}

// Up to this many projects are listed with their place, which one digit then picks.
const places = 9

func list(out io.Writer, found []project.Project) {
	for i, p := range found {
		line := "  " + p.Name
		if len(found) <= places {
			line = fmt.Sprintf("  %d) %s", i+1, p.Name)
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
