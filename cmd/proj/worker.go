package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/worker"
)

// aboutWorkers opens the help of "proj worker".
const aboutWorkers = `Tell the board about work that a session handed to another process.

Claude Code reports its own subagents and background shells, and the board
shows them with their session. A worker that something else starts, such as a
script or tmux, is unknown to Claude Code. Report it here, and the session that
started it says "working" while the worker is in a turn.

A worker is known by an ID that you choose, such as "fm/api-tests". It is over
after "done", or when the process given as --pid is gone, or when its --ttl
has run out. "run" does all of it around one command.

The session to report to is --parent, or else $PROJ_WORKER_PARENT, or else the
Claude Code session that runs the command. "proj worker parent" prints it, for
a worker that starts where that environment does not reach, as in tmux:

  tmux new-window \
    "proj worker run --parent '$(proj worker parent)' -- ./worker.sh"`

func workerCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "worker",
		Short: "Tell the board about work that a session handed to another process",
		Long:  aboutWorkers,
	}
	cmd.AddCommand(workerRunCmd(), workerStartCmd(), workerSetCmd(), workerDoneCmd(), workerParentCmd(), workerListCmd())
	// None of these takes a file, which the shell would offer. A command without the flag refuses it.
	for _, sub := range cmd.Commands() {
		for _, flag := range []string{"parent", "id", "title", "note", "model", "pid", "ttl"} {
			_ = sub.RegisterFlagCompletionFunc(flag, cobra.NoFileCompletions)
		}
	}
	return cmd
}

// Texts of the flags that several commands have.
const (
	parentFlag = "the session to report to, such as session:ID (default $" + worker.ParentEnv + ", or the Claude Code that runs this)"
	titleFlag  = "what the board calls the worker"
	stateFlag  = worker.States
	noteFlag   = "one line on what it does or waits for"
	modelFlag  = "the model that the worker runs on, by the name to show, such as 'Opus 5.6'"
)

func workerStartCmd() *cobra.Command {
	var parent, title, state, note, model string
	var pid int
	var ttl time.Duration
	cmd := &cobra.Command{
		Use:   "start ID",
		Short: "Report a worker, or report it again in place of what was reported",
		Args:  takes(cobra.ExactArgs(1)),

		ValidArgsFunction: cobra.NoFileCompletions,
		// It runs before cobra looks at the two, whose own error names them as a group of flags.
		PreRunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("pid") && cmd.Flags().Changed("ttl") {
				return errors.New("pass --pid or --ttl, not both: a worker ends with its process, or when its time has run out")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := worker.CheckID(args[0]); err != nil {
				return err
			}
			if !worker.IsState(state) {
				return fmt.Errorf("--state takes %s, not %q", worker.States, state)
			}
			if cmd.Flags().Changed("ttl") && ttl <= 0 {
				return fmt.Errorf("--ttl takes a time to come, such as 10m, not %s", ttl)
			}
			p, err := worker.ParentHere(parent)
			if err != nil {
				return err
			}
			w := worker.Worker{ID: args[0], Title: title, State: state, Note: note, Model: model, Parent: p, Since: time.Now()}
			w.Changed = w.Since
			if ttl > 0 {
				w.Until = w.Since.Add(ttl)
			}
			if cmd.Flags().Changed("pid") {
				if w, err = w.Bound(pid); err != nil {
					return fmt.Errorf("--pid: %w", err)
				}
			}
			store, err := worker.Open()
			if err != nil {
				return err
			}
			_, err = store.Report(w, current(parent))
			return err
		},
	}
	cmd.Flags().StringVar(&parent, "parent", "", parentFlag)
	cmd.Flags().StringVar(&title, "title", "", titleFlag+" (default the ID)")
	cmd.Flags().StringVar(&state, "state", worker.Working, stateFlag)
	cmd.Flags().StringVar(&note, "note", "", noteFlag)
	cmd.Flags().StringVar(&model, "model", "", modelFlag)
	cmd.Flags().IntVar(&pid, "pid", 0, "the process whose end ends the worker")
	cmd.Flags().DurationVar(&ttl, "ttl", 0, "how long the worker lasts unless it is reported again, such as 10m or 72h")
	cmd.MarkFlagsMutuallyExclusive("pid", "ttl")
	completeState(cmd)
	return cmd
}

// current reports whether the session to report to, with named for --parent, is the one that
// its Claude Code has now. ParentEnv keeps the one from when the worker around this process was
// started, and the user can have cleared the conversation since.
func current(named string) bool { return named != "" || os.Getenv(worker.ParentEnv) == "" }

