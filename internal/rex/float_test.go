package rex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What Rex says about the command of a pane: a board, a program of the user's, the shell that a
// restarted Rex gives a pane that was there before, and a command that failed.
const (
	aBoard  = `{"last_exit":null,"child":{"name":"proj","argv0":"/before/the/upgrade/proj"}}`
	another = `{"last_exit":null,"child":{"name":"nvim","argv0":"/usr/bin/nvim"}}`
	aShell  = `{"last_exit":null,"child":{"name":"login","path":"/usr/bin/login"}}`
	failed  = `{"last_exit":{"exit_code":1,"error":"exit status 1"}}`
	closed  = ""
)

// floating is a floating pane labelled Projects. The tab that is up is "up".
type floating struct{ tab, id, state, runs string }

// float calls Float with a made-up rex command, and returns what that changed. A call of the
// method breaks ends with the exit code.
func float(t *testing.T, panes []floating, breaks, code string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	write := func(name, text string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	var windows []any
	for _, tab := range []string{"before", "up", "after"} {
		layers := []any{map[string]any{"layer_id": "tiled", "kind": "tiled", "blocks": []any{map[string]string{"block_id": "b", "label": "shell"}}}}
		for _, p := range panes {
			if p.tab == tab {
				layers = append(layers, map[string]any{"layer_id": p.id, "kind": "floating", "state": p.state, "blocks": []any{map[string]string{"block_id": p.id, "label": "Projects"}}})
			}
		}
		windows = append(windows, map[string]any{"window_id": tab, "layers": layers})
	}
	view, err := json.Marshal(map[string]any{"active_window_id": "up", "windows": windows})
	if err != nil {
		t.Fatal(err)
	}
	write("view", string(view), 0o600)
	for _, p := range panes {
		if p.runs != closed {
			write("on-"+p.id, p.runs, 0o600)
		}
	}
	write("rex", `#!/bin/sh
cd "`+dir+`" || exit
case "$*" in
*session.view) cat view; exit ;;
"block call"*) [ -e "on-$4" ] || exit 3; cat "on-$4"; exit ;;
esac
layer=${6#*\"layer_id\":\"} state=${6#*\"state\":\"}
case $5 in
session.new_layer) echo new ;;
session.close_layer) echo "close ${layer%%\"*}" ;;
*) echo "${state%%\"*} ${layer%%\"*}" ;;
esac >>calls
[ "$5" != "`+breaks+`" ] || { echo "Error: timed out" >&2; exit `+code+`; }
echo '{}'
`, 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	t.Setenv("REX_BLOCK", "b")
	err = Float("Projects", []string{"/now/proj", "board"}, nil)
	calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
	return strings.Join(strings.Split(strings.TrimSpace(string(calls)), "\n"), ", "), err
}

// The key of the board shows one board over the tab that is up, or hides it, whatever is left
// of others.
func TestFloat(t *testing.T) {
	for name, tt := range map[string]struct {
		panes []floating
		want  string
	}{
		"no board":                             {nil, "new"},
		"a board that shows":                   {[]floating{{"up", "a", "", aBoard}}, "minimized a"},
		"a board that is hidden":               {[]floating{{"up", "a", minimized, aBoard}}, "normal a"},
		"a board of the tab before":            {[]floating{{"before", "a", "", aBoard}}, "new, close a"},
		"a board of the tab after":             {[]floating{{"after", "a", minimized, aBoard}}, "new, close a"},
		"boards of this tab and another":       {[]floating{{"up", "a", "", aBoard}, {"after", "b", "", aBoard}}, "minimized a, close b"},
		"two boards of this tab":               {[]floating{{"up", "a", "", aBoard}, {"up", "b", "", aBoard}}, "minimized b, close a"},
		"a board that failed":                  {[]floating{{"up", "a", "", failed}}, "close a"},
		"a board that failed while hidden":     {[]floating{{"up", "a", minimized, failed}}, "new, close a"},
		"a board that failed in another tab":   {[]floating{{"before", "a", "", failed}}, "new, close a"},
		"the shell that Rex put for a board":   {[]floating{{"up", "a", "", aShell}}, "new"},
		"that shell and the board after it":    {[]floating{{"up", "a", "", aShell}, {"up", "b", "", aBoard}}, "minimized b"},
		"a program of the user's":              {[]floating{{"up", "a", "", another}}, "new"},
		"a program of the user's, another tab": {[]floating{{"before", "a", "", another}}, "new"},
		"a board that has closed by now":       {[]floating{{"up", "a", "", closed}}, "new"},
		"Rex does not say what runs":           {[]floating{{"up", "a", "", "{}"}}, "minimized a"},
	} {
		t.Run(name, func(t *testing.T) {
			if did, err := float(t, tt.panes, "", "0"); err != nil || did != tt.want {
				t.Errorf("did %q, %v; want %q", did, err, tt.want)
			}
		})
	}
}

// A board of another tab goes only once there is one over this tab.
func TestFloatThatFailsHalfway(t *testing.T) {
	elsewhere := []floating{{"before", "a", "", aBoard}}
	if did, err := float(t, elsewhere, "session.new_layer", "1"); err == nil || did != "new" {
		t.Errorf("no new board: did %q, %v; want an error and the old one left", did, err)
	}
	if did, err := float(t, elsewhere, "session.close_layer", "1"); err == nil || did != "new, close a" {
		t.Errorf("the old board stays: did %q, %v; want an error", did, err)
	}
	if did, err := float(t, elsewhere, "session.close_layer", "3"); err != nil || did != "new, close a" {
		t.Errorf("the old board has closed by itself: did %q, %v", did, err)
	}
}

// A Rex session without a tab is no answer, and no reason to open a board or to hide none.
func TestFloatAndHideNeedAView(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rex"), []byte("#!/bin/sh\necho '{}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	if err := Float("Projects", []string{"proj"}, nil); err == nil {
		t.Error("Float has no error")
	}
	if err := Hide("Projects"); err == nil {
		t.Error("Hide has no error")
	}
}

// An answer that does not say what runs in a pane is no sign that its command has ended.
func TestFocusRunningNeedsAnAnswer(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rex"), []byte("#!/bin/sh\necho '{}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if on, err := FocusRunning("p"); on || err == nil {
		t.Errorf("got %v, %v; want an error", on, err)
	}
}
