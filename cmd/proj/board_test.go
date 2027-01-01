package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/integrations/git"
	"github.com/carlisia/rex-proj/internal/integrations/terminal/rex"
	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/worker"
)

func TestFloatTwiceMakesOnePane(t *testing.T) {
	w := newWorld(t)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := rex.Float("Projects", []string{"proj"}, nil, nil); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if layers, _ := os.ReadDir(filepath.Join(w.fake, "layers")); len(layers) != 1 {
		t.Errorf("%d panes", len(layers))
	}
}

// The board in the floating pane is told that it is in one, for its esc and its listing.
func TestFloatTellsTheBoard(t *testing.T) {
	w := newWorld(t)
	cmd := boardCmd()
	cmd.SetArgs([]string{"--float"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if asked := w.read("floated"); !strings.Contains(asked, `"board","--once","--floating"]`) {
		t.Errorf("the floating pane was asked for with %s", asked)
	}
}

// --float leaves the pane that it runs for, which is that of the key, when the board comes up and
// not when it hides. The board takes it once.
func TestFloatLeavesThePaneItRunsFor(t *testing.T) {
	newWorld(t)
	for _, step := range []struct{ what, pane, want string }{
		{"a new board", "block:one", "block:one"}, {"one that hides", "block:two", ""}, {"one that is back", "block:three", "block:three"},
	} {
		t.Setenv("REX_BLOCK", step.pane)
		cmd := boardCmd()
		cmd.SetArgs([]string{"--float"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if got := takeFrom(); got != step.want {
			t.Errorf("%s: the pane is %q, want %q", step.what, got, step.want)
		}
		if got := takeFrom(); got != "" {
			t.Errorf("%s: taken twice: %q", step.what, got)
		}
	}
}

// A board hides the floating pane that it is in, and never shows it: Float does that. One in
// another pane leaves the floating pane as it is.
func TestHide(t *testing.T) {
	w := newWorld(t)
	do := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	do("the first float", rex.Float(floatLabel, []string{"proj"}, nil, nil))
	layers, _ := os.ReadDir(filepath.Join(w.fake, "layers"))
	if len(layers) != 1 {
		t.Fatalf("%d floating panes", len(layers))
	}
	is := func(after, want string) {
		t.Helper()
		if state := w.read(filepath.Join("layers", layers[0].Name())); state != want {
			t.Errorf("after %s the floating pane is %q, want %q", after, state, want)
		}
	}
	do("in a tab", rex.Hide(floatLabel))
	is("a board in a tab hid", "")

	t.Setenv("REX_BLOCK", "pane-"+layers[0].Name())
	do("under another label", rex.Hide("Notes"))
	is("another label", "")
	do("the first", rex.Hide(floatLabel))
	is("the first", "minimized")
	do("the second", rex.Hide(floatLabel))
	is("the second", "minimized")
	do("float", rex.Float(floatLabel, []string{"proj"}, nil, nil))
	is("float", "")

	for _, fails := range []string{"session.view", "session.set_layer_state"} {
		w.write(filepath.Join(w.fake, "fail"), fails)
		if err := rex.Hide(floatLabel); err == nil || !strings.Contains(err.Error(), "timed out") {
			t.Errorf("%s fails: %v", fails, err)
		}
		is("a failure", "")
	}
}

// The board gets a provider only where its command is installed, and Claude everywhere. Each
// is asked with its own command, and read from where that answer went.
func TestProvidersThatAreInstalled(t *testing.T) {
	for _, tt := range []struct{ installed, want string }{
		{"", "Claude"},
		{"amp", "Claude Amp"},
		{"codex", "Claude Codex"},
		{"copilot", "Claude Copilot"},
		{"grok", "Claude Grok"},
		{"grok copilot amp codex claude", "Claude Codex Amp Copilot Grok"},
	} {
		bin := t.TempDir()
		t.Setenv("PATH", bin)
		t.Setenv("HOME", t.TempDir())
		t.Setenv("XDG_CACHE_HOME", "")
		t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
		for name := range strings.FieldsSeq(tt.installed) {
			script := "#!/bin/sh\necho \"$0\" >> '" + bin + "/asked'\nexit 1\n"
			if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		var names []string
		for _, p := range providers() {
			if !strings.Contains(tt.installed, strings.ToLower(p.Name)) {
				if p.Name == "Claude" {
					names = append(names, p.Name)
					continue
				}
				// One whose command is missing asks for nothing and gives nothing, so the board leaves it out.
				if limits := p.Read(time.Hour); p.Refresh(t.Context()) != nil || limits.Known() || limits.Unknown != "" {
					t.Errorf("%s is not installed, and gives %+v", p.Name, limits)
				}
				continue
			}
			names = append(names, p.Name)
			if err := p.Refresh(t.Context()); err == nil {
				t.Errorf("%s: a command that fails gives no error", p.Name)
			}
			asked, _ := os.ReadFile(filepath.Join(bin, "asked"))
			if !strings.HasSuffix(strings.TrimSpace(string(asked)), "/"+strings.ToLower(p.Name)) {
				t.Errorf("%s: asked %q", p.Name, asked)
			}
			if limits := p.Read(time.Hour); limits.Unknown == "" {
				t.Errorf("%s: no reason in %+v", p.Name, limits)
			}
		}
		if got := strings.Join(names, " "); got != tt.want {
			t.Errorf("with %q installed the board has %q, want %q", tt.installed, got, tt.want)
		}
	}
}

// A provider whose command is installed while the board runs is on it from the next time that
// the board asks for new limits.
func TestAProviderThatIsInstalledLater(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	all := providers() // as the board gets them when it comes up
	for _, name := range []string{"codex", "amp", "copilot", "grok"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var there []string
	for _, p := range all {
		if p.Name != "Claude" && p.Read(time.Hour).Unknown != "" {
			t.Errorf("%s gives a reason before the board asked it anything", p.Name)
		}
		_ = p.Refresh(t.Context())
		// The command fails, so what shows that the provider is asked is the reason it gives.
		if p.Read(time.Hour).Unknown != "" {
			there = append(there, p.Name)
		}
	}
	if got, want := strings.Join(there, " "), "Claude Codex Amp Copilot Grok"; got != want {
		t.Errorf("after all are installed the board can ask %q, want %q", got, want)
	}
}

func TestCommitted(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git command")
	}
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "fix: The  old one", "--date=2020-01-01T00:00:00Z")
	offered := time.Now().Add(-time.Minute)
	elsewhere, tree := t.TempDir(), filepath.Join(t.TempDir(), "tree")
	git("worktree", "add", "-q", tree)
	commitIn(t, tree, "") // an offer with no title is taken by a commit that is made there
	another := oldRepository(t, t.TempDir())
	for name, tt := range map[string]struct {
		commit claude.Commit
		want   bool
	}{
		"made since":       {claude.Commit{Title: "fix: The old one", Dir: repo, At: offered}, true},
		"another title":    {claude.Commit{Title: "feat: A new one", Dir: repo, At: offered}, false},
		"no title":         {claude.Commit{Title: claude.Untitled, Dir: repo, At: offered}, true},
		"made before":      {claude.Commit{Title: "fix: The old one", Dir: repo, At: time.Now().Add(time.Hour)}, false},
		"not a repository": {claude.Commit{Title: "fix: The old one", Dir: t.TempDir(), At: offered}, false},
		"no directory":     {claude.Commit{Title: "fix: The old one", At: offered}, false},
		"another repository": {claude.Commit{Title: "fix: The old one", Dir: elsewhere,
			Worked: []string{elsewhere, filepath.Join(repo, "a", "b")}, At: offered}, true},
		"no title, another repository": {claude.Commit{Title: claude.Untitled, Dir: elsewhere,
			Worked: []string{repo}, At: offered}, true},
		"no title, only in a worktree": {claude.Commit{Title: claude.Untitled, Dir: elsewhere,
			Worked: []string{filepath.Join(tree, "a")}, At: offered}, false},
		"no title, in the worktree of the session": {claude.Commit{Title: claude.Untitled, Dir: tree, At: offered}, true},
		"no title, its block names a worktree": {claude.Commit{Title: claude.Untitled, Dir: repo,
			Named: []string{tree}, At: offered}, true},
		"no title, its block names a worktree alone": {claude.Commit{Title: claude.Untitled, Dir: elsewhere,
			Named: []string{tree}, At: offered}, false},
		"a title, its block names another place": {claude.Commit{Title: "fix: The old one", Dir: repo,
			Named: []string{another}, At: offered}, true},
		"a title, in a worktree": {claude.Commit{Title: "fix: The old one", Dir: elsewhere,
			Worked: []string{tree}, At: offered}, true},
		"a directory that is gone": {claude.Commit{Title: "fix: The old one",
			Dir: filepath.Join(repo, "worktrees", "gone"), At: offered}, true},
		"no time": {claude.Commit{Title: "fix: The old one", Dir: repo}, false},
	} {
		if got := committedBy(tellsOf(committedIn), tt.commit); got != tt.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

// git is asked about an offer once, and again when the repository's history has moved.
func TestCommitsAsksGitWhenHistoryMoved(t *testing.T) {
	repo := plainGit(t)
	asked := 0
	k := &commits{ask: func(repo string, c claude.Commit) (bool, error) { asked++; return committedIn(repo, c) }}
	offered := claude.Commit{Title: "fix: The one", Dir: repo, At: time.Now().Add(-time.Minute)}
	for range 3 {
		if k.committed(offered) {
			t.Fatal("committed before the commit")
		}
	}
	if asked != 1 {
		t.Errorf("git was asked %d times about a repository that stayed as it was", asked)
	}
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "fix: The one")
	for range 3 {
		if !k.committed(offered) {
			t.Fatal("not committed after the commit")
		}
	}
	if asked != 2 {
		t.Errorf("git was asked %d times in all, and the history moved once", asked)
	}

	// A worktree has a history of its own, and no log means no answer is kept.
	tree := filepath.Join(t.TempDir(), "tree")
	gitIn(t, repo, "worktree", "add", "-q", tree)
	if log := git.HeadLog(tree); log == nil {
		t.Error("no log of HEAD for a worktree")
	}
	bare := t.TempDir()
	if log := git.HeadLog(bare); log != nil {
		t.Error("a log of HEAD where there is no repository")
	}
	asked = 0
	for range 2 {
		k.committedIn(bare, offered)
	}
	if asked != 2 {
		t.Errorf("git was asked %d times of 2 where there is no log to go by", asked)
	}
}

// An offer that is newer than all that happened in a repository was not taken there yet. Git is
// asked about it once that answer is old, and once something happens.
func TestCommitsKnowsAnOfferNewerThanTheHistory(t *testing.T) {
	repo := plainGit(t)
	asked := 0
	k := &commits{ask: func(repo string, c claude.Commit) (bool, error) { asked++; return committedIn(repo, c) }}
	before := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(repo, ".git", "logs", "HEAD"), before, before); err != nil {
		t.Fatal(err)
	}
	offered := claude.Commit{Title: "fix: The one", Dir: repo, At: time.Now().Add(-time.Minute)}
	for range 3 {
		if k.committed(offered) {
			t.Fatal("committed before the commit")
		}
	}
	if asked != 0 {
		t.Errorf("git was asked %d times about a repository where nothing happened since the offer", asked)
	}
	for about, last := range k.known {
		last.when = last.when.Add(-keepAnswer)
		k.known[about] = last
	}
	if k.committed(offered) || asked != 1 {
		t.Errorf("git was asked %d times once the answer was old", asked)
	}
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "fix: The one")
	if !k.committed(offered) || asked != 2 {
		t.Errorf("not committed after the commit, with git asked %d times", asked)
	}
}

// A disk that keeps the time of a file to the second alone has a commit of the same second before
// the offer. Git is asked then.
func TestCommitsAsksGitWithinTheSecondOfTheOffer(t *testing.T) {
	repo := plainGit(t)
	second := time.Now().Add(-time.Minute).Truncate(time.Second)
	if err := os.Chtimes(filepath.Join(repo, ".git", "logs", "HEAD"), second, second); err != nil {
		t.Fatal(err)
	}
	k := &commits{ask: func(string, claude.Commit) (bool, error) { return true, nil }}
	if !k.committed(claude.Commit{Title: "fix: The one", Dir: repo, At: second.Add(time.Second / 2)}) {
		t.Error("git is not asked")
	}
}

// Where git gives no answer, none is kept: it is asked again at the next look, and not only once the
// history moves or a minute is over.
func TestCommitsKeepsNoAnswerThatGitDidNotGive(t *testing.T) {
	repo := plainGit(t)
	asked := 0
	k := &commits{ask: func(string, claude.Commit) (bool, error) {
		if asked++; asked == 1 {
			return false, context.DeadlineExceeded
		}
		return true, nil
	}}
	offered := claude.Commit{Title: "fix: The one", Dir: repo, At: time.Now().Add(-time.Minute)}
	if k.committed(offered) {
		t.Error("committed, though git did not say so")
	}
	if !k.committed(offered) || asked != 2 {
		t.Errorf("not committed once git says so, and it was asked %d times", asked)
	}
	brokenGit := t.TempDir()
	if _, err := committedIn(brokenGit, offered); err == nil {
		t.Error("git answers about a folder without a repository")
	}
}

// The title that the reader takes from an offered command is the one git has for the commit
// that the command makes, so an offer with an apostrophe in its title, in a directory with a
// space in its name, is seen to be taken.
func TestCommittedInByTheTitleOffered(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git command")
	}
	const title = "fix: Don't crash on an empty file"
	work := t.TempDir()
	repo := filepath.Join(work, "P-026 Gaps skill")
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "the first")

	// The command as the fish shell reads it, on the lines that commit-block breaks it into.
	fence := "```"
	said := "Done.\n\n" + fence + "fish\ngit -C 'P-026 Gaps skill' add \\\n    a.md \\\n" +
		"  && git -C 'P-026 Gaps skill' \\\n    commit -m 'fix: Don\\'t crash on an empty file'\n" + fence + "\n"
	line, err := json.Marshal(map[string]any{
		"type": "assistant", "cwd": work, "timestamp": time.Now().Add(-time.Minute).Format(time.RFC3339Nano),
		"message": map[string]any{"content": []map[string]string{{"type": "text", "text": said}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	transcript := filepath.Join(config, "projects", "-work", "s1.jsonl")
	if err := os.MkdirAll(filepath.Dir(transcript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(transcript, line, 0o644); err != nil {
		t.Fatal(err)
	}
	offered := new(claude.Reader).Activity("s1").Commit
	if offered.Title != title || !slices.Contains(offered.Worked, repo) {
		t.Fatalf("the offer is read as %+v", offered)
	}
	if committedBy(tellsOf(committedIn), offered) {
		t.Fatal("committed before the commit")
	}
	git("commit", "-q", "--allow-empty", "-m", title)
	if !committedBy(tellsOf(committedIn), offered) {
		t.Errorf("the commit %q is not seen to take the offer %q", title, offered.Title)
	}
}

// commitIn makes a commit in a repository, on a date where one is given.
func commitIn(t *testing.T, dir, date string) {
	t.Helper()
	cmd := exec.Command("git", "-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
		"commit", "-q", "--allow-empty", "-F", "-")
	cmd.Stdin = strings.NewReader("docs: Write it down")
	if cmd.Env = os.Environ(); date != "" {
		cmd.Env = append(cmd.Env, "GIT_COMMITTER_DATE="+date)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("commit in %s: %v\n%s", dir, err, out)
	}
}

// oldRepository makes a repository whose one commit is an old one.
func oldRepository(t *testing.T, dir string) string {
	t.Helper()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	commitIn(t, dir, "2020-01-01T00:00:00Z")
	return dir
}

// offerOf reads the offer of a session in a directory that ran commands and then said a message.
func offerOf(t *testing.T, dir, said string, commands ...string) claude.Commit {
	t.Helper()
	at := time.Now().Add(-time.Minute).Format(time.RFC3339Nano)
	var lines []byte
	add := func(content map[string]any) {
		line, err := json.Marshal(map[string]any{
			"type": "assistant", "cwd": dir, "timestamp": at, "message": map[string]any{"content": []any{content}},
		})
		if err != nil {
			t.Fatal(err)
		}
		lines = append(append(lines, line...), '\n')
	}
	for _, command := range commands {
		add(map[string]any{"type": "tool_use", "name": "Bash", "input": map[string]string{"command": command}})
	}
	add(map[string]any{"type": "text", "text": said})
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	transcript := filepath.Join(config, "projects", "-work", "s1.jsonl")
	if err := os.MkdirAll(filepath.Dir(transcript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(transcript, lines, 0o644); err != nil {
		t.Fatal(err)
	}
	offer := new(claude.Reader).Activity("s1").Commit
	if offer.Title != claude.Untitled {
		t.Fatalf("the offer is read as %+v", offer)
	}
	return offer
}

// An offer that gives no title and names no repository is taken by a commit in the main folder
// of one that the session worked in, and not by one that a worker makes in a worktree of it.
func TestAnOfferWithoutATitleIsTakenElsewhere(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git command")
	}
	work, repo := oldRepository(t, t.TempDir()), oldRepository(t, filepath.Join(t.TempDir(), "dots"))
	tree := filepath.Join(t.TempDir(), "lane")
	if out, err := exec.Command("git", "-C", repo, "worktree", "add", "-q", tree).CombinedOutput(); err != nil {
		t.Fatalf("worktree: %v\n%s", err, out)
	}
	offer := offerOf(t, work, "It is ready.\n\n```\ngit commit -F /tmp/message.txt\n```\n",
		"R="+repo+"; git -C $R status", "git -C "+tree+" status")
	k := &commits{}
	if k.committed(offer) {
		t.Fatal("committed before the commit")
	}
	if commitIn(t, tree, ""); k.committed(offer) {
		t.Error("a commit in a worktree takes the offer")
	}
	if commitIn(t, repo, ""); !k.committed(offer) {
		t.Error("a commit in the main folder does not take the offer")
	}
}

// An offer without a title whose block names its repositories, here through variables, is
// taken by a commit in one of those, and by none elsewhere.
func TestAnOfferIsTakenWhereItsBlockCommits(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git command")
	}
	const block = "Three commits, in two repositories.\n\n```fish\n" + `begin
  set -l c ~/code/src/example.com
  set -l r $c/me/garden
  set -l f $c/me/dots
  set -l p $c/tools/plans/data/land-13
  set -l b /opt/homebrew/bin
  set -l ok 1
  git -C $f diff --cached --quiet
  and git -C $f apply --check $p/cf.patch
  and git -C $r diff --cached --binary \
    -- site > $p/site.patch
  and git -C $r restore --staged -- site
  or set ok 0
  for i in 1 2
    test $ok = 1
    and git -C $r apply $p/$i.patch
    and git -C $r commit -F $p/$i.txt
    or set ok 0
  end
  test $ok = 1
  and git -C $f commit -F $p/cf.txt
  and env GOBIN=$HOME/code/bin \
    $b/go -C $r install ./cmd/garden
  and echo "All in: 3 commits, garden installed"
  or echo "Stopped: send me the output"
end
` + "```\n"
	for _, taken := range []string{"me/garden", "me/dots"} {
		t.Run(taken, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			code := filepath.Join(home, "code", "src", "example.com")
			work, other := oldRepository(t, filepath.Join(code, "me/desk")), oldRepository(t, filepath.Join(code, "me/other"))
			garden, dots := oldRepository(t, filepath.Join(code, "me/garden")), oldRepository(t, filepath.Join(code, "me/dots"))
			offer := offerOf(t, work, block, "R="+garden+"; git -C $R status", "git -C "+other+" status")
			for _, dir := range []string{garden, dots, other} {
				if !slices.Contains(offer.Worked, dir) {
					t.Errorf("%s is not among %q", dir, offer.Worked)
				}
			}
			k := &commits{}
			for _, dir := range []string{work, other} {
				if commitIn(t, dir, ""); k.committed(offer) {
					t.Errorf("a commit in %s takes the offer, whose block does not name it", dir)
				}
			}
			if commitIn(t, filepath.Join(code, taken), ""); !k.committed(offer) {
				t.Errorf("a commit in %s does not take the offer", taken)
			}
		})
	}
}

func TestBoardCompletesNoFiles(t *testing.T) {
	if f := boardCmd().ValidArgsFunction; f == nil {
		t.Fatal("Tab offers files")
	} else if _, directive := f(nil, nil, ""); directive != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("directive = %v", directive)
	}
}

func TestRunNotify(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("OUT", out)
	notice := board.Notice{Name: "P-001 a; touch /nope", State: "needs you", Text: `approve "ls" $(id)`, Count: 2}
	command := `printf '%s|%s|%s|%s' "$PROJ_NOTIFY_NAME" "$PROJ_NOTIFY_STATE" "$PROJ_NOTIFY_TEXT" "$PROJ_NOTIFY_COUNT" > "$OUT"`
	if err := runNotify(command, notice); err != nil {
		t.Fatal(err)
	}
	// The words of a session arrive as they are, and the shell runs none of them.
	got, err := os.ReadFile(out)
	if want := `P-001 a; touch /nope|needs you|approve "ls" $(id)|2`; err != nil || string(got) != want {
		t.Errorf("the command got %q, %v, want %q", got, err, want)
	}
	if err := runNotify("echo no such service >&2; exit 3", notice); err == nil || !strings.Contains(err.Error(), "notify: exit status 3: no such service") {
		t.Errorf("a failing command: %v", err)
	}
}

// The limit holds for a command that starts programs of its own, which outlive its shell.
func TestNotifyEndsWhatItsCommandStarted(t *testing.T) {
	start := time.Now()
	err := notifyWithin(300*time.Millisecond, "sleep 30; true", board.Notice{})
	if err == nil || !strings.Contains(err.Error(), "notify: no answer in") {
		t.Errorf("a command that hangs: %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("it took %s to give up", took.Round(time.Second))
	}
}

func TestOneBoardGivesTheNotices(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	given := map[string]int{}
	board1 := oneNotifier(func(board.Notice) error { given["first"]++; return nil })
	board2 := oneNotifier(func(board.Notice) error { given["second"]++; return nil })
	for _, id := range []string{"one", "two"} {
		for _, give := range []func(board.Notice) error{board1, board2} {
			if err := give(board.Notice{ID: id}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if given["first"] != 2 || given["second"] != 0 {
		t.Errorf("two boards gave %v, want every notice from the first alone", given)
	}
}

// The boards still give each notice once after the folder of their lock was emptied.
func TestOneBoardGivesTheNoticesAfterTheLockIsGone(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	given := 0
	give := func(board.Notice) error { given++; return nil }
	board1, board2 := oneNotifier(give), oneNotifier(give)
	both := func(id string) {
		for _, give := range []func(board.Notice) error{board1, board2} {
			if err := give(board.Notice{ID: id}); err != nil {
				t.Fatal(err)
			}
		}
	}
	both("one")
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(cache, "proj")); err != nil {
		t.Fatal(err)
	}
	both("two")
	both("three")
	if given != 3 {
		t.Errorf("two boards gave %d notices of 3", given)
	}
}

// workersOn says what the board is given: each session's workers as "session: name state note".
func workersOn(store worker.Store, sessions map[string]sessions.OpenSession) string {
	var all []string
	found, _ := withWorkers(store, sessions)
	for session, open := range found {
		for _, on := range open.Workers {
			all = append(all, strings.TrimSpace(session+": "+on.Name+" "+on.State+" "+on.Note))
		}
	}
	slices.Sort(all)
	return strings.Join(all, ", ")
}

// A session's card gets the workers that were reported for it, each with its state, after
// what Claude Code itself runs. Workers of a session that is not open are on no card.
func TestBoardGetsReportedWorkers(t *testing.T) {
	store := workersOf(t, "")
	mine := worker.Parent{Session: "s1", Pane: "b1", PID: nobody}
	at := time.Now()
	for i, reported := range []worker.Worker{
		{ID: "fm/api", Title: "api tests", State: worker.Working, Parent: mine},
		{ID: "fm/docs", State: worker.Blocked, Note: "approve Bash: git push", Parent: mine},
		{ID: "fm/idle", State: worker.Idle, Parent: mine},
		{ID: "fm/over", State: worker.Working, Parent: mine, PID: nobody},
		{ID: "fm/late", State: worker.Working, Parent: mine, Until: at.Add(-time.Minute)},
		{ID: "closed", State: worker.Working, Parent: worker.Parent{Session: "s9", Pane: "b9", PID: another}},
	} {
		reported.Since = at.Add(time.Duration(i) * time.Second)
		if err := store.Put(reported); err != nil {
			t.Fatal(err)
		}
	}
	open := map[string]sessions.OpenSession{
		"s1": {Pane: "block:b1", PID: nobody, State: "done", Workers: []sessions.Worker{{Name: "npm run dev", State: "working"}}},
		"s2": {Pane: "block:b2", PID: another, State: "done"},
	}
	got, err := withWorkers(store, open)
	if err != nil {
		t.Fatal(err)
	}
	// A worker has the time that it was reported at, whatever its state is. What Claude
	// Code runs has the time that Rex gave it, which here is none.
	want := []sessions.Worker{
		{Name: "npm run dev", State: "working"},
		{Name: "api tests", State: "working", Since: at},
		{Name: "fm/docs", State: "blocked", Note: "approve Bash: git push", Since: at.Add(time.Second)},
		{Name: "fm/idle", State: "idle", Since: at.Add(2 * time.Second)},
	}
	same := func(a, b sessions.Worker) bool {
		return a.Name == b.Name && a.State == b.State && a.Note == b.Note && a.Since.Equal(b.Since)
	}
	if !slices.EqualFunc(got["s1"].Workers, want, same) {
		t.Errorf("the session has %+v, want %+v", got["s1"].Workers, want)
	}
	if len(got["s2"].Workers) != 0 || len(got) != 2 {
		t.Errorf("another session has %+v, of %d sessions", got["s2"].Workers, len(got))
	}
	if got["s1"].Count("working") != 2 || got["s1"].Count("blocked") != 1 {
		t.Errorf("%d at work and %d that wait", got["s1"].Count("working"), got["s1"].Count("blocked"))
	}
	// The worker of the closed session stays on record for when the session is back.
	if on := workersOn(store, map[string]sessions.OpenSession{"s9": {Pane: "block:b7", PID: nobody}}); on != "s9: closed working" {
		t.Errorf("after its session was resumed: %s", on)
	}
	if on := workersOn(store, nil); on != "" {
		t.Errorf("with no session open: %s", on)
	}
}

// A worker stays on its session's card when a clear gives the session another ID, and when
// the session is closed and resumed in another pane, in whatever order.
func TestBoardKeepsWorkersThroughClearAndResume(t *testing.T) {
	store := workersOf(t, "")
	put := func(id string, parent worker.Parent) {
		t.Helper()
		if err := store.Put(worker.Worker{ID: id, State: worker.Working, Parent: parent, Since: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	onPane := func(block string, pid int) sessions.OpenSession {
		return sessions.OpenSession{Pane: "block:" + block, PID: pid, State: "done"}
	}
	put("w", worker.Parent{Session: "s1", Pane: "b1", PID: nobody})
	for _, step := range []struct {
		name     string
		sessions map[string]sessions.OpenSession
		want     string
	}{
		{"reported", map[string]sessions.OpenSession{"s1": onPane("b1", nobody)}, "s1: w working"},
		{"cleared: another session ID", map[string]sessions.OpenSession{"s2": onPane("b1", nobody)}, "s2: w working"},
		{"closed", map[string]sessions.OpenSession{"s8": onPane("b8", 1)}, ""},
		{"resumed in another pane, and a new session in the old one",
			map[string]sessions.OpenSession{"s2": onPane("b2", another), "s9": onPane("b1", 1)}, "s2: w working"},
		{"cleared again", map[string]sessions.OpenSession{"s3": onPane("b2", another)}, "s3: w working"},
		{"the session from before the clear is resumed beside it",
			map[string]sessions.OpenSession{"s3": onPane("b2", another), "s2": onPane("b5", 1)}, "s3: w working"},
		{"resumed where Rex does not tell the process", map[string]sessions.OpenSession{"s3": onPane("b6", 0)}, "s3: w working"},
	} {
		if got := workersOn(store, step.sessions); got != step.want {
			t.Fatalf("%s: %q, want %q", step.name, got, step.want)
		}
	}
	workers, err := store.List()
	if err != nil || len(workers) != 1 || workers[0].Parent != (worker.Parent{Session: "s3", Pane: "b2", PID: another}) {
		t.Errorf("on record at the end: %+v, %v", workers, err)
	}

	// The process counts for more than the session ID: the Claude Code that reported the
	// worker keeps it when the session it had before is open in another pane.
	put("x", worker.Parent{Session: "s1", Pane: "b1", PID: nobody})
	if got := workersOn(store, map[string]sessions.OpenSession{"s2": onPane("b1", nobody), "s1": onPane("b4", 1)}); got != "s2: x working" {
		t.Errorf("with the old session open elsewhere: %s", got)
	}
	// A pane of another Claude Code that got the same process ID is not the parent.
	me := os.Getpid()
	put("y", worker.Parent{Session: "gone", Pane: "b3", PID: me, Born: "1.000000"})
	if got := workersOn(store, map[string]sessions.OpenSession{"s7": onPane("b3", me)}); got != "" {
		t.Errorf("with a later process under the parent's ID: %s", got)
	}
}

// While nothing names the session of a pane, the board has it under the pane's own ID. Its
// workers show there, and their records keep the session, which finds them after a resume.
func TestBoardKeepsTheSessionOfWorkersInAPaneWithoutAName(t *testing.T) {
	store := workersOf(t, "")
	if err := store.Put(worker.Worker{ID: "w", State: worker.Working, Parent: worker.Parent{Session: "s1", Pane: "b1", PID: nobody}}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		sessions map[string]sessions.OpenSession
		want     string
	}{
		{map[string]sessions.OpenSession{"b1": {Pane: "b1", PID: nobody}}, "b1: w working"},
		{map[string]sessions.OpenSession{"s1": {Claude: "s1", Pane: "b2", PID: another}}, "s1: w working"},
	} {
		if got := workersOn(store, step.sessions); got != step.want {
			t.Errorf("the board has %q, want %q", got, step.want)
		}
	}
}

// A worker whose record cannot follow its session is lost once that is closed, so the look
// says why, beside the sessions with their workers.
func TestBoardTellsWhenARecordCannotFollow(t *testing.T) {
	store := workersOf(t, "")
	if err := store.Put(worker.Worker{ID: "w", State: worker.Working, Parent: worker.Parent{Session: "s1", Pane: "b1", PID: nobody}}); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root writes every folder")
	}
	folder := filepath.Dir(recorded(t)[0])
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	got, err := withWorkers(store, map[string]sessions.OpenSession{"s2": {Pane: "block:b1", PID: nobody, Claude: "s2"}})
	if err == nil || len(got["s2"].Workers) != 1 {
		t.Errorf("the look gives %+v and says %v", got, err)
	}
}

// The board shows nothing new while it waits for the store, so a program that keeps the store
// does not keep the board, however many records it has to change.
func TestBoardWaitsBrieflyForTheStore(t *testing.T) {
	store := workersOf(t, "")
	for _, id := range []string{"a", "b"} {
		if err := store.Put(worker.Worker{ID: id, State: worker.Working, Parent: worker.Parent{Session: "s1", Pane: "b1", PID: nobody}}); err != nil {
			t.Fatal(err)
		}
	}
	stuck, err := os.Open(filepath.Dir(recorded(t)[0]))
	if err != nil {
		t.Fatal(err)
	}
	defer stuck.Close()
	if err := syscall.Flock(int(stuck.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	cleared := map[string]sessions.OpenSession{"s2": {Claude: "s2", Pane: "b1", PID: nobody}}
	start := time.Now()
	if got := workersOn(store, cleared); got != "s2: a working, s2: b working" {
		t.Errorf("the board has %q", got)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("a look took %s", took)
	}
	// Once the store is free, the next look makes the changes.
	if err := syscall.Flock(int(stuck.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	workersOn(store, map[string]sessions.OpenSession{"s2": {Claude: "s2", Pane: "b1", PID: nobody}})
	workers, err := store.List()
	if err != nil || len(workers) != 2 || workers[0].Parent.Session != "s2" || workers[1].Parent.Session != "s2" {
		t.Errorf("on record after the next look: %+v, %v", workers, err)
	}
}

// tellsOf is an answer about a repository, for a test that does not tell no from no answer.
func tellsOf(ask func(string, claude.Commit) (bool, error)) func(string, claude.Commit) bool {
	return func(repo string, c claude.Commit) bool {
		made, _ := ask(repo, c)
		return made
	}
}
