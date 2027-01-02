package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	idA = "11111111-1111-1111-1111-111111111111"
	idB = "22222222-2222-2222-2222-222222222222"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCreateConcurrently(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "x_Archived", "P-007 old", "a.md"), "")
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := Create(root, "same title"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	all, err := Find(root, []string{"title"})
	titles := map[string]bool{}
	for _, p := range all {
		titles[title(p.Name)] = true
	}
	if err != nil || len(titles) != 20 || !titles["same title"] || !titles["same title 20"] {
		t.Errorf("the titles are %v, %v", titles, err)
	}
	for n := 8; n <= 27; n++ {
		found, err := Find(root, []string{string(rune('0'+n/10)) + string(rune('0'+n%10))})
		if err != nil || len(found) != 1 {
			t.Errorf("P-%03d: found %d, err %v", n, len(found), err)
		}
	}
}

// Runs at once that take a project with the title make one between them.
func TestReuseConcurrently(t *testing.T) {
	root := t.TempDir()
	dirs := make([]string, 20)
	var made atomic.Int32
	var wg sync.WaitGroup
	for i := range dirs {
		wg.Go(func() {
			dir, found, err := Reuse(root, "one title")
			if err != nil {
				t.Error(err)
			}
			if !found {
				made.Add(1)
			}
			dirs[i] = dir
		})
	}
	wg.Wait()
	if slices.Sort(dirs); made.Load() != 1 || dirs[0] != filepath.Join(root, "P-001 one title") || dirs[19] != dirs[0] {
		t.Errorf("%d are made, in %q", made.Load(), slices.Compact(dirs))
	}
}

func TestCreateRejectsTitle(t *testing.T) {
	for _, title := range []string{"", "  ", "a/b", "a\nb", "a\tb", "a\rb", "a\x1b[31mb"} {
		if _, err := Create(t.TempDir(), title); err == nil {
			t.Errorf("Create(%q) succeeded", title)
		}
	}
}

func TestFind(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"P-021 Cgroup posts", "P-021 Nvim keymaps", "P-019-Book", "PROJECTS"} {
		write(t, filepath.Join(root, name, "x.md"), "")
	}
	for query, want := range map[string]int{
		"21": 2, "P-021": 2, "p-21": 2, "21 nvim": 1, "book": 1, "19": 1, "2": 0, "nope": 0,
	} {
		found, err := Find(root, strings.Fields(query))
		if err != nil || len(found) != want {
			t.Errorf("Find(%q) = %d projects, err %v; want %d", query, len(found), err, want)
		}
	}
}

// A whole name is one project's, also where the name of another one goes on after it.
func TestFindTakesAWholeName(t *testing.T) {
	root := filed(t, "work/P-028 Scanner", "work/P-028 Scanner tests", "work/P-030", "work/P-030 Docs", "home/P-028 Scanner")
	for term, want := range map[string][]string{
		"work/P-028 Scanner":  {"work/P-028 Scanner"},
		"WORK/p-028 scanner":  {"work/P-028 Scanner"},
		"P-028 Scanner":       {"home/P-028 Scanner", "work/P-028 Scanner"},
		"P-028 Scanner tests": {"work/P-028 Scanner tests"},
		"P-028 Scan":          {"home/P-028 Scanner", "work/P-028 Scanner", "work/P-028 Scanner tests"},
		"P-030":               {"work/P-030", "work/P-030 Docs"},
	} {
		found, err := Find(root, []string{term})
		var got []string
		for _, p := range found {
			got = append(got, p.FullName())
		}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("Find(%q) = %q, %v; want %q", term, got, err, want)
		}
	}
}

func TestRecordKeepsEverythingElse(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "P-001 x")
	readme := filepath.Join(dir, "README.md")
	write(t, readme, "---\ntags:\n  - a\nstatus: waiting # on Sam\nup: \"[[Home]]\"\n---\n# X\n\n---\nbody\n")
	for _, id := range []string{idA, idB} {
		if _, err := Record(root, dir, id, "/work: odd #1", never); err != nil {
			t.Fatal(err)
		}
	}
	want := "---\ntags:\n  - a\nstatus: waiting # on Sam\nup: \"[[Home]]\"\nclaude_session: " + idB +
		"\nclaude_cwd: \"/work: odd #1\"\ncheckpoint: .\nclaude_previous: " + idA + "\n---\n# X\n\n---\nbody\n"
	if got := read(t, readme); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != "waiting" || p.Session != idB || p.Cwd != "/work: odd #1" || p.Checkpoint != readme {
		t.Errorf("Load = %+v", p)
	}
}

