package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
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
			watcher := new(rex.Watcher)
			defer watcher.Close()
			if rex.Available() {
				opts.Sessions = watcher.OpenSessions
				opts.Used = rex.LastUse
				opts.Create = func(n board.New) (project.Project, string, error) { return createFrom(root, n) }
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
				opts.Message = claude.Message
				if runtime.GOOS == "darwin" {
					opts.Copy = toClipboard
				}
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
					return out.String(), nil
				}
			}
			choice, err := board.Run(opts)
			if err != nil {
				return err
			}
			if choice == nil {
				return late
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
	return boardError{strings.ReplaceAll(err.Error(), freshAdvice(p), "the R key starts a fresh one"), err}
}

// boardError is an error in the words of the board. What it wraps has those of the command, for
// when the board has closed.
type boardError struct {
	said string
	err  error
}

func (e boardError) Error() string { return e.said }
func (e boardError) Unwrap() error { return e.err }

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
	return sessions, errors.Join(unread, unmoved)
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
// without it each of them would give the same notice. The others get board.ErrNotGiven until that
// board has given theirs, so that the next one gives what it left, and the record of what was
// given keeps that one from giving any twice.
func oneNotifier(give func(board.Notice) error) func(board.Notice) error {
	var (
		mu   sync.Mutex
		turn *os.File
	)
	return func(n board.Notice) error {
		mu.Lock()
		defer mu.Unlock()
		// The lock is on a file. Once that is gone, as from a cache folder that was emptied,
		// another board can have the lock on the file that takes its place.
		if turn != nil && !inPlace(turn) {
			turn.Close()
			turn = nil
		}
		if turn == nil {
			held, err := lock.Try("notify")
			if err != nil {
				return err
			}
			turn = held
		}
		all := givenNotices()
		one, known := all[n.ID]
		if turn == nil && !one.Over {
			return board.ErrNotGiven
		}
		// One that is not over was begun by a board that has closed since. Its command goes on.
		if known {
			return nil
		}
		all[n.ID] = given{At: time.Now()}
		all.keep()
		mu.Unlock()
		err := give(n)
		mu.Lock()
		if all = givenNotices(); err != nil {
			delete(all, n.ID)
		} else {
			all[n.ID] = given{At: time.Now(), Over: true}
		}
		all.keep()
		return err
	}
}

// inPlace reports whether an open file is still the one at its path.
func inPlace(f *os.File) bool {
	held, err := f.Stat()
	if err != nil {
		return false
	}
	now, err := os.Stat(f.Name())
	return err == nil && os.SameFile(held, now)
}

// notifyLimit is how long the command of a notice may run.
const notifyLimit = 20 * time.Second

// runNotify runs the user's command for a notice, in a shell. The notice is in the command's
// environment, and not in its text, so that no word of a session reaches the shell as code.
func runNotify(command string, n board.Notice) error { return notifyWithin(notifyLimit, command, n) }

// watched runs a command, $2, in a shell of its own, and ends their process group once $1
// seconds are over, also when the board that started it is gone by then.
const watched = `(sleep "$1" & s=$!; trap 'kill $s' TERM; wait $s && kill -KILL 0) >/dev/null 2>&1 &
sh -c "$2"; code=$?; kill $!; exit $code`

// noticeText is how many bytes of what a session asks a notice's command gets at most. Linux
// starts no command with a variable of 128 KiB.
const noticeText = 100 << 10

func notifyWithin(limit time.Duration, command string, n board.Notice) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", watched, "sh", strconv.Itoa(int(limit.Seconds())+1), command)
	endsWhole(cmd)
	// What the command says goes to a file. A pipe would break when the board quits, and end a
	// command that still has its notice to give.
	out, unsaid := os.CreateTemp("", "proj-notify-")
	if unsaid == nil {
		defer out.Close()
		_ = os.Remove(out.Name())
		cmd.Stdout, cmd.Stderr = out, out
	}
	cmd.Env = append(os.Environ(),
		"PROJ_NOTIFY_NAME="+n.Name,
		"PROJ_NOTIFY_STATE="+n.State,
		"PROJ_NOTIFY_TEXT="+strings.ToValidUTF8(n.Text[:min(len(n.Text), noticeText)], ""),
		"PROJ_NOTIFY_COUNT="+strconv.Itoa(n.Count),
	)
	err := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return fmt.Errorf("notify: no answer in %s", limit)
	case err != nil && unsaid != nil:
		return fmt.Errorf("notify: %w", err)
	case err != nil:
		said, _ := io.ReadAll(io.NewSectionReader(out, 0, 4096))
		return fmt.Errorf("notify: %w: %s", err, strings.TrimSpace(string(said)))
	}
	return nil
}

// endsWhole puts a command in a process group of its own, which ends as a whole with the
// command's context: what the command started can outlive it and hold its output open.
func endsWhole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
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

// isMainFolder reports whether a repository is a main folder, as a submodule is too. The git
// folder of a linked worktree names the one that it shares.
func isMainFolder(repo string) bool {
	git := gitFolder(repo)
	if git == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(git, "commondir"))
	return errors.Is(err, fs.ErrNotExist)
}

