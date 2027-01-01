// The tests of what builds the board of the page. They run anywhere, while the board itself is
// built for a browser alone.
package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// leftOff are the fields of board.Options that the page does without, each with the reason.
var leftOff = map[string]string{
	"Used":         "a browser does not say when Rex was in front",
	"ProviderFile": "each board on the page comes up on the first provider",
	"Unsent":       "nobody types in the prompt of a made-up session",
	"Late":         "the page shows nothing once a board has stopped",
	"Hide":         "the board of the page does not float",
	"ViewFile":     "the page says which view a board comes up on",
	"From":         "the board of the page does not float",
	"Notify":       "a made-up session is no reason for a notice",
	"Once":         "the board of the page stays up",
	"Mark":         "there is no Rex with a tab to mark",
	"SeenFile":     "a visitor starts anew each time",
}

// A field that the board gets is on the page too, or in leftOff: without it the board leaves out
// what the field is for, and nothing else says so.
func TestThePageHasEachOptionOfTheBoard(t *testing.T) {
	var fields, set []string
	look(t, "../../internal/board/board.go", func(n ast.Node) {
		if spec, ok := n.(*ast.TypeSpec); ok && spec.Name.Name == "Options" {
			for _, field := range spec.Type.(*ast.StructType).Fields.List {
				for _, name := range field.Names {
					fields = append(fields, name.Name)
				}
			}
		}
	})
	look(t, "main.go", func(n ast.Node) {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return
		}
		if of, ok := lit.Type.(*ast.SelectorExpr); !ok || of.Sel.Name != "Options" {
			return
		}
		for _, one := range lit.Elts {
			set = append(set, one.(*ast.KeyValueExpr).Key.(*ast.Ident).Name)
		}
	})
	if len(fields) == 0 || len(set) == 0 {
		t.Fatalf("found %d fields and %d that the page sets", len(fields), len(set))
	}
	for _, name := range fields {
		if _, off := leftOff[name]; off == slices.Contains(set, name) {
			t.Errorf("board.Options.%s: set it in main.go, or give the reason why not in leftOff, and not both", name)
		}
	}
	for name := range maps.Keys(leftOff) {
		if !slices.Contains(fields, name) {
			t.Errorf("leftOff has %s, which board.Options has not", name)
		}
	}
}

// The page stands still until a function that it calls has returned, and a file is written only while
// the page goes on. So such a function that waits for a lock, which a part that writes a file can
// hold, waits forever: it takes one in a goroutine of its own, or not at all.
func TestNoCallOfThePageWaitsForALock(t *testing.T) {
	calls := 0
	look(t, "main.go", func(n ast.Node) {
		named, ok := n.(*ast.KeyValueExpr)
		if !ok {
			return
		}
		call, ok := named.Value.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return
		}
		if by, ok := call.Fun.(*ast.Ident); !ok || by.Name != "do" {
			return
		}
		calls++
		ast.Inspect(call.Args[0], func(n ast.Node) bool {
			if _, apart := n.(*ast.GoStmt); apart {
				return false
			}
			if lock, ok := n.(*ast.SelectorExpr); ok && lock.Sel.Name == "Lock" {
				t.Errorf("%s, which the page calls, takes a lock before it returns", named.Key.(*ast.BasicLit).Value)
			}
			return true
		})
	})
	if calls == 0 {
		t.Fatal("found no function that the page calls")
	}
}

