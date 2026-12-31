package main

import (
	"cmp"
	"fmt"
	"slices"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/project"
)

func categoriesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "categories",
		Short: "List the categories, with how many projects each has",
		Long: "List the categories, with how many projects each has.\n\n" +
			"PROJECTS counts the ones on the board, and INACTIVE those in the category's\n" +
			"x_inActive. SEEN says \"last\" for the category that the board showed last,\n" +
			"where a bare number such as 26 is looked for, and for each of them when it\n" +
			"showed all. When it has shown none of them, that is the first. Projects beside\n" +
			"the categories are \"in no category\". A folder whose name starts with a dot or an\n" +
			"underscore is no category.",
		Example: "  proj categories\n" +
			"  proj categories | awk -F '  +' 'NR > 1 { print $1 }'    # the names alone",
		Args: takes(cobra.NoArgs),

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := project.Root()
			if err != nil {
				return err
			}
			tallies, err := project.Tallies(root)
			if err != nil && len(tallies) == 0 {
				return err
			}
			if err != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "note: projects can be missing here:", claude.Inert(err.Error()))
			}
			if len(tallies) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), noCategory(root))
				return nil
			}
			// The board has no place for the ones in no category when all of them are inactive.
			names, err := project.Categories(root)
			if err != nil {
				return err
			}
			last := lastCategory(names)
			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(table, "CATEGORY\tPROJECTS\tINACTIVE\tSEEN")
			for _, t := range tallies {
				seen := "-"
				if t.Category == last || last == project.All && slices.Contains(names, t.Category) {
					seen = "last"
				}
				fmt.Fprintf(table, "%s\t%d\t%d\t%s\n", cmp.Or(t.Category, "in no category"), t.Projects, t.Inactive, seen)
			}
			return table.Flush()
		},
	}
}
