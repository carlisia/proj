package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/integrations/agents/amp"
	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/integrations/agents/codex"
	"github.com/carlisia/rex-proj/internal/integrations/agents/copilot"
	"github.com/carlisia/rex-proj/internal/integrations/agents/grok"
	"github.com/carlisia/rex-proj/internal/integrations/terminal/rex"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/usage"
	"github.com/carlisia/rex-proj/internal/worker"
)

// floatLabel is the label of the floating board's pane, by which Rex finds it again.
const floatLabel = "Projects"

func boardCmd() *cobra.Command {
	var once, float, floating bool
	var notify string
	cmd := &cobra.Command{
		Use:   "board",
		Short: "Show open sessions in a list, and the projects as a kanban board",
		Args:  takes(cobra.NoArgs),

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
				if workspace := os.Getenv("REXPROJ"); workspace != "" {
					env["REXPROJ"] = workspace
				}
				if notify != "" {
					env["PROJ_NOTIFY"] = notify
				}
				return rex.Float(floatLabel, []string{self, "board", "--once", "--floating"}, env, noteFrom)
			}
			root, err := project.Root()
			if err != nil {
				return err
			}
			// The board shows what is off the disk as such, and looks again.
			project.WaitForCloud(false)
			defer project.WaitForCloud(true)

			// What the notes gave is kept for this board alone.
			notes := new(project.Notes)
			opts := board.Options{
				Load:       func() ([]project.Project, error) { return notes.Current(root) },
				Categories: func() ([]string, error) { return project.Categories(root) },
				Once:       once,
			}
			if file, err := cacheFile("category"); err == nil {
				opts.CategoryFile = file
			}
			var late error
			opts.Late = func(text string, err error) {
				if on, ok := errors.AsType[boardError](err); ok {
					err = on.err
				}
				late = errors.Join(late, err)
				if text = strings.TrimSpace(text); text != "" {
					fmt.Fprintln(cmd.OutOrStdout(), text)
				}
			}
			watcher := sessions.NewWatcher()
			defer watcher.Close()
			if rex.Available() {
				opts.Sessions = watcher.OpenSessions
				opts.Used = rex.LastUse
				opts.Create = func(n board.New) (project.Project, string, error) { return createFrom(root, n) }
				if store, err := worker.Open(); err == nil {
					opts.Sessions = func() (map[string]sessions.OpenSession, error) {
						found, err := watcher.OpenSessions()
						if err != nil {
							return nil, err
						}
						return withWorkers(store, found)
					}
				}
				opts.CloseTab, opts.Unsent = closeTab, unsent
				opts.Mark = rex.MarkTab
				saver := newSaver(root, opts.Sessions)
				opts.Unsaved, opts.Save = saver.unsaved, saver.save
				opts.Rounded = true
				if floating {
					opts.Hide = func() error { return rex.Hide(floatLabel) }
					opts.From = takeFrom
					if file, err := cacheFile("view"); err == nil {
						opts.ViewFile = file
					}
				}
				opts.Activity = new(claude.Reader).Activity
				opts.Message = claude.Message
				opts.Copy = toClipboard
				opts.Committed = new(commits).committed
				opts.Providers = providers()
				if notify != "" {
					opts.Notify = oneNotifier(func(n board.Notice) error { return runNotify(notify, n) })
				}
				if file, err := cacheFile("seen.json"); err == nil {
					opts.SeenFile = file
					opts.ProviderFile, _ = cacheFile("provider")
				}
				opts.Open = func(p project.Project, fresh bool) (string, error) {
					var out strings.Builder
					err := open(&out, watcher.OpenSessions, p, fresh)
					if err != nil {
						return "", onBoard(err)
					}
					return out.String(), nil
				}
			}
			choice, err := runBoard(opts)
			if err != nil {
				return errors.Join(err, late)
			}
			if choice == nil {
				return late
			}
			watcher.Close()
			project.WaitForCloud(true)
			return open(cmd.OutOrStdout(), sessions.OpenSessions, choice.Project, choice.Fresh)
		},
	}
	cmd.Flags().BoolVar(&once, "once", false, "close the board after opening a session or a project")
	cmd.Flags().StringVar(&notify, "notify", os.Getenv("PROJ_NOTIFY"),
		"shell command to run when a session starts to need you (default $PROJ_NOTIFY)")
	cmd.Flags().Lookup("notify").DefValue = "" // the help shows no value of the environment
	cmd.Flags().BoolVarP(&float, "float", "f", false, "show the board over the current Rex tab, or hide it when it is there")
	cmd.Flags().BoolVar(&floating, "floating", false, "this board is in the pane that --float opened")
	_ = cmd.Flags().MarkHidden("floating")
	return cmd
}

// cacheFile returns where rex-proj keeps one of its files of state, by the name of the file. They
// are in one folder, which "proj uninstall" removes, see findKept.
func cacheFile(name string) (string, error) {
	cache, err := os.UserCacheDir()
	return filepath.Join(cache, "proj", name), err
}

