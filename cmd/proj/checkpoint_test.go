package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	courier = "- The lists go to the printer on the first Monday of a month, by courier. I decided it.\n"
	streets = "- Rows are sorted by street and then by house number, which the carriers asked for.\n  - Not by district: the carriers walk a street at a time.\n"
	decided = "## Settled Decisions\n\n" + courier + streets
)

// proj runs the program as a session does, and returns what it prints.
func (w *world) proj(session string, args ...string) (string, error) {
	w.t.Helper()
	cmd := projCmd(w.t, args...)
	cmd.Env = append(cmd.Env, "CLAUDE_CODE_SESSION_ID="+session)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// decisions writes the decisions file of the world's project.
func (w *world) decisions(text string) string {
	w.t.Helper()
	path := filepath.Join(w.p.Dir, "01-decisions-and-dead-ends.md")
	w.write(path, text)
	return path
}

// A session begins a checkpoint, takes an entry out, and hears of it from "proj record", whose
// first line is what it always was, until the entry is back.
func TestRecordNamesTheEntriesThatAreGone(t *testing.T) {
	w := newWorld(t)
	w.session(other)
	w.decisions(decided)
	readme := w.read2(filepath.Join(w.p.Dir, "README.md"))
	out, err := w.proj(other, "checkpoint", "begin", w.p.Dir)
	if err != nil || !strings.Contains(out, "2 entries") || !strings.Contains(out, "\nthe folder holds: 01-decisions-and-dead-ends.md, README.md\n") {
		t.Fatalf("begin: %v\n%s", err, out)
	}
	if now := w.read2(filepath.Join(w.p.Dir, "README.md")); now != readme {
		t.Errorf("begin changed the README.md:\n%s", now)
	}
	w.decisions("## Settled Decisions\n\n" + courier)
	first := "recorded session " + other + " (" + w.cwd + ") in " + filepath.Join(w.p.Dir, "README.md") + "\n"
	for range 2 {
		out, err = w.proj(other, "record", w.p.Dir)
		if err != nil || !strings.HasPrefix(out, first) {
			t.Fatalf("record: %v\n%s", err, out)
		}
		for _, says := range []string{
			"\n1 entry was there before this checkpoint and is not now:\n",
			"\n  1. 01-decisions-and-dead-ends.md, Settled Decisions\n     " + strings.ReplaceAll(strings.TrimSuffix(streets, "\n"), "\n", "\n     ") + "\n",
			"\nPut it back", "proj record '" + w.p.Dir + "'",
		} {
			if !strings.Contains(out, says) {
				t.Errorf("record does not say %q:\n%s", says, out)
			}
		}
	}
	w.decisions("## Settled Decisions\n\n" + courier + "\n## Dead Ends\n\n" + streets)
	for range 2 {
		if out, err = w.proj(other, "record", w.p.Dir); err != nil || !strings.HasPrefix(out, first) ||
			!strings.HasSuffix(out, "\nall 2 entries from before this checkpoint are still there\n") {
			t.Errorf("record: %v\n%s", err, out)
		}
	}
}

// An entry that "proj record" named and that is still not back is named once more when the next
// checkpoint begins. Begin also says when the README.md gave it no standing instruction to watch.
func TestCheckpointBeginNamesWhatIsStillNotBack(t *testing.T) {
	const unwatched = "\nREADME.md gave no entry: \"proj record\" watches a standing instruction only as a list item under \"## Standing Instructions\"\n"
	w := newWorld(t)
	w.session(other)
	w.decisions(decided)
	if out, err := w.proj(other, "checkpoint", "begin", w.p.Dir); err != nil || !strings.Contains(out, unwatched) || strings.Contains(out, "not back") {
		t.Fatalf("begin: %v\n%s", err, out)
	}
	w.decisions("## Settled Decisions\n\n" + courier)
	if out, err := w.proj(other, "record", w.p.Dir); err != nil || !strings.Contains(out, "\n1 entry was there before this checkpoint and is not now:\n") {
		t.Fatalf("record: %v\n%s", err, out)
	}
	readme := filepath.Join(w.p.Dir, "README.md")
	w.write(readme, w.read2(readme)+"\n## Standing Instructions\n\n- \"Ask me before you print.\"\n")
	out, err := w.proj(old, "checkpoint", "begin", w.p.Dir)
	for _, says := range []string{
		"for \"proj record\" to compare with: 2 entries\n",
		"\n\n1 entry that the last \"proj record\" here named is still not back:\n\n  1. 01-decisions-and-dead-ends.md, Settled Decisions\n     " +
			strings.ReplaceAll(strings.TrimSuffix(streets, "\n"), "\n", "\n     ") + "\n\nPut it back",
		"It is named here for the last time.\n",
	} {
		if err != nil || !strings.Contains(out, says) {
			t.Errorf("begin does not say %q: %v\n%s", says, err, out)
		}
	}
	if strings.Contains(out, "gave no entry") {
		t.Errorf("begin says that a README.md with a standing instruction gave none:\n%s", out)
	}
	if out, err := w.proj(old, "record", w.p.Dir); err != nil || !strings.HasSuffix(out, "\nall 2 entries from before this checkpoint are still there\n") {
		t.Errorf("record after it: %v\n%s", err, out)
	}
}

// read2 returns the text of a file.
func (w *world) read2(path string) string {
	w.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		w.t.Fatal(err)
	}
	return string(data)
}

