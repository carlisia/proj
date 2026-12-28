// Command proj manages numbered project folders and the Claude Code sessions behind them.
package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"uuid"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/rex"
	"github.com/carlisia/rex-proj/internal/task"
)

func main() {
	root := &cobra.Command{
		Use:          "proj",
		Short:        "Manage project folders and the Claude Code sessions behind them",
		Long:         about,
		SilenceUsage: true,
	}
	// Go stamps the version: the tag of a release, or one made from the commit of any other build.
	if info, ok := debug.ReadBuildInfo(); ok {
		root.Version = info.Main.Version
	}
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return fmt.Errorf("%w\n\n%s takes:\n%s", err, cmd.CommandPath(), strings.TrimRight(cmd.Flags().FlagUsages(), "\n"))
	})
	root.AddCommand(newCmd(), recordCmd(), openCmd(), boardCmd(), taskCmd())
	if root.Execute() != nil {
		os.Exit(1)
	}
}

// about opens the help of proj, above the commands, which cobra lists by itself.
const about = `proj - project folders and Claude Code sessions on a kanban board

Manages numbered project folders and the Claude Code sessions that work on them.
A project is a plain folder for any type of file. Built for the Rex terminal.

Requirements:
  - macOS or Linux
  - Claude Code, to open projects; other coding agents are not supported

Optional:
  - Rex, for live sessions, alerts and plan usage
  - Git, to clear "commit ready" on the board once you commit

Environment:
  VAULT_MAIN   Directory that holds "01 Projects" (required)
  PROJ_NOTIFY  Command the board runs when a session needs you

Files:
  $VAULT_MAIN/01 Projects/             Folders named "P-<number> <title>"
  $VAULT_MAIN/01 Projects/x_inActive/  Inactive ones: not on the board, but
                                       "proj open" finds them
  <project>/README.md                  The only project file proj writes:
                                       status, rank, session and checkpoint`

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