func workerSetCmd() *cobra.Command {
	var title, state, note string
	var ttl time.Duration
	cmd := &cobra.Command{
		Use:   "set ID",
		Short: "Change what a worker is reported to do",
		Long: "Change what a worker is reported to do.\n\n" +
			"Only what a flag names changes, except that a new state without --note drops\n" +
			"the note, which went with the state before it. --ttl counts from now, and is\n" +
			"not for a worker that ends with its process.",
		Args: takes(cobra.ExactArgs(1)),

		ValidArgsFunction: completeWorker,
		RunE: func(cmd *cobra.Command, args []string) error {
			changed := cmd.Flags().Changed
			if !changed("state") && !changed("note") && !changed("title") && !changed("ttl") {
				return errors.New("nothing to change: pass --state, --note, --title or --ttl")
			}
			if changed("ttl") && ttl <= 0 {
				return fmt.Errorf("--ttl takes a time to come, such as 10m, not %s", ttl)
			}
			if changed("state") && !worker.IsState(state) {
				return fmt.Errorf("--state takes %s, not %q", worker.States, state)
			}
			if args[0] == "" {
				return errors.New("the ID is empty; $" + worker.IDEnv + " has one only in what \"proj worker run\" started")
			}
			store, err := worker.Open()
			if err != nil {
				return err
			}
			hasProcess := false
			_, err = store.Change(args[0], func(w *worker.Worker) {
				if hasProcess = changed("ttl") && w.PID != 0; hasProcess {
					return
				}
				if changed("ttl") {
					w.Until = time.Now().Add(ttl)
				}
				if changed("state") && w.State != state {
					w.State, w.Note, w.Changed = state, "", time.Now()
				}
				if changed("note") {
					w.Note = note
				}
				if changed("title") {
					w.Title = title
				}
			})
			if errors.Is(err, worker.ErrNone) {
				return fmt.Errorf("no worker %q runs: it is over, or was never reported; \"proj worker start\" reports it, and \"proj worker list\" names the ones that run", args[0])
			}
			if err == nil && hasProcess {
				return fmt.Errorf("worker %q ends with its process, so it takes no --ttl; nothing was changed", args[0])
			}
			return err
		},
	}
	cmd.Flags().StringVar(&state, "state", "", stateFlag)
	cmd.Flags().StringVar(&note, "note", "", noteFlag)
	cmd.Flags().StringVar(&title, "title", "", titleFlag)
	cmd.Flags().DurationVar(&ttl, "ttl", 0, "how long the worker lasts from now, such as 10m or 72h")
	completeState(cmd)
	return cmd
}

// completeState offers the states for --state, where the shell would offer file names.
func completeState(cmd *cobra.Command) {
	_ = cmd.RegisterFlagCompletionFunc("state", cobra.FixedCompletions(
		[]string{worker.Working, worker.Blocked, worker.Idle}, cobra.ShellCompDirectiveNoFileComp))
}

func workerDoneCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "done ID",
		Short: "Report a worker as over; one that is not on record is no error",
		Args:  takes(cobra.ExactArgs(1)),

		ValidArgsFunction: completeWorker,
		RunE: func(_ *cobra.Command, args []string) error {
			store, err := worker.Open()
			if err != nil {
				return err
			}
			return store.Drop(args[0])
		},
	}
}

func workerParentCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "parent",
		Short: "Print the session a worker started here reports to, for --parent",
		Args:  takes(cobra.NoArgs),

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := worker.ParentHere("")
			if err == nil {
				fmt.Fprintln(cmd.OutOrStdout(), p)
			}
			return err
		},
	}
}

func workerListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the workers that still run, whatever session they report to",
		Args:  takes(cobra.NoArgs),

		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, err := worker.Open()
			if err != nil {
				return err
			}
			workers, unread := store.List()
			if len(workers) == 0 {
				if unread == nil {
					fmt.Fprintln(cmd.ErrOrStderr(), "no worker runs")
				}
				return unread
			}
			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(table, "ID\tSTATE\tTITLE\tNOTE\tENDS\tPARENT")
			for _, w := range workers {
				fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\n", w.ID, w.State, w.Title, w.Note, ends(w), w.Parent)
			}
			return errors.Join(table.Flush(), unread)
		},
	}
}

// ends says what ends a worker besides "proj worker done".
func ends(w worker.Worker) string {
	// The record has the time zone of whoever reported the worker.
	at := w.Until.Local()
	until := at.Format(time.TimeOnly)
	if today := time.Now().Format(time.DateOnly); at.Format(time.DateOnly) != today {
		until = at.Format(time.DateTime)
	}
	switch {
	case w.PID > 0 && !w.Until.IsZero():
		return fmt.Sprintf("with process %d, or at %s", w.PID, until)
	case w.PID > 0:
		return "with process " + strconv.Itoa(w.PID)
	case !w.Until.IsZero():
		return "at " + until
	}
	return "when done"
}

