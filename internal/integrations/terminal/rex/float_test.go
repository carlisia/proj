package rex

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// floating is a floating pane labelled Projects. The tab that is up is "up", and "other" is the tab of
// another Rex session.
type floating struct{ tab, id, state, runs string }

// float calls Float with a made-up rex command, and returns what that changed. A call of the
// method breaks has the failure for its answer. Float starts the command once, however many
// calls it makes: that is what a press of the key waits on.
func float(t *testing.T, panes []floating, breaks, failure string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	write := func(name, text string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	var windows, others []any
	for _, tab := range []string{"before", "up", "after", "other"} {
		layers := []any{map[string]any{"layer_id": "tiled", "kind": "tiled", "blocks": []any{map[string]string{"block_id": "b", "label": "shell"}}}}
		for _, p := range panes {
			if p.tab == tab {
				layers = append(layers, map[string]any{"layer_id": p.id, "kind": "floating", "state": p.state, "blocks": []any{map[string]string{"block_id": p.id, "label": "Projects"}}})
			}
		}
		if tab == "other" {
			others = append(others, map[string]any{"window_id": tab, "layers": layers})
			continue
		}
		windows = append(windows, map[string]any{"window_id": tab, "layers": layers})
	}
	view, err := json.Marshal(map[string]any{"session_id": "s", "active_window_id": "up", "windows": windows})
	if err != nil {
		t.Fatal(err)
	}
	write("view", string(view), 0o600)
	attached, err := json.Marshal(map[string]any{"view": map[string]any{"session_id": "o", "active_window_id": "other", "windows": others}})
	if err != nil {
		t.Fatal(err)
	}
	write("attached", string(attached), 0o600)
	for _, p := range panes {
		if p.tab == "other" { // as Rex does, the fake finds a pane in its own Rex session alone
			p.id = "o-" + p.id
		}
		if p.runs != closed {
			write("on-"+p.id, p.runs, 0o600)
		}
	}
	write("rex", `#!/bin/sh
cd "`+dir+`" || exit
echo started >>starts
while read -r line; do
	method=${line#*\"method\":\"} method=${method##*\"method\":\"}
	case $line in *\"session_id\"*) at=${line#*\"session_id\":\"} at=${at%%\"*}- ;; *) at= ;; esac
	pane=$at${line#*\"block_id\":\"} layer=${line#*\"layer_id\":\"} state=${line#*\"state\":\"}
	case $method in
	session.view*) printf '{"found":%s}\n' "$(cat view)"; continue ;;
	session.attach*)
		case $at in
		o-) printf '{"found":%s}\n' "$(cat attached)" ;;
		ended-) echo '{"failed":"gone (code=session_not_found)"}' ;;
		*) echo '{"failed":"timed out"}' ;;
		esac
		continue ;;
	session.list*) ;;
	block.method*)
		if [ -e "on-${pane%%\"*}" ]; then printf '{"found":%s}\n' "$(cat "on-${pane%%\"*}")"; else echo '{"failed":"gone (code=not_found)"}'; fi
		continue ;;
	session.new_layer*) echo new >>calls ;;
	session.disown_block*) pane=${line#*\"block_ids\":\[\"}; echo "give up ${pane%%\"*}" >>calls ;;
	session.close_layer*) echo "close $at${layer%%\"*}" >>calls ;;
	*) echo "${state%%\"*} ${layer%%\"*}" >>calls ;;
	esac
	case $method in
	"`+breaks+`"\"*) echo '{"failed":"`+failure+`"}' ;;
	session.new_layer*) echo '{"found":{"block_ids":["made"]}}' ;;
	session.list*) echo '{"found":{"sessions":[{"session_id":"ended"},{"session_id":"stuck"},{"session_id":"s"},{"session_id":"o"}]}}' ;;
	*) echo '{"found":{}}' ;;
	esac
done
`, 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	t.Setenv("REX_BLOCK", "b")
	err = Float("Projects", []string{"/now/proj", "board"}, nil, func() {
		calls, err := os.OpenFile(filepath.Join(dir, "calls"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer calls.Close()
		_, _ = calls.WriteString("shows\n")
	})
	calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
	if starts, _ := os.ReadFile(filepath.Join(dir, "starts")); string(starts) != "started\n" {
		t.Errorf("the rex command started %d times, want once", strings.Count(string(starts), "\n"))
	}
	return strings.Join(strings.Split(strings.TrimSpace(string(calls)), "\n"), ", "), err
}

// The key of the board shows one board over the tab that is up, or hides it, whatever is left
// of others. It gives a new pane up before anything else, for the app to give it its size.
func TestFloat(t *testing.T) {
	for name, tt := range map[string]struct {
		panes []floating
		want  string
	}{
		"no board":                             {nil, "shows, new, give up made"},
		"a board that shows":                   {[]floating{{"up", "a", "", aBoard}}, "minimized a"},
		"a board that is hidden":               {[]floating{{"up", "a", minimized, aBoard}}, "shows, normal a"},
		"a board of the tab before":            {[]floating{{"before", "a", "", aBoard}}, "shows, new, give up made, close a"},
		"a board of the tab after":             {[]floating{{"after", "a", minimized, aBoard}}, "shows, new, give up made, close a"},
		"boards of this tab and another":       {[]floating{{"up", "a", "", aBoard}, {"after", "b", "", aBoard}}, "minimized a, close b"},
		"two boards of this tab":               {[]floating{{"up", "a", "", aBoard}, {"up", "b", "", aBoard}}, "minimized b, close a"},
		"a board that failed":                  {[]floating{{"up", "a", "", failed}}, "close a"},
		"a board that failed while hidden":     {[]floating{{"up", "a", minimized, failed}}, "shows, new, give up made, close a"},
		"a board that failed in another tab":   {[]floating{{"before", "a", "", failed}}, "shows, new, give up made, close a"},
		"the shell that Rex put for a board":   {[]floating{{"up", "a", "", aShell}}, "shows, new, give up made"},
		"that shell and the board after it":    {[]floating{{"up", "a", "", aShell}, {"up", "b", "", aBoard}}, "minimized b"},
		"a program of the user's":              {[]floating{{"up", "a", "", another}}, "shows, new, give up made"},
		"a program of the user's, another tab": {[]floating{{"before", "a", "", another}}, "shows, new, give up made"},
		"a board that has closed by now":       {[]floating{{"up", "a", "", closed}}, "shows, new, give up made"},
		"Rex does not say what runs":           {[]floating{{"up", "a", "", "{}"}}, "minimized a"},

		"a board of another Rex session":       {[]floating{{"other", "a", "", aBoard}}, "shows, new, give up made, close o-a"},
		"one that is hidden there":             {[]floating{{"other", "a", minimized, aBoard}}, "shows, new, give up made, close o-a"},
		"one that failed there":                {[]floating{{"other", "a", "", failed}}, "shows, new, give up made, close o-a"},
		"two there":                            {[]floating{{"other", "a", "", aBoard}, {"other", "b", "", aBoard}}, "shows, new, give up made, close o-a, close o-b"},
		"boards of this tab and there":         {[]floating{{"up", "a", "", aBoard}, {"other", "b", "", aBoard}}, "minimized a, close o-b"},
		"a hidden one of this tab, and there":  {[]floating{{"up", "a", minimized, aBoard}, {"other", "b", "", aBoard}}, "shows, normal a, close o-b"},
		"boards of another tab and there":      {[]floating{{"after", "a", "", aBoard}, {"other", "b", "", aBoard}}, "shows, new, give up made, close a, close o-b"},
		"a program of the user's there":        {[]floating{{"other", "a", "", another}, {"other", "b", "", aBoard}}, "shows, new, give up made, close o-b"},
		"the shell that Rex put for one there": {[]floating{{"other", "a", "", aShell}}, "shows, new, give up made"},
		"a board there that has closed by now": {[]floating{{"other", "a", "", closed}, {"other", "b", "", aBoard}}, "shows, new, give up made, close o-b"},
	} {
		t.Run(name, func(t *testing.T) {
			if did, err := float(t, tt.panes, "none", ""); err != nil || did != tt.want {
				t.Errorf("did %q, %v; want %q", did, err, tt.want)
			}
		})
	}
}

// A board of another tab goes only once there is one over this tab.
func TestFloatThatFailsHalfway(t *testing.T) {
	elsewhere := []floating{{"before", "a", "", aBoard}}
	if did, err := float(t, elsewhere, "session.new_layer", "timed out"); err == nil || did != "shows, new" {
		t.Errorf("no new board: did %q, %v; want an error and the old one left", did, err)
	}
	if did, err := float(t, elsewhere, "session.close_layer", "timed out"); err == nil || did != "shows, new, give up made, close a" {
		t.Errorf("the old board stays: did %q, %v; want an error", did, err)
	}
	if did, err := float(t, elsewhere, "session.disown_block", "timed out"); err != nil || did != "shows, new, give up made, close a" {
		t.Errorf("the new pane is not given up: did %q, %v; want the old board closed all the same", did, err)
	}
	if did, err := float(t, elsewhere, "session.close_layer", "gone (code=not_found)"); err != nil || did != "shows, new, give up made, close a" {
		t.Errorf("the old board has closed by itself: did %q, %v", did, err)
	}
}

// A board of another Rex session goes only once there is one here too. What Rex cannot do there
// is an error, with the new board up.
func TestFloatThatFailsElsewhere(t *testing.T) {
	there := []floating{{"other", "a", "", aBoard}, {"other", "b", "", aBoard}}
	for _, tt := range []struct{ breaks, failure, want string }{
		{"session.new_layer", "timed out", "shows, new"},
		{"session.list", "timed out", "shows, new, give up made"},
		{"session.close_layer", "timed out", "shows, new, give up made, close o-a, close o-b"},
	} {
		if did, err := float(t, there, tt.breaks, tt.failure); err == nil || did != tt.want {
			t.Errorf("%s fails: did %q, %v; want %q and an error", tt.breaks, did, err, tt.want)
		}
	}
	if did, err := float(t, there[:1], "session.close_layer", "gone (code=session_not_found)"); err != nil || did != "shows, new, give up made, close o-a" {
		t.Errorf("the other Rex session has ended: did %q, %v", did, err)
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
	if err := Float("Projects", []string{"proj"}, nil, nil); err == nil {
		t.Error("Float has no error")
	}
	if err := Hide("Projects"); err == nil {
		t.Error("Hide has no error")
	}
}

// A pane that has closed has no tab to show a board over. The error says that, and where to run
// the command, and not only that something was not found.
func TestFloatAndHideSayThatTheirPaneHasClosed(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rex"), []byte("#!/bin/sh\necho '{\"failed\":\"no such block (code=not_found)\"}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	const want = "the pane that this runs in has closed, so Rex has no tab to show the board over; run it in a pane of Rex (rex api: not found)"
	if err := Float("Projects", []string{"proj"}, nil, nil); err == nil || err.Error() != want || !errors.Is(err, errNotFound) {
		t.Errorf("Float: %v", err)
	}
	if err := Hide("Projects"); err == nil || err.Error() != want {
		t.Errorf("Hide: %v", err)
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

// The login shell of a new pane runs before the command does, and a press of the key in that time
// must not take the pane for one of the user's: Float ends its turn once the command runs.
func TestFloatKeepsItsTurnUntilTheCommandRuns(t *testing.T) {
	const shell, board, failed = `{"found":{"child":{"argv0":"/usr/bin/login"}}}`, `{"found":{"child":{"argv0":"/some/folder/proj"}}}`, `{"found":{"last_exit":{}}}`
	for name, answers := range map[string][]string{
		"it starts":                 {`{"found":{}}`, shell, shell, board},
		"it fails at once":          {shell, failed},
		"its pane has closed again": {shell, `{"failed":"gone (code=not_found)"}`},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			script := `#!/bin/sh
while read -r line; do
	case $line in
	*session.view*) echo '{"found":{"session_id":"s","active_window_id":"w"}}' ;;
	*session.list*) echo '{"found":{}}' ;;
	*session.new_layer*) echo '{"found":{"block_ids":["new"]}}' ;;
	*session.disown_block*) echo '{"found":{}}' ;;
	*) echo asked >>"` + dir + `/asked"; sed -n "$(($(wc -l <"` + dir + `/asked")))p" "` + dir + `/answers" ;;
	esac
done
`
			for file, text := range map[string]string{"rex": script, "answers": strings.Join(answers, "\n") + "\n"} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("HOME", t.TempDir())
			t.Setenv("REX_BLOCK", "b")
			if err := Float("Projects", []string{"/bin/proj"}, nil, nil); err != nil {
				t.Fatal(err)
			}
			asked, _ := os.ReadFile(filepath.Join(dir, "asked"))
			if got := strings.Count(string(asked), "\n"); got != len(answers) {
				t.Errorf("it asked %d times what runs in the new pane, want %d", got, len(answers))
			}
		})
	}
}

// A hidden board gets the signal that it comes up, and no other program or board does.
func TestFloatSignalsAHiddenBoard(t *testing.T) {
	for name, tt := range map[string]struct {
		state, program string
		signals        bool
	}{
		"hidden":                {minimized, "proj", true},
		"shown":                 {"", "proj", false},
		"a program of the user": {minimized, "nvim", false},
	} {
		cmd := exec.Command("/bin/sh", "-c", `trap 'echo signal; exit' WINCH; echo ready; while kill -0 $PPID 2>/dev/null; do sleep 0.02; done`)
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill() })
		said := bufio.NewReader(out)
		if _, err := said.ReadString('\n'); err != nil {
			t.Fatal(err)
		}
		runs := fmt.Sprintf(`{"last_exit":null,"child":{"argv0":%q,"pid":%d}}`, tt.program, cmd.Process.Pid)
		if _, err := float(t, []floating{{"up", "a", tt.state, runs}}, "", ""); err != nil {
			t.Error(err)
		}
		if !tt.signals {
			time.Sleep(200 * time.Millisecond) // for a signal that must not come
			_ = cmd.Process.Kill()
		}
		stop := time.AfterFunc(5*time.Second, func() { _ = cmd.Process.Kill() })
		line, _ := said.ReadString('\n')
		stop.Stop()
		_ = cmd.Wait()
		if got := line == "signal\n"; got != tt.signals {
			t.Errorf("%s: signalled %v, want %v", name, got, tt.signals)
		}
	}
}
