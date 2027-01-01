package main

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/text"
)

func listCmd() *cobra.Command {
	var inactive, paths bool
	cmd := &cobra.Command{
		Use:   "list [CATEGORY/|NUMBER|WORDS|PATH]",
		Short: "List the projects, or the ones that match",
		Long: "List the projects, or the ones that match, by category and with their status.\n\n" +
			"Without arguments that is every active project, and with a category and a slash\n" +
			"each one there. Else it is what \"proj open\" finds with the same arguments,\n" +
			"inactive ones too. Under PROJECT are the ones that \"proj open\" takes or asks\n" +
			"about. What matches in another category than the board showed last comes after\n" +
			"them, under IN ANOTHER CATEGORY: \"proj open\" needs its category too, as in\n" +
			"work/26.\n\n" +
			"STATUS is \"-\" for a project without one, or whose README.md cannot be read. It\n" +
			"is \"in iCloud\" for one whose README.md did not arrive from there in time, and\n" +
			"\"cloud drive\" for one that is still on another cloud drive.\n\n" +
			"With --paths there is one line for each project under PROJECT, with the full\n" +
			"path of its folder and nothing else, for a program to read.",
		Example: "  proj list\n\n" +
			"  # one category\n" +
			"  proj list work/\n\n" +
			"  # number plus part of the title\n" +
			"  proj list 21 nvim\n\n" +
			"  # the inactive ones too\n" +
			"  proj list --inactive\n\n" +
			"  proj list --paths | tr '\\n' '\\0' | xargs -0 du -sh",
		ValidArgsFunction: completeList,
		RunE: func(cmd *cobra.Command, args []string) error {
			out, notes := cmd.OutOrStdout(), cmd.ErrOrStderr()
			root, err := project.Root()
			if err != nil {
				return err
			}
			if paths { // which no README.md says
				project.WaitForCloud(false)
				defer project.WaitForCloud(true)
			}
			found, elsewhere, err := matching(root, args, inactive)
			if err != nil {
				return err
			}
			if _, err := project.Tallies(root); err != nil {
				fmt.Fprintln(notes, "note: projects can be missing here:", text.Inert(err.Error()))
			}
			if len(found) == 0 && (paths || len(elsewhere) == 0) {
				none := errors.New(text.Inert(nothing(root, args, elsewhere).Error()))
				if len(args) == 0 {
					fmt.Fprintln(notes, none)
					return nil
				}
				if category, known := categoryOf(root, args[0]); known && aCategory(args) {
					return fmt.Errorf("the category %q has no projects", category)
				}
				return none
			}
			if paths {
				for _, p := range found {
					if text.Shown(p.Dir) != p.Dir {
						fmt.Fprintf(notes, "note: %s is left out: its path has characters that are not text\n", text.Inert(p.FullName()))
						continue
					}
					if _, err := fmt.Fprintln(out, p.Dir); err != nil {
						return err
					}
				}
				if len(elsewhere) > 0 {
					fmt.Fprintln(notes, text.Inert(matchToo(elsewhere)))
				}
				return nil
			}
			away := slices.DeleteFunc(slices.Concat(found, elsewhere), func(p project.Project) bool {
				// Each conflict is for the user to resolve in its own file, so each has its note.
				if unmerged, is := errors.AsType[project.Conflict](p.Away); is {
					fmt.Fprintln(notes, "note:", text.Inert(unmerged.Error()))
					return true
				}
				return p.Away == nil
			})
			if len(away) == 1 {
				fmt.Fprintln(notes, "note:", text.Inert(away[0].Away.Error()))
			} else if len(away) > 1 {
				all, do := project.InCloud{}, "check that this Mac is online, and try again"
				for _, p := range away {
					if in, is := errors.AsType[project.InCloud](p.Away); is && in.Elsewhere {
						all, do = in, "open each README.md in Finder, which downloads it, then try again"
					}
				}
				fmt.Fprintf(notes, "note: %d projects are still %s: %s; %s\n", len(away), all.Place(), text.Inert(someNames(away)), do)
			}
			return table(out, found, elsewhere)
		},
	}
	cmd.Flags().BoolVar(&inactive, "inactive", false, "list the inactive projects too")
	cmd.Flags().BoolVar(&paths, "paths", false, "print the path of each folder instead, one on a line")
	return cmd
}

