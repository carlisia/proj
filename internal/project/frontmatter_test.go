package project

import (
	"path/filepath"
	"testing"
)

// A value that needs quotes is read back as it was written, and a value that a hand put in
// quotes of either kind is read without them, also with a comment after it.
func TestQuotedValuesAreReadBack(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "P-001 a")
	readme := filepath.Join(dir, readmeName)
	for _, value := range []string{"/Users/x/notes #1", "/Users/x/a: b", "it's", `say "hi"`, "- dash", "tab\there", "plain"} {
		write(t, readme, "---\nstatus: active\n---\n")
		if err := writeFields(readme, only(field{keyCwd, value})); err != nil {
			t.Fatal(err)
		}
		if p, err := Load(dir); err != nil || p.Cwd != value {
			t.Errorf("%q is written as %q and read back as %q, %v", value, read(t, readme), p.Cwd, err)
		}
	}
	for raw, want := range map[string]string{
		`"active"`:          "active",
		`'active'`:          "active",
		`"active" # note`:   "active",
		`active # note`:     "active",
		`'it''s'`:           "it's",
		`'active' # it's`:   "active",
		`'it''s' # it's`:    "it's",
		`''`:                "",
		`# note`:            "",
		`"never closed`:     `"never closed`,
		`'never closed`:     `'never closed`,
		`'never ''closed`:   `'never ''closed`,
		`"a \"b\"" # "c"`:   `a "b"`,
		`'a # b' # c`:       "a # b",
		`"a # b"`:           "a # b",
		`active#no comment`: "active#no comment",
	} {
		write(t, readme, "---\nstatus: "+raw+"\n---\n")
		if p, err := Load(dir); err != nil || p.Status != want {
			t.Errorf("status: %s is read as %q, %v; want %q", raw, p.Status, err, want)
		}
	}
}

// The comment after a value stays on its line when the value changes, or is blanked.
func TestWriteKeepsTheCommentAfterAValue(t *testing.T) {
	dir := t.TempDir()
	readme := filepath.Join(dir, readmeName)
	for before, want := range map[string]string{
		"status: active # set by hand":        "status: waiting # set by hand",
		`status: "active" # set by hand`:      "status: waiting # set by hand",
		"status: 'active' # it's mine":        "status: waiting # it's mine",
		"status: # not yet":                   "status: waiting # not yet",
		"status: active   # far to the right": "status: waiting # far to the right",
		"status: active#1":                    "status: waiting",
	} {
		write(t, readme, "---\n"+before+"\ntags:\n- a\n---\nbody\n")
		p := Project{Dir: dir}
		if err := p.SetStatus(Waiting); err != nil {
			t.Fatal(err)
		}
		if got := read(t, readme); got != "---\n"+want+"\ntags:\n- a\n---\nbody\n" {
			t.Errorf("%q became:\n%s", before, got)
		}
		if p, err := Load(dir); err != nil || p.Status != Waiting {
			t.Errorf("%q is read back as %q, %v", before, p.Status, err)
		}
	}

	write(t, readme, "---\nclaude_session: "+idA+" # the long one\nclaude_cwd: \"/w #1\" # there\n---\n")
	p := Project{Dir: dir}
	if err := p.ClearSession(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, readme); got != "---\nclaude_session: # the long one\nclaude_cwd: # there\nclaude_previous:\n---\n" {
		t.Errorf("a blanked value:\n%s", got)
	}
	if p, err := Load(dir); err != nil || p.Session != "" || p.Cwd != "" {
		t.Errorf("a blanked value is read back as %+v, %v", p, err)
	}
}

// A byte order mark stays at the start of the file, with frontmatter there or without.
func TestWriteKeepsTheByteOrderMark(t *testing.T) {
	dir := t.TempDir()
	readme := filepath.Join(dir, readmeName)
	for before, want := range map[string]string{
		"\ufeff---\nstatus: active\n---\nbody\n": "\ufeff---\nstatus: waiting\n---\nbody\n",
		"\ufeff# X\n":                            "\ufeff---\nstatus: waiting\n---\n\n# X\n",
		"\ufeff":                                 "\ufeff---\nstatus: waiting\n---\n",
	} {
		write(t, readme, before)
		p := Project{Dir: dir}
		if err := p.SetStatus(Waiting); err != nil {
			t.Fatal(err)
		}
		if got := read(t, readme); got != want {
			t.Errorf("%q became %q, want %q", before, got, want)
		}
		if p, err := Load(dir); err != nil || p.Status != Waiting {
			t.Errorf("%q is read back as %q, %v", before, p.Status, err)
		}
	}
}

// Spaces after the line that opens the frontmatter, or after the one that ends it, change nothing
// of what is read, and a write gives the note no second block.
func TestSpacesAfterTheLinesOfTheFrontmatter(t *testing.T) {
	dir := t.TempDir()
	readme := filepath.Join(dir, readmeName)
	for _, before := range []string{"--- \nstatus: active\n---\nbody\n", "---\t\nstatus: active\n--- \nbody\n"} {
		write(t, readme, before)
		p, err := Load(dir)
		if err != nil || p.Status != Active {
			t.Errorf("%q has the status %q, %v", before, p.Status, err)
		}
		if err := p.SetStatus(Waiting); err != nil {
			t.Fatal(err)
		}
		if got, want := read(t, readme), "---\nstatus: waiting\n---\nbody\n"; got != want {
			t.Errorf("%q became %q, want %q", before, got, want)
		}
	}
}

// A property that is there twice changes on both lines, so that a reader of the file gets the
// same value whichever of the two it takes.
func TestWriteChangesEveryLineOfAProperty(t *testing.T) {
	dir := t.TempDir()
	readme := filepath.Join(dir, readmeName)
	write(t, readme, "---\nstatus: active\nrank: 3\nstatus: waiting # the old one\n  more\nup: x\n---\nbody\n")
	p := Project{Dir: dir}
	if err := p.SetStatus(Backlog); err != nil {
		t.Fatal(err)
	}
	if got := read(t, readme); got != "---\nstatus: backlog\nrank: 3\nstatus: backlog # the old one\nup: x\n---\nbody\n" {
		t.Errorf("got:\n%s", got)
	}
	// A property that is there once, or not at all, is still written once.
	if err := p.SetRank(4); err != nil {
		t.Fatal(err)
	}
	if err := writeFields(readme, only(field{keyCwd, "/w"})); err != nil {
		t.Fatal(err)
	}
	if got := read(t, readme); got != "---\nstatus: backlog\nrank: 4\nstatus: backlog # the old one\nup: x\nclaude_cwd: /w\n---\nbody\n" {
		t.Errorf("got:\n%s", got)
	}
}

// A block that is never closed counts as text, as it does when the note is read: the
// properties go into a block of their own above it, and the text stays as it is.
func TestWriteLeavesABlockThatIsNeverClosed(t *testing.T) {
	dir := t.TempDir()
	readme := filepath.Join(dir, readmeName)
	text := "---\nstatus: active\nbody without an end\n"
	write(t, readme, text)
	p, err := Load(dir)
	if err != nil || p.Status != "" {
		t.Fatalf("Load = %+v, %v", p, err)
	}
	for _, status := range []string{Waiting, Backlog} {
		if err := p.SetStatus(status); err != nil {
			t.Fatal(err)
		}
		if got := read(t, readme); got != "---\nstatus: "+status+"\n---\n\n"+text {
			t.Errorf("to %s:\n%s", status, got)
		}
		if loaded, err := Load(dir); err != nil || loaded.Status != status {
			t.Errorf("to %s: read back as %q, %v", status, loaded.Status, err)
		}
	}
}
