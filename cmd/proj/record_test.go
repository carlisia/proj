package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestRecordNumberKeepsTheCheckpoint(t *testing.T) {
	w := newWorld(t)
	readme := filepath.Join(w.p.Dir, "README.md")
	w.write(readme, "---\ncheckpoint: 2026-12-01\n---\n# X\n")
	cmd := recordCmd()
	cmd.SetArgs([]string{"1", "--session", old})
	cmd.SetOut(io.Discard)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	p := w.load(w.p.Dir)
	if p.Session != old || p.Checkpoint != filepath.Join(w.p.Dir, "2026-12-01", "README.md") {
		t.Errorf("p = %+v", p)
	}
	if err := w.open(p, true); err == nil || !strings.Contains(err.Error(), "proj record PATH") {
		t.Errorf("err = %v, want one that says how to set another checkpoint", err)
	}
}

// record runs "proj record" as the session does, and returns what it prints.
func (w *world) record(session string, args ...string) (string, error) {
	w.t.Setenv("CLAUDE_CODE_SESSION_ID", session)
	cmd := recordCmd()
	var out strings.Builder
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SilenceUsage = true
	err := cmd.Execute()
	return out.String(), err
}

// session adds a session that has a transcript.
func (w *world) session(id string) {
	w.write(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "-w", id+".jsonl"), fmt.Sprintf("{\"cwd\":%q}\n", w.cwd))
}

const other = "33333333-3333-3333-3333-333333333333"

func TestRecordSaysWhatChanged(t *testing.T) {
	w := newWorld(t)
	w.session(other)
	root := filepath.Dir(w.p.Dir)
	w.write(filepath.Join(root, "P-002 y", "c-1", "README.md"), "# C\n")
	out, err := w.record(other, filepath.Join(root, "P-002 y", "c-1"))
	if want := "\nP-002 y: status active, checkpoint c-1/README.md\n"; err != nil || !strings.Contains(out, want) {
		t.Errorf("out = %q, %v; want %q", out, err, want)
	}
	if out, err = w.record(other, "1"); err != nil || !strings.Contains(out, "\nP-002 y resumes this session too\n") {
		t.Errorf("shared: out = %q, %v", out, err)
	}
	repo := t.TempDir()
	if out, err = w.record(other, repo); err == nil || !strings.Contains(err.Error(), "is not in your workspace, "+root) {
		t.Errorf("elsewhere: out = %q, %v", out, err)
	}
	if left, err := os.ReadDir(repo); err != nil || len(left) > 0 {
		t.Errorf("elsewhere: %v, %v, want nothing written", left, err)
	}
}

func TestRecordOffersTheWayBack(t *testing.T) {
	w := newWorld(t)
	w.session(other)
	want := fmt.Sprintf("to go back to the session before it:\nproj record '%s' --session %s\n", w.p.Name, old)
	for _, arg := range []string{"1", w.p.Dir, "1"} {
		if out, err := w.record(other, arg); err != nil || !strings.Contains(out, "\n"+want) {
			t.Errorf("record %s: %q, %v", arg, out, err)
		}
	}
	if _, err := w.record(other, w.p.Name, "--session", old); err != nil {
		t.Fatal(err)
	}
	if p := w.load(w.p.Dir); p.Session != old || p.Previous != other {
		t.Errorf("p = %+v", p)
	}
}

func TestRecordOffersNoWayBackToASessionThatIsGone(t *testing.T) {
	w := newWorld(t)
	w.session(other)
	w.write(filepath.Join(w.p.Dir, "README.md"), "---\nclaude_session: 44444444-4444-4444-4444-444444444444\nclaude_previous: 55555555-5555-5555-5555-555555555555\n---\n")
	if out, err := w.record(other, "1"); err != nil || strings.Contains(out, "go back") {
		t.Errorf("out = %q, %v", out, err)
	}
}

