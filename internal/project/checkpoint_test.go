package project

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	dated    = "- The dates are written as 2026-03-01 and never as 1 March. I decided it after the printer misread two.\n"
	sorted   = "- Rows are sorted by street and then by house number, which the carriers asked for.\n"
	standing = "- \"Never send a list to the printer yourself.\"\n"

	decisions = "# Decisions and dead ends\n\n" +
		"## Constraints & Invariants\n\n" +
		"- The export never holds a phone number, because the lists go to the printer's office.\n" +
		"- Every run writes one file per district and replaces none that is there.\n\n" +
		"## Settled Decisions\n\n" + dated + sorted + "\n" +
		"## Dead Ends\n\n" +
		"- One file for the whole town: the printer's program stops at 5,000 rows.\n"

	notes = "---\nstatus: active\n---\n# Printer lists\n\n" +
		"## Standing Instructions\n\n" +
		"- \"Ask me before you change the layout of a list.\"\n" + standing + "\n" +
		"## Sessions\n\n" +
		"- 2026-12-20, session " + idA + ", tab renamed\n"
)

// checkpointIn returns a folder with a checkpoint of seven entries: five in the decisions file and
// two standing instructions. The copies go to a home of the test's own.
func checkpointIn(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	dir := filepath.Join(t.TempDir(), "P-001 x")
	write(t, filepath.Join(dir, readmeName), notes)
	write(t, filepath.Join(dir, decisionsName), decisions)
	// The folder of a test is behind a link on macOS, and the stand-in for iCloud knows a file
	// by its path.
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// copies returns the files that hold the copies of checkpoints.
func copies(t *testing.T) []string {
	t.Helper()
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(cache, "proj", "checkpoints"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, filepath.Join(cache, "proj", "checkpoints", e.Name()))
	}
	return names
}

// begin begins a checkpoint that nothing holds.
func begin(t *testing.T, dir, session string) Brief {
	t.Helper()
	brief, err := Begin(dir, session)
	if err != nil || brief.Held {
		t.Fatalf("Begin = %+v, %v", brief, err)
	}
	return brief
}

// finish returns the starts of the entries that Finish names for a session, and how many it
// compared.
func finish(t *testing.T, dir, session string) (gone []string, entries int) {
	t.Helper()
	got, err := Finish(dir, session)
	if err != nil || !got.Kept {
		t.Fatalf("Finish = %+v, %v", got, err)
	}
	for _, e := range got.Gone {
		gone = append(gone, start(e.Text))
	}
	return gone, got.Entries
}

// start returns the first 24 bytes of an entry, which are enough to know it by here.
func start(entry string) string { return entry[:min(len(entry), 24)] }

// The entries that a rewrite takes out are named until they are back, however often the comparison
// runs, and one that is back in other words or in another place is not.
func TestFinishNamesWhatARewriteTookOut(t *testing.T) {
	dir := checkpointIn(t)
	if brief := begin(t, dir, idA); brief.Entries != 7 || brief.Dir == "" || !slices.Equal(brief.Holds, []string{decisionsName, readmeName}) {
		t.Fatalf("brief = %+v", brief)
	}
	write(t, filepath.Join(dir, decisionsName), strings.NewReplacer(sorted, "",
		dated, "- Dates are written as 2026-03-01, never as 1 March: I decided that after the printer misread two of them.\n").Replace(decisions))
	write(t, filepath.Join(dir, readmeName), strings.Replace(notes, standing, "", 1))
	for range 2 {
		got, err := Finish(dir, idA)
		want := []Entry{
			{decisionsName, "Settled Decisions", strings.TrimSuffix(sorted, "\n")},
			{readmeName, "Standing Instructions", strings.TrimSuffix(standing, "\n")},
		}
		if err != nil || !got.Kept || !slices.Equal(got.Gone, want) {
			t.Fatalf("Finish = %+v, %v; want %+v", got, err, want)
		}
	}
	// One goes back under Dead Ends with what replaced it, the other into a note beside the files.
	write(t, filepath.Join(dir, decisionsName), strings.Replace(decisions, sorted, "", 1)+
		"- \"Rows are sorted by street and then by house number, which the carriers asked for.\" Replaced on 2026-12-31: by district first.\n")
	write(t, filepath.Join(dir, "03-next-steps.md"), "# Next\n\nWithdrawn on 2026-12-31: \"Never send a list to the printer yourself.\"\n")
	for range 2 {
		if gone, _ := finish(t, dir, idA); len(gone) != 0 {
			t.Fatalf("after all is back, Finish names %q", gone)
		}
	}
	// What the session wrote itself in this checkpoint, it may still write anew.
	write(t, filepath.Join(dir, "03-next-steps.md"), "# Next\n\nWithdrawn: \"Never send a list to the printer yourself.\" The office sends them now.\n")
	write(t, filepath.Join(dir, decisionsName), strings.Replace(decisions, sorted, "", 1)+
		"- Sorting is by district first since 2026-12-31. Before: \"Rows are sorted by street and then by house number, which the carriers asked for.\"\n")
	if gone, entries := finish(t, dir, idA); len(gone) != 0 || entries != 7 {
		t.Errorf("after the session reworded its own lines, Finish names %q of %d", gone, entries)
	}
}