func recordCmd() *cobra.Command {
	var session string
	cmd := &cobra.Command{
		Use:   "record [NUMBER|WORDS|PATH]",
		Short: "Make this Claude Code session the one that \"proj open\" resumes",
		Long: "Make this Claude Code session the one that \"proj open\" resumes.\n\n" +
			"The session goes into the frontmatter of the project's README.md. A project\n" +
			"without a status becomes active. A path also makes the README.md in that\n" +
			"folder the checkpoint that \"proj open --fresh\" starts from. Outside Claude\n" +
			"Code a path sets only that.",
		ValidArgsFunction: completeProject,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := project.Root()
			if err != nil {
				return err
			}
			if session == "" {
				// A checkpoint needs no session, so a plain terminal can set one.
				if len(args) == 1 && isPath(args[0]) {
					p, err := project.SetCheckpoint(root, folder(args[0]))
					if err == nil {
						fmt.Fprintf(cmd.OutOrStdout(), "%s starts from the checkpoint %s; its session is as it was\n", p.Name, p.Checkpoint)
					}
					return err
				}
				return fmt.Errorf("no session here: in the Claude Code session to record, type \"! proj %s\" or have Claude run it; or pass --session",
					strings.Join(append([]string{"record"}, args...), " "))
			}
			if session == "none" {
				return unlink(cmd, args)
			}
			if strings.ContainsAny(session, `/\`) {
				return fmt.Errorf("%q is a path, and a session ID has none; give the ID alone", session)
			}
			cwd, err := claude.SessionDir(session)
			if errors.Is(err, claude.ErrNoTranscript) {
				// Claude Code saves a session at its first message, and names it before.
				return fmt.Errorf("session %s: %w; a new session is saved at its first message, so send it one and record again", session, err)
			}
			if err != nil {
				return fmt.Errorf("session %s: %w", session, err)
			}
			if cwd == "" {
				if cwd, err = os.Getwd(); err != nil {
					return err
				}
			}
			var readme string
			if len(args) != 1 || !isPath(args[0]) {
				p, err := choose(cmd.InOrStdin(), cmd.ErrOrStderr(), args)
				if err != nil {
					return err
				}
				readme, err = p.SetSession(session, cwd, resumable)
				if err != nil {
					return err
				}
			} else if readme, err = project.Record(root, folder(args[0]), session, cwd, resumable); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "recorded session %s (%s) in %s\n", session, cwd, readme)
			describe(cmd.OutOrStdout(), root, filepath.Dir(readme))
			return nil
		},
	}
	cmd.Flags().StringVar(&session, "session", os.Getenv("CLAUDE_CODE_SESSION_ID"),
		"Claude Code session ID, or \"none\" to unlink the project")
	// Without this the shell would offer file names.
	_ = cmd.RegisterFlagCompletionFunc("session", cobra.FixedCompletions(
		[]string{"none\tunlink the project from its session"}, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

// unlink leaves the project that the arguments name without a session.
func unlink(cmd *cobra.Command, args []string) error {
	if len(args) == 1 {
		args = []string{folder(args[0])}
	}
	p, err := choose(cmd.InOrStdin(), cmd.ErrOrStderr(), args)
	if err != nil {
		return err
	}
	if p, err = project.Containing(p); err != nil {
		return err
	}
	if p.Session != "" {
		if err := p.ClearSession(); err != nil {
			return err
		}
		if p, err = project.Load(p.Dir); err != nil {
			return err
		}
	}
	if p.Session != "" {
		fmt.Fprintf(cmd.OutOrStdout(), "%s now resumes session %s, the last one under Sessions in its README.md\n", p.Name, p.Session)
		return nil
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s has no session now\n", p.Name)
	return nil
}

// describe says what a project's README.md holds after a record, so that nobody has to read it
// to find out. What it cannot tell it leaves out, because the record itself is done.
func describe(out io.Writer, root, dir string) {
	p, err := project.Load(dir)
	if err != nil {
		return
	}
	checkpoint := "none"
	if rel, err := filepath.Rel(p.Dir, p.Checkpoint); err == nil {
		checkpoint = rel
	}
	fmt.Fprintf(out, "%s: status %s, checkpoint %s\n", p.Name, p.Status, checkpoint)
	all, err := project.Find(root, nil)
	if err != nil {
		return
	}
	name := p.Name
	if !slices.ContainsFunc(all, func(o project.Project) bool { return project.Same(o.Dir, p.Dir) }) {
		name = p.Dir
		fmt.Fprintf(out, "this is not a project in %s: only \"proj open PATH\" finds it\n", root)
	}
	for _, o := range all {
		if o.Session == p.Session && !project.Same(o.Dir, p.Dir) {
			fmt.Fprintf(out, "%s resumes this session too\n", o.Name)
		}
	}
	if p.Previous != "" && p.Previous != p.Session && resumable(p.Previous) {
		fmt.Fprintf(out, "to go back to the session before it: proj record %q --session %s\n", name, p.Previous)
	} else if p.Previous == "" {
		fmt.Fprintf(out, "to unlink it: proj record %q --session none\n", name)
	}
}

// resumable reports whether Claude Code may still hold a session's transcript.
func resumable(session string) bool {
	_, err := claude.SessionDir(session)
	return !errors.Is(err, claude.ErrNoTranscript)
}

func openCmd() *cobra.Command {
	var fresh bool
	cmd := &cobra.Command{
		Use:   "open [NUMBER|WORDS|PATH]",
		Short: "Reopen a project's Claude Code session, or start a new one from its checkpoint",
		Example: "  proj open 26\n" +
			"  proj open 21 nvim       # number plus part of the title\n" +
			"  proj open 26 --fresh    # new session that reads the checkpoint\n" +
			"  proj open               # pick from the list",
		ValidArgsFunction: completeProject,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := choose(cmd.InOrStdin(), cmd.ErrOrStderr(), args)
			if err != nil {
				return err
			}
			// A folder inside a project is a checkpoint to start from, and has no session to resume.
			if !fresh {
				if p, err = project.Containing(p); err != nil {
					return err
				}
			}
			if err := open(cmd.OutOrStdout(), p, fresh); err != nil {
				return err
			}
			// Opening it twice can switch to the session that the first time started.
			if now, err := project.Load(p.Dir); err != nil || !fresh || p.Session == "" || now.Session == p.Session {
				return nil
			}
			if _, err := claude.SessionDir(p.Session); err == nil {
				fmt.Fprintf(cmd.OutOrStdout(), "to go back to the session before it: proj record %q --session %s\n", p.Name, p.Session)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&fresh, "fresh", false, "start a new session from the checkpoint")
	return cmd
}

// folder returns the folder that a path names, also through the README.md in it.
func folder(path string) string {
	if info, err := os.Stat(path); err == nil && !info.IsDir() && filepath.Base(path) == "README.md" {
		return filepath.Dir(path)
	}
	return path
}

func isPath(arg string) bool {
	return arg == "." || arg == ".." || strings.ContainsRune(arg, filepath.Separator)
}

// completeProject offers the names of projects, without the inactive ones, or after the first
// argument the words in the titles that are left. The shell narrows them down to what is typed.
func completeProject(_ *cobra.Command, args []string, typed string) ([]string, cobra.ShellCompDirective) {
	if isPath(typed) {
		return nil, cobra.ShellCompDirectiveDefault
	}
	root, err := project.Root()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var offers []string
	if len(args) == 0 {
		found, _ := project.Current(root)
		// Inactive projects are offered too once what is typed is in no other name.
		if !slices.ContainsFunc(found, func(p project.Project) bool {
			return strings.Contains(strings.ToLower(p.Name), strings.ToLower(typed))
		}) {
			found, _ = project.Find(root, nil)
		}
		// Like on the board, the newest comes first unless a rank says otherwise.
		slices.SortStableFunc(found, func(a, b project.Project) int {
			return cmp.Or(cmp.Compare(b.Rank, a.Rank), cmp.Compare(b.Name, a.Name))
		})
		for _, p := range found {
			offers = append(offers, p.Name)
		}
	} else {
		// Words from the title help only while they tell projects apart.
		if found, _ := project.Find(root, args); len(found) > 1 {
			for _, p := range found {
				offers = append(offers, strings.Fields(p.Name)[1:]...)
			}
		}
	}
	return offers, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveKeepOrder
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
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
	question := fmt.Sprintf("%d projects match %q:", len(found), strings.Join(args, " "))
	if len(args) == 0 {
		question = "Projects:"
		found = slices.DeleteFunc(found, project.Project.Inactive)
	}
	all, err := project.Find(root, nil)
	if err != nil {
		return project.Project{}, err
	}
	switch {
	case len(all) == 0:
		return project.Project{}, fmt.Errorf("no projects in %s; \"proj new TITLE\" makes one", root)
	case len(found) == 0 && len(args) == 0:
		return project.Project{}, fmt.Errorf("every project in %s is inactive; name one to open it", root)
	case len(found) == 0 && len(args) == 1 && isFolder(args[0]):
		return project.Project{}, fmt.Errorf("no project matches %q; for the folder of that name here, write %q", args[0], "./"+args[0])
	case len(found) == 0:
		return project.Project{}, fmt.Errorf("no project matches %q; \"proj open\" lists them", strings.Join(args, " "))
	case len(found) == 1 && len(args) > 0:
		return found[0], nil
	}

	lines := bufio.NewReader(in)
	for {
		fmt.Fprintln(out, question)
		list(out, found)
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return project.Project{}, errors.New("add a word from the title to pick one")
		}
		fmt.Fprint(out, "Which one? ")
		line, err := lines.ReadString('\n')
		if err != nil {
			return project.Project{}, err
		}
		picked := pick(found, strings.Fields(line))
		if len(picked) == 1 {
			return picked[0], nil
		}
		question = "Answer with a number or a word from the title:"
		if len(picked) > 1 {
			found = picked
		}
	}
}

// Up to this many projects are listed with their place, which one digit then picks.
const places = 9

func list(out io.Writer, found []project.Project) {
	for i, p := range found {
		line := "  " + p.Name
		if len(found) <= places {
			line = fmt.Sprintf("  %d) %s", i+1, p.Name)
		}
		if p.Inactive() {
			line += " (inactive)"
		}
		fmt.Fprintln(out, line)
	}
}

// pick returns the listed projects that an answer names, by place, number or words.
func pick(found []project.Project, answer []string) []project.Project {
	if len(answer) == 0 {
		return nil
	}
	if n, err := strconv.Atoi(answer[0]); err == nil && len(answer) == 1 && len(found) <= places && n >= 1 && n <= len(found) {
		return found[n-1 : n]
	}
	var picked []project.Project
	for _, p := range found {
		if p.Matches(answer) {
			picked = append(picked, p)
		}
	}
	return picked
}

func boardCmd() *cobra.Command {
	var once, float bool
	var notify string
	cmd := &cobra.Command{
		Use:   "board",
		Short: "Show the open sessions in a list, and the projects as a kanban board",
		Args:  cobra.NoArgs,

		ValidArgsFunction: cobra.NoFileCompletions,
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
				if notify != "" {
					env["PROJ_NOTIFY"] = notify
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
			panes := new(rex.Watcher)
			defer panes.Close()
			if rex.Available() {
				opts.Panes = panes.ClaudePanes
				if store, err := task.Open(); err == nil {
					opts.Panes = func() (map[string]rex.Pane, error) {
						found, err := panes.ClaudePanes()
						return withTasks(store, found), err
					}
				}
				opts.Activity = new(claude.Reader).Activity
				opts.Committed = new(commits).committed
				opts.Limits = claude.ReadLimits
				opts.RefreshLimits = claude.RefreshLimits
				if notify != "" {
					opts.Notify = oneNotifier(func(n board.Notice) error { return runNotify(notify, n) })
				}
				if cache, err := os.UserCacheDir(); err == nil {
					opts.SeenFile = filepath.Join(cache, "proj", "seen.json")
				}
				opts.Open = func(p project.Project, fresh bool) (string, error) {
					var out strings.Builder
					err := open(&out, p, fresh)
					if err != nil {
						// On the board the command is a key.
						err = errors.New(strings.ReplaceAll(err.Error(), freshAdvice(p), "the f key starts a new one"))
					}
					return strings.TrimSpace(out.String()), err
				}
			}
			choice, err := board.Run(opts)
			if err != nil || choice == nil {
				return err
			}
			panes.Close()
			return open(cmd.OutOrStdout(), choice.Project, choice.Fresh)
		},
	}
	cmd.Flags().BoolVar(&once, "once", false, "close the board after opening a session or a project")
	cmd.Flags().StringVar(&notify, "notify", os.Getenv("PROJ_NOTIFY"),
		"shell command to run when a session starts to need you (default $PROJ_NOTIFY)")
	cmd.Flags().BoolVarP(&float, "float", "f", false, "show the board over the current Rex tab, or hide it when it is there")
	return cmd
}

// withTasks adds to each pane the work that its session handed to processes that Claude Code
// does not run, as the task store has it, after what Claude Code itself reports. A task goes
// to the pane where the Claude Code that it was reported from runs, and else to the pane of
// the session that it was reported for, which can be open elsewhere by now. A task whose
// session is not open is on no pane.
func withTasks(store task.Store, panes map[string]rex.Pane) map[string]rex.Pane {
	tasks, err := store.List()
	if err != nil {
		// The sessions themselves are worth showing without them.
		return panes
	}
	for _, t := range tasks {
		session, open := sessionOf(t.Parent, panes)
		if !open {
			continue
		}
		pane := panes[session]
		pane.Tasks = append(pane.Tasks, rex.Task{Name: t.Name(), State: t.State, Note: t.Note, Since: t.Since})
		panes[session] = pane
		// A clear gives the session another ID, and resuming it another pane and process.
		// The record takes what the session has now, so that the next such change finds it.
		_ = store.Rehome(t.ID, t.Parent, t.Parent.Moved(session, pane.ID, pane.PID))
	}
	return panes
}

// sessionOf returns the session of the pane that a task's parent runs in.
func sessionOf(parent task.Parent, panes map[string]rex.Pane) (session string, open bool) {
	for session, pane := range panes {
		if parent.In(pane.ID, pane.PID) {
			return session, true
		}
	}
	_, open = panes[parent.Session]
	return parent.Session, open && parent.Session != ""
}

// oneNotifier returns give for one board at a time: the first that has a notice to give, and
// after it has closed the next that does. Every board that is up sees the same sessions, so
// without it each of them would give the same notice.
func oneNotifier(give func(board.Notice) error) func(board.Notice) error {
	var (
		mu   sync.Mutex
		turn *os.File
	)
	return func(n board.Notice) error {
		mu.Lock()
		if turn == nil {
			held, err := lock.Try("notify")
			if err != nil {
				mu.Unlock()
				return err
			}
			turn = held
		}
		mine := turn != nil
		mu.Unlock()
		if !mine {
			return nil
		}
		return give(n)
	}
}

// notifyLimit is how long the command of a notice may run.
const notifyLimit = 20 * time.Second

// runNotify runs the user's command for a notice, in a shell. The notice is in the command's
// environment, and not in its text, so that no word of a session reaches the shell as code.
func runNotify(command string, n board.Notice) error { return notifyWithin(notifyLimit, command, n) }

func notifyWithin(limit time.Duration, command string, n board.Notice) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	// What the shell started, such as curl, holds the output open after the shell is gone.
	// It is in a process group with the shell, and ends with it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	cmd.Env = append(os.Environ(),
		"PROJ_NOTIFY_NAME="+n.Name,
		"PROJ_NOTIFY_STATE="+n.State,
		"PROJ_NOTIFY_TEXT="+n.Text,
		"PROJ_NOTIFY_COUNT="+strconv.Itoa(n.Count),
	)
	out, err := cmd.CombinedOutput()
	switch {
	case ctx.Err() != nil:
		return fmt.Errorf("notify: no answer in %s", limit)
	case err != nil:
		return fmt.Errorf("notify: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func open(out io.Writer, p project.Project, fresh bool) error {
	if p.Dir != "" {
		// The board can hold a project as it was some seconds ago.
		if now, ok := p.Renamed(); ok {
			p = now
		}
		if _, err := os.Stat(p.Dir); err != nil {
			return err
		}
		var err error
		if p, err = project.Load(p.Dir); err != nil {
			return err
		}
	}
	if rex.Available() {
		if switched, err := switchToStarting(out, p, fresh); switched || err != nil {
			return err
		}
	}
	if fresh {
		return startFresh(out, p, "")
	}
	return resume(out, p)
}

// switchToStarting switches to the tab that a project was opened in a moment ago, if Claude
// Code still runs there, and reports whether it did. Rex may not list that session yet. When
// Claude Code ended there, or a fresh session is wanted beside a resumed one, the way is clear
// for another tab.
func switchToStarting(out io.Writer, p project.Project, fresh bool) (bool, error) {
	note, err := lock.Claimed(claimName(p), startup)
	if err != nil || note == "" {
		return false, err
	}
	pane, wasFresh := strings.CutPrefix(note, freshNote)
	if !fresh || wasFresh {
		if switched, err := rex.FocusRunning(pane); err != nil {
			return false, fmt.Errorf("%s was just opened, but its tab could not be shown: %w", p.Name, err)
		} else if switched {
			fmt.Fprintf(out, "%s was just opened; switched to its tab\n", p.Name)
			return true, nil
		}
	}
	return false, lock.Release(claimName(p), note)
}

// freshNote marks the pane of a fresh session in the note of a claim.
const freshNote = "fresh "

// claimName is what keeps a project, or a session without one, from being opened twice.
func claimName(p project.Project) string { return "open " + cmp.Or(p.Dir, p.Session) }

func resume(out io.Writer, p project.Project) error {
	if p.Session == "" {
		// Any other folder, such as a repository, gets no session and no frontmatter unasked.
		if !p.Numbered() {
			return fmt.Errorf("%s is not a numbered project and has no recorded session", p.Name)
		}
		if err := startFresh(out, p, ""); err != nil {
			return err
		}
		fmt.Fprintln(out, "(its first recorded session)")
		return nil
	}
	err := resumeSession(out, p, p.Session, "")
	if errors.Is(err, claude.ErrNoTranscript) && p.Previous != "" {
		err = resumeSession(out, p, p.Previous,
			fmt.Sprintf("This is the session before %s, which has no transcript.", p.Session))
	}
	if errors.Is(err, claude.ErrNoTranscript) && p.Numbered() {
		err = startFresh(out, p, fmt.Sprintf("This is a new session, because session %s has no transcript.", p.Session))
	}
	if errors.Is(err, claude.ErrNoTranscript) {
		return fmt.Errorf("%s: the transcript of session %s is gone; %s",
			p.Name, p.Session, freshAdvice(p))
	}
	return err
}

// resumeSession switches to a session's tab, or resumes the session when it has none. The note
// is for launch.
func resumeSession(out io.Writer, p project.Project, session, note string) error {
	if rex.Available() {
		panes, err := rex.ClaudePanes()
		if err != nil {
			return fmt.Errorf("cannot tell whether the session is open: %w", err)
		}
		if pane, open := panes[session]; open {
			err := rex.Focus(pane)
			if err == nil {
				fmt.Fprintf(out, "%s is already open; switched to its tab\n", p.Name)
				if note != "" {
					fmt.Fprintln(out, note)
				}
				return nil
			}
			// A tab that closed since Rex listed it leaves the session as one that is not open.
			if !errors.Is(err, rex.ErrClosed) {
				return err
			}
		}
	}
	cwd, err := claude.SessionDir(session)
	if err != nil {
		return err
	}
	if cwd == "" {
		cwd = p.Cwd
	}
	return launch(out, p, cwd, note, []string{"claude", "--resume", session}, nil)
}

// freshAdvice says how to go on without the recorded session.
func freshAdvice(p project.Project) string {
	return fmt.Sprintf("proj open %q --fresh starts a new one", p.Name)
}

// startFresh records a new session as the one to resume, and starts it from the project's
// checkpoint if there is one. Recording comes first, so that no session runs without it. When the
// start then fails, "proj open" goes back to the session before it.
func startFresh(out io.Writer, p project.Project, note string) error {
	if p.Checkpoint == "" && !p.Numbered() {
		return fmt.Errorf("%s is not a numbered project and has no checkpoint to start from", p.Name)
	}
	if p.Checkpoint != "" {
		if _, err := os.Stat(p.Checkpoint); err != nil {
			return fmt.Errorf("the checkpoint is not usable: %w; set another with \"proj record PATH\"", err)
		}
	}
	cwd := p.Cwd
	if cwd == "" && p.Session != "" {
		// Without a transcript the project folder is the best place left to start in.
		cwd, _ = claude.SessionDir(p.Session)
	}
	if info, err := os.Stat(cwd); err != nil || !info.IsDir() {
		if cwd != "" {
			note = strings.TrimSpace(fmt.Sprintf("%s\n%s is gone, so this starts in the project folder.", note, cwd))
		}
		cwd = p.Dir
	}
	root, err := project.Root()
	if err != nil {
		return err
	}
	session := uuid.New().String()
	command, start := []string{"claude", "--session-id", session}, p.Dir
	if p.Checkpoint != "" {
		start = filepath.Dir(p.Checkpoint)
		command = append(command, fmt.Sprintf("Continue the work checkpointed in %q. Read that file first, "+
			"then the files it points to as you need them.", p.Checkpoint))
	}
	return launch(out, p, cwd, note, command, func() error {
		_, err := project.Record(root, start, session, cwd, resumable)
		return err
	})
}

// startup is how long a new tab gets to show up in Rex as a Claude Code session. Until then,
// opening the project again would start a second one.
const startup = 15 * time.Second

// launch runs a command for a project in a new Rex tab, or in this terminal outside Rex. It
// first calls before, which records a fresh session, unless it is nil.
func launch(out io.Writer, p project.Project, cwd, note string, command []string, before func() error) error {
	if info, err := os.Stat(cwd); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("its session ran in a folder that is gone; %s (%s)", freshAdvice(p), cwd)
		}
		return fmt.Errorf("the session's directory is not usable: %w; %s", err, freshAdvice(p))
	} else if !info.IsDir() {
		return fmt.Errorf("the session's directory is not a directory: %s", cwd)
	}
	if rex.Available() {
		err := lock.Claim(claimName(p), startup)
		if taken, ok := errors.AsType[lock.Taken](err); ok {
			return fmt.Errorf("%s was opened %.0f seconds ago and its tab may still be starting; try again in %.0f seconds",
				p.Name, taken.Ago.Seconds(), math.Ceil(taken.Left.Seconds()))
		}
		if err != nil {
			return err
		}
		if before != nil {
			if err := before(); err != nil {
				_ = lock.Release(claimName(p), "")
				return err
			}
		}
		pane, err := rex.OpenTab(p.Name, cwd, note, command)
		if err != nil {
			// The claim stays, because Rex can fail to answer after it made the tab.
			return fmt.Errorf("%w; if no tab appeared, try again in %.0f seconds", err, startup.Seconds())
		}
		claim := pane
		if before != nil {
			claim = freshNote + pane
		}
		// Without the note, opening the project again has to wait until the claim ends.
		_ = lock.Note(claimName(p), claim)
		if err := rex.Show(pane); err != nil {
			return fmt.Errorf("opened %s in a new tab; %w", p.Name, err)
		}
		fmt.Fprintf(out, "opened %s in a new tab\n", p.Name)
		if note != "" {
			fmt.Fprintln(out, note)
		}
		return nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("run this in a Rex tab or an interactive terminal")
	}
	path, err := exec.LookPath(command[0])
	if err != nil {
		return fmt.Errorf("opening a project needs Claude Code: %w", err)
	}
	if err := os.Chdir(cwd); err != nil {
		return err
	}
	if before != nil {
		if err := before(); err != nil {
			return err
		}
	}
	if note != "" {
		fmt.Fprintf(out, "%s\n\n", note)
	}
	return syscall.Exec(path, command, os.Environ())
}

// committed reports whether a repository that Claude worked in has had a commit of the
// offered title since. An offer with no title is made by any commit where the session was. It
// is false when git cannot tell.
func committed(c claude.Commit) bool { return committedBy(committedIn, c) }

// committedBy is committed, with in to tell of one repository.
func committedBy(in func(repo string, c claude.Commit) bool, c claude.Commit) bool {
	if c.At.IsZero() {
		return false
	}
	dirs := []string{c.Dir}
	if c.Title != claude.Untitled {
		dirs = append(dirs, c.Worked...)
	}
	var repos []string
	for _, dir := range dirs {
		if repo := repository(dir); repo != "" && !slices.Contains(repos, repo) {
			repos = append(repos, repo)
		}
	}
	return slices.ContainsFunc(repos, func(repo string) bool { return in(repo, c) })
}

// repository returns the closest directory with a .git, from dir up, and is empty when there
// is none. It finds the main folder from inside a worktree there that has been removed.
func repository(dir string) string {
	for filepath.IsAbs(dir) {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	return ""
}

// commits answers committed for the same offers again and again. It asks git about a
// repository when the history of what is checked out there has changed since its last answer,
// and when that answer is older than keepAnswer, for what changes a branch from elsewhere.
type commits struct {
	known map[offer]answer
	ask   func(repo string, c claude.Commit) bool // committedIn when nil
}

type offer struct {
	repo, title string
	at          time.Time
}

type answer struct {
	made  bool
	when  time.Time
	moved fs.FileInfo // the log of HEAD at the time; nil when there is none to go by
}

// keepAnswer is how long an answer of git holds while the repository's history is as it was.
const keepAnswer = time.Minute

func (k *commits) committed(c claude.Commit) bool { return committedBy(k.committedIn, c) }

func (k *commits) committedIn(repo string, c claude.Commit) bool {
	asked := offer{repo, c.Title, c.At}
	moved := headLog(repo)
	last, known := k.known[asked]
	if known && moved != nil && last.moved != nil && time.Since(last.when) < keepAnswer &&
		moved.Size() == last.moved.Size() && moved.ModTime().Equal(last.moved.ModTime()) {
		return last.made
	}
	if k.known == nil || len(k.known) >= 256 {
		k.known = map[offer]answer{}
	}
	ask := k.ask
	if ask == nil {
		ask = committedIn
	}
	made := ask(repo, c)
	k.known[asked] = answer{made, time.Now(), moved}
	return made
}

// headLog returns the file where git notes every commit, checkout and reset of what is checked
// out in a repository, or nil when there is none.
func headLog(repo string) fs.FileInfo {
	git := filepath.Join(repo, ".git")
	// In a worktree, .git is a file that names the folder.
	if link, err := os.ReadFile(git); err == nil {
		dir, ok := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir: ")
		if !ok {
			return nil
		}
		if git = dir; !filepath.IsAbs(git) {
			git = filepath.Join(repo, git)
		}
	}
	info, err := os.Stat(filepath.Join(git, "logs", "HEAD"))
	if err != nil {
		return nil
	}
	return info
}

// committedIn is committed for one repository.
func committedIn(repo string, c claude.Commit) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	since := "--since=" + c.At.Format(time.RFC3339)
	subjects, err := exec.CommandContext(ctx, "git", "-C", repo, "log", since, "--format=%s").Output()
	if err != nil {
		return false
	}
	for subject := range strings.Lines(string(subjects)) {
		if c.Title == claude.Untitled || strings.Join(strings.Fields(subject), " ") == c.Title {
			return true
		}
	}
	return false
}
