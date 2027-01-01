//go:build js && wasm

// Command play is the board on the page: the real one, on a made-up workspace and made-up
// sessions, in the browser. The page gives it a file system in memory, see site/board.js.
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall/js"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/integrations/agents/amp"
	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/integrations/agents/codex"
	"github.com/carlisia/rex-proj/internal/integrations/terminal/rex"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
	"github.com/carlisia/rex-proj/internal/usage"
)

func main() {
	js.Global().Set("playBoard", js.FuncOf(func(_ js.Value, args []js.Value) any { return play(args[0]) }))
	select {}
}

// keys are those that a browser names in words.
var keys = map[string]rune{
	"Enter": tea.KeyEnter, "Tab": tea.KeyTab, "Escape": tea.KeyEscape, "Backspace": tea.KeyBackspace,
	"ArrowLeft": tea.KeyLeft, "ArrowDown": tea.KeyDown, "ArrowUp": tea.KeyUp, "ArrowRight": tea.KeyRight,
}

var played int // how many boards the page has started

// play starts a board as the page asks for it, and returns what the page can do with it.
func play(on js.Value) any {
	projects := on.Get("view").String() == "projects"
	played++
	root := fmt.Sprintf("/%s-%d", on.Get("view").String(), played)
	last := filepath.Join(root, "category")
	var w *world // once it is made

	var mu sync.Mutex
	fresh := func(read func() usage.Limits) usage.Limits {
		limits := read()
		limits.At, limits.Looked = time.Now(), time.Now()
		return limits
	}
	p := board.NewPlay()
	p.Draw = func(screen, selected, view string, naming bool) { on.Call("draw", screen, selected, view, naming) }
	p.Quit = func() { on.Call("quit") }
	p.Wheel = func(moved bool) { on.Call("wheeled", moved) }
	opts := board.Options{
		Load:       func() ([]project.Project, error) { return project.Current(w.projects) },
		Categories: func() ([]string, error) { return project.Categories(w.projects) },
		Sessions: func() (map[string]sessions.OpenSession, error) {
			mu.Lock()
			defer mu.Unlock()
			found := map[string]sessions.OpenSession{}
			for _, s := range w.open {
				s.Beside = w.beside(s)
				found[s.Claude] = s
			}
			return found, nil
		},
		Activity:     new(claude.Reader).Activity,
		Committed:    func(claude.Commit) bool { return false },
		CategoryFile: last,
		Rounded:      true,
		Message:      claude.Message,
		Copy: func(text string) error {
			copied := make(chan bool)
			done := js.FuncOf(func(_ js.Value, args []js.Value) any {
				go func() { copied <- args[0].Bool() }()
				return nil
			})
			defer done.Release()
			on.Call("copy", text, done)
			if !<-copied {
				return errors.New("not copied: the browser did not allow it")
			}
			return nil
		},
		Open: func(p project.Project, fresh bool) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			on.Call("open", w.tab(p, fresh))
			return "", nil
		},
		Create: func(n board.New) (project.Project, string, error) { return w.create(n) },
		CloseTab: func(s sessions.OpenSession) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			t := w.talks[s.Claude]
			at, _ := t.place()
			if !w.close(s) {
				return "", rex.ErrClosed
			}
			next, name, needs := "", "", false
			for i, pane := range w.beside(s) {
				other := w.talks[strings.TrimPrefix(pane, "pane-")]
				if i == 0 {
					next, name = other.place()
				}
				needs = needs || other.state == "done" || other.state == "error"
			}
			on.Call("closed", at, next, name, needs)
			id := sha256.Sum256([]byte(s.Claude)) // looks as those of Claude Code do
			return fmt.Sprintf("cd ~/code/%s && claude --resume %x-%x-%x-%x-%x", t.dir, id[:4], id[4:6], id[6:8], id[8:10], id[10:16]), nil
		},
		Unsaved: func(s sessions.OpenSession, _ project.Project) (bool, error) {
			mu.Lock()
			defer mu.Unlock()
			return !w.saved[s.Claude], nil
		},
		Save: func(ctx context.Context, s sessions.OpenSession, p project.Project) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(3 * time.Second): // about as long as it takes to read what the board says
			}
			mu.Lock()
			defer mu.Unlock()
			return w.save(s, p)
		},
		Providers: []board.Provider{
			{Name: "Claude", Read: func(old Age) usage.Limits { return fresh(func() usage.Limits { return claude.ReadLimits(old) }) }},
			{Name: "Codex", Read: func(old Age) usage.Limits { return fresh(func() usage.Limits { return codex.ReadLimits(old) }) }},
			{Name: "Amp", Read: func(old Age) usage.Limits { return fresh(func() usage.Limits { return amp.ReadLimits(old) }) }},
		},
	}
	size := func() tea.WindowSizeMsg {
		return tea.WindowSizeMsg{Width: on.Get("cols").Int(), Height: on.Get("rows").Int()}
	}
	ground := func() tea.BackgroundColorMsg {
		return tea.BackgroundColorMsg{Color: lipgloss.Color(on.Get("ground").String())}
	}
	// A call from the page has to return before a file can be written.
	go func() {
		list := ofSessions
		if projects {
			list = ofProjects
		}
		w = newWorld(root, list)
		must(os.WriteFile(last, []byte("research"), 0o600))
		p.Run(opts, projects, size().Width, size().Height, ground().Color)
	}()

	do := func(f func(args []js.Value)) js.Func {
		return js.FuncOf(func(_ js.Value, args []js.Value) any {
			f(args)
			return nil
		})
	}
	return map[string]any{
		"key": do(func(args []js.Value) {
			name, shift := args[0].String(), args[1].Bool()
			key := tea.Key{Code: keys[name]}
			if key.Code == 0 {
				key = tea.Key{Text: name, Code: []rune(name)[0]}
			} else if shift {
				key.Mod = tea.ModShift
			}
			p.Send(tea.KeyPressMsg(key))
		}),
		"mouse": do(func(args []js.Value) {
			at := tea.Mouse{X: args[1].Int(), Y: args[2].Int(), Button: tea.MouseLeft}
			switch args[0].String() {
			case "down":
				p.Send(tea.MouseClickMsg(at))
			case "move":
				p.Send(tea.MouseMotionMsg(at))
			case "up":
				p.Send(tea.MouseReleaseMsg(at))
			case "wheelup":
				p.Send(tea.MouseWheelMsg{X: at.X, Y: at.Y, Button: tea.MouseWheelUp})
			case "wheeldown":
				p.Send(tea.MouseWheelMsg{X: at.X, Y: at.Y, Button: tea.MouseWheelDown})
			}
		}),
		"look": do(func([]js.Value) {
			p.Send(ground())
			p.Send(size())
		}),
		"stop": do(func([]js.Value) { p.Stop() }),
		// A script that a browser kept from before it had the second value gives the first alone.
		"hold": do(func(args []js.Value) { p.Hold(args[0].Bool(), len(args) > 1 && args[1].Bool()) }),
		// back has the board look at the sessions at once, since the user has been in one.
		"back": do(func([]js.Value) { p.Look() }),
		// tab opens the session of a place, as a press on its tab does.
		"tab": do(func(args []js.Value) {
			place := args[0].String()
			// A call from the page cannot wait for the lock: what holds it may be writing a file, and
			// that ends only once the call has returned.
			go func() {
				mu.Lock()
				defer mu.Unlock()
				for id, t := range w.talks {
					if at, _ := t.place(); at == place {
						on.Call("open", w.tab(project.Project{Session: id}, false))
						return
					}
				}
			}()
		}),
		// ask has a session at work start to wait for the user.
		"ask": do(func([]js.Value) {
			// A call from the page has to return before a file can be written.
			go func() {
				mu.Lock()
				place := w.ask()
				mu.Unlock()
				if place != "" {
					on.Call("asks", place)
				}
				p.Look()
			}()
		}),
	}
}

func must(err error) {
	if err != nil {
		panic(fmt.Sprint("the made-up workspace: ", err))
	}
}