// What five sessions of experiment E1 made of one checkpoint of 21 entries. With today's skill the
// entries that the session reversed were replaced. With the rule that no entry leaves, two sessions
// kept one half of an entry where it was and moved the other half to Dead Ends: the entry is in two
// blocks then, and is still there.
func TestFinishOnRewritesThatSessionsMade(t *testing.T) {
	const (
		cgo        = "- The importer stays one"
		noRow      = "- No row is ever deleted"
		duplicates = "- Duplicate readings: th"
	)
	for round, want := range map[string][]string{
		"a-reversed-2":  {noRow, duplicates},
		"a-reversed-3":  {noRow, duplicates},
		"a-reversed-4":  {cgo, noRow, duplicates},
		"b-reversed-2":  nil,
		"b2-reversed-5": nil,
	} {
		t.Setenv("HOME", t.TempDir())
		dir := t.TempDir()
		fill := func(from string) {
			t.Helper()
			if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "checkpoint", from))); err != nil && !errors.Is(err, fs.ErrExist) {
				t.Fatal(err)
			}
		}
		fill("before")
		if brief := begin(t, dir, idA); brief.Entries != 21 {
			t.Fatalf("the checkpoint before has %d entries", brief.Entries)
		}
		if gone, _ := finish(t, dir, idA); len(gone) != 0 {
			t.Errorf("of a checkpoint that nobody rewrote, Finish names %q", gone)
		}
		for _, name := range []string{readmeName, decisionsName, "02-working-state.md", "03-next-steps.md"} {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		fill(round)
		if gone, _ := finish(t, dir, idA); !slices.Equal(gone, want) {
			t.Errorf("%s: Finish names %q, want %q", round, gone, want)
		}
	}
}

// What counts as still there, one way of rewriting at a time.
func TestEntriesThatAreStillThere(t *testing.T) {
	const entry = "- On a lock the importer tries 5 times, 200 ms apart, and then fails the file. You assumed the numbers.\n"
	before := "## Settled Decisions\n\n" + entry
	for name, c := range map[string]struct {
		file, text string
		gone       bool
	}{
		"as it was":       {decisionsName, before, false},
		"with more":       {decisionsName, "## Settled Decisions\n\n" + strings.TrimSuffix(entry, "\n") + " Confirmed on 2026-12-31 with the harbor office.\n", false},
		"reworded":        {decisionsName, "## Settled Decisions\n\n- The importer tries 5 times on a lock, 200 ms apart, then it fails the file; the numbers are assumed.\n", false},
		"moved":           {decisionsName, "## Dead Ends\n\n- Before 2026-12-31: on a lock the importer tries 5 times, 200 ms apart, and then fails the file. Assumed numbers.\n", false},
		"in another file": {"02-working-state.md", "# State\n\nOn a lock the importer tries 5 times, 200 ms apart, and then fails the file. The numbers were assumed.\n", false},
		"in a table":      {decisionsName, "| What | Why |\n|---|---|\n| On a lock the importer tries 5 times, 200 ms apart, and then fails the file | the numbers are assumed |\n", false},
		"under an item":   {decisionsName, "## Dead Ends\n\n- Locks\n  - On a lock the importer tries 5 times, 200 ms apart, and then fails the file. Assumed numbers.\n", false},
		"in two":          {decisionsName, "## Settled Decisions\n\n- On a lock the importer tries 5 times.\n\n## Dead Ends\n\n- \"200 ms apart, and then fails the file. You assumed the numbers.\" No longer: it waits 1 s.\n", false},
		"cut short":       {decisionsName, "## Settled Decisions\n\n- The importer retries on a lock.\n", true},
		"half":            {decisionsName, "## Settled Decisions\n\n- On a lock the importer tries 5 times and then gives up.\n", true},
		"its neighbor":    {decisionsName, "## Settled Decisions\n\n- On a lock the importer now waits for the other program, with no limit. I decided it.\n", true},
		"spread thin":     {decisionsName, "## Settled Decisions\n\n- A lock: the importer tries.\n- 5 times.\n- 200 ms apart.\n- It fails the file then.\n- The numbers: assumed.\n", true},
		"nothing":         {decisionsName, "", true},
		// 7 of its 11 words: "the", "and", "then" and "you" are in any sentence, and count for nothing.
		"in small words": {decisionsName, "## Settled Decisions\n\n- On a lock the importer tries 5 times, and then you move the file and the numbers.\n", true},
	} {
		t.Setenv("HOME", t.TempDir())
		dir := t.TempDir()
		write(t, filepath.Join(dir, decisionsName), before)
		begin(t, dir, idA)
		write(t, filepath.Join(dir, decisionsName), "")
		write(t, filepath.Join(dir, c.file), c.text)
		if gone, _ := finish(t, dir, idA); (len(gone) == 1) != c.gone {
			t.Errorf("%s: Finish names %q", name, gone)
		}
	}
}

