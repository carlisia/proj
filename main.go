// Command proj manages numbered project folders and the Claude Code sessions behind them.
package main

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"uuid"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/carlisia/proj/internal/board"
	"github.com/carlisia/proj/internal/claude"
	"github.com/carlisia/proj/internal/lock"
	"github.com/carlisia/proj/internal/project"
	"github.com/carlisia/proj/internal/rex"
)

func main() {
	root := &cobra.Command{
		Use:          "proj",
		Short:        "Manage project folders and the Claude Code sessions behind them",
		SilenceUsage: true,
	}
	root.AddCommand(newCmd(), recordCmd(), openCmd(), boardCmd())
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
		Use:   "record NUMBER|WORDS|PATH",
		Short: "Make this Claude Code session the one that \"proj open\" resumes",
		Long: "Make this Claude Code session the one that \"proj open\" resumes.\n\n" +
			"The session goes into the frontmatter of the project's README.md. A project\n" +
			"without a status becomes active. A path also makes the README.md in that\n" +
			"folder the checkpoint that \"proj open --fresh\" starts from.",
		Args: cobra.MinimumNArgs(1),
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
			var readme string
			if len(args) > 1 || !isPath(args[0]) {
				p, err := choose(cmd.InOrStdin(), cmd.ErrOrStderr(), args)
				if err != nil {
					return err
				}
				readme, err = p.SetSession(session, cwd)
				if err != nil {
					return err
				}
			} else if readme, err = project.Record(root, args[0], session, cwd); err != nil {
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
			return open(cmd.OutOrStdout(), p, fresh)
		},
	}
	cmd.Flags().BoolVar(&fresh, "fresh", false, "start a new session from the checkpoint")
	return cmd
}

func isPath(arg string) bool {
	return arg == "." || arg == ".." || strings.ContainsRune(arg, filepath.Separator)
}

