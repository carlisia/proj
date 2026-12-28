package main

import (
	"cmp"
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
)

func categoriesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "categories",
		Short: "List the categories, with how many projects each has",
		Long: "List the categories, with how many projects each has.\n\n" +
			"PROJECTS counts the ones on the board, and INACTIVE those in the category's\n" +
			"x_inActive. SEEN says \"last\" for the category that the board showed last,\n" +
			"where a bare number such as 26 is looked for. When it has shown none of them,\n" +
			"that is the first. Projects beside the categories are \"in no category\".",
		Example: "  proj categories\n" +
			"  proj categories | awk -F '  +' 'NR > 1 { print $1 }'    # the names alone",
		Args: cobra.NoArgs,

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := project.Root()
			if err != nil {
				return err
			}
			tallies, err := project.Tallies(root)
			if err != nil {
				return err
			}
			if len(tallies) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), errNoCategory)
				return nil
			}
			// The board has no place for the ones in no category when all of them are inactive.
			var names []string
			for _, t := range tallies {
				if t.Category != "" || t.Projects > 0 {
					names = append(names, t.Category)
				}
			}
			last := lastCategory(names)
			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(table, "CATEGORY\tPROJECTS\tINACTIVE\tSEEN")
			for _, t := range tallies {
				seen := "-"
				if t.Category == last {
					seen = "last"
				}
				fmt.Fprintf(table, "%s\t%d\t%d\t%s\n", cmp.Or(t.Category, "in no category"), t.Projects, t.Inactive, seen)
			}
			return table.Flush()
		},
	}
}
