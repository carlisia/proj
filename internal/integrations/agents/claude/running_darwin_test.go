package claude

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The file of a Claude Code that crashed stays, and in time another process has its ID. Claude Code
// writes when its process began, as ps says it in UTC, and that tells the two apart.
func TestSessionOfAProcessThatTookTheID(t *testing.T) {
	const asPS = "Mon Jan _2 15:04:05 2006"
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	if err := os.Mkdir(filepath.Join(config, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	pid := os.Getpid()
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(info.Proc.P_starttime.Sec, 0).UTC()
	began := at.Format(asPS)
	// A sandbox can keep ps from running, and the test then goes without its word.
	ps := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid))
	ps.Env = []string{"LC_ALL=C", "TZ=UTC"}
	if out, err := ps.Output(); err == nil && strings.TrimSpace(string(out)) != began {
		t.Fatalf("ps says that this process began %q, and the test took it for %q", out, began)
	}
	for name, tt := range map[string]struct {
		began any
		want  string
	}{
		"its own file":                     {began, "own"},
		"the file of a process that ended": {at.Add(-time.Hour).Format(asPS), ""},
		"a file that does not say":         {"", "own"},
		"a start in another form":          {at.Add(-time.Hour).Format(time.RFC3339), "own"},
		"a start of another type":          {at.Add(-time.Hour).Unix(), "own"},
	} {
		record, err := json.Marshal(map[string]any{"pid": pid, "sessionId": "own", "cwd": "/work/tides", "procStart": tt.began})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(config, "sessions", strconv.Itoa(pid)+".json"), record, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := SessionOf(pid); got != tt.want {
			t.Errorf("%s, which began %#v: got the session %q, want %q", name, tt.began, got, tt.want)
		}
		if got, want := DirOf(pid) != "", tt.want != ""; got != want {
			t.Errorf("%s: a folder is %v, want %v", name, got, want)
		}
	}
}