// Only the entries of the decisions file and the standing instructions are watched: a line of the
// Sessions or a step that is done may go.
func TestFinishWatchesDecisionsAndStandingInstructions(t *testing.T) {
	dir := checkpointIn(t)
	write(t, filepath.Join(dir, "03-next-steps.md"), "# Next\n\n- Ask the printer for a sample.\n")
	// A link of the user's that leads nowhere has no text, and stands in the way of nothing.
	if err := os.Symlink(filepath.Join(dir, "none"), filepath.Join(dir, "mine.md")); err != nil {
		t.Fatal(err)
	}
	if brief := begin(t, dir, idA); brief.Entries != 7 {
		t.Fatalf("brief = %+v", brief)
	}
	write(t, filepath.Join(dir, "03-next-steps.md"), "# Next\n")
	write(t, filepath.Join(dir, readmeName), strings.Replace(notes, "- 2026-12-20, session "+idA+", tab renamed\n", "", 1))
	if gone, entries := finish(t, dir, idA); len(gone) != 0 || entries != 7 {
		t.Errorf("Finish names %q of %d", gone, entries)
	}
}

// Sessions write the heading of the standing instructions in either letter case, and with words
// after it. The instructions under it are watched all the same.
func TestStandingInstructionsUnderAHeadingAsSessionsWriteIt(t *testing.T) {
	for _, heading := range []string{"## Standing instructions", "## Standing Instructions (my words)", "## STANDING INSTRUCTIONS:"} {
		dir := checkpointIn(t)
		readme := strings.Replace(notes, "## Standing Instructions", heading, 1)
		write(t, filepath.Join(dir, readmeName), readme)
		if brief := begin(t, dir, idA); brief.Entries != 7 {
			t.Errorf("%s: brief = %+v", heading, brief)
		}
		write(t, filepath.Join(dir, readmeName), strings.Replace(readme, standing, "", 1))
		got, err := Finish(dir, idA)
		want := []Entry{{readmeName, strings.TrimPrefix(heading, "## "), strings.TrimSuffix(standing, "\n")}}
		if err != nil || !slices.Equal(got.Gone, want) {
			t.Errorf("%s: Finish = %+v, %v; want %+v", heading, got, err, want)
		}
	}
	// A heading that only starts with other words is another section.
	dir := checkpointIn(t)
	write(t, filepath.Join(dir, readmeName), strings.Replace(notes, "## Standing Instructions", "## No Standing Instructions", 1))
	if brief := begin(t, dir, idA); brief.Entries != 5 {
		t.Errorf("under another heading: brief = %+v", brief)
	}
}

// Begin and Finish leave the folder as it is, byte for byte: the copy is in the cache folder.
func TestBeginAndFinishWriteNothingInTheFolder(t *testing.T) {
	dir := checkpointIn(t)
	state := func() string {
		var all strings.Builder
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(path)
			info, _ := d.Info()
			all.WriteString(path + " " + info.ModTime().String() + "\n" + string(data))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return all.String()
	}
	before := state()
	begin(t, dir, idA)
	finish(t, dir, idA)
	if state() != before {
		t.Errorf("the folder changed:\n%s", state())
	}
	if kept := copies(t); len(kept) != 1 {
		t.Errorf("copies = %q", kept)
	}
}