// completeWorker offers the IDs of the workers on record.
func completeWorker(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	var offers []string
	if store, err := worker.Open(); err == nil && len(args) == 0 {
		workers, _ := store.List()
		for _, w := range workers {
			offers = append(offers, w.ID)
		}
	}
	return offers, cobra.ShellCompDirectiveNoFileComp
}

func workerRunCmd() *cobra.Command {
	var parent, id, title, model string
	cmd := &cobra.Command{
		Use:   "run [flags] -- COMMAND...",
		Short: "Run a worker, reported for as long as it runs",
		Long: "Run a worker, reported for as long as it runs.\n\n" +
			"The command gets $" + worker.ParentEnv + ", so that what it starts reports to the same\n" +
			"session, and $" + worker.IDEnv + ", so that it can say what it does, as in\n" +
			"\"proj worker set \"$" + worker.IDEnv + "\" --state idle\". It runs in the place of proj,\n" +
			"as the same process, so it gets the signals and ends with its own exit code.\n\n" +
			"A command that has no session to report to runs all the same, with a note.",
		Example: "  proj worker run --title 'api tests' -- ./run-worker.sh",
		Args:    takes(cobra.MinimumNArgs(1)),

		RunE: func(cmd *cobra.Command, args []string) error {
			if id == "" {
				id = "run-" + strconv.Itoa(os.Getpid())
			}
			if err := worker.CheckID(id); err != nil {
				return err
			}
			p, err := worker.ParentHere(parent)
			if err != nil && parent != "" {
				return err
			}
			var store *worker.Store
			if err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "proj worker: %s is not reported: %v\n", args[0], err)
			} else if opened, err := worker.Open(); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "proj worker: %s is not reported: %v\n", args[0], err)
			} else {
				store = &opened
			}
			w := worker.Worker{ID: id, Title: title, State: worker.Working, Model: model, Parent: p}
			if w.Title == "" {
				w.Title = filepath.Base(args[0])
			}
			return runWorker(store, w, current(parent), args, cmd.ErrOrStderr())
		},
	}
	// What follows the command's name is the command's own.
	cmd.Flags().SetInterspersed(false)
	cmd.Flags().StringVar(&parent, "parent", "", parentFlag)
	cmd.Flags().StringVar(&id, "id", "", "the worker's ID (default one of its own)")
	cmd.Flags().StringVar(&title, "title", "", titleFlag+" (default the command's name)")
	cmd.Flags().StringVar(&model, "model", "", modelFlag)
	return cmd
}

// runWorker puts a command in the place of proj, as a worker, and returns only when the command
// did not start. The worker goes on record first, under the process that the command takes on,
// and nothing takes it off: it is over once that process is gone, and the next report clears
// its file. A nil store keeps no record, and follow is as Report takes it.
func runWorker(store *worker.Store, w worker.Worker, follow bool, command []string, errs io.Writer) error {
	cmd := exec.Command(command[0], command[1:]...)
	if cmd.Err != nil {
		return cmd.Err
	}
	cmd.Env = append(os.Environ(), worker.IDEnv+"="+w.ID)
	takeBack := func() {}
	if store != nil {
		cmd.Env = append(cmd.Env, worker.ParentEnv+"="+w.Parent.String())
		w.Since = time.Now()
		w.Changed = w.Since
		// The command takes on the process of proj, so that is its own. One that cannot be
		// reported runs all the same.
		if bound, err := w.Bound(os.Getpid()); err == nil {
			if before, err := store.Report(bound, follow); err != nil {
				fmt.Fprintf(errs, "proj worker: %s is not reported: %v\n", command[0], err)
			} else {
				taken := before.PID > 0 && before.PID != bound.PID
				if taken {
					fmt.Fprintf(errs, "proj worker: process %d still runs and is not on record as %q any more; another --id keeps both\n", before.PID, w.ID)
				}
				takeBack = func() {
					if err := store.Undo(bound, before); err != nil {
						fmt.Fprintf(errs, "proj worker: the record of %q is not as it was: %v\n", w.ID, err)
					} else if taken {
						fmt.Fprintf(errs, "proj worker: process %d is on record as %q again\n", before.PID, w.ID)
					}
				}
			}
		}
	}
	// No proj stays to pass signals on: a terminal sends its Ctrl-C to the command as well,
	// which would then get it twice. Environ has each variable once, with its last value.
	err := syscall.Exec(cmd.Path, cmd.Args, cmd.Environ())
	takeBack()
	return fmt.Errorf("%s: %w", command[0], err)
}
