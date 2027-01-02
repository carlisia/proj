package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
)

func archiveCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "archive PROJECT",
		Short: "Archive a project, which takes it off the board",
		Long: "Archive a project, which takes it off the board.\n\n" +
			"Its folder moves into the x_Archived of its category. It keeps its number,\n" +
			"title, status, session and checkpoint, and \"proj unarchive\" brings it back.\n" +
			"It does the same as \"x\" on the board. PROJECT is what \"proj open\" takes.",
		Example: "  proj archive 26\n\n" +
			"  # each project that matches\n" +
			"  proj archive --all kiln",
		Args: takes(cobra.MinimumNArgs(1)),
		ValidArgsFunction: func(_ *cobra.Command, args []string, typed string) ([]string, cobra.ShellCompDirective) {
			return completeAmong(func(p project.Project) bool { return !p.Archived() }, args, typed)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return each(cmd, args, all, project.Project.Archived, "is archived already", func(p project.Project) error {
				return relocate(cmd, p, p.CanArchive(), p.Archive, "archived")
			})
		},
	}
	takesAll(cmd, &all)
	return cmd
}

func unarchiveCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "unarchive PROJECT",
		Short: "Bring an archived project back to the board",
		Long: "Bring an archived project back to the board.\n\n" +
			"Its folder moves out of x_Archived, back beside the other projects of its\n" +
			"category. It keeps its number, title, status, session and checkpoint. PROJECT\n" +
			"is what \"proj open\" takes, and \"proj list --archived\" lists the ones there are.",
		Example: "  proj unarchive 26\n\n" +
			"  # each archived project of a category\n" +
			"  proj unarchive --all work/",
		Args: takes(cobra.MinimumNArgs(1)),
		ValidArgsFunction: func(_ *cobra.Command, args []string, typed string) ([]string, cobra.ShellCompDirective) {
			return completeAmong(project.Project.Archived, args, typed)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return each(cmd, args, all, func(p project.Project) bool { return !p.Archived() }, "is not archived", func(p project.Project) error {
				return relocate(cmd, p, p.CanUnarchive(), p.Unarchive, "unarchived")
			})
		},
	}
	takesAll(cmd, &all)
	return cmd
}

// relocate archives or unarchives a project, unless refused says why not, and prints where it is.
func relocate(cmd *cobra.Command, p project.Project, refused error, move func() (project.Project, error), done string) error {
	if refused != nil {
		return refused
	}
	warnOpen(cmd.ErrOrStderr(), p)
	now, err := move()
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s is %s now, in %s\n", now.FullName(), done, now.Dir)
	return nil
}

// takesAll gives a command the option that each has.
func takesAll(cmd *cobra.Command, all *bool) {
	cmd.Flags().BoolVar(all, "all", false, "take every project that matches, and do not ask")
}

// each runs do for the project that the arguments name, or with all for every one that matches. One that
// fails does not stop the others. Those that are there already, where do would put them, are left as they
// are, and already says so of each.
func each(cmd *cobra.Command, args []string, all bool, there func(project.Project) bool, already string, do func(project.Project) error) error {
	notes := cmd.ErrOrStderr()
	found, missed, err := meant(args)
	if err != nil {
		return err
	}
	var todo, done []project.Project
	for _, p := range found {
		if p, err = project.Containing(p); err != nil {
			return err
		}
		if there(p) {
			done = append(done, p)
		} else {
			todo = append(todo, p)
		}
	}
	var failed []error
	switch {
	case all && missed != nil:
		failed = append(failed, fmt.Errorf("projects can be missing here: %w", missed))
	case all:
	case len(todo) == 0:
		if err := unsure(args, done, missed); err != nil {
			return err
		}
	default:
		p, err := one(cmd.InOrStdin(), notes, args, todo, missed, ", or --all for each of them")
		if err != nil {
			return err
		}
		todo = []project.Project{p}
	}
	for _, p := range todo {
		err := p.Away
		if err == nil {
			err = do(p)
		}
		if err != nil && !strings.Contains(err.Error(), p.FullName()) {
			err = fmt.Errorf("%s: %w", p.FullName(), err)
		}
		failed = append(failed, err)
	}
	for _, p := range done {
		if len(todo) == 0 {
			fmt.Fprintln(cmd.OutOrStdout(), p.FullName(), already)
		} else {
			fmt.Fprintln(notes, "note:", p.FullName(), already)
		}
	}
	return errors.Join(failed...)
}