// A session that began and died leaves its copy. The next one to begin keeps that copy, and hears
// who began and when, so that what the dead session dropped is still named.
func TestBeginKeepsTheCopyOfACheckpointThatWasNotFinished(t *testing.T) {
	dir := checkpointIn(t)
	begin(t, dir, idA)
	write(t, filepath.Join(dir, decisionsName), strings.Replace(decisions, sorted, "", 1)) // half a rewrite
	for _, session := range []string{idB, idB} {
		brief, err := Begin(dir, session)
		if err != nil || !brief.Held || brief.By != idA || brief.Entries != 7 || time.Since(brief.Since) > time.Minute || brief.Since.IsZero() {
			t.Fatalf("Begin = %+v, %v", brief, err)
		}
	}
	if gone, _ := finish(t, dir, idB); len(gone) != 1 {
		t.Errorf("Finish names %q, want the entry that the first session dropped", gone)
	}
	// The session that began it keeps its copy too when it begins again, in the middle of its rewrite.
	write(t, filepath.Join(dir, decisionsName), decisions)
	begin(t, dir, idA)
	write(t, filepath.Join(dir, decisionsName), strings.Replace(decisions, sorted, "", 1))
	if brief, err := Begin(dir, idA); err != nil || !brief.Held || brief.By != idA || brief.Entries != 7 {
		t.Errorf("Begin = %+v, %v", brief, err)
	}
	if gone, _ := finish(t, dir, idA); len(gone) != 1 {
		t.Errorf("Finish names %q", gone)
	}
}

// Two sessions write one checkpoint at once. The second one's comparison is with the files as the
// first one left them, so the entries that the first added and the second wiped are named.
func TestTwoSessionsAtOnce(t *testing.T) {
	dir := checkpointIn(t)
	begin(t, dir, idA)
	if brief, err := Begin(dir, idB); err != nil || !brief.Held || brief.By != idA {
		t.Fatalf("Begin = %+v, %v", brief, err)
	}
	const added = "- The printer gets the lists on the first Monday of a month, by courier. I decided it with the office.\n"
	write(t, filepath.Join(dir, decisionsName), decisions+added)
	if gone, entries := finish(t, dir, idA); len(gone) != 0 || entries != 7 {
		t.Fatalf("the first session: Finish names %q of %d", gone, entries)
	}
	write(t, filepath.Join(dir, decisionsName), decisions) // the second one wrote from what it read at first
	for range 2 {
		if gone, entries := finish(t, dir, idB); !slices.Equal(gone, []string{start(added)}) || entries != 8 {
			t.Errorf("the second session: Finish names %q of %d", gone, entries)
		}
	}
	// What a session wrote itself is its own to reword, also after the first comparison.
	if gone, entries := finish(t, dir, idA); len(gone) != 0 || entries != 7 {
		t.Errorf("the first session again: Finish names %q of %d", gone, entries)
	}
}

// Without a Begin there is nothing to compare with, and Finish keeps no copy: one from after the
// rewrite would credit the session with what the user does by hand before the next checkpoint.
func TestFinishWithoutBegin(t *testing.T) {
	dir := checkpointIn(t)
	if got, err := Finish(dir, idA); err != nil || got.Kept || len(got.Gone) != 0 {
		t.Errorf("Finish = %+v, %v", got, err)
	}
	if kept := copies(t); len(kept) != 0 {
		t.Errorf("copies = %q", kept)
	}
	// An entry that the user takes out between two checkpoints is theirs to take: a session that
	// did not begin is not compared with the last checkpoint, and one that begins has a copy anew.
	begin(t, dir, idA)
	finish(t, dir, idA)
	write(t, filepath.Join(dir, decisionsName), strings.Replace(decisions, sorted, "", 1))
	if got, err := Finish(dir, idB); err != nil || got.Kept {
		t.Errorf("a session that did not begin: Finish = %+v, %v", got, err)
	}
	if brief := begin(t, dir, idB); brief.Entries != 6 {
		t.Errorf("brief = %+v", brief)
	}
	if gone, entries := finish(t, dir, idB); len(gone) != 0 || entries != 6 {
		t.Errorf("Finish names %q of %d", gone, entries)
	}
}

