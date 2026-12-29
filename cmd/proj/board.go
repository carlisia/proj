package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/amp"
	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/claude"
	"github.com/carlisia/rex-proj/internal/codex"
	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/rex"
	"github.com/carlisia/rex-proj/internal/worker"
)

// floatLabel is the label of the floating board's pane, by which Rex finds it again.
const floatLabel = "Projects"

func boardCmd() *cobra.Command {
	var once, float, floating bool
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
				if workspace := os.Getenv("REXPROJ"); workspace != "" {
					env["REXPROJ"] = workspace
				}
				if notify != "" {
					env["PROJ_NOTIFY"] = notify
				}
				return rex.Float(floatLabel, []string{self, "board", "--once", "--floating"}, env)
			}
			root, err := project.Root()
			if err != nil {
				return err
			}

			opts := board.Options{
				Load:       func() ([]project.Project, error) { return project.Current(root) },
				Categories: func() ([]string, error) { return project.Categories(root) },
				Once:       once,
			}
			if file, err := categoryFile(); err == nil {
				opts.CategoryFile = file
			}
			var opened atomic.Value // what open said last, as a string
			watcher := new(rex.Watcher)
			defer watcher.Close()
			if rex.Available() {
				opts.Sessions = watcher.OpenSessions
				opts.Used = rex.LastUse
				if store, err := worker.Open(); err == nil {
					opts.Sessions = func() (map[string]rex.OpenSession, error) {
						found, err := watcher.OpenSessions()
						if err != nil {
							return nil, err
						}
						return withWorkers(store, found)
					}
				}
				opts.Rounded = true
				if floating {
					opts.Hide = func() error { return rex.Hide(floatLabel) }
				}
				opts.Activity = new(claude.Reader).Activity
				opts.Committed = new(commits).committed
				opts.Providers = providers()
				if notify != "" {
					opts.Notify = oneNotifier(func(n board.Notice) error { return runNotify(notify, n) })
				}
				if cache, err := os.UserCacheDir(); err == nil {
					opts.SeenFile = filepath.Join(cache, "proj", "seen.json")
					opts.ProviderFile = filepath.Join(cache, "proj", "provider")
				}
				opts.Open = func(p project.Project, fresh bool) (string, error) {
					var out strings.Builder
					err := open(&out, p, fresh)
					if err != nil {
						return "", onBoard(err, p)
					}
					opened.Store(out.String())
					return out.String(), nil
				}
			}
			choice, err := board.Run(opts)
			if err != nil {
				return err
			}
			if choice == nil {
				// A board that closes once it has opened something takes its footer with it.
				if text, ok := opened.Load().(string); ok && once {
					fmt.Fprint(cmd.OutOrStdout(), text)
				}
				return nil
			}
			watcher.Close()
			return open(cmd.OutOrStdout(), choice.Project, choice.Fresh)
		},
	}
	cmd.Flags().BoolVar(&once, "once", false, "close the board after opening a session or a project")
	cmd.Flags().StringVar(&notify, "notify", os.Getenv("PROJ_NOTIFY"),
		"shell command to run when a session starts to need you (default $PROJ_NOTIFY)")
	cmd.Flags().BoolVarP(&float, "float", "f", false, "show the board over the current Rex tab, or hide it when it is there")
	cmd.Flags().BoolVar(&floating, "floating", false, "this board is in the pane that --float opened")
	_ = cmd.Flags().MarkHidden("floating")
	return cmd
}

// providers returns those whose limits the board can show, in the order in which it goes
// through them: Claude, and each other one whose command is installed.
func providers() []board.Provider {
	all := []board.Provider{{Name: "Claude", Read: claude.ReadLimits, Refresh: claude.RefreshLimits}}
	if _, err := exec.LookPath("codex"); err == nil {
		all = append(all, board.Provider{Name: "Codex", Read: codex.ReadLimits, Refresh: codex.RefreshLimits})
	}
	if _, err := exec.LookPath("amp"); err == nil {
		all = append(all, board.Provider{Name: "Amp", Read: amp.ReadLimits, Refresh: amp.RefreshLimits})
	}
	return all
}

// onBoard returns an error of open for the board, where the command that it advises is a key.
func onBoard(err error, p project.Project) error {
	return errors.New(strings.ReplaceAll(err.Error(), freshAdvice(p), "the R key starts a fresh one"))
}

// withWorkers adds to each session the work that it handed to processes that Claude Code
// does not run, as the worker store has it, after what Claude Code itself reports. A worker goes
// to the session where the Claude Code that it was reported from runs, and else to
// the session that it was reported for, which can be open elsewhere by now. A worker whose
// session is not open goes to none. With an error it returns the sessions all the same, which
// are worth showing without the workers that cannot be read.
func withWorkers(store worker.Store, sessions map[string]rex.OpenSession) (map[string]rex.OpenSession, error) {
	workers, unread := store.List()
	var unmoved error
	for _, w := range workers {
		session, open := sessionOf(w.Parent, sessions)
		if !open {
			continue
		}
		on := sessions[session]
		on.Workers = append(on.Workers, rex.Worker{Name: w.Name(), State: w.State, Note: w.Note, Model: w.Model, Since: w.Since, Changed: w.Changed})
		sessions[session] = on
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
	return sessions, unread
}

// sessionOf returns the session that is on the pane of a worker's parent.
func sessionOf(parent worker.Parent, sessions map[string]rex.OpenSession) (session string, open bool) {
	for session, on := range sessions {
		if parent.In(on.Pane, on.PID) {
			return session, true
		}
	}
	_, open = sessions[parent.Session]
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

// committedBy reports whether a repository that Claude worked in has had a commit of the
// offered title since, with in to ask about one repository. An offer with no title is made by
// any commit in a main folder that its command names. Where that names none, it is made by any
// commit where the session was, or in the main folder of another repository that it worked in.
// Workers commit in linked worktrees of their own, which is not what the user was asked for. It
// is false when in cannot tell.
func committedBy(in func(repo string, c claude.Commit) bool, c claude.Commit) bool {
	if c.At.IsZero() {
		return false
	}
	var repos []string
	add := func(dir string, onlyMain bool) {
		repo := repository(dir)
		if repo != "" && !slices.Contains(repos, repo) && (!onlyMain || isMainFolder(repo)) {
			repos = append(repos, repo)
		}
	}
	untitled := c.Title == claude.Untitled
	if untitled {
		for _, dir := range c.Named {
			add(dir, true)
		}
	}
	if len(repos) == 0 {
		add(c.Dir, false)
		for _, dir := range c.Worked {
			add(dir, untitled)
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

// isMainFolder reports whether a repository is a main folder. In a linked worktree .git is a file.
func isMainFolder(repo string) bool {
	info, err := os.Stat(filepath.Join(repo, ".git"))
	return err == nil && info.IsDir()
}

// commits answers committedBy for the same offers again and again. It asks git about a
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

// committedIn asks git about one repository, and is false when git cannot tell.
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