func TestRecordAddsFrontmatter(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "P-001 x")
	write(t, filepath.Join(dir, "README.md"), "# X\n")
	if _, err := Record(root, dir, idA, "/w", never); err != nil {
		t.Fatal(err)
	}
	want := "---\nstatus: active\nclaude_session: " + idA + "\nclaude_cwd: /w\ncheckpoint: .\n---\n\n# X\n"
	if got := read(t, filepath.Join(dir, "README.md")); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A project's own name and a path to its folder note a session the same way. They differ
// in the checkpoint alone: a path makes its folder the checkpoint, a name leaves one that is
// set.
func TestSetSessionNotesWhatRecordDoes(t *testing.T) {
	always := func(string) bool { return true }
	listed := "\n# X\n\n## Sessions\n\n- 2026-12-21, session `" + idA + "`\n"
	for start, want := range map[string]string{
		"# X\n": "---\nstatus: active\nclaude_session: " + idB + "\nclaude_cwd: /w\ncheckpoint: .\n---\n\n# X\n",
		"---\nclaude_session: " + idA + "\n---\n# X\n": "---\nclaude_session: " + idB +
			"\nstatus: active\nclaude_previous: " + idA + "\nclaude_cwd: /w\ncheckpoint: .\n---\n# X\n",
		"---\nstatus: waiting\nclaude_session: " + idA + "\nclaude_cwd: /old\ncheckpoint: .\n---\n# X\n": "---\nstatus: waiting\nclaude_session: " + idB +
			"\nclaude_cwd: /w\ncheckpoint: .\nclaude_previous: " + idA + "\n---\n# X\n",
		listed[1:]: "---\nstatus: active\nclaude_previous: " + idA + "\nclaude_session: " + idB +
			"\nclaude_cwd: /w\ncheckpoint: .\n---\n" + listed,
	} {
		root := t.TempDir()
		byPath, byName := filepath.Join(root, "P-001 x"), filepath.Join(root, "P-002 x")
		write(t, filepath.Join(byPath, "README.md"), start)
		write(t, filepath.Join(byName, "README.md"), start)
		if _, err := Record(root, byPath, idB, "/w", always); err != nil {
			t.Fatal(err)
		}
		if _, err := (&Project{Dir: byName}).SetSession(idB, "/w", always); err != nil {
			t.Fatal(err)
		}
		if got := read(t, filepath.Join(byPath, "README.md")); got != want {
			t.Errorf("%q by a path became:\n%s", start, got)
		}
		if got := read(t, filepath.Join(byName, "README.md")); got != want {
			t.Errorf("%q by a name became:\n%s", start, got)
		}
	}

	root := t.TempDir()
	dir := filepath.Join(root, "P-001 x")
	readme := filepath.Join(dir, "README.md")
	write(t, readme, "---\ncheckpoint: sub\n---\n")
	if _, err := (&Project{Dir: dir}).SetSession(idA, "/w", never); err != nil {
		t.Fatal(err)
	}
	if got := read(t, readme); got != "---\ncheckpoint: sub\nstatus: active\nclaude_session: "+idA+"\nclaude_cwd: /w\n---\n" {
		t.Errorf("by a name, with a checkpoint that is set:\n%s", got)
	}
	if _, err := Record(root, dir, idA, "/w", never); err != nil {
		t.Fatal(err)
	}
	if got := read(t, readme); got != "---\ncheckpoint: .\nstatus: active\nclaude_session: "+idA+"\nclaude_cwd: /w\n---\n" {
		t.Errorf("by a path, with a checkpoint that is set:\n%s", got)
	}
}

