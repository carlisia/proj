package main

import (
	"context"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/integrations/git"
)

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
		repo := git.Repository(dir)
		if repo != "" && !slices.Contains(repos, repo) && (!onlyMain || git.IsMainFolder(repo)) {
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

// commits answers committedBy for the same offers again and again. It asks git about a
// repository when the history of what is checked out there has changed since its last answer,
// and when that answer is older than keepAnswer, for what changes a branch from elsewhere. It
// keeps no answer where git gave none.
type commits struct {
	mu    sync.Mutex // for known, out and late
	known map[offer]answer
	out   map[offer]*question // each under the folder of its session, as in made
	late  map[offer]bool      // the offers whose last question took gitLimit or longer
	made  sync.Map            // the offers that were taken

	ask func(repo string, c claude.Commit) (made bool, err error) // committedIn when nil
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
// false for that offer. No later look waits for such an offer: its question is asked beside the
// look, and the answer is there for the look after, until one comes within gitLimit again. It
// can be called for several offers at once.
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
	// The answer to the last question can have come in since committed looked.
	if _, q.made = k.made.Load(taken); q.made {
		close(q.answered)
		return q
	}
	if k.out == nil {
		k.out, k.late = map[offer]*question{}, map[offer]bool{}
	}
	asked := q.began
	if k.late[taken] {
		q.began = asked.Add(-gitLimit) // so that the look does not wait
	}
	k.out[taken] = q
	go func() {
		if q.made = committedBy(k.committedIn, c); q.made {
			k.made.Store(taken, true)
		}
		k.mu.Lock()
		delete(k.out, taken)
		if delete(k.late, taken); time.Since(asked) >= gitLimit {
			// shortcut: every offer waits once more after 256 late ones; keep them by age if that shows.
			if len(k.late) >= 256 {
				clear(k.late)
			}
			k.late[taken] = true
		}
		k.mu.Unlock()
		close(q.answered)
	}()
	return q
}

func (k *commits) committedIn(repo string, c claude.Commit) bool {
	asked := offer{repo, c.Title, c.At}
	moved := git.HeadLog(repo)
	k.mu.Lock()
	last, known := k.known[asked]
	k.mu.Unlock()
	if known && moved != nil && last.moved != nil && time.Since(last.when) < keepAnswer &&
		moved.Size() == last.moved.Size() && moved.ModTime().Equal(last.moved.ModTime()) {
		return last.made
	}
	// A log of HEAD from before the offer has no commit made since, so the first answer needs no
	// git. The next one, after keepAnswer, is git's, for what changes a branch from elsewhere. Some
	// disks keep the time of a file to the second alone.
	if !known && moved != nil && moved.ModTime().Before(c.At.Truncate(time.Second)) {
		k.keep(asked, answer{false, time.Now(), moved})
		return false
	}
	ask := k.ask
	if ask == nil {
		ask = committedIn
	}
	made, err := ask(repo, c)
	if err != nil {
		return false
	}
	k.keep(asked, answer{made, time.Now(), moved})
	return made
}

// keep notes an answer, and drops the old ones where there are many. One that a look is about to renew
// stays: without it, the next answer would be a first one.
func (k *commits) keep(asked offer, is answer) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.known == nil {
		k.known = map[offer]answer{}
	}
	if len(k.known) >= 256 {
		maps.DeleteFunc(k.known, func(_ offer, old answer) bool { return time.Since(old.when) >= 2*keepAnswer })
	}
	k.known[asked] = is
}

// committedIn asks git about one repository. The error is why git cannot tell. A commit counts
// when what is checked out has it, and when it was made there since the offer, as git's log of
// HEAD says: another branch can have it by now, or an amended commit its place. For an offer
// with no title, a commit that is checked out counts only where that log has nothing since the
// offer, as where git keeps none: what a pull, a merge or another branch brought was not made
// there, and the log tells it apart.
func committedIn(repo string, c claude.Commit) (made bool, unknown error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
	defer cancel()
	title, untitled := claude.Plain(c.Title), c.Title == claude.Untitled
	for _, moves := range []bool{true, false} {
		ask := git.Titles
		if moves {
			ask = git.Moves
		}
		subjects, err := ask(ctx, repo, c.At)
		if err != nil {
			if unknown = err; untitled {
				break
			}
			continue
		}
		for subject := range strings.Lines(subjects) {
			if moves {
				// The log of HEAD has "commit: TITLE" and "commit (amend): TITLE".
				how, title, _ := strings.Cut(subject, ": ")
				if !strings.HasPrefix(how, "commit") {
					continue
				}
				subject = title
			}
			if untitled || claude.Plain(subject) == title {
				return true, nil
			}
		}
		if untitled && subjects != "" {
			break
		}
	}
	return false, unknown
}
