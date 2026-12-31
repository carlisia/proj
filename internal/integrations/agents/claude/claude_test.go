package claude

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionDir(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	folder := filepath.Join(config, "projects", "-src-github-com-me-app")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for id, tc := range map[string]struct{ transcript, want string }{
		"moved":   {`{"type":"x"}` + "\n" + `{"cwd":"/tmp"}` + "\n" + `{"cwd":"/src/github.com/me/app"}` + "\n", "/src/github.com/me/app"},
		"unknown": {`{"cwd":"/tmp"}` + "\n" + `{"cwd":"/var"}` + "\n", "/tmp"},
		"partial": {`{"cwd":"/tmp"}` + "\n" + `{"cw`, "/tmp"},
		"none":    {`{"type":"x"}` + "\n", ""},
	} {
		if err := os.WriteFile(filepath.Join(folder, id+".jsonl"), []byte(tc.transcript), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := SessionDir(id); err != nil || got != tc.want {
			t.Errorf("%s: SessionDir = %q, %v; want %q", id, got, err, tc.want)
		}
	}
	if _, err := SessionDir("missing"); !errors.Is(err, ErrNoTranscript) {
		t.Errorf("missing: err = %v", err)
	}
	for _, none := range []string{"", ".", "../-src-github-com-me-app/moved", "a;b/../moved", "a\nb", "-x", "--x=/../moved", "$(x) " + strings.Repeat("x", 300)} {
		if _, err := SessionDir(none); !errors.Is(err, ErrNoTranscript) {
			t.Errorf("%q is no ID of a session: err = %v", none, err)
		}
	}
}

func TestSessionDirBeforeTheFirstTranscript(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	if _, err := SessionDir("x"); !errors.Is(err, ErrNoTranscript) {
		t.Errorf("nothing saved yet: err = %v", err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(config, "typo"))
	if _, err := SessionDir("x"); err == nil || errors.Is(err, ErrNoTranscript) {
		t.Errorf("no such setting: err = %v", err)
	}
}

// A folder that cannot be looked in for another reason than its permissions may hold the
// transcript too. A file beside the folders holds none.
func TestSessionDirWhereNoLookIsPossible(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	projects := filepath.Join(config, "projects")
	if err := os.Mkdir(projects, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projects, ".DS_Store"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SessionDir("s1"); !errors.Is(err, ErrNoTranscript) {
		t.Errorf("a file among the folders: err = %v, want ErrNoTranscript", err)
	}
	if err := os.Symlink("-w", filepath.Join(projects, "-w")); err != nil {
		t.Fatal(err)
	}
	if _, err := SessionDir("s1"); err == nil || errors.Is(err, ErrNoTranscript) {
		t.Errorf("a link to itself: err = %v, want what stopped the look", err)
	}
}

// Claude Code files the transcript of a session that moves under the folder that it moves to. The
// name of that can be one that no cwd encodes to: it cuts a long path short and adds a code, and
// has two dashes for a character that takes two in JavaScript.
func TestSessionDirOfASessionThatMoved(t *testing.T) {
	long := "/w/" + strings.Repeat("deep/", 50) + "kiln"
	for name, tc := range map[string]struct{ folder, transcript, want string }{
		"to an emoji":     {"-w----kiln", `{"cwd":"/w/shed"}` + "\n" + `{"type":"relocated","relocatedCwd":"/w/🔥 kiln"}` + "\n" + `{"cwd":"/w/🔥 kiln/sub"}` + "\n", "/w/🔥 kiln"},
		"to a long path":  {nonAlphanumeric.ReplaceAllString(long, "-")[:200] + "-1x2y3z", `{"cwd":"/w/shed"}` + "\n" + `{"relocatedCwd":"` + long + `"}` + "\n", long},
		"twice":           {"-w----kiln", `{"cwd":"/w"}` + "\n" + `{"relocatedCwd":"/w/shed"}` + "\n" + `{"relocatedCwd":"/w/🔥 kiln"}` + "\n" + `{"cwd":"/w"}` + "\n", "/w/🔥 kiln"},
		"there and back":  {"-w-shed", `{"cwd":"/w/shed"}` + "\n" + `{"relocatedCwd":"/w/🔥 kiln"}` + "\n" + `{"relocatedCwd":"/w/shed"}` + "\n", "/w/shed"},
		"to a plain name": {"-w-kiln", `{"cwd":"/w/shed"}` + "\n" + `{"relocatedCwd":"/w/kiln"}` + "\n" + `{"cwd":"/w/kiln"}` + "\n", "/w/kiln"},
		"never":           {"-w----kiln", `{"cwd":"/w/🔥 kiln"}` + "\n" + `{"cwd":"/w"}` + "\n", "/w/🔥 kiln"},
	} {
		config := t.TempDir()
		t.Setenv("CLAUDE_CONFIG_DIR", config)
		path := filepath.Join(config, "projects", tc.folder, "s1.jsonl")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(tc.transcript), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := SessionDir("s1"); err != nil || got != tc.want {
			t.Errorf("%s: SessionDir = %q, %v; want %q", name, got, err, tc.want)
		}
	}
}
