package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
)

// A git that hangs holds one look for gitLimit. The looks after it go on at once, and the commit
// is seen at the second look after git answers again.
func TestAGitThatHangsHoldsOneLook(t *testing.T) {
	repo := plainGit(t)
	var hangs atomic.Bool
	hangs.Store(true)
	k := &commits{ask: func(repo string, c claude.Commit) (bool, error) {
		if hangs.Load() {
			time.Sleep(gitLimit + gitLimit/10) // as a git that is ended when its time is up
			return false, context.DeadlineExceeded
		}
		return committedIn(repo, c)
	}}
	offer := offered(repo, theOne)
	look := func() (made bool, took time.Duration) {
		began := time.Now()
		made = k.committed(offer)
		return made, time.Since(began)
	}
	answered := func() {
		t.Helper()
		for began := time.Now(); ; time.Sleep(10 * time.Millisecond) {
			k.mu.Lock()
			out := len(k.out)
			k.mu.Unlock()
			if out == 0 {
				return
			}
			if time.Since(began) > 5*gitLimit {
				t.Fatal("a question stays out")
			}
		}
	}
	if made, took := look(); made || took < gitLimit {
		t.Fatalf("the first look: made = %v after %v, want it to wait %v for git", made, took, gitLimit)
	}
	if made, took := look(); made || took > gitLimit/4 {
		t.Errorf("a look while the question is out: made = %v after %v", made, took)
	}
	answered()
	if made, took := look(); made || took > gitLimit/4 {
		t.Errorf("the look after git was late: made = %v after %v, want it to go on at once", made, took)
	}
	answered()
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", theOne)
	hangs.Store(false)
	if _, took := look(); took > gitLimit/4 {
		t.Errorf("the first look after git is back took %v", took)
	}
	answered()
	if made, took := look(); !made || took > gitLimit/4 {
		t.Errorf("the second look after git is back: made = %v after %v", made, took)
	}
	// Git answers in time again, so a look waits for it as before.
	other := offered(repo, "fix: Another")
	if k.committed(other) {
		t.Fatal("an offer that no commit has is taken")
	}
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "fix: Another")
	if !k.committed(other) {
		t.Error("a commit is not seen at the first look after it, though git answers in time")
	}
}