func TestRecordOutsideClaudeCode(t *testing.T) {
	w := newWorld(t)
	if _, err := w.record("", "1", "x"); err == nil || !strings.Contains(err.Error(), "\"! proj record 1 x\"") {
		t.Errorf("err = %v, want one that says where it works", err)
	}
	w.write(filepath.Join(w.p.Dir, "c-2", "README.md"), "# C\n")
	if out, err := w.record("", filepath.Join(w.p.Dir, "c-2")); err != nil || strings.Contains(out, "recorded session") {
		t.Errorf("out = %q, %v", out, err)
	}
	if p := w.load(w.p.Dir); p.Session != old || p.Checkpoint != filepath.Join(w.p.Dir, "c-2", "README.md") {
		t.Errorf("p = %+v", p)
	}
	repo := t.TempDir()
	w.write(filepath.Join(repo, "README.md"), "# R\n")
	for _, dir := range []string{repo, filepath.Join(w.p.Dir, "none")} {
		if _, err := w.record("", dir); err == nil {
			t.Errorf("%s became a checkpoint", dir)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(repo, "README.md")); string(data) != "# R\n" {
		t.Errorf("the repository changed: %q", data)
	}
}

func TestRecordAloneListsTheProjects(t *testing.T) {
	w := newWorld(t)
	if out, err := w.record(old); err == nil || !strings.Contains(out, w.p.Name) {
		t.Errorf("out = %q, %v", out, err)
	}
}

func TestRecordTakesWhatNamesTheFolder(t *testing.T) {
	w := newWorld(t)
	readme := filepath.Join(w.p.Dir, "c-2", "README.md")
	w.write(readme, "# C\n")
	if _, err := w.record(old, readme); err != nil || w.load(w.p.Dir).Checkpoint != readme {
		t.Errorf("err = %v, checkpoint %q", err, w.load(w.p.Dir).Checkpoint)
	}
	t.Chdir(w.p.Dir)
	if _, err := w.record(old, "c-2"); err == nil || !strings.Contains(err.Error(), "\"./c-2\"") {
		t.Errorf("err = %v, want one that says how to name a folder", err)
	}
}

func TestRecordNoneUnlinks(t *testing.T) {
	w := newWorld(t)
	w.write(filepath.Join(w.p.Dir, "README.md"), "# X\n")
	if out, err := w.record(old, "1"); err != nil || !strings.HasSuffix(out, "to unlink it:\nproj record 'P-001 x' --session none\n") {
		t.Errorf("out = %q, %v", out, err)
	}
	sub := filepath.Join(w.p.Dir, "c-1", "README.md")
	w.write(sub, "# C\n")
	for _, arg := range []string{"1", w.p.Dir, filepath.Dir(sub), sub} {
		if _, err := w.record(old, "1"); err != nil {
			t.Fatal(err)
		}
		out, err := w.record(old, arg, "--session", "none")
		if err != nil || out != "P-001 x has no session now\n" || w.load(w.p.Dir).Session != "" {
			t.Errorf("%s: out = %q, %v, p = %+v", arg, out, err, w.load(w.p.Dir))
		}
	}
	if data, _ := os.ReadFile(sub); string(data) != "# C\n" {
		t.Errorf("the checkpoint changed: %q", data)
	}
	w.write(filepath.Join(w.p.Dir, "README.md"), "# X\n\n## Sessions\n\n- 2026-01-02 "+other+"\n")
	if out, err := w.record(old, "1", "--session", "none"); err != nil || !strings.Contains(out, "now resumes session "+other) {
		t.Errorf("listed: out = %q, %v", out, err)
	}
}

// A session that Claude Code has named and not yet saved is not recorded, and the error says
// what to do.
func TestRecordOfASessionNotYetSaved(t *testing.T) {
	w := newWorld(t)
	before := w.load(w.p.Dir).Session
	_, err := w.record("named-and-not-saved", "1")
	if err == nil || !strings.Contains(err.Error(), "no transcript") || !strings.Contains(err.Error(), "record again") {
		t.Errorf("got %v; want what to do about a session with no transcript", err)
	}
	if now := w.load(w.p.Dir).Session; now != before {
		t.Errorf("the project's session went from %q to %q", before, now)
	}
}

func TestRecordRefusesASessionThatIsAPath(t *testing.T) {
	w := newWorld(t)
	before := w.load(w.p.Dir).Session
	if out, err := w.record("x/../"+old, "1"); err == nil || !strings.Contains(err.Error(), "is a path") {
		t.Errorf("out = %q, %v", out, err)
	}
	if now := w.load(w.p.Dir).Session; now != before {
		t.Errorf("the session became %q", now)
	}
}

// A project whose README.md cannot be read is not said to have no session.
func TestRecordNoneOfAnUnreadableProject(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	w := newWorld(t)
	readme := filepath.Join(w.p.Dir, "README.md")
	if err := os.Chmod(readme, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(readme, 0o644) })
	if out, err := w.record("none", "1"); err == nil || !strings.Contains(err.Error(), w.p.Name) || strings.Contains(out, "no session now") {
		t.Errorf("out = %q, err = %v; want an error that names the project", out, err)
	}
	if err := os.Chmod(readme, 0o644); err != nil {
		t.Fatal(err)
	}
	if p := w.load(w.p.Dir); p.Session != old {
		t.Errorf("the project's session became %q", p.Session)
	}
}

