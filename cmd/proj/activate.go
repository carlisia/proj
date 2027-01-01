package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
)

func activateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "activate PROJECT",
		Short: "Make an inactive project active again",
		Long: "Make an inactive project active again.\n\n" +
			"Its folder moves out of x_inActive, back beside the other projects of its\n" +
			"category, and the board shows it again. It keeps its number, title, status,\n" +
			"session and checkpoint. PROJECT is what \"proj open\" takes, and\n" +
			"\"proj list --inactive\" lists the ones there are.",
		Example: "  proj activate 26\n\n" +
			"  # in a category that the board did not show last\n" +
			"  proj activate work/26",
		Args:              takes(cobra.MinimumNArgs(1)),
		ValidArgsFunction: completeInactive,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := choose(cmd.InOrStdin(), cmd.ErrOrStderr(), args)
			if err != nil {
				return err
			}
			if p, err = project.Containing(p); err != nil {
				return err
			}
			if err := p.CanActivate(); err != nil {
				return err
			}
			warnOpen(cmd.ErrOrStderr(), p)
			now, err := p.Activate()
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s is active again, in %s\n", now.FullName(), now.Dir)
			return nil
		},
	}
}

// completeInactive offers the full names of the inactive projects.
func completeInactive(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	var offers []string
	if root, err := project.Root(); err == nil && len(args) == 0 {
		project.WaitForCloud(false) // names are enough here
		defer project.WaitForCloud(true)
		all, _ := project.Find(root, nil)
		for _, p := range all {
			if p.Inactive() {
				offers = append(offers, p.FullName())
			}
		}
	}
	return offers, cobra.ShellCompDirectiveNoFileComp
}