func TestRecordInSubdirectory(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "P-001 x")
	sub := filepath.Join(dir, "2026-12-23")
	write(t, filepath.Join(sub, "README.md"), "# X\n")
	readme, err := Record(root, sub, idA, "/w", never)
	if err != nil {
		t.Fatal(err)
	}
	if readme != filepath.Join(dir, "README.md") {
		t.Errorf("wrote %s", readme)
	}
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Checkpoint != filepath.Join(sub, "README.md") {
		t.Errorf("Checkpoint = %q", p.Checkpoint)
	}
}

func TestRecordOutsideRoot(t *testing.T) {
	dir := t.TempDir()
	readme, err := Record(t.TempDir(), dir, idA, "/w", never)
	if err != nil || readme != filepath.Join(dir, "README.md") {
		t.Errorf("Record = %q, %v", readme, err)
	}
}

func TestLoadFrontmatterOnlyHasNoCheckpoint(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "README.md"), "---\nstatus: backlog\n---\n")
	p, err := Load(dir)
	if err != nil || p.Checkpoint != "" || p.Status != "backlog" {
		t.Errorf("Load = %+v, %v", p, err)
	}
}

func TestLoadSessionsList(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "README.md"), "# X\n\n## Sessions\n\n"+
		"- 2026-12-21, session `"+idB+"`\n- 2026-12-22, session `"+idA+"`, more\n"+
		"- Source of the work: session `"+idB+"`\n\n## Later\n\n- 2026-12-23 `"+idB+"`\n")
	p, err := Load(dir)
	if err != nil || p.Session != idA {
		t.Errorf("Session = %q, %v; want %q", p.Session, err, idA)
	}
}