// "proj record PATH" has no session to record outside Claude Code, and compares all the same.
func TestRecordWithoutASessionCompares(t *testing.T) {
	w := newWorld(t)
	w.decisions(decided)
	if out, err := w.proj("", "checkpoint", "begin", w.p.Dir); err != nil {
		t.Fatalf("begin: %v\n%s", err, out)
	}
	w.decisions("## Settled Decisions\n\n" + streets)
	out, err := w.proj("", "record", w.p.Dir)
	if err != nil || !strings.HasPrefix(out, "P-001 x starts fresh from the checkpoint ") || strings.Contains(out, "recorded session") ||
		!strings.Contains(out, "\n1 entry was there before this checkpoint and is not now:\n") || !strings.Contains(out, "\n     "+courier) {
		t.Errorf("record: %v\n%s", err, out)
	}
}

// Nothing to compare with is said in as many words, and so is a copy that cannot be read: neither
// is "all entries are still there".
func TestRecordSaysWhenNothingWasCompared(t *testing.T) {
	w := newWorld(t)
	w.session(other)
	w.decisions(decided)
	out, err := w.proj(other, "record", w.p.Dir)
	if want := "\nnothing was compared: \"proj checkpoint begin\" was not run here for this checkpoint\n"; err != nil || !strings.HasSuffix(out, want) {
		t.Errorf("without begin: %v\n%s", err, out)
	}
	// A project that is named and not given by a path has no folder to compare.
	if out, err = w.proj(other, "record", "1"); err != nil || strings.Contains(out, "compared") {
		t.Errorf("by number: %v\n%s", err, out)
	}
	if out, err = w.proj(other, "checkpoint", "begin", w.p.Dir); err != nil {
		t.Fatalf("begin: %v\n%s", err, out)
	}
	kept, err := findKept()
	if err != nil || len(kept.others) != 0 || !slices.ContainsFunc(kept.files, func(file string) bool {
		return filepath.Base(filepath.Dir(file)) == "checkpoints"
	}) {
		t.Fatalf("what rex-proj keeps: %+v, %v", kept, err)
	}
	for _, file := range kept.files {
		if filepath.Base(filepath.Dir(file)) == "checkpoints" {
			w.write(file, "{")
		}
	}
	out, err = w.proj(other, "record", w.p.Dir)
	if err != nil || !strings.Contains(out, "\nnothing was compared: the copy of the checkpoint in ") || !strings.Contains(out, " cannot be read: ") {
		t.Errorf("with a broken copy: %v\n%s", err, out)
	}
	// Uninstalling takes the copies with the other files, and the folder they were in.
	if err := kept.remove(io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(kept.dir, "checkpoints")); err == nil {
		t.Errorf("the folder of the copies is still there")
	}
}

// A checkpoint that began and was not recorded keeps its copy, and the next session to begin
// hears who began it and when.
func TestCheckpointBeginWhileAnotherIsNotRecorded(t *testing.T) {
	w := newWorld(t)
	w.decisions(decided)
	if out, err := w.proj(old, "checkpoint", "begin", filepath.Join(w.p.Dir, "README.md")); err != nil || !strings.Contains(out, "2 entries") {
		t.Fatalf("begin through the README.md: %v\n%s", err, out)
	}
	w.decisions("")
	out, err := w.proj(other, "checkpoint", "begin", w.p.Dir)
	for _, says := range []string{"session " + old + " began a checkpoint in ", " a moment ago and has not recorded it\n", "the copy from then stays, with 2 entries", "wait for it"} {
		if err != nil || !strings.Contains(out, says) {
			t.Errorf("begin by another session does not say %q: %v\n%s", says, err, out)
		}
	}
	if out, err = w.proj(old, "checkpoint", "begin", w.p.Dir); err != nil || !strings.Contains(out, "this session began a checkpoint in ") || strings.Contains(out, "wait for it") {
		t.Errorf("begin again: %v\n%s", err, out)
	}
	if out, err = w.proj("", "checkpoint", "begin", w.p.Dir); err != nil || !strings.Contains(out, "session "+old+" began") {
		t.Errorf("begin outside Claude Code: %v\n%s", err, out)
	}
}

func TestCheckpointBeginTakesOneFolder(t *testing.T) {
	w := newWorld(t)
	for _, c := range []struct {
		args []string
		says string
	}{
		{[]string{"checkpoint", "begin"}, "wrong number of arguments: 0; the command is: proj checkpoint begin PATH"},
		{[]string{"checkpoint", "begin", filepath.Join(w.p.Dir, "none")}, "a checkpoint needs its folder, so make that first"},
		{[]string{"checkpoint", "nope"}, `unknown command "nope" for "proj checkpoint"; it has begin`},
	} {
		if out, err := w.proj(other, c.args...); err == nil || !strings.Contains(out, c.says) {
			t.Errorf("proj %s: %v\n%s", strings.Join(c.args, " "), err, out)
		}
	}
	// The shell offers folders for it, and no files.
	if out, err := w.proj(other, "__complete", "checkpoint", "begin", ""); err != nil || !strings.HasPrefix(out, ":16\n") {
		t.Errorf("completion: %v\n%s", err, out)
	}
	if out, err := w.proj(other, "checkpoint", "begin", "--help"); err != nil || !strings.Contains(out, `"proj record"`) || !strings.Contains(out, "~/Library/Caches/proj") {
		t.Errorf("help: %v\n%s", err, out)
	}
}

func TestAgo(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "a moment ago", 59 * time.Second: "a moment ago", time.Minute: "1 minute ago", 3*time.Minute + time.Second: "3 minutes ago",
		time.Hour: "1 hour ago", 47 * time.Hour: "47 hours ago", 48 * time.Hour: "2 days ago", -time.Hour: "a moment ago",
	} {
		if got := ago(d); got != want {
			t.Errorf("ago(%v) = %q, want %q", d, got, want)
		}
	}
}
