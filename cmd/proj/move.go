package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/integrations/terminal/rex"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

func moveCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "move PROJECT CATEGORY",
		Short: "File a project under another category",
		Long: "File a project under another category.\n\n" +
			"The project takes the next free number there, and its folder is renamed. It\n" +
			"keeps its title, status, session and checkpoint. PROJECT is what \"proj open\"\n" +
			"takes. One in no category is not moved: put its folder into a category yourself,\n" +
			"where it keeps its number.\n\n" +
			"The links to its notes are not rewritten, so a link that spells out the old\n" +
			"folder breaks. An open session of the project still has the old folder: tell\n" +
			"it the new one. In Rex the command first says when the session is open, and\n" +
			"then moves the project all the same.",
		Example: "  proj move 32 work\n" +
			"  proj move work/7 personal\n\n" +
			"  # each project that matches\n" +
			"  proj move --all kiln personal",
		Args:              takes(cobra.MinimumNArgs(2)),
		ValidArgsFunction: completeMove,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := project.Root()
			if err != nil {
				return err
			}
			categories, err := project.Categories(root)
			if err != nil {
				return err
			}
			if len(categories) == 0 {
				return noCategory(root)
			}
			last := len(args) - 1
			name := strings.TrimSuffix(args[last], "/")
			to, known := spelled(root, categories, name)
			if !known || to == "" {
				return fmt.Errorf("there is no category %q; there is %s", name, strings.Join(named(categories), ", "))
			}
			there := func(p project.Project) bool { return all && p.Category == to }
			return each(cmd, args[:last], all, there, "is in "+to+" already", func(p project.Project) error {
				if err := p.CanMoveTo(to); err != nil {
					return err
				}
				warnOpen(cmd.ErrOrStderr(), p)
				now, err := p.MoveTo(to)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s is now %s, in %s\n", p.FullName(), now.FullName(), now.Dir)
				if _, title, _ := strings.Cut(now.Name, " "); title != "" {
					if twin, _ := project.Titled(root, title, now.Dir); strings.HasPrefix(twin, to+"/") {
						fmt.Fprintf(cmd.ErrOrStderr(), "note: %s has the same title\n", twin)
					}
				}
				return nil
			})
		},
	}
	takesAll(cmd, &all)
	return cmd
}

// warnOpen says when a project's session is open, because one that writes to the old folder
// after a move makes that folder again. Outside Rex nothing shows which sessions are open.
func warnOpen(out io.Writer, p project.Project) {
	if p.Session == "" || !rex.Available() {
		return
	}
	sessions, err := sessions.OpenSessions()
	if err != nil {
		fmt.Fprintf(out, "note: cannot tell whether its session is open: %v\n", err)
	} else if _, open := sessions[p.Session]; open {
		fmt.Fprintln(out, "Its session is open and keeps the old folder: tell it the new one.")
	}
}

// completeMove offers projects for the first argument, and categories after it.
func completeMove(cmd *cobra.Command, args []string, typed string) ([]string, cobra.ShellCompDirective) {
	if len(args) == 0 {
		return completeProject(cmd, args, typed)
	}
	var offers []string
	if root, err := project.Root(); err == nil {
		categories, _ := project.Categories(root)
		offers = named(categories)
	}
	return offers, cobra.ShellCompDirectiveNoFileComp
}