// commits answers committedBy for the same offers again and again. It asks git about a
// repository when the history of what is checked out there has changed since its last answer,
// and when that answer is older than keepAnswer, for what changes a branch from elsewhere.
type commits struct {
	mu    sync.Mutex // for known and out
	known map[offer]answer
	out   map[offer]*question                     // each under the folder of its session, as in made
	made  sync.Map                                // the offers that were taken
	ask   func(repo string, c claude.Commit) bool // committedIn when nil
}

// question is one about an offer that waits for its answer.
type question struct {
	began    time.Time
	made     bool          // the answer, once answered is closed
	answered chan struct{} // closed with the answer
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

// gitLimit is how long git may take for one repository, and how long a look waits for the
// answer about all those of an offer.
const gitLimit = 2 * time.Second

// committed is committedBy for the board. An offer that was taken stays so, whatever becomes
// of the commit's branch, of its folder or of git. When a disk or git does not answer within
// gitLimit, the question stays out and the look goes on. Until it is answered, committed is
// false for that offer. It can be called for several offers at once.
func (k *commits) committed(c claude.Commit) bool {
	taken := offer{c.Dir, c.Title, c.At}
	if _, known := k.made.Load(taken); known {
		return true
	}
	q := k.question(taken, c)
	select {
	case <-q.answered:
		return q.made
	case <-time.After(gitLimit - time.Since(q.began)):
		return false
	}
}

// question returns the question that is out about an offer, and asks it when none is.
func (k *commits) question(taken offer, c claude.Commit) *question {
	k.mu.Lock()
	defer k.mu.Unlock()
	if q := k.out[taken]; q != nil {
		return q
	}
	q := &question{began: time.Now(), answered: make(chan struct{})}
	if k.out == nil {
		k.out = map[offer]*question{}
	}
	k.out[taken] = q
	go func() {
		if q.made = committedBy(k.committedIn, c); q.made {
			k.made.Store(taken, true)
		}
		k.mu.Lock()
		delete(k.out, taken)
		k.mu.Unlock()
		close(q.answered)
	}()
	return q
}

func (k *commits) committedIn(repo string, c claude.Commit) bool {
	asked := offer{repo, c.Title, c.At}
	moved := headLog(repo)
	k.mu.Lock()
	last, known := k.known[asked]
	k.mu.Unlock()
	if known && moved != nil && last.moved != nil && time.Since(last.when) < keepAnswer &&
		moved.Size() == last.moved.Size() && moved.ModTime().Equal(last.moved.ModTime()) {
		return last.made
	}
	ask := k.ask
	if ask == nil {
		ask = committedIn
	}
	made := ask(repo, c)
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.known == nil {
		k.known = map[offer]answer{}
	}
	if len(k.known) >= 256 {
		maps.DeleteFunc(k.known, func(_ offer, old answer) bool { return time.Since(old.when) >= keepAnswer })
	}
	k.known[asked] = answer{made, time.Now(), moved}
	return made
}

// gitFolder returns the folder where git keeps what is checked out in a repository, and is
// empty when there is none. In a worktree and in a submodule, .git is a file that names it.
func gitFolder(repo string) string {
	git := filepath.Join(repo, ".git")
	if link, err := os.ReadFile(git); err == nil {
		dir, ok := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir: ")
		if !ok {
			return ""
		}
		if git = dir; !filepath.IsAbs(git) {
			git = filepath.Join(repo, git)
		}
	}
	if info, err := os.Stat(git); err != nil || !info.IsDir() {
		return ""
	}
	return git
}

// headLog returns the file where git notes every commit, checkout and reset of what is checked
// out in a repository, or nil when there is none.
func headLog(repo string) fs.FileInfo {
	git := gitFolder(repo)
	if git == "" {
		return nil
	}
	info, err := os.Stat(filepath.Join(git, "logs", "HEAD"))
	if err != nil {
		return nil
	}
	return info
}

// committedIn asks git about one repository, and is false when git cannot tell. A commit counts
// when what is checked out has it, and when it was made there since the offer, as git's log of
// HEAD says: another branch can have it by now, or an amended commit its place.
func committedIn(repo string, c claude.Commit) bool {
	ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
	defer cancel()
	title := claude.Plain(c.Title)
	for _, from := range [][]string{{"--format=%s"}, {"--walk-reflogs", "--format=%gs"}} {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo, "log", "--since=" + c.At.Format(time.RFC3339),
			"--no-show-signature", "--encoding=UTF-8"}, from...)...)
		endsWhole(cmd)
		// A git command that runs the board can name its own repository, which -C does not undo.
		cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "GIT_DIR=") })
		subjects, err := cmd.Output()
		if err != nil {
			continue
		}
		for subject := range strings.Lines(string(subjects)) {
			if len(from) > 1 {
				// The log of HEAD has "commit: TITLE" and "commit (amend): TITLE".
				how, title, _ := strings.Cut(subject, ": ")
				if !strings.HasPrefix(how, "commit") {
					continue
				}
				subject = title
			}
			if c.Title == claude.Untitled || claude.Plain(subject) == title {
				return true
			}
		}
	}
	return false
}
