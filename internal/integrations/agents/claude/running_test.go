package claude

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionOf(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	if got := SessionOf(7); got != "" {
		t.Errorf("without the folder: got %q, want no session", got)
	}
	if err := os.Mkdir(filepath.Join(config, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, record := range map[string]string{
		"7.json":  `{"pid":7,"sessionId":"id7","cwd":"/work/tides","status":"busy"}`,
		"8.json":  `{"pid":9,"sessionId":"id9","cwd":"/work/kiln"}`,
		"10.json": `{"pid":10,`,
		"11.json": `{"pid":11}`,
	} {
		if err := os.WriteFile(filepath.Join(config, "sessions", name), []byte(record), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, tt := range map[string]struct {
		pid  int
		want string
		dir  string
	}{
		"an open session":              {7, "id7", "/work/tides"},
		"the file of another process":  {8, "", ""},
		"no file":                      {9, "", ""},
		"a damaged file":               {10, "", ""},
		"a file that names no session": {11, "", ""},
		"no process":                   {0, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := SessionOf(tt.pid); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if got := DirOf(tt.pid); got != tt.dir {
				t.Errorf("got the folder %q, want %q", got, tt.dir)
			}
		})
	}
}
