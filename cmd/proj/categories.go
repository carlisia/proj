package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/text"
)

func categoriesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "categories",
		Short: "List the categories, with how many projects each has",
		Long: "List the categories, with how many projects each has.\n\n" +
			"PROJECTS counts the ones on the board, and ARCHIVED those in the category's\n" +
			"x_Archived. SEEN says \"last\" for the category that the board showed last,\n" +
			"whose projects come first when a command asks which one you mean, and for each\n" +
			"of them when it showed all. When it has shown none of them, that is the first.\n" +
			"Projects beside the categories are \"in no category\". A folder whose name starts\n" +
			"with a dot or an underscore is no category.",
		Example: "  proj categories\n\n" +
			"  # the names alone\n" +
			"  proj categories | awk -F '  +' 'NR > 1 { print $1 }'",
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
				fmt.Fprintln(cmd.ErrOrStderr(), "note: projects can be missing here:", text.Inert(err.Error()))
			}
			if len(tallies) == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), noCategory(root))
				return nil
			}
			// The board has no place for the ones in no category when all of them are archived.
			names, err := project.Categories(root)
			if err != nil {
				return err
			}
			last := lastCategory(names)
			rows := [][]string{{"CATEGORY", "PROJECTS", "ARCHIVED", "SEEN"}}
			for _, t := range tallies {
				seen := "-"
				if t.Category == last || last == project.All && slices.Contains(names, t.Category) {
					seen = "last"
				}
				rows = append(rows, []string{cmp.Or(t.Category, "in no category"), strconv.Itoa(t.Projects), strconv.Itoa(t.Archived), seen})
			}
			return columns(cmd.OutOrStdout(), rows)
		},
	}
}
