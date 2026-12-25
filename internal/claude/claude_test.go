package claude

import (
	"errors"
	"os"
	"path/filepath"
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