// choose finds the project the arguments name, and asks when several match.
func choose(in io.Reader, out io.Writer, args []string) (project.Project, error) {
	if len(args) == 1 && isPath(args[0]) {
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

func boardCmd() *cobra.Command {
	var once, float bool
	cmd := &cobra.Command{
		Use:   "board",
		Short: "Show the projects as a kanban board",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if float {
				if !rex.Available() {
					return errors.New("--float needs a Rex terminal")
				}
				self, err := os.Executable()
				if err != nil {
					return err
				}
				// Without a value here, the pane's own shell may still have one.
				env := map[string]string{}
				if vault := os.Getenv("VAULT_MAIN"); vault != "" {
					env["VAULT_MAIN"] = vault
				}
				return rex.Float("Projects", []string{self, "board", "--once"}, env)
			}
			root, err := project.Root()
			if err != nil {
				return err
			}

			opts := board.Options{
				Load: func() ([]project.Project, error) { return project.Current(root) },
				Once: once,
			}
			if rex.Available() {
				opts.Panes = rex.ClaudePanes
				opts.Activity = new(claude.Reader).Activity
				opts.Open = func(p project.Project, fresh bool) (string, error) {
					var out strings.Builder
					err := open(&out, p, fresh)
					return strings.TrimSpace(out.String()), err
				}
			}
			choice, err := board.Run(opts)
			if err != nil || choice == nil {
				return err
			}
			return open(cmd.OutOrStdout(), choice.Project, choice.Fresh)
		},
	}
	cmd.Flags().BoolVar(&once, "once", false, "close the board after opening a project")
	cmd.Flags().BoolVarP(&float, "float", "f", false, "show the board over the current Rex tab, or hide it when it is there")
	return cmd
}

func open(out io.Writer, p project.Project, fresh bool) error {
	if p.Dir != "" {
		// The board can hold a project as it was some seconds ago.
		if _, err := os.Stat(p.Dir); err != nil {
			return err
		}
		var err error
		if p, err = project.Load(p.Dir); err != nil {
			return err
		}
	}
	if fresh {
		return startFresh(out, p)
	}
	return resume(out, p)
}

func resume(out io.Writer, p project.Project) error {
	if p.Session == "" {
		if p.Checkpoint == "" {
			return fmt.Errorf("%s has no recorded session and no checkpoint", p.Name)
		}
		return fmt.Errorf("%s has no recorded session; start from the checkpoint with --fresh", p.Name)
	}
	err := resumeSession(out, p, p.Session)
	if errors.Is(err, claude.ErrNoTranscript) && p.Previous != "" {
		if err = resumeSession(out, p, p.Previous); err == nil {
			fmt.Fprintf(out, "(the one before session %s, which has no transcript)\n", p.Session)
		}
	}
	if errors.Is(err, claude.ErrNoTranscript) {
		return fmt.Errorf("%s: the transcript of session %s is gone; start from the checkpoint with --fresh",
			p.Name, p.Session)
	}
	return err
}

// resumeSession switches to a session's tab, or resumes the session when it has none.
func resumeSession(out io.Writer, p project.Project, session string) error {
	if rex.Available() {
		panes, err := rex.ClaudePanes()
		if err != nil {
			return fmt.Errorf("cannot tell whether the session is open: %w", err)
		}
		if pane, open := panes[session]; open {
			if err := rex.Focus(pane); err != nil {
				return err
			}
			fmt.Fprintf(out, "%s is already open; switched to its tab\n", p.Name)
			return nil
		}
	}
	cwd, err := claude.SessionDir(session)
	if err != nil {
		return err
	}
	if cwd == "" {
		cwd = p.Cwd
	}
	return launch(out, p, cwd, []string{"claude", "--resume", session}, nil)
}

// startFresh records a new session as the one to resume, and starts it from the project's
// checkpoint. Recording comes first, so that no session runs without being recorded. When the
// start then fails, "proj open" goes back to the session before it.
func startFresh(out io.Writer, p project.Project) error {
	if p.Checkpoint == "" {
		return fmt.Errorf("%s has no checkpoint to start from", p.Name)
	}
	if _, err := os.Stat(p.Checkpoint); err != nil {
		return fmt.Errorf("the checkpoint is not usable: %w; set another with \"proj record PATH\"", err)
	}
	cwd := p.Cwd
	if cwd == "" && p.Session != "" {
		// Without a transcript the project folder is the best place left to start in.
		cwd, _ = claude.SessionDir(p.Session)
	}
	if info, err := os.Stat(cwd); err != nil || !info.IsDir() {
		if cwd != "" {
			fmt.Fprintf(out, "%s is gone, so this starts in the project folder\n", cwd)
		}
		cwd = p.Dir
	}
	prompt := fmt.Sprintf("Continue the work checkpointed in %q. Read that file first, "+
		"then the files it points to as you need them.", p.Checkpoint)
	root, err := project.Root()
	if err != nil {
		return err
	}
	session := uuid.New().String()
	return launch(out, p, cwd, []string{"claude", "--session-id", session, prompt}, func() error {
		_, err := project.RecordFresh(root, filepath.Dir(p.Checkpoint), session, cwd, func(old string) bool {
			_, err := claude.SessionDir(old)
			return !errors.Is(err, claude.ErrNoTranscript)
		})
		return err
	})
}

// startup is how long a new tab gets to show up in Rex as a Claude Code session. Until then,
// opening the project again would start a second one.
const startup = 15 * time.Second

// launch runs a command for a project in a new Rex tab, or in this terminal outside Rex. It
// calls before, unless that is nil, right before the command starts.
func launch(out io.Writer, p project.Project, cwd string, command []string, before func() error) error {
	if before == nil {
		before = func() error { return nil }
	}
	if info, err := os.Stat(cwd); err != nil {
		return fmt.Errorf("the session's directory is not usable: %w; start from the checkpoint with --fresh", err)
	} else if !info.IsDir() {
		return fmt.Errorf("the session's directory is not a directory: %s", cwd)
	}
	if rex.Available() {
		giveBack, err := lock.Claim("open "+cmp.Or(p.Dir, p.Session), startup)
		var taken lock.Taken
		if errors.As(err, &taken) {
			return fmt.Errorf("%s was opened %.0f seconds ago and its tab may still be starting; try again in %.0f seconds",
				p.Name, taken.Ago.Seconds(), math.Ceil(taken.Left.Seconds()))
		}
		if err != nil {
			return err
		}
		if err := before(); err != nil {
			giveBack()
			return err
		}
		if err := rex.OpenTab(p.Name, cwd, command); err != nil {
			// The claim stays, because Rex can fail to answer after it made the tab.
			return fmt.Errorf("%w; if no tab appeared, try again in %.0f seconds", err, startup.Seconds())
		}
		fmt.Fprintf(out, "opened %s in a new tab\n", p.Name)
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
	if err := before(); err != nil {
		return err
	}
	return syscall.Exec(path, command, os.Environ())
}
