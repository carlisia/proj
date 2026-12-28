package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/skills"
)

func skillCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Print the /proj skill for Claude Code",
	}
	cmd.AddCommand(skillShowCmd())
	return cmd
}

func skillShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Print the /proj skill",
		Long:  "Print the /proj skill that this proj has built in, without installing it.",
		Args:  cobra.NoArgs,

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprint(cmd.OutOrStdout(), skills.Proj)
			return err
		},
	}
}
