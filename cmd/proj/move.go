package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
)

func moveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "move PROJECT CATEGORY",
		Short: "File a project under another category",
		Long: "File a project under another category.\n\n" +
			"The project takes the next free number there, and its folder is renamed. It\n" +
			"keeps its title, status, session and checkpoint. PROJECT is what \"proj open\"\n" +
			"takes.\n\n" +
			"Obsidian does not see this move as its own, so a link that spells out the old\n" +
			"folder breaks. An open session of the project still has the old folder: tell\n" +
			"it the new one.",
		Example: "  proj move 32 work\n" +
			"  proj move work/7 personal",
		Args:              cobra.MinimumNArgs(2),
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
				return errNoCategory
			}
			last := len(args) - 1
			name := strings.TrimSuffix(args[last], "/")
			to, known := spelled(categories, name)
			if !known || to == "" {
				return fmt.Errorf("there is no category %q; there is %s", name, strings.TrimPrefix(strings.Join(categories, ", "), ", "))
			}
			p, err := choose(cmd.InOrStdin(), cmd.ErrOrStderr(), args[:last])
			if err != nil {
				return err
			}
			if p, err = project.Containing(p); err != nil {
				return err
			}
			now, err := p.MoveTo(to)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s is now %s, in %s\n", p.FullName(), now.FullName(), now.Dir)
			return nil
		},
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
		for _, category := range categories {
			if category != "" {
				offers = append(offers, category)
			}
		}
	}
	return offers, cobra.ShellCompDirectiveNoFileComp
}