// completeList offers the categories, as "work/", and then what completeProject offers.
func completeList(cmd *cobra.Command, args []string, typed string) ([]string, cobra.ShellCompDirective) {
	offers, how := completeProject(cmd, args, typed)
	root, err := project.Root()
	if err != nil || len(args) > 0 || strings.Contains(typed, "/") {
		return offers, how
	}
	var names []string
	categories, _ := project.Categories(root)
	for _, name := range categories {
		if name != "" {
			names = append(names, name+"/")
		}
	}
	return append(names, offers...), how
}

// aCategory reports whether the arguments are a category and nothing more, such as "work/".
func aCategory(args []string) bool { return len(args) == 1 && strings.HasSuffix(args[0], "/") }

// matching returns the projects that "proj open" finds with these arguments, and those that match
// elsewhere, see find. A list of everything, or of one category, has the inactive ones only when
// they are wanted, or when a category has no others.
func matching(root string, args []string, inactive bool) (found, elsewhere []project.Project, err error) {
	switch {
	case len(args) == 0:
		found, err = project.Find(root, nil)
	case len(args) == 1 && isPath(args[0]):
		p, err := choose(nil, io.Discard, args)
		if err != nil {
			return nil, nil, err
		}
		if p, err = project.Containing(p); err != nil {
			return nil, nil, err
		}
		if !p.Numbered() {
			return nil, nil, fmt.Errorf("%q is a folder here, and no project", args[0])
		}
		return []project.Project{p}, nil, nil
	default:
		found, elsewhere, _, err = find(root, args)
	}
	if err != nil || inactive || len(args) > 0 && !aCategory(args) {
		return found, elsewhere, err
	}
	active := slices.DeleteFunc(slices.Clone(found), project.Project.Inactive)
	if len(active) > 0 || len(args) == 0 {
		found = active
	}
	return found, elsewhere, nil
}

// table prints projects with an empty line between two categories, and the ones elsewhere under
// a heading of their own.
func table(to io.Writer, found, elsewhere []project.Project) error {
	out := bufio.NewWriter(to)
	const heading = "STATUS"
	width := len(heading)
	for _, p := range slices.Concat(found, elsewhere) {
		width = max(width, ansi.StringWidth(standing(p)))
	}
	line := func(status, name string) {
		fmt.Fprintf(out, "%s%*s  %s\n", status, width-ansi.StringWidth(status), "", name)
	}
	between := ""
	for _, part := range []struct {
		title    string
		projects []project.Project
	}{{"PROJECT", found}, {"IN ANOTHER CATEGORY", elsewhere}} {
		for i, p := range part.projects {
			if i == 0 {
				fmt.Fprint(out, between)
				line(heading, part.title)
			} else if p.Category != part.projects[i-1].Category {
				fmt.Fprintln(out)
			}
			line(standing(p), text.Shown(p.FullName()))
			between = "\n"
		}
	}
	return out.Flush()
}

// columns prints rows as a table, with two spaces between two columns. A column is as wide as its
// widest cell is on the screen, where a Chinese character takes two places and an accent that
// follows its letter takes none.
func columns(to io.Writer, rows [][]string) error {
	var widths []int
	for _, row := range rows {
		for i, cell := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], ansi.StringWidth(cell))
		}
	}
	out := bufio.NewWriter(to)
	for _, row := range rows {
		for i, cell := range row[:len(row)-1] {
			fmt.Fprintf(out, "%s%*s", cell, widths[i]-ansi.StringWidth(cell)+2, "")
		}
		fmt.Fprintln(out, row[len(row)-1])
	}
	return out.Flush()
}

// standing is a project's status as text to show, which says so when the project is inactive.
func standing(p project.Project) string {
	status := text.Shown(p.Status)
	if away, is := errors.AsType[project.InCloud](p.Away); is {
		status = away.Word()
	}
	switch {
	case !p.Inactive():
		return cmp.Or(status, "-")
	case status == "":
		return "inactive"
	}
	return status + ", inactive"
}
