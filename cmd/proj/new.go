package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

func newCmd() *cobra.Command {
	var start bool
	var category string
	cmd := &cobra.Command{
		Use:   "new TITLE",
		Short: "Create the next numbered project folder and print its path",
		Long: "Create the next numbered project folder and print its path.\n\n" +
			"With categories, which are folders beside or in place of the projects, it asks\n" +
			"for the one that the project goes into, unless --category names it.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.New("give the project a title, such as: proj new Website newsletter")
			}
			return nil
		},
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := project.Root()
			if err != nil {
				return err
			}
			title := strings.Join(args, " ")
			// Checked before newIn asks for the category, so that no answer is lost.
			if err := project.CheckTitle(title); err != nil {
				_, rest, _ := strings.Cut(title, "/")
				if in, known := categoryOf(root, title); known && project.CheckTitle(rest) == nil {
					return fmt.Errorf("a title has no '/'; for a project in %s: proj new --category %s %s", in, quoted(in), quoted(rest))
				}
				return err
			}
			in, err := newIn(cmd.InOrStdin(), cmd.ErrOrStderr(), root, category)
			if err != nil {
				return err
			}
			dir, err := project.Create(in, title)
			if err != nil {
				return err
			}
			// Looked for once the folder is there, so that of two runs at once, one sees the other.
			if twin, err := project.Titled(root, title, dir); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "note: could not look for the same title: %v\n", err)
			} else if twin != "" {
				fmt.Fprintf(cmd.ErrOrStderr(), "note: %s has the same title\n", twin)
			}
			fmt.Fprintln(cmd.OutOrStdout(), dir)
			if !start {
				return nil
			}
			p, err := project.Load(dir)
			if err != nil {
				return err
			}
			if err := open(cmd.OutOrStdout(), sessions.OpenSessions, p, false); err != nil {
				// The same command again would make a second project.
				return fmt.Errorf("the project is made, and did not open: %w; to open it: proj open %s", err, quoted(argument(root, p)))
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&category, "category", "c", "", "the category that the project goes into")
	_ = cmd.RegisterFlagCompletionFunc("category", func(cmd *cobra.Command, _ []string, typed string) ([]string, cobra.ShellCompDirective) {
		return completeMove(cmd, []string{""}, typed)
	})
	cmd.Flags().BoolVar(&start, "open", false, "open it too, like \"proj open\"")
	return cmd
}