func TestScalarRoundTrip(t *testing.T) {
	for _, v := range []string{"", "plain", "/a b/c", "a: b", "a #b", `q"\`, "it's", "- x", "é & <b>"} {
		if got, _ := scalar(encodeScalar(v)); got != v {
			t.Errorf("%q encoded as %s, decoded as %q", v, encodeScalar(v), got)
		}
	}
}

func TestSetStatus(t *testing.T) {
	dir := t.TempDir()
	p := Project{Dir: dir}
	if err := p.SetStatus(Waiting); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "README.md")); got != "---\nstatus: waiting\n---\n" {
		t.Errorf("created %q", got)
	}
	write(t, filepath.Join(dir, "README.md"), "---\nstatus: waiting\nup: x\n---\n\n# X\n")
	if err := p.SetStatus(Done); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "README.md")); got != "---\nstatus: done\nup: x\nfinished: "+p.Finished.Format(time.RFC3339)+"\n---\n\n# X\n" {
		t.Errorf("updated to %q", got)
	}
}

// A project that becomes done has the time of that in its README.md, until it leaves done.
// No other project gets the property, and a time that a hand wrote is read too.
func TestSetStatusNotesWhenAProjectIsDone(t *testing.T) {
	dir := t.TempDir()
	readme := filepath.Join(dir, "README.md")
	write(t, readme, "---\nstatus: backlog\n---\n")
	p, err := Load(dir)
	if err != nil || !p.Finished.IsZero() || time.Since(p.Changed) > time.Minute {
		t.Fatalf("loaded %+v, %v", p, err)
	}
	// A move between two other columns writes no such property.
	if err := p.SetStatus(Active); err != nil || !p.Finished.IsZero() || read(t, readme) != "---\nstatus: active\n---\n" {
		t.Fatalf("to active: %v, finished %v, in %q", err, p.Finished, read(t, readme))
	}
	before := time.Now().Truncate(time.Second)
	if err := p.SetStatus(Done); err != nil {
		t.Fatal(err)
	}
	if p.Finished.Before(before) || time.Since(p.Finished) > time.Minute ||
		read(t, readme) != "---\nstatus: done\nfinished: "+p.Finished.Format(time.RFC3339)+"\n---\n" {
		t.Errorf("to done at %v: finished %v, in %q", before, p.Finished, read(t, readme))
	}
	if loaded, err := Load(dir); err != nil || !loaded.Finished.Equal(p.Finished) || loaded.Changed.IsZero() || !loaded.Changed.Equal(p.Changed) {
		t.Errorf("loaded finished %v and changed %v, %v; want %v and %v", loaded.Finished, loaded.Changed, err, p.Finished, p.Changed)
	}
	// A project that is done keeps the time it has.
	write(t, readme, "---\nstatus: done\nfinished: 2026-03-04T15:30:00+01:00\n---\n")
	if p, _ = Load(dir); p.SetStatus(Done) != nil || !p.Finished.Equal(time.Date(2026, 3, 4, 14, 30, 0, 0, time.UTC)) ||
		read(t, readme) != "---\nstatus: done\nfinished: 2026-03-04T15:30:00+01:00\n---\n" {
		t.Errorf("done again: finished %v, in %q", p.Finished, read(t, readme))
	}
	// One that leaves done has the property blanked, where it stands.
	if err := p.SetStatus(Waiting); err != nil || !p.Finished.IsZero() || read(t, readme) != "---\nstatus: waiting\nfinished:\n---\n" {
		t.Errorf("to waiting: %v, finished %v, in %q", err, p.Finished, read(t, readme))
	}
	if loaded, _ := Load(dir); !loaded.Finished.IsZero() {
		t.Errorf("loaded finished %v after it left done", loaded.Finished)
	}
	// And gets a new time when it is done again.
	if err := p.SetStatus(Done); err != nil || time.Since(p.Finished) > time.Minute ||
		read(t, readme) != "---\nstatus: done\nfinished: "+p.Finished.Format(time.RFC3339)+"\n---\n" {
		t.Errorf("done once more: %v, finished %v, in %q", err, p.Finished, read(t, readme))
	}

	for text, want := range map[string]time.Time{
		"2026-03-04":               time.Date(2026, 3, 4, 0, 0, 0, 0, time.Local),
		"2026-03-04 15:30":         time.Date(2026, 3, 4, 15, 30, 0, 0, time.Local),
		"2026-03-04T15:30:05":      time.Date(2026, 3, 4, 15, 30, 5, 0, time.Local),
		"\"2026-03-04T15:30:05Z\"": time.Date(2026, 3, 4, 15, 30, 5, 0, time.UTC),
		"last spring":              {},
		"":                         {},
	} {
		write(t, readme, "---\nstatus: done\nfinished: "+text+"\n---\n")
		if loaded, err := Load(dir); err != nil || !loaded.Finished.Equal(want) {
			t.Errorf("finished: %s is read as %v, %v; want %v", text, loaded.Finished, err, want)
		}
	}
	// Only a project that is done has such a time.
	write(t, readme, "---\nstatus: active\nfinished: 2026-03-04\n---\n")
	if loaded, err := Load(dir); err != nil || !loaded.Finished.IsZero() {
		t.Errorf("an active project is read as finished at %v, %v", loaded.Finished, err)
	}
	// A folder without a README.md has neither time.
	if bare, err := Load(t.TempDir()); err != nil || !bare.Finished.IsZero() || !bare.Changed.IsZero() {
		t.Errorf("without a README.md: %+v, %v", bare, err)
	}
}

// A session that was started in the project's own folder is found there after the folder was
// moved, or got another number or another title. Any other directory stays as it is.
func TestWhereFollowsTheProjectsFolder(t *testing.T) {
	above := t.TempDir()
	root := filepath.Join(above, "notes")
	t.Setenv("REXPROJ", root)
	dir := filepath.Join(root, "work", "P-007 Garden shed")
	write(t, filepath.Join(dir, "plans", "a.md"), "")
	write(t, filepath.Join(root, "P-002 Bread", "a.md"), "")
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for was, want := range map[string]string{
		filepath.Join(root, "P-007 Garden shed"):          dir,
		filepath.Join(root, "P-007 Garden shed", "plans"): filepath.Join(dir, "plans"),
		filepath.Join(root, "P-007 Shed"):                 dir,
		filepath.Join(root, "home", "P-032-garden shed"):  dir,
		filepath.Join(root, "P-007 Garden shed", "gone"):  filepath.Join(root, "P-007 Garden shed", "gone"),
		filepath.Join(root, "P-003 Bike"):                 filepath.Join(root, "P-003 Bike"),
		filepath.Join(root, "P-002 Bread"):                filepath.Join(root, "P-002 Bread"),
		filepath.Join(root, "code"):                       filepath.Join(root, "code"),
		"":                                                "",

		filepath.Join(root, "x_Archived", "P-007 Shed"):           dir,
		filepath.Join(root, "home", "x_Archived", "P-007 Shed"):   dir,
		filepath.Join(above, "worktrees", "P-7-fix-login"):        filepath.Join(above, "worktrees", "P-7-fix-login"),
		filepath.Join(above, "worktrees", "P-007 Garden shed"):    filepath.Join(above, "worktrees", "P-007 Garden shed"),
		filepath.Join(root, "P-003 Bike", "trees", "P-7-fix-tap"): filepath.Join(root, "P-003 Bike", "trees", "P-7-fix-tap"),
	} {
		if got := p.Where(was); got != want {
			t.Errorf("Where(%q) = %q, want %q", was, got, want)
		}
	}
	// A link leads to the same workspace, whatever its name.
	link := filepath.Join(above, "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REXPROJ", link)
	if was := filepath.Join(root, "home", "P-007 Shed"); p.Where(was) != dir {
		t.Errorf("through a link: Where(%q) = %q, want %q", was, p.Where(was), dir)
	}
	write(t, filepath.Join(dir, "README.md"), "---\nclaude_cwd: "+filepath.Join(root, "P-007 Garden shed")+"\n---\n")
	if p, err := Load(dir); err != nil || p.Cwd != dir {
		t.Errorf("Load: Cwd = %q, %v; want %q", p.Cwd, err, dir)
	}
	if none := (Project{Name: "P-007 Garden shed"}); none.Where("/gone/P-007 x") != "/gone/P-007 x" {
		t.Error("a project without a folder has a place for a directory")
	}
}

func TestCurrentLeavesOutArchived(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "P-001 a", "x.md"), "")
	write(t, filepath.Join(root, "x_Archived", "P-002 b", "x.md"), "")
	got, err := Current(root)
	if err != nil || len(got) != 1 || got[0].Name != "P-001 a" {
		t.Errorf("Current = %+v, %v", got, err)
	}
}

// never says that no session can be resumed.
func never(string) bool { return false }

// A command on a project takes a path into the workspace alone. What a link there leads to is in it,
// also by its own path, and the workspace can be typed through a link.
func TestInside(t *testing.T) {
	root, away := t.TempDir(), t.TempDir()
	for _, dir := range []string{
		filepath.Join(root, "work", "P-001 a", "checkpoint"), filepath.Join(root, archivedDir, "P-002 b"),
		filepath.Join(away, "disk", "P-003 c"), filepath.Join(away, "P-004 d", "sub"), filepath.Join(away, "P-005 e"),
		filepath.Join(away, "repo", "notes"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for from, to := range map[string]string{
		filepath.Join(root, "linked"):          filepath.Join(away, "disk"),
		filepath.Join(root, "work", "P-004 d"): filepath.Join(away, "P-004 d"),
		filepath.Join(away, "workspace"):       root,
	} {
		if err := os.Symlink(to, from); err != nil {
			t.Fatal(err)
		}
	}
	for path, in := range map[string]bool{
		root:                                   true,
		filepath.Join(root, "work", "P-001 a"): true,
		filepath.Join(root, "work", "P-001 a", "checkpoint"): true,
		filepath.Join(root, "work", "P-001 a", "not-there"):  true,
		filepath.Join(root, archivedDir, "P-002 b"):          true,
		filepath.Join(root, "linked", "P-003 c"):             true,
		filepath.Join(away, "disk", "P-003 c"):               true,
		filepath.Join(away, "P-004 d", "sub"):                true,
		filepath.Join(away, "workspace", "work", "P-001 a"):  true,
		filepath.Join(away, "P-005 e"):                       false,
		filepath.Join(away, "repo", "notes"):                 false,
		filepath.Join(root, "..", "P-006 f"):                 false,
		away:                                                 false,
	} {
		if err := Inside(root, path); (err == nil) != in {
			t.Errorf("Inside(%s) = %v, want in the workspace: %t", path, err, in)
		}
	}
}
