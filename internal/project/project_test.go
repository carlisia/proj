package project

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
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
	write(t, filepath.Join(root, "x_inActive", "P-007 old", "a.md"), "")
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := Create(root, "same title"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	for n := 8; n <= 27; n++ {
		found, err := Find(root, []string{string(rune('0'+n/10)) + string(rune('0'+n%10))})
		if err != nil || len(found) != 1 {
			t.Errorf("P-%03d: found %d, err %v", n, len(found), err)
		}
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
		"\nclaude_cwd: \"/work: odd #1\"\ncheckpoint: .\n---\n# X\n\n---\nbody\n"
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
		if got := decodeScalar(encodeScalar(v)); got != v {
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
	if got := read(t, filepath.Join(dir, "README.md")); got != "---\nstatus: done\nup: x\n---\n\n# X\n" {
		t.Errorf("updated to %q", got)
	}
}

func TestCurrentLeavesOutInactive(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "P-001 a", "x.md"), "")
	write(t, filepath.Join(root, "x_inActive", "P-002 b", "x.md"), "")
	got, err := Current(root)
	if err != nil || len(got) != 1 || got[0].Name != "P-001 a" {
		t.Errorf("Current = %+v, %v", got, err)
	}
}

// never tells that no session can be resumed.
func never(string) bool { return false }