// The folder of a session is recorded as the transcript has it, and shown without what a
// terminal would act on.
func TestRecordShowsAFolderAsText(t *testing.T) {
	w := newWorld(t)
	w.cwd = filepath.Join(t.TempDir(), "sh\u009b31med\x1b]0;t\a")
	entry, err := json.Marshal(map[string]string{"cwd": w.cwd})
	if err != nil {
		t.Fatal(err)
	}
	w.write(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "-w", other+".jsonl"), string(entry))
	out, err := w.record(other, "1")
	if err != nil || strings.ContainsAny(out, "\u009b\x1b\a") || !strings.Contains(out, "sh31med]0;t)") {
		t.Errorf("out = %q, %v", out, err)
	}
	if p := w.load(w.p.Dir); p.Cwd != w.cwd {
		t.Errorf("the folder on record is %q, want %q", p.Cwd, w.cwd)
	}
}

// The tab that an open just made is not where the project opens once it has another session, whether
// the record names it by its number, its folder or a checkpoint in it.
func TestRecordEndsTheWayToTheStartingTab(t *testing.T) {
	for _, name := range []string{"number", "folder", "checkpoint"} {
		w := newWorld(t)
		w.session(other)
		w.write(filepath.Join(w.fake, "tab"), "/bin/sh")
		w.write(filepath.Join(w.p.Dir, "c-1", "README.md"), "# C\n")
		if err := w.open(w.p, false); err != nil {
			t.Fatal(err)
		}
		arg := map[string]string{"number": "1", "folder": w.p.Dir, "checkpoint": filepath.Join(w.p.Dir, "c-1")}[name]
		if out, err := w.record(other, arg); err != nil {
			t.Fatalf("%s: %v", out, err)
		}
		if err := w.open(w.load(w.p.Dir), false); err != nil {
			t.Fatal(err)
		}
		if tabs := w.tabs(); len(tabs) != 2 || !strings.HasSuffix(tabs[1], other) {
			t.Errorf("by its %s: tabs = %q", name, tabs)
		}
	}
}

// Every command on a project leaves one that is not in the workspace as it is, and says why.
func TestNoCommandTakesAProjectFromElsewhere(t *testing.T) {
	for name, args := range map[string][]string{
		"list":             {"--paths"},
		"open":             {"--fresh"},
		"archive":          nil,
		"unarchive":        nil,
		"move":             {"work"},
		"record":           {"--session", old},
		"record none":      {"--session", "none"},
		"checkpoint begin": nil,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.filed("work", "work/P-002 y")
			away := t.TempDir()
			dir := filepath.Join(away, "P-003 elsewhere")
			if name == "unarchive" {
				dir = filepath.Join(away, "x_Archived", "P-003 elsewhere")
			}
			const text = "---\nstatus: waiting\n---\n# X\n"
			w.write(filepath.Join(dir, "README.md"), text)
			cmd := map[string]func() *cobra.Command{
				"list": listCmd, "open": openCmd, "archive": archiveCmd, "unarchive": unarchiveCmd, "move": moveCmd,
				"record": recordCmd, "record none": recordCmd, "checkpoint begin": checkpointBeginCmd,
			}[name]()
			cmd.SetArgs(append([]string{dir}, args...))
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)
			if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "is not in your workspace") {
				t.Errorf("err = %v, want one that says it is not in the workspace", err)
			}
			if got, err := os.ReadFile(filepath.Join(dir, "README.md")); err != nil || string(got) != text {
				t.Errorf("README.md = %q, %v, want it as it was", got, err)
			}
		})
	}
}
