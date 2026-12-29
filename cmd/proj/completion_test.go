package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The line that the help gives for the session at hand has to work in the bash of macOS, 3.2.
func TestBashLoadsCompletionAsItsHelpSays(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip(err)
	}
	if _, err := os.Stat("/bin/bash"); err == nil {
		bash = "/bin/bash"
	}
	help, err := projCmd(t, "completion", "bash", "--help").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, help)
	}
	_, rest, _ := strings.Cut(string(help), "current shell session:")
	line, _, _ := strings.Cut(strings.TrimSpace(rest), "\n")
	// A later bash loads <(...) as well, so there the run below cannot fail for it.
	if line == "" || strings.Contains(line, "<(") {
		t.Errorf("the help says to run %q", line)
	}

	proj := projCmd(t)
	folder := t.TempDir()
	script := "#!/bin/sh\nexec '" + proj.Path + "' '-test.run=^TestProj$' -- \"$@\"\n"
	if err := os.WriteFile(filepath.Join(folder, "proj"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash, "--norc", "-c", line+"\ncomplete -p proj")
	cmd.Env = append(proj.Env, "PATH="+folder+":"+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "__start_proj") {
		t.Errorf("after %s: %v\n%s", line, err, out)
	}
}
