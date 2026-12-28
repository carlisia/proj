package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/task"
)

// aboutTasks opens the help of "proj task".
const aboutTasks = `Tell the board about work that a session handed to another process.

Claude Code reports its own subagents and background shells, and the board
shows them on the session's card. A worker that something else starts, such
as a script or tmux, is unknown to Claude Code. Report it here, and the card
of the session that started it says "working" while the worker is in a turn.

A task is known by an ID that you choose, such as "fm/api-tests". It is over
after "done", or when the process given as --pid is gone, or when its --ttl
has run out. "run" does all of it around one command.

The session to report to is --parent, or else $PROJ_TASK_PARENT, or else the
Claude Code session that runs the command. "proj task parent" prints it, for
a worker that starts where that environment does not reach, as in tmux:

  tmux new-window "proj task run --parent '$(proj task parent)' -- ./worker.sh"`

func taskCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "task",
		Short: "Tell the board about work that a session handed to another process",
		Long:  aboutTasks,
	}
	cmd.AddCommand(taskRunCmd(), taskStartCmd(), taskSetCmd(), taskDoneCmd(), taskParentCmd(), taskListCmd())
	return cmd
}

// Texts of the flags that several commands have.
const (
	parentFlag = "the session to report to (default $" + task.ParentEnv + ", or the Claude Code that runs this)"
	titleFlag  = "what the board calls the worker"
	stateFlag  = task.States
	noteFlag   = "one line on what it does or waits for"
)

func taskStartCmd() *cobra.Command {
	var parent, title, state, note string
	var pid int
	var ttl time.Duration
	cmd := &cobra.Command{
		Use:   "start ID",
		Short: "Report a worker, or report it again in place of what was reported",
		Args:  cobra.ExactArgs(1),

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := task.CheckID(args[0]); err != nil {
				return err
			}
			if !task.IsState(state) {
				return fmt.Errorf("--state takes %s, not %q", task.States, state)
			}
			if cmd.Flags().Changed("ttl") && ttl <= 0 {
				return fmt.Errorf("--ttl takes a time to come, such as 10m, not %s", ttl)
			}
			p, err := task.ParentHere(parent)
			if err != nil {
				return err
			}
			t := task.Task{ID: args[0], Title: title, State: state, Note: note, Parent: p, Since: time.Now()}
			if ttl > 0 {
				t.Until = t.Since.Add(ttl)
			}
			if cmd.Flags().Changed("pid") {
				if t, err = t.Bound(pid); err != nil {
					return fmt.Errorf("--pid: %w", err)
				}
			}
			store, err := task.Open()
			if err != nil {
				return err
			}
			return report(store, t)
		},
	}
	cmd.Flags().StringVar(&parent, "parent", "", parentFlag)
	cmd.Flags().StringVar(&title, "title", "", titleFlag+" (default the ID)")
	cmd.Flags().StringVar(&state, "state", task.Working, stateFlag)
	cmd.Flags().StringVar(&note, "note", "", noteFlag)
	cmd.Flags().IntVar(&pid, "pid", 0, "the process whose end ends the task")
	cmd.Flags().DurationVar(&ttl, "ttl", 0, "how long the task lasts unless it is reported again, such as 10m")
	cmd.MarkFlagsMutuallyExclusive("pid", "ttl")
	return cmd
}

// report puts a task on record. It first clears away the tasks that are over, and gives the
// tasks that the same Claude Code reported under an earlier session ID the one it has now.
func report(store task.Store, t task.Task) error {
	// Neither is worth failing a report for: the next one does them again.
	_ = store.Sweep()
	_ = store.Follow(t.Parent)
	return store.Put(t)
}

func taskSetCmd() *cobra.Command {
	var title, state, note string
	cmd := &cobra.Command{
		Use:   "set ID",
		Short: "Change what a worker is reported to do",
		Long: "Change what a worker is reported to do.\n\n" +
			"Only what a flag names changes, except that a new state without --note drops\n" +
			"the note, which went with the state before it.",
		Args: cobra.ExactArgs(1),

		ValidArgsFunction: completeTask,
		RunE: func(cmd *cobra.Command, args []string) error {
			changed := cmd.Flags().Changed
			if !changed("state") && !changed("note") && !changed("title") {
				return errors.New("nothing to change: pass --state, --note or --title")
			}
			if changed("state") && !task.IsState(state) {
				return fmt.Errorf("--state takes %s, not %q", task.States, state)
			}
			store, err := task.Open()
			if err != nil {
				return err
			}
			_, err = store.Change(args[0], func(t *task.Task) {
				if changed("state") && t.State != state {
					t.State, t.Note = state, ""
				}
				if changed("note") {
					t.Note = note
				}
				if changed("title") {
					t.Title = title
				}
			})
			if errors.Is(err, task.ErrNone) {
				return fmt.Errorf("no task %q runs; \"proj task list\" names the ones that do", args[0])
			}
			return err
		},
	}
	cmd.Flags().StringVar(&state, "state", "", stateFlag)
	cmd.Flags().StringVar(&note, "note", "", noteFlag)
	cmd.Flags().StringVar(&title, "title", "", titleFlag)
	return cmd
}

func taskDoneCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "done ID",
		Short: "Report a worker as over; one that is not on record is no error",
		Args:  cobra.ExactArgs(1),

		ValidArgsFunction: completeTask,
		RunE: func(_ *cobra.Command, args []string) error {
			store, err := task.Open()
			if err != nil {
				return err
			}
			return store.Drop(args[0])
		},
	}
}

func taskParentCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "parent",
		Short: "Print the session that a worker started here reports to, for --parent",
		Args:  cobra.NoArgs,

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := task.ParentHere("")
			if err == nil {
				fmt.Fprintln(cmd.OutOrStdout(), p)
			}
			return err
		},
	}
}

func taskListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the workers that still run, whatever session they report to",
		Args:  cobra.NoArgs,

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, err := task.Open()
			if err != nil {
				return err
			}
			tasks, err := store.List()
			if err != nil || len(tasks) == 0 {
				return err
			}
			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(table, "ID\tSTATE\tTITLE\tNOTE\tENDS\tPARENT")
			for _, t := range tasks {
				fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\n", t.ID, t.State, t.Title, t.Note, ends(t), t.Parent)
			}
			return table.Flush()
		},
	}
}

// ends says what ends a task besides "proj task done".
func ends(t task.Task) string {
	switch {
	case t.PID > 0 && !t.Until.IsZero():
		return fmt.Sprintf("with process %d, or at %s", t.PID, t.Until.Format(time.TimeOnly))
	case t.PID > 0:
		return "with process " + strconv.Itoa(t.PID)
	case !t.Until.IsZero():
		return "at " + t.Until.Format(time.TimeOnly)
	}
	return "when done"
}

// completeTask offers the IDs of the tasks on record.
func completeTask(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	var offers []string
	if store, err := task.Open(); err == nil && len(args) == 0 {
		tasks, _ := store.List()
		for _, t := range tasks {
			offers = append(offers, t.ID)
		}
	}
	return offers, cobra.ShellCompDirectiveNoFileComp
}

func taskRunCmd() *cobra.Command {
	var parent, id, title string
	cmd := &cobra.Command{
		Use:   "run [flags] -- COMMAND...",
		Short: "Run a worker, reported for as long as it runs",
		Long: "Run a worker, reported for as long as it runs.\n\n" +
			"The command gets $" + task.ParentEnv + ", so that what it starts reports to the same\n" +
			"session, and $" + task.IDEnv + ", so that it can say what it does, as in\n" +
			"\"proj task set \"$" + task.IDEnv + "\" --state idle\". proj ends as the command does.\n\n" +
			"A command that has no session to report to runs all the same, with a note.",
		Example: "  proj task run --title 'api tests' -- ./run-worker.sh",
		Args:    cobra.MinimumNArgs(1),

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			if id == "" {
				id = "run-" + strconv.Itoa(os.Getpid())
			}
			if err := task.CheckID(id); err != nil {
				return err
			}
			p, err := task.ParentHere(parent)
			if err != nil && parent != "" {
				return err
			}
			var store *task.Store
			if err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "proj task: %s is not reported: %v\n", args[0], err)
			} else if opened, err := task.Open(); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "proj task: %s is not reported: %v\n", args[0], err)
			} else {
				store = &opened
			}
			t := task.Task{ID: id, Title: title, State: task.Working, Parent: p}
			if t.Title == "" {
				t.Title = filepath.Base(args[0])
			}
			code, err := runTask(store, t, args, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			if code != 0 {
				exit(code)
			}
			return nil
		},
	}
	// What follows the command's name is the command's own.
	cmd.Flags().SetInterspersed(false)
	cmd.Flags().StringVar(&parent, "parent", "", parentFlag)
	cmd.Flags().StringVar(&id, "id", "", "the task's ID (default one of its own)")
	cmd.Flags().StringVar(&title, "title", "", titleFlag+" (default the command's name)")
	return cmd
}

// exit ends proj with the exit code of the command that "proj task run" ran.
var exit = os.Exit

// passedOn are the signals that "proj task run" hands to its command, so that whoever ends
// proj ends the worker.
var passedOn = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}

// runTask runs a command as a task, and returns the exit code that the command ended with,
// as a shell tells it. The task is on record from the command's start to its end, under the
// command's own process, so that it also ends when proj is killed and the command later
// ends. A nil store keeps no record.
func runTask(store *task.Store, t task.Task, command []string, in io.Reader, out, errs io.Writer) (int, error) {
	worker := exec.Command(command[0], command[1:]...)
	worker.Stdin, worker.Stdout, worker.Stderr = in, out, errs
	worker.Env = append(os.Environ(), task.IDEnv+"="+t.ID)
	if store != nil {
		worker.Env = append(worker.Env, task.ParentEnv+"="+t.Parent.String())
	}
	signals := make(chan os.Signal, len(passedOn))
	signal.Notify(signals, passedOn...)
	defer func() {
		signal.Stop(signals)
		close(signals)
	}()
	if err := worker.Start(); err != nil {
		return 0, err
	}
	go func() {
		for s := range signals {
			_ = worker.Process.Signal(s)
		}
	}()
	if store != nil {
		t.Since = time.Now()
		// A command that has ended already has nothing to report, and one that cannot be
		// reported runs all the same.
		if bound, err := t.Bound(worker.Process.Pid); err == nil {
			if err := report(*store, bound); err != nil {
				fmt.Fprintf(errs, "proj task: %s is not reported: %v\n", command[0], err)
			}
		}
	}
	err := worker.Wait()
	if store != nil {
		_ = store.Drop(t.ID)
	}
	if ended, ok := errors.AsType[*exec.ExitError](err); ok {
		if status, ok := ended.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal()), nil
		}
		return ended.ExitCode(), nil
	}
	return 0, err
}
