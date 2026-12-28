package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
)

func newCmd() *cobra.Command {
	var start bool
	cmd := &cobra.Command{
		Use:   "new TITLE",
		Short: "Create the next numbered project folder and print its path",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.New("give the project a title, such as: proj new Website newsletter")
			}
			return nil
		},
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := project.NewRoot()
			if err != nil {
				return err
			}
			title := strings.Join(args, " ")
			dir, err := project.Create(root, title)
			if err != nil {
				return err
			}
			// Looked for once the folder is there, so that of two runs at once, one sees the other.
			if twin, err := project.Titled(root, title, filepath.Base(dir)); err != nil {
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
			return open(cmd.OutOrStdout(), p, false)
		},
	}
	cmd.Flags().BoolVar(&start, "open", false, "open it too, like \"proj open\"")
	return cmd
}
