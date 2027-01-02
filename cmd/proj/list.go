package main

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/text"
)

func listCmd() *cobra.Command {
	var archived, noArchived, paths, null bool
	var in, statuses []string
	cmd := &cobra.Command{
		Use:   "list [CATEGORY/|NUMBER|WORDS|PATH]",
		Short: "List the projects, or the ones that match",
		Long: "List the projects, or the ones that match, by category and with their status.\n\n" +
			"Without arguments that is every project, and else it is what \"proj open\" finds\n" +
			"with the same arguments. --category lists one category, or several with a comma\n" +
			"between them, and words are then looked for in those alone. Archived projects\n" +
			"are listed too, unless --no-archived leaves them out. --status takes the names\n" +
			"of the columns on the board, also several.\n\n" +
			"STATUS is \"-\" for a project without one, or whose README.md cannot be read. It\n" +
			"is \"in iCloud\" for one whose README.md did not arrive from there in time, and\n" +
			"\"cloud drive\" for one that is still on another cloud drive.\n\n" +
			"With --paths there is one line for each project, with the full path of its\n" +
			"folder and nothing else, for a program to read. With -0 too, each path ends with\n" +
			"a NUL and not with the line, as \"xargs -0\" reads them.",
		Example: "  proj list\n\n" +
			"  # two categories\n" +
			"  proj list --category work,research\n\n" +
			"  # what you are working on\n" +
			"  proj list --status active,waiting --no-archived\n\n" +
			"  # number plus part of the title\n" +
			"  proj list 21 nvim\n\n" +
			"  # the archived ones alone\n" +
			"  proj list --archived\n\n" +
			"  proj list --paths -0 | xargs -0 du -sh",
		ValidArgsFunction: func(_ *cobra.Command, args []string, typed string) ([]string, cobra.ShellCompDirective) {
			return completeList(in, func(p project.Project) bool {
				return (!noArchived || !p.Archived()) && (!archived || p.Archived()) && (len(statuses) == 0 || inColumn(p, statuses))
			}, args, typed)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			out, notes := cmd.OutOrStdout(), cmd.ErrOrStderr()
			if null && !paths {
				return errors.New("-0 is for the paths of the projects, so write --paths too")
			}
			for _, status := range statuses {
				if !slices.Contains(board.Columns(), strings.ToLower(status)) {
					return fmt.Errorf("there is no status %q; there is %s", status, strings.Join(board.Columns(), ", "))
				}
			}
			root, err := project.Root()
			if err != nil {
				return err
			}
			if len(in) > 0 {
				categories, err := project.Categories(root)
				if err != nil {
					return err
				}
				for i, name := range in {
					if in[i], err = existing(root, named(categories), name); err != nil {
						return err
					}
				}
			}
			if paths && len(statuses) == 0 { // no README.md says the path
				project.WaitForCloud(false)
				defer project.WaitForCloud(true)
			}
			found, missed, err := matching(root, args, in)
			if err != nil {
				return err
			}
			if missed != nil {
				fmt.Fprintln(notes, "note: projects can be missing here:", text.Inert(missed.Error()))
			}
			if len(found) == 0 {
				return none(notes, root, args, in)
			}
			if archived || noArchived {
				found = slices.DeleteFunc(found, func(p project.Project) bool { return p.Archived() == noArchived })
				if len(found) == 0 && archived {
					fmt.Fprintln(notes, "note: no project that matches is archived; without --archived they are listed")
				} else if len(found) == 0 {
					fmt.Fprintln(notes, "note: only archived projects match; without --no-archived they are listed")
				}
				if len(found) == 0 {
					return nil
				}
			}
			if len(statuses) > 0 {
				found = slices.DeleteFunc(found, func(p project.Project) bool {
					err := p.Away
					if err == nil && p.Status == "" { // also one whose README.md cannot be read
						_, err = project.Load(p.Dir)
					}
					if err != nil {
						fmt.Fprintf(notes, "note: %s is left out, because its status is not known: %s\n", text.Inert(p.FullName()), text.Inert(err.Error()))
					}
					return err != nil || !inColumn(p, statuses)
				})
				if len(found) == 0 {
					fmt.Fprintln(notes, "note: no project that matches has the status", strings.ToLower(strings.Join(statuses, ", ")))
					return nil
				}
			}
			if paths {
				end := "\n"
				if null {
					end = "\x00"
				}
				for _, p := range found {
					if text.Shown(p.Dir) != p.Dir {
						fmt.Fprintf(notes, "note: %s is left out: its path has characters that are not text\n", text.Inert(p.FullName()))
						continue
					}
					if _, err := fmt.Fprint(out, p.Dir, end); err != nil {
						return err
					}
				}
				return nil
			}
			away := slices.DeleteFunc(slices.Clone(found), func(p project.Project) bool {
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
			return table(out, found)
		},
	}
	cmd.Flags().StringSliceVarP(&in, "category", "c", nil, "list the projects of these categories alone, as in work,research")
	_ = cmd.RegisterFlagCompletionFunc("category", func(cmd *cobra.Command, _ []string, typed string) ([]string, cobra.ShellCompDirective) {
		return completeMove(cmd, []string{""}, typed)
	})
	cmd.Flags().StringSliceVar(&statuses, "status", nil, "list the projects of these columns of the board alone, as in active,waiting")
	_ = cmd.RegisterFlagCompletionFunc("status", cobra.FixedCompletions(board.Columns(), cobra.ShellCompDirectiveNoFileComp))
	cmd.Flags().BoolVar(&noArchived, "no-archived", false, "leave the archived projects out")
	cmd.Flags().BoolVar(&archived, "archived", false, "list the archived projects alone")
	cmd.MarkFlagsMutuallyExclusive("no-archived", "archived")
	cmd.Flags().BoolVar(&paths, "paths", false, "print the path of each folder instead, one on a line")
	cmd.Flags().BoolVarP(&null, "null", "0", false, "with --paths, end each path with a NUL instead")
	return cmd
}

// inColumn reports whether the board has a project in one of these columns, as the user types them.
func inColumn(p project.Project, columns []string) bool {
	return slices.ContainsFunc(columns, func(name string) bool { return strings.EqualFold(name, board.Column(p.Status)) })
}

// none says that the list is empty. That is an error only for arguments that match nothing: a workspace
// and a category can have no projects.
func none(notes io.Writer, root string, args, in []string) error {
	if category, known := categoryOf(root, strings.Join(args, " ")); known && aCategory(args) {
		args, in = nil, []string{category}
	}
	switch {
	case len(args) == 0 && len(in) > 0:
		fmt.Fprintln(notes, "note: no projects in", text.Inert(strings.Join(in, ", ")))
		return nil
	case len(args) == 0:
		fmt.Fprintln(notes, text.Inert(nothing(root, args).Error()))
		return nil
	case len(in) > 0:
		return fmt.Errorf("no project matches %q in %s", strings.Join(args, " "), strings.Join(in, ", "))
	case len(args) == 1 && isFolder(args[0]) && isCategory(root, args[0]):
		return fmt.Errorf("no project matches %q; %s", args[0], listsCategory(args[0]))
	}
	return nothing(root, args)
}

// listsCategory says how to list a category, whatever the current folder has under its name.
func listsCategory(name string) string {
	return fmt.Sprintf("%q is a category, so run: proj list --category %s", name, quoted(name))
}

// completeList offers the categories, as "work/", and then those of the projects that completeProject
// offers that are wanted. With --category it offers no project of another one, and no category.
func completeList(in []string, wanted func(project.Project) bool, args []string, typed string) ([]string, cobra.ShellCompDirective) {
	if len(in) == 0 && isPath(typed) {
		return nil, cobra.ShellCompDirectiveDefault
	}
	root, err := project.Root()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	categories, _ := project.Categories(root)
	categories = named(categories)
	var among []string
	for _, name := range in {
		category, err := existing(root, categories, name)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		among = append(among, category)
	}
	offers, how := completeAmong(wanted, args, typed, among...)
	if len(args) > 0 || strings.Contains(typed, "/") || len(in) > 0 {
		return offers, how
	}
	var names []string
	for _, name := range categories {
		names = append(names, name+"/")
	}
	return append(names, offers...), how
}

// aCategory reports whether the arguments are a category and nothing more, such as "work/".
func aCategory(args []string) bool { return len(args) == 1 && strings.HasSuffix(args[0], "/") }

// matching returns the projects that "proj open" finds with these arguments, or those of them in some
// categories, where no argument is a path whatever the current folder has under that name. missed is as
// in find.
func matching(root string, args, in []string) (found []project.Project, missed, err error) {
	if len(args) == 1 && len(in) == 0 && isPath(args[0]) {
		p, err := choose(nil, io.Discard, args)
		if err != nil {
			return nil, nil, err
		}
		if p, err = project.Containing(p); err != nil {
			return nil, nil, err
		}
		if !p.Numbered() {
			if name := filepath.Base(p.Dir); project.Same(filepath.Dir(p.Dir), root) && isCategory(root, name) {
				return nil, nil, fmt.Errorf("%q is a folder here, and no project; %s", args[0], listsCategory(name))
			}
			return nil, nil, fmt.Errorf("%q is a folder here, and no project", args[0])
		}
		return []project.Project{p}, nil, nil
	}
	found, missed = find(root, args, in...)
	switch {
	case missed == nil || len(found) > 0:
		return found, missed, nil
	case len(args) == 0:
		return nil, nil, missed
	}
	return nil, nil, noMatch(args, missed)
}

// table prints projects with an empty line between two categories.
func table(to io.Writer, found []project.Project) error {
	out := bufio.NewWriter(to)
	const heading = "STATUS"
	width := len(heading)
	for _, p := range found {
		width = max(width, ansi.StringWidth(standing(p)))
	}
	line := func(status, name string) {
		fmt.Fprintf(out, "%s%*s  %s\n", status, width-ansi.StringWidth(status), "", name)
	}
	line(heading, "PROJECT")
	for i, p := range found {
		if i > 0 && p.Category != found[i-1].Category {
			fmt.Fprintln(out)
		}
		line(standing(p), text.Shown(p.FullName()))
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

// standing is a project's status as text to show, which says so when the project is archived.
func standing(p project.Project) string {
	status := text.Shown(p.Status)
	if away, is := errors.AsType[project.InCloud](p.Away); is {
		status = away.Word()
	}
	switch {
	case !p.Archived():
		return cmp.Or(status, "-")
	case status == "":
		return "archived"
	}
	return status + ", archived"
}
