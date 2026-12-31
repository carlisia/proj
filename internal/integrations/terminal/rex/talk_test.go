package rex

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/rextest"
)

// A talk whose rex command ends or hangs fails with the reason, and leaves nothing to wait for.
func TestTalkThatEnds(t *testing.T) {
	limit := callLimit
	t.Cleanup(func() { callLimit = limit })
	for name, tt := range map[string]struct {
		rex, want string
		limit     time.Duration
	}{
		"at once, with an error":              {`echo "Error: no server" >&2; exit 1`, "rex api: Error: no server", limit},
		"at once, as its pane is gone":        {`echo "Error: gone" >&2; exit 3`, errNotFound.Error(), limit},
		"at once, and says nothing":           {`exit 0`, "rex api: no answer", limit},
		"after a question":                    {`read -r line; echo "Error: lost the server" >&2; exit 1`, "rex api: Error: lost the server", limit},
		"with half an answer":                 {`read -r line; printf '{"fou'; exit 1`, "rex api: unexpected EOF", limit},
		"never":                               {`exec sleep 30`, "rex api: no answer in 200ms", 200 * time.Millisecond},
		"never, nor does what holds its pipe": {`sleep 30 & wait`, "rex api: no answer in 200ms", 200 * time.Millisecond},
		"never, after a question":             {`read -r line; exec sleep 30`, "rex api: no answer in 200ms", 200 * time.Millisecond},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "rex"), []byte("#!/bin/sh\n"+tt.rex+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			callLimit = tt.limit
			began := time.Now()
			err := talking(func(t *talk) error {
				_, err := t.view()
				return err
			})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
			if gone := strings.Contains(tt.rex, "exit 3"); errors.Is(err, errNotFound) != gone {
				t.Errorf("%v counts as not found: %v", err, !gone)
			}
			// A command that ends has all of the limit to start in, on a computer that is busy.
			if took := time.Since(began); took > max(5*time.Second, tt.limit) {
				t.Errorf("it took %s", took)
			}
		})
	}
}

// The calls themselves, against a real server: a floating pane opens, hides and shows again, and a
// layer that is gone is not found.
func TestTalkOnAServer(t *testing.T) {
	rextest.StartServer(t)
	t.Setenv("SHELL", "/bin/sh")
	if out, err := run("new", "one", "--shell=none", "--", "/bin/cat"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var at struct {
		Blocks []struct {
			ID string `json:"block_id"`
		} `json:"blocks"`
	}
	if err := query(&at, "api", "call", "-s", "one", "session.list_blocks"); err != nil || len(at.Blocks) != 1 {
		t.Fatalf("got %+v, %v; want one pane", at, err)
	}
	t.Setenv("REX_BLOCK", at.Blocks[0].ID)
	states := func() (all []string) {
		t.Helper()
		if err := talking(func(t *talk) error {
			now, err := t.view()
			for _, w := range now.Windows {
				for _, l := range w.Layers {
					if l.floats("Projects") {
						all = append(all, l.State)
					}
				}
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return all
	}
	for _, want := range []string{"", minimized, ""} {
		if err := Float("Projects", []string{"/bin/cat"}, map[string]string{"A": "b"}, nil); err != nil {
			t.Fatal(err)
		}
		if got := states(); len(got) != 1 || got[0] != want {
			t.Fatalf("the floating panes are %q, want one that is %q", got, want)
		}
	}
	gone := layer{ID: "layer:11111111-1111-7111-8111-111111111111"}
	if err := talking(func(t *talk) error { return t.hide(gone) }); !errors.Is(err, errNotFound) {
		t.Errorf("a layer that is gone: %v", err)
	}
	if err := talking(func(t *talk) error { return t.close(gone) }); err != nil {
		t.Errorf("a layer that is gone, closed again: %v", err)
	}
}

// On a real server, a floating pane opens over the current tab and goes from every other Rex
// session, shown or hidden there. One of the user's with that label stays, and so does a tab that
// runs the same program.
func TestFloatOverSessionsOnAServer(t *testing.T) {
	rextest.StartServer(t)
	t.Setenv("SHELL", "/bin/sh")
	sessions := []string{"one", "two", "three"}
	pane := map[string]string{}
	at := func(session string) view {
		t.Helper()
		var now view
		if err := query(&now, "api", "call", "-s", session, "session.view"); err != nil {
			t.Fatal(err)
		}
		return now
	}
	for _, name := range sessions {
		if out, err := run("new", name, "--shell=none", "--", "/bin/cat"); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		pane[name] = at(name).Windows[0].Layers[0].Blocks[0].ID
	}
	float := func(session, program string) {
		t.Helper()
		t.Setenv("REX_BLOCK", pane[session])
		if err := Float("Projects", []string{program}, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	is := func(when string, want map[string]string) {
		t.Helper()
		for _, name := range sessions {
			var got []string
			tiled := 0
			for _, w := range at(name).Windows {
				for _, l := range w.Layers {
					if l.floats("Projects") {
						got = append(got, "floating"+l.State)
					} else {
						tiled++
					}
				}
			}
			if all := strings.Join(got, " "); all != want[name] || tiled != 1 {
				t.Errorf("%s, %s has %q and %d tabs; want %q and 1", when, name, all, tiled, want[name])
			}
		}
	}
	float("one", "/bin/cat")
	is("opened in one", map[string]string{"one": "floating"})
	float("two", "/bin/cat")
	is("opened in two", map[string]string{"two": "floating"})
	float("two", "/bin/cat")
	is("hidden in two", map[string]string{"two": "floating" + minimized})
	float("three", "/bin/cat")
	is("opened in three", map[string]string{"three": "floating"})
	float("one", "/usr/bin/yes") // stands for a program of the user's
	is("another program in one", map[string]string{"one": "floating", "three": "floating"})
	float("two", "/bin/cat")
	is("opened in two again", map[string]string{"one": "floating", "two": "floating"})
}