// The part of the board that the page drives is built into the board's own package, and for a browser
// alone. Its tests run there too, on this machine, with both files put in as the build puts the first.
func TestTheBoardAsThePageDrivesIt(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	in := func(name string) string { return filepath.Join(root, "internal/board", name) }
	overlay, err := json.Marshal(map[string]any{"Replace": map[string]string{
		in("play_page.go"):      filepath.Join(root, "site/play/board.go.txt"),
		in("play_page_test.go"): filepath.Join(root, "site/play/board_test.go.txt"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(file, overlay, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-count=1", "-overlay", file, "-run", "ThePage", "./internal/board")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// look calls see with each node of a Go file.
func look(t *testing.T, file string, see func(ast.Node)) {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(parsed, func(n ast.Node) bool { see(n); return true })
}

// tools are the programs that build.sh runs besides go, gzip and trash, which each test stands in for.
var tools = []string{"sh", "sed", "grep", "cat", "basename", "dirname", "mktemp", "mkdir", "mv", "cp", "chmod", "ls"}

func TestABuildThatStopsLeavesTheSiteAsItWas(t *testing.T) {
	made := map[string]string{"site/board/board.wasm.gz": "program", "site/board/wasm_exec.js": "exec", "site/licenses.txt": "licenses\n\n==== The icon of the ntfy app: LICENSE ====\n\nntfy\n"}
	for name, test := range map[string]struct {
		files map[string]string // in place of those of a build that works
		says  string            // what the build has to say
		stops bool              // before the site has its files
	}{
		"it works":                 {nil, "", false},
		"trash fails":              {map[string]string{"bin/trash": "exit 1"}, "left behind: ", false},
		"no trash":                 {nil, "left behind: ", false},
		"the disk is full":         {map[string]string{"bin/gzip": "printf pro; echo 'no space' >&2; exit 1"}, "no space", true},
		"killed":                   {map[string]string{"bin/gzip": "printf pro; kill -9 $PPID"}, "", true},
		"a license is missing":     {map[string]string{"scripts/notices.sh": `echo some >"$1"; echo 'no license' >&2; exit 1`}, "no license", true},
		"the order is not there":   {map[string]string{"internal/project/project.go": "order := other.New()"}, "project.go has no", true},
		"a line to replace is not": {map[string]string{"internal/integrations/agents/claude/activity.go": "path := last.file"}, "activity.go has no line", true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			script, err := os.ReadFile("build.sh")
			if err != nil {
				t.Fatal(err)
			}
			files := map[string]string{
				"site/play/build.sh": string(script), "site/play/ntfy-LICENSE": "ntfy\n", "tmp/x": "",
				"internal/lock/lock.go": "", "internal/integrations/agents/amp/amp.go": "", "internal/integrations/agents/codex/codex.go": "", "internal/integrations/agents/claude/limits.go": "",
				"internal/integrations/agents/claude/activity.go": "\tpath := last.path\n", "internal/board/board.go": "",
				"internal/project/project.go":  "\torder := collate.New(language.Und)\n",
				"goroot/lib/wasm/wasm_exec.js": "exec", "scripts/notices.sh": `echo licenses >"$1"`,
				"bin/go":   `if [ "$1" = env ]; then echo "$TOP/goroot"; exit; fi; while [ "$1" != -o ]; do shift; done; printf program >"$2"`,
				"bin/gzip": `for f; do :; done; cat "$f"`, "bin/trash": "",
			}
			for file := range made {
				files[file] = "before"
			}
			maps.Copy(files, test.files)
			if name == "no trash" {
				delete(files, "bin/trash")
			}
			for file, text := range files {
				if strings.HasPrefix(file, "bin/") {
					text = "#!/bin/sh\n" + text + "\n"
				}
				path := filepath.Join(dir, file)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			// The build finds these programs alone, so that no trash of the computer is in its way.
			for _, tool := range tools {
				found, err := exec.LookPath(tool)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(found, filepath.Join(dir, "bin", tool)); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(filepath.Join(dir, "bin/sh"), filepath.Join(dir, "site/play/build.sh"))
			cmd.Env = []string{"TOP=" + dir, "TMPDIR=" + filepath.Join(dir, "tmp"), "PATH=" + filepath.Join(dir, "bin")}
			out, err := cmd.CombinedOutput()
			if test.stops == (err == nil) || !strings.Contains(string(out), test.says) {
				t.Errorf("the build says %q, %v; want %q", out, err, test.says)
			}
			// The stand-in for trash removes nothing, so the folder of the build is still where it was made.
			if left, _ := filepath.Glob(filepath.Join(dir, "tmp", "tmp.*")); len(left) != 1 {
				t.Errorf("the build left %d folders where TMPDIR says, %q; want the one it works in", len(left), left)
			} else if test.says == "left behind: " && !strings.Contains(string(out), test.says+left[0]) {
				t.Errorf("the build says %q; want %q", out, test.says+left[0])
			}
			for file, want := range made {
				if test.stops {
					want = "before"
				}
				if got, err := os.ReadFile(filepath.Join(dir, file)); err != nil || string(got) != want {
					t.Errorf("%s has %q, %v; want %q", file, got, err, want)
				}
			}
		})
	}
}
