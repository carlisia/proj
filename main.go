// Command proj manages numbered project folders and the Claude Code sessions behind them.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/carlisia/proj/internal/claude"
	"github.com/carlisia/proj/internal/project"
	"github.com/carlisia/proj/internal/rex"
)

func main() {
	root := &cobra.Command{
		Use:          "proj",
		Short:        "Manage project folders and the Claude Code sessions behind them",
		SilenceUsage: true,
	}
	root.AddCommand(newCmd(), recordCmd(), openCmd())
	if root.Execute() != nil {
		os.Exit(1)
	}
}

func newCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "new TITLE",
		Short: "Create the next numbered project folder and print its path",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := project.Root()
			if err != nil {
				return err
			}
			dir, err := project.Create(root, args[0])
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), dir)
			return nil
		},
	}
}

func recordCmd() *cobra.Command {
	var session string
	cmd := &cobra.Command{
		Use:   "record DIR",
		Short: "Record the Claude Code session that wrote the checkpoint in DIR",
		Long: "Record the Claude Code session that wrote the checkpoint in DIR.\n\n" +
			"The session goes into the frontmatter of the project's README.md, where\n" +
			"\"proj open\" finds it. A project without a status becomes active.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if session == "" {
				return errors.New("no session: CLAUDE_CODE_SESSION_ID is empty, so pass --session")
			}
			root, err := project.Root()
			if err != nil {
				return err
			}
			cwd, err := claude.SessionDir(session)
			if err != nil {
				return fmt.Errorf("session %s: %w", session, err)
			}
			if cwd == "" {
				if cwd, err = os.Getwd(); err != nil {
					return err
				}
			}
			readme, err := project.Record(root, args[0], session, cwd)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "recorded session %s (%s) in %s\n", session, cwd, readme)
			return nil
		},
	}
	cmd.Flags().StringVar(&session, "session", os.Getenv("CLAUDE_CODE_SESSION_ID"),
		"Claude Code session ID")
	return cmd
}

func openCmd() *cobra.Command {
	var fresh bool
	cmd := &cobra.Command{
		Use:   "open NUMBER|WORDS|PATH",
		Short: "Reopen a project's Claude Code session, or start a new one from its checkpoint",
		Example: "  proj open 26\n" +
			"  proj open 21 nvim       # number plus part of the title\n" +
			"  proj open 26 --fresh    # new session that reads the checkpoint",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := choose(cmd.InOrStdin(), cmd.ErrOrStderr(), args)
			if err != nil {
				return err
			}
			if fresh {
				return startFresh(cmd.OutOrStdout(), p)
			}
			return resume(cmd.OutOrStdout(), p)
		},
	}
	cmd.Flags().BoolVar(&fresh, "fresh", false, "start a new session from the checkpoint")
	return cmd
}

// choose finds the project the arguments name, and asks when several match.
func choose(in io.Reader, out io.Writer, args []string) (project.Project, error) {
	if len(args) == 1 && strings.ContainsRune(args[0], filepath.Separator) {
		if _, err := os.Stat(args[0]); err != nil {
			return project.Project{}, err
		}
		return project.Load(args[0])
	}
	root, err := project.Root()
	if err != nil {
		return project.Project{}, err
	}
	found, err := project.Find(root, args)
	if err != nil {
		return project.Project{}, err
	}
	query := strings.Join(args, " ")
	switch len(found) {
	case 0:
		return project.Project{}, fmt.Errorf("no project matches %q", query)
	case 1:
		return found[0], nil
	}

	fmt.Fprintf(out, "%d projects match %q:\n", len(found), query)
	for i, p := range found {
		fmt.Fprintf(out, "  %d) %s\n", i+1, p.Name)
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return project.Project{}, errors.New("add a word from the title to pick one")
	}
	fmt.Fprint(out, "Which one? ")
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil {
		return project.Project{}, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || n < 1 || n > len(found) {
		return project.Project{}, fmt.Errorf("not a choice: %q", strings.TrimSpace(line))
	}
	return found[n-1], nil
}

func resume(out io.Writer, p project.Project) error {
	if p.Session == "" {
		if p.Checkpoint == "" {
			return fmt.Errorf("%s has no recorded session and no checkpoint", p.Name)
		}
		return fmt.Errorf("%s has no recorded session; start from the checkpoint with --fresh", p.Name)
	}
	if rex.Available() {
		block, err := rex.FindClaude(p.Session)
		if err != nil {
			return err
		}
		if block != nil {
			if err := rex.Focus(*block); err != nil {
				return err
			}
			fmt.Fprintf(out, "%s is already open; switched to its tab\n", p.Name)
			return nil
		}
	}
	cwd, err := claude.SessionDir(p.Session)
	if errors.Is(err, claude.ErrNoTranscript) {
		return fmt.Errorf("%s: the transcript of session %s is gone; start from the checkpoint with --fresh",
			p.Name, p.Session)
	}
	if err != nil {
		return err
	}
	if cwd == "" {
		cwd = p.Cwd
	}
	return launch(out, p.Name, cwd, []string{"claude", "--resume", p.Session})
}

func startFresh(out io.Writer, p project.Project) error {
	if p.Checkpoint == "" {
		return fmt.Errorf("%s has no checkpoint to start from", p.Name)
	}
	if _, err := os.Stat(p.Checkpoint); err != nil {
		return err
	}
	cwd := p.Cwd
	if cwd == "" && p.Session != "" {
		// Without a transcript the project folder is the best place left to start in.
		cwd, _ = claude.SessionDir(p.Session)
	}
	if cwd == "" {
		cwd = p.Dir
	}
	prompt := fmt.Sprintf("Continue the work checkpointed in %q. Read that file first, "+
		"then the files it points to as you need them.", p.Checkpoint)
	return launch(out, p.Name, cwd, []string{"claude", prompt})
}

// launch runs a command in a new Rex tab, or in this terminal outside Rex.
func launch(out io.Writer, label, cwd string, command []string) error {
	if info, err := os.Stat(cwd); err != nil {
		return fmt.Errorf("the session's directory is not usable: %w", err)
	} else if !info.IsDir() {
		return fmt.Errorf("the session's directory is not a directory: %s", cwd)
	}
	if rex.Available() {
		if err := rex.OpenTab(label, cwd, command); err != nil {
			return err
		}
		fmt.Fprintf(out, "opened %s in a new tab\n", label)
		return nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("run this in a Rex tab or an interactive terminal")
	}
	path, err := exec.LookPath(command[0])
	if err != nil {
		return err
	}
	if err := os.Chdir(cwd); err != nil {
		return err
	}
	return syscall.Exec(path, command, os.Environ())
}
