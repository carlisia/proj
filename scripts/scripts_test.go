// Package scripts has the tests of the release scripts.
package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// run copies a script into a project that has only these files, runs it there with the bin folder
// of that project first on PATH, and returns what it printed and the folder.
func run(t *testing.T, script string, files map[string]string, args ...string) (out, dir string, err error) {
	t.Helper()
	dir = t.TempDir()
	text, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	files["scripts/"+script] = string(text)
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("sh", append([]string{filepath.Join(dir, "scripts", script)}, args...)...)
	cmd.Env = append(os.Environ(), "TOP="+dir, "PATH="+filepath.Join(dir, "bin")+":"+os.Getenv("PATH"))
	said, err := cmd.CombinedOutput()
	return string(said), dir, err
}

func TestReleaseNotes(t *testing.T) {
	const older = "\n## v0.8.0 - 2027-01-01\n\n- Old.\n"
	for name, test := range map[string]struct{ section, want string }{
		"plain":                          {"- One.\n", "- One.\n"},
		"groups":                         {"### Added\n\n- One.\n", "### Added\n\n- One.\n"},
		"a heading's sign in code":       {"```sh\n## x\nproj\n```\n\n- Last.\n", "```sh\n## x\nproj\n```\n\n- Last.\n"},
		"nothing":                        {"", ""},
		"blank lines with spaces":        {"   \n\t\n", ""},
		"groups with nothing under them": {"### Added\n\n### Fixed\n", ""},
		"a code block without an end":    {"- One.\n\n```sh\nproj\n", ""},
	} {
		for _, next := range []string{older, strings.Replace(older, "## ", "##\t", 1)} {
			changelog := "# Changelog\n\n## Unreleased\n\n## v0.9.0 - 2027-01-02\n\n" + test.section + next
			out, _, err := run(t, "release-notes.sh", map[string]string{"CHANGELOG.md": changelog}, "v0.9.0")
			if test.want == "" {
				if err == nil || !strings.Contains(out, `nothing under "## v0.9.0"`) {
					t.Errorf("%s: %q, %v; want a failure", name, out, err)
				}
			} else if err != nil || out != test.want {
				t.Errorf("%s: %q, %v; want %q", name, out, err, test.want)
			}
		}
	}
}

// goCommand is a go command for a build that has the module "both" in every binary, and the
// module "one" only in the binary for the system and processor in $TOP/target.
const goCommand = `#!/bin/sh
case "$1 $2" in
  "env GOROOT") echo "$TOP/goroot" ;;
  "env GOVERSION") echo go1 ;;
  "list "*)
    echo "both v1|$TOP/both"
    [ "$GOOS/$GOARCH" != "$(cat "$TOP/target")" ] || echo "one v1|$TOP/one" ;;
esac
`

func TestNoticesHaveTheModulesOfEveryBinary(t *testing.T) {
	for _, target := range []string{"darwin/amd64", "darwin/arm64"} {
		files := func() map[string]string {
			return map[string]string{"bin/go": goCommand, "target": target, "goroot/LICENSE": "go\n", "both/LICENSE": "both\n",
				"internal/integrations/agents/claude/LICENSE.rex-wip": "wip\n"}
		}
		with := files()
		with["one/LICENSE"] = "one\n"
		out, dir, err := run(t, "notices.sh", with)
		text, _ := os.ReadFile(filepath.Join(dir, "THIRD_PARTY_NOTICES.txt"))
		if err != nil || strings.Count(string(text), "==== one v1: LICENSE ====\n\none\n") != 1 || strings.Count(string(text), "==== both v1") != 1 || !strings.Contains(string(text), "LICENSE.rex-wip ====\n\nwip\n") {
			t.Errorf("%s: %q, %v; the notices are:\n%s", target, out, err, text)
		}
		empty := files()
		empty["one/LICENSE"] = ""
		for name, bad := range map[string]map[string]string{"no license": files(), "an empty license": empty} {
			if out, _, err := run(t, "notices.sh", bad); err == nil || !strings.Contains(out, "no license file for one v1") {
				t.Errorf("%s, %s: %q, %v; want a failure", target, name, out, err)
			}
		}
	}
}
