package claude

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestActivity(t *testing.T) {
	stamp := func(ago time.Duration, line string) string {
		return strings.Replace(line, `{`, `{"timestamp":"`+time.Now().Add(-ago).UTC().Format(time.RFC3339Nano)+`",`, 1)
	}
	run := `{"type":"assistant","message":{"model":"claude-opus-5-6","content":[` +
		`{"type":"tool_use","name":"Bash","input":{"command":"cd \"/a b\" && go test ./...\nmore","description":"Run tests"}},` +
		`{"type":"tool_use","name":"Edit","input":{"file_path":"/x/y.go"}}]}}`
	writeTranscript(t, strings.Join([]string{
		stamp(2*time.Hour, asking), stamp(time.Hour, asking), stamp(2*time.Minute, hello), stamp(time.Minute, run),
	}, "\n"))
	got := new(Reader).Activity("s1")
	if got.Model != "Opus 5.6" {
		t.Errorf("model %q", got.Model)
	}
	want := []Step{
		{Said: true, Text: "Want the rest too?"},
		{Said: true, Text: "Want the rest too?"},
		{Said: true, Text: "Done. See the log"},
		{Command: true, Note: "Run tests", Text: "go test ./..."},
		{Text: "Edit y.go"},
	}
	if !slices.Equal(got.Steps, want) {
		t.Errorf("steps %+v", got.Steps)
	}
}

// A shell command shows as one line, from the first command on that does more than set the
// stage for it.
func TestCommandLine(t *testing.T) {
	for command, want := range map[string]string{
		"go test ./...":                                            "go test ./...",
		"go test ./...\nmore":                                      "go test ./...",
		"cd \"/a b\" && go test ./...":                             "go test ./...",
		"S=/tmp/x; W=/w\ngo -C $W test ./... | tail\nmore":         "go -C $W test ./... | tail",
		"set -euo pipefail\n\ncd /w\nexport A=1 B='x; y'\nmake it": "make it",
		"# Bake first.\nbake --hot":                                "bake --hot",
		"CGO_ENABLED=0 GOOS=linux go build":                        "go build",
		`A="$(ls "x y" | head -1)" && echo "$A"`:                   `echo "$A"`,
		"N=$(wc -l < $(pwd)/list); echo $N":                        "echo $N",
		"D=/x \\\n  bake":                                          "bake",
		"for f in a b; do\n  bake $f\ndone":                        "for f in a b; do",
		"(cd /w && make)":                                          "(cd /w && make)",
		"cd /w || exit 1; make":                                    "cd /w || exit 1; make",
		"cdparanoia -B; settle=1":                                  "cdparanoia -B; settle=1",
		"test A=b && exports":                                      "test A=b && exports",
		"cd /w && A=1; export B=2\nset -e":                         "cd /w && A=1; export B=2",
		"A='never closed && bake":                                  "A='never closed && bake",
		"":                                                         "",
	} {
		if got := commandLine(command); got != want {
			t.Errorf("%q shows as %q, want %q", command, got, want)
		}
	}
}