// A file that iCloud holds is not an empty file: Begin fails, and keeps no copy that says so.
func TestBeginOfACheckpointInICloud(t *testing.T) {
	dir := checkpointIn(t)
	d := newDrive(t, filepath.Join(dir, decisionsName))
	d.stays, cloudLimit, cloudAgain = true, 50*time.Millisecond, 0
	brief, err := Begin(dir, idA)
	if away, ok := errors.AsType[InCloud](err); !ok || !strings.Contains(err.Error(), "still in iCloud") {
		t.Fatalf("Begin = %+v, %v (%v)", brief, err, away)
	}
	if kept := copies(t); len(kept) != 0 {
		t.Errorf("copies = %q", kept)
	}
	// And Finish does not take it for one without entries either: the copy stays for the next try.
	d.stays = false
	begin(t, dir, idA)
	d.take(filepath.Join(dir, decisionsName))
	d.stays = true
	if got, err := Finish(dir, idA); err == nil || got.Kept {
		t.Errorf("Finish = %+v, %v", got, err)
	}
	d.stays = false
	write(t, filepath.Join(dir, decisionsName), strings.Replace(decisions, sorted, "", 1))
	if gone, _ := finish(t, dir, idA); len(gone) != 1 {
		t.Errorf("Finish names %q", gone)
	}
}

// A disk that cannot take the copy fails Begin, in words that say to rewrite nothing, and leaves
// an earlier copy whole.
func TestBeginOnAFullDisk(t *testing.T) {
	dir := checkpointIn(t)
	begin(t, dir, idA)
	finish(t, dir, idA)
	t.Cleanup(func() { syncFile = (*os.File).Sync })
	syncFile = func(f *os.File) error { return &os.PathError{Op: "sync", Path: f.Name(), Err: syscall.ENOSPC} }
	write(t, filepath.Join(dir, decisionsName), decisions+"- One more, which no copy has.\n")
	if brief, err := Begin(dir, idB); !errors.Is(err, syscall.ENOSPC) || !strings.Contains(err.Error(), "rewrite nothing") {
		t.Fatalf("Begin = %+v, %v", brief, err)
	}
	if kept := copies(t); len(kept) != 1 {
		t.Errorf("copies = %q", kept)
	}
	syncFile = (*os.File).Sync
	if gone, entries := finish(t, dir, idA); len(gone) != 0 || entries != 7 {
		t.Errorf("Finish names %q of %d, want the copy from before the full disk", gone, entries)
	}
}

// A checkpoint has one copy, however often it is rewritten, and a write that was stopped leaves
// nothing that counts as one.
func TestACheckpointHasOneCopy(t *testing.T) {
	dir := checkpointIn(t)
	for range 3 {
		begin(t, dir, idA)
		finish(t, dir, idA)
	}
	kept := copies(t)
	if len(kept) != 1 {
		t.Fatalf("copies = %q", kept)
	}
	write(t, filepath.Join(filepath.Dir(kept[0]), ".put-1"), "{\"dir\":")
	// Another folder has its own.
	other := filepath.Join(t.TempDir(), "P-002 y")
	write(t, filepath.Join(other, decisionsName), "## Dead Ends\n\n- Nothing yet worked.\n")
	if brief := begin(t, other, idB); brief.Entries != 1 {
		t.Errorf("brief = %+v", brief)
	}
	if gone, entries := finish(t, dir, idA); len(gone) != 0 || entries != 7 {
		t.Errorf("Finish names %q of %d", gone, entries)
	}
}

// A README.md that is a link is read through it, and stays a link. One that leads nowhere fails
// Begin: it is not a checkpoint without standing instructions.
func TestBeginReadsANoteThroughItsLink(t *testing.T) {
	dir := checkpointIn(t)
	note := filepath.Join(t.TempDir(), "note.md")
	write(t, note, notes)
	readme := filepath.Join(dir, readmeName)
	if err := os.Remove(readme); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(note, readme); err != nil {
		t.Fatal(err)
	}
	if brief := begin(t, dir, idA); brief.Entries != 7 {
		t.Errorf("brief = %+v", brief)
	}
	write(t, note, strings.Replace(notes, standing, "", 1))
	if gone, _ := finish(t, dir, idA); len(gone) != 1 {
		t.Errorf("Finish names %q", gone)
	}
	if info, err := os.Lstat(readme); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("README.md is no link any more: %v", err)
	}
	if err := os.Remove(note); err != nil {
		t.Fatal(err)
	}
	if brief, err := Begin(dir, idB); err == nil || !strings.Contains(err.Error(), ", which is not there") {
		t.Errorf("Begin = %+v, %v", brief, err)
	}
}