// noteFrom leaves the pane that this command runs for, which is the one that the user pressed the
// key of --float in, for the board that it brings up. Without it the board comes up as it does
// from a pane that has no session, so a file that cannot be written is not worth an error.
func noteFrom() {
	file, err := cacheFile("from")
	if err != nil || os.MkdirAll(filepath.Dir(file), 0o755) != nil {
		return
	}
	_ = os.WriteFile(file, []byte(os.Getenv("REX_BLOCK")), 0o644)
}

// takeFrom returns the pane that noteFrom left, once.
func takeFrom() string {
	file, err := cacheFile("from")
	if err != nil {
		return ""
	}
	pane, err := os.ReadFile(file)
	if err != nil || os.Remove(file) != nil {
		return ""
	}
	return string(pane)
}

// providers returns those whose limits the board can show: Claude, which a board comes up on
// when the user has gone to no other, and then each other one, from when its command is installed.
func providers() []board.Provider {
	all := []board.Provider{{Name: "Claude", Read: claude.ReadLimits, Refresh: claude.RefreshLimits}}
	for _, p := range []board.Provider{
		{Name: "Codex", Read: codex.ReadLimits, Refresh: codex.RefreshLimits},
		{Name: "Amp", Read: amp.ReadLimits, Refresh: amp.RefreshLimits},
		{Name: "Copilot", Read: copilot.ReadLimits, Refresh: copilot.RefreshLimits},
		{Name: "Grok", Read: grok.ReadLimits, Refresh: grok.RefreshLimits},
	} {
		all = append(all, onceInstalled(p))
	}
	return all
}

// onceInstalled returns a provider that gives no limits while its command is not on the PATH,
// so that the board leaves it out. It looks for the command now, and then whenever the board
// asks it for new limits, so one that is installed later is on the board from then on.
func onceInstalled(p board.Provider) board.Provider {
	var found atomic.Bool
	installed := func() bool {
		if _, err := exec.LookPath(strings.ToLower(p.Name)); err == nil {
			found.Store(true)
		}
		return found.Load()
	}
	installed()
	read, refresh := p.Read, p.Refresh
	p.Read = func(old time.Duration) usage.Limits {
		if !found.Load() {
			return usage.Limits{}
		}
		return read(old)
	}
	p.Refresh = func(ctx context.Context) error {
		if !found.Load() && !installed() {
			return nil
		}
		return refresh(ctx)
	}
	return p
}

// onBoard returns an error of open for the board, where the command that it advises is a key.
func onBoard(err error) error {
	if lost, ok := errors.AsType[lostError](err); ok {
		return boardError{lost.advise("the R key"), err}
	}
	return err
}

// boardError is an error in the words of the board. What it wraps has those of the command, for
// when the board has closed.
type boardError struct {
	said string
	err  error
}

func (e boardError) Error() string { return e.said }
func (e boardError) Unwrap() error { return e.err }

// runBoard is board.Run, for a test to see what the board is given.
var runBoard = board.Run

// withWorkers adds to each session the work that it handed to processes that Claude Code
// does not run, as the worker store has it, after what Claude Code itself reports. A worker goes
// to the session where the Claude Code that it was reported from runs, and else to
// the session that it was reported for, which can be open elsewhere by now. A worker whose
// session is not open goes to none. With an error it returns the sessions all the same, which
// are worth showing without the workers that cannot be read.
func withWorkers(store worker.Store, found map[string]sessions.OpenSession) (map[string]sessions.OpenSession, error) {
	workers, unread := store.List()
	var unmoved error
	for _, w := range workers {
		session, open := sessionOf(w.Parent, found)
		if !open {
			continue
		}
		on := found[session]
		on.Workers = append(on.Workers, sessions.Worker{Name: w.Name(), State: w.State, Note: w.Note, Model: w.Model, Since: w.Since, Changed: w.Changed})
		found[session] = on
		// A clear gives the session another ID, and resuming it another pane and process.
		// The record takes what the session has now, so that the next such change finds it.
		now := cmp.Or(on.Claude, session)
		if now == on.Pane {
			// The pane's own ID stands where nothing names its session, and finds none later.
			now = w.Parent.Session
		}
		// What keeps one record from being changed keeps the others too, until the next look.
		if unmoved == nil {
			unmoved = store.Rehome(w.ID, w.Parent, w.Parent.Moved(now, on.Pane, on.PID))
		}
	}
	return found, errors.Join(unread, unmoved)
}

// sessionOf returns the session that is on the pane of a worker's parent.
func sessionOf(parent worker.Parent, sessions map[string]sessions.OpenSession) (session string, open bool) {
	for session, on := range sessions {
		if parent.In(on.Pane, on.PID) {
			return session, true
		}
	}
	_, open = sessions[parent.Session]
	return parent.Session, open && parent.Session != ""
}
