package main

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

func newCmd() *cobra.Command {
	var start, reuse bool
	var category string
	cmd := &cobra.Command{
		Use:   "new TITLE",
		Short: "Create the next numbered project folder and print its path",
		Long: "Create the next numbered project folder and print its path.\n\n" +
			"With categories, which are folders beside or in place of the projects, it asks\n" +
			"for the one that the project goes into, unless --category names it. A title that\n" +
			"another project there has gets a number at its end, as in \"nvim 2\". With --reuse\n" +
			"it makes none then, and prints the path of that project.",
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
				// Named, for a loop that makes a project for each line of a list.
				return fmt.Errorf("%q: %w", title, err)
			}
			in, err := newIn(cmd.InOrStdin(), cmd.ErrOrStderr(), root, category)
			if err != nil {
				return err
			}
			dir, found := "", false
			if reuse {
				dir, found, err = project.Reuse(in, title)
			} else {
				dir, err = project.Create(in, title)
			}
			if err != nil {
				return err
			}
			if found {
				p := project.Project{Name: filepath.Base(dir), Dir: dir, Category: strings.Trim(strings.TrimPrefix(in, root), "/")}
				there := "is there already"
				if p.Archived() {
					there += " and is archived"
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "note: %s %s, so no project was made\n", p.FullName(), there)
			} else if note, err := sameTitle(root, title, dir); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "note: could not look for the same title: %v\n", err)
			} else if note != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), note)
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
				if found {
					return err
				}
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
	cmd.Flags().BoolVar(&reuse, "reuse", false, "take the project there that has this title, if there is one")
	cmd.Flags().BoolVar(&start, "open", false, "open it too, like \"proj open\"")
	return cmd
}

// sameTitle returns a note on another project with the title that was asked for, when there is one, and
// on the title that the new project in dir got for that.
func sameTitle(root, title, dir string) (string, error) {
	// Looked for once the folder is there, so that of two runs at once, one sees the other.
	twin, err := project.Titled(root, title, dir)
	if _, got, _ := strings.Cut(filepath.Base(dir), " "); got != strings.TrimSpace(title) {
		return fmt.Sprintf("note: %s has the same title, so this one is %q", cmp.Or(twin, "another project"), got), nil
	}
	if twin == "" {
		return "", err
	}
	return "note: " + twin + " has the same title", nil
}