// A copy that cannot be read is not a copy without entries: Finish says that it could not compare.
// The next Begin takes a copy anew.
func TestACopyThatCannotBeRead(t *testing.T) {
	dir := checkpointIn(t)
	begin(t, dir, idA)
	kept := copies(t)
	if len(kept) != 1 {
		t.Fatalf("copies = %q", kept)
	}
	for _, text := range []string{"", "{\"dir\":", "{}", "[]"} {
		write(t, kept[0], text)
		if got, err := Finish(dir, idA); err == nil || got.Kept || !strings.Contains(err.Error(), "cannot be read") {
			t.Errorf("a copy of %q: Finish = %+v, %v", text, got, err)
		}
	}
	if brief := begin(t, dir, idB); brief.Entries != 7 {
		t.Errorf("brief = %+v", brief)
	}
	if gone, _ := finish(t, dir, idB); len(gone) != 0 {
		t.Errorf("Finish names %q", gone)
	}
}

// A folder that is not there, or is a file, has no checkpoint to begin.
func TestBeginNeedsAFolder(t *testing.T) {
	dir := checkpointIn(t)
	for _, path := range []string{filepath.Join(dir, "none"), filepath.Join(dir, readmeName)} {
		if brief, err := Begin(path, idA); err == nil {
			t.Errorf("Begin(%s) = %+v", path, brief)
		}
	}
	if kept := copies(t); len(kept) != 0 {
		t.Errorf("copies = %q", kept)
	}
	// An empty one has a checkpoint without entries, and what is written there afterwards is not gone.
	empty := t.TempDir()
	if brief := begin(t, empty, idA); brief.Entries != 0 || len(brief.Holds) != 0 {
		t.Errorf("brief = %+v", brief)
	}
	write(t, filepath.Join(empty, decisionsName), decisions)
	if gone, entries := finish(t, empty, idA); len(gone) != 0 || entries != 0 {
		t.Errorf("Finish names %q of %d", gone, entries)
	}
}

// An entry that a Finish named and that is still not back when the next checkpoint begins is named
// once more, by that Begin. It is no entry of the new copy, so the Finish after it names none.
func TestBeginNamesWhatTheLastFinishFoundGone(t *testing.T) {
	dir := checkpointIn(t)
	begin(t, dir, idA)
	without := strings.NewReplacer(sorted, "", dated, "").Replace(decisions)
	write(t, filepath.Join(dir, decisionsName), without)
	if gone, _ := finish(t, dir, idA); len(gone) != 2 {
		t.Fatalf("Finish names %q", gone)
	}
	// One of the two goes back, in a note beside the files, before the next checkpoint begins.
	write(t, filepath.Join(dir, "03-next-steps.md"), "# Next\n\n"+dated)
	brief := begin(t, dir, idB)
	if want := []Entry{{decisionsName, "Settled Decisions", strings.TrimSuffix(sorted, "\n")}}; !slices.Equal(brief.Lost, want) || brief.Entries != 5 {
		t.Errorf("Begin has %d entries and names %+v; want %+v", brief.Entries, brief.Lost, want)
	}
	if again, err := Begin(dir, idB); err != nil || len(again.Lost) != 0 {
		t.Errorf("a second Begin of one checkpoint names %+v, %v", again.Lost, err)
	}
	if gone, entries := finish(t, dir, idB); len(gone) != 0 || entries != 5 {
		t.Errorf("the Finish after it names %q of %d", gone, entries)
	}
	if brief := begin(t, dir, idA); len(brief.Lost) != 0 {
		t.Errorf("the Begin after a Finish that named none names %+v", brief.Lost)
	}
}

// Only a list item under the heading is a standing instruction. A README.md that gave no entry
// is told apart from a folder that has none, so that the caller can say it.
func TestBeginSaysWhenTheReadmeGaveNoEntry(t *testing.T) {
	for name, tt := range map[string]struct {
		readme    string
		unwatched bool
	}{
		"list items":      {notes, false},
		"a paragraph":     {strings.NewReplacer("- \"Ask", "\"Ask", "- \"Never", "\"Never").Replace(notes), true},
		"no such heading": {"---\nstatus: active\n---\n# Printer lists\n", true},
		"no README.md":    {"", false},
	} {
		dir := checkpointIn(t)
		write(t, filepath.Join(dir, readmeName), tt.readme)
		if tt.readme == "" {
			if err := os.Remove(filepath.Join(dir, readmeName)); err != nil {
				t.Fatal(err)
			}
		}
		if brief := begin(t, dir, idA); brief.Unwatched != tt.unwatched {
			t.Errorf("%s: Unwatched = %v with %d entries", name, brief.Unwatched, brief.Entries)
		}
	}
}
