package board

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/usage"
)

// weekOf returns the limits of a provider that has one, of a week.
func weekOf(name string, used int) usage.Limits {
	return usage.Limits{At: time.Now(), Looked: time.Now(), Each: []usage.Limit{
		{Name: name, Used: used, Resets: time.Now().Add(80 * time.Hour), Window: 7 * 24 * time.Hour},
	}}
}

// providersBoard returns the board of listBoard with providers of these names, which have given
// these limits.
func providersBoard(t *testing.T, names string, limits ...usage.Limits) model {
	t.Helper()
	m, _ := listBoard(t)
	for name := range strings.FieldsSeq(names) {
		m.providers = append(m.providers, provider{Provider: Provider{Name: name}})
	}
	return tell(update(m, tea.WindowSizeMsg{Width: 160, Height: 40}), limits...)
}

// tell has a look find these limits.
func tell(m model, limits ...usage.Limits) model {
	look := listLook()
	look.limits = limits
	return update(m, look)
}

func TestUsageKeyGoesThroughTheProviders(t *testing.T) {
	claude, codex, amp := weekOf("All of Claude", 59), weekOf("All of Codex", 9), usage.Limits{Balance: "$17.46 of credit left"}
	none := usage.Limits{Unknown: "signed out"}
	m := providersBoard(t, "Claude Codex Cursor Amp", claude, codex, none, amp)
	// Cursor has given nothing, so it is not among them.
	for _, view := range []view{sessionsView, projectsView} {
		m.show(view)
		for _, want := range []string{"Claude", "Codex", "Amp", "Claude"} {
			if got := m.provider().Name; got != want {
				t.Errorf("view %d: %s is up, want %s", view, got, want)
			}
			if screen := ansi.Strip(m.render()); strings.Contains(screen, "All of "+want) != (want != "Amp") || strings.Count(screen, "All of ") > 1 {
				t.Errorf("view %d: with %s up the board has the limits of another:\n%s", view, want, screen)
			}
			if want != "Claude" || m.shown == "" {
				m = press(m, usageKey)
			}
		}
		m.shown = ""
	}

	// One that stops stays, with its reason, and one that starts comes in at its place.
	m = press(m, usageKey)
	if m = tell(m, claude, none, amp, amp); m.provider().Name != "Codex" || m.provider().limits.Unknown != "signed out" {
		t.Errorf("after Codex stopped, %s is up with %+v", m.provider().Name, m.provider().limits)
	}
	if m = press(m, usageKey); m.provider().Name != "Cursor" {
		t.Errorf("after Codex comes %s, want Cursor", m.provider().Name)
	}
	if on := update(m, tea.KeyPressMsg{Code: 'u', Text: "u"}); on.provider().Name != "Amp" {
		t.Errorf("the key as the terminal sends it goes to %s", on.provider().Name)
	}
}

// The key goes by name through the providers, whatever order the board is given them in. That order
// says which one a board comes up on, and no more.
func TestUsageKeyGoesByName(t *testing.T) {
	calm := slices.Repeat([]usage.Limits{weekOf("All models", 1)}, 5)
	for given, want := range map[string]string{
		"Claude Codex Amp Copilot Grok": "Claude Codex Copilot Grok Amp Claude",
		"Claude Grok Copilot Codex Amp": "Claude Codex Copilot Grok Amp Claude",
		"Grok Claude":                   "Grok Claude Grok",
	} {
		names := strings.Fields(given)
		m := providersBoard(t, given, calm[:len(names)]...)
		up := []string{m.provider().Name}
		for range names {
			m = press(m, usageKey)
			up = append(up, m.provider().Name)
		}
		if got := strings.Join(up, " "); got != want {
			t.Errorf("given %s, the key goes %s, want %s", given, got, want)
		}
	}
}

// The hint is there while the key does something. The keys before it on the right make room for
// it, and no other moves.
func TestUsageKeyIsHintedWhereItWorks(t *testing.T) {
	two := []usage.Limits{weekOf("All models", 59), weekOf("All models", 9)}
	for _, tt := range []struct {
		what          string
		limits        []usage.Limits
		width, height int
		hinted, works bool
	}{
		{"two providers", two, 160, 40, true, true},
		{"a hint that has no room", two, 109, 40, false, true},
		{"no room for the limits", two, minMetersWidth - 1, 40, false, false},
		{"no room for the header", two, 160, minHeight - 1, false, false},
		{"one that gives limits", []usage.Limits{two[0], {}}, 160, 40, false, false},
		{"none that does", []usage.Limits{{}, {}}, 160, 40, false, false},
	} {
		m := update(providersBoard(t, "Claude Codex", tt.limits...), tea.WindowSizeMsg{Width: tt.width, Height: tt.height})
		one := update(providersBoard(t, "Claude", tt.limits[0]), tea.WindowSizeMsg{Width: tt.width, Height: tt.height})
		line, without := helpLine(m), helpLine(one)
		if tt.hinted {
			if !strings.Contains(line, "   tab group   p projects   u limits   q quit   ? keys") {
				t.Errorf("%s: the help line is %q", tt.what, line)
			}
			line = strings.Replace(line, "   u limits", "", 1)
			line = strings.Replace(line, "tab group", strings.Repeat(" ", len("   u limits"))+"tab group", 1)
			if projects := helpLine(onProjects(m)); !strings.HasSuffix(projects, "   p sessions   u limits   q quit   ? keys") {
				t.Errorf("%s: the help line of the projects is %q", tt.what, projects)
			}
		}
		if line != without {
			t.Errorf("%s: the help line is\n%q, want\n%q", tt.what, line, without)
		}
		if !tt.works && m.render() != one.render() {
			t.Errorf("%s: the board is not that of one provider", tt.what)
		}
		if on := press(m, usageKey); (on.provider().Name == "Codex") != tt.works || !tt.works && on.render() != m.render() {
			t.Errorf("%s: the key goes to %q", tt.what, on.provider().Name)
		}
		if tt.hinted {
			at := ansi.StringWidth(helpLine(m)[:strings.Index(helpLine(m), "u limits")])
			if m = update(m, tea.MouseClickMsg{X: at, Y: tt.height - 1, Button: tea.MouseLeft}); m.provider().Name != "Codex" {
				t.Errorf("%s: a click on the hint leaves %s up", tt.what, m.provider().Name)
			}
		}
	}
}

// Wherever the hint shows it is directly before quit, and every other key of the view shows too:
// it is the first of them to go where there is no room.
func TestUsageHintIsDirectlyBeforeQuit(t *testing.T) {
	right := map[string]string{
		"sessions": "   tab group   p projects   u limits   q quit   ? keys",
		"projects": "   tab filter   p sessions   u limits   q quit   ? keys",
	}
	for view, board := range helpBoards(t) {
		board.providers = []provider{{Provider: Provider{Name: "Claude"}}, {Provider: Provider{Name: "Codex"}}}
		board.learn([]usage.Limits{weekOf("All models", 59), weekOf("All models", 9)})
		shown := false
		for width := minMetersWidth; width <= 200; width++ {
			line := helpLine(update(board, tea.WindowSizeMsg{Width: width, Height: 40}))
			if !strings.Contains(line, "u limits") {
				continue
			}
			shown = true
			if !strings.HasSuffix(line, right[view]) {
				t.Errorf("the keys of the %s in %d columns are %q, want them to end in %q", view, width, line, right[view])
			}
		}
		if !shown {
			t.Errorf("no width up to 200 has the hint in the %s", view)
		}
	}
}

func TestTheBoardOpensOnTheProviderSeenLast(t *testing.T) {
	file := filepath.Join(t.TempDir(), "proj", "provider")
	limits := []usage.Limits{weekOf("All models", 59), weekOf("All models", 9)}
	open := func(limits ...usage.Limits) model {
		t.Helper()
		m := newModel(Options{ProviderFile: file, Providers: []Provider{{Name: "Claude"}, {Name: "Codex"}}})
		return tell(update(m, tea.WindowSizeMsg{Width: 160, Height: 40}), limits...)
	}
	m := open(limits...)
	if _, err := os.Stat(file); m.provider().Name != "Claude" || err == nil {
		t.Errorf("the first board comes up on %s, or notes it before the user has gone to one", m.provider().Name)
	}
	press(m, usageKey)
	if m = open(limits...); m.provider().Name != "Codex" {
		t.Errorf("the next board comes up on %s", m.provider().Name)
	}
	// While that one has given nothing the first is up, and it comes back once it has.
	if m = open(limits[0], usage.Limits{}); m.provider().Name != "Claude" {
		t.Errorf("without limits of Codex, %s is up", m.provider().Name)
	}
	if m = tell(m, limits...); m.provider().Name != "Codex" {
		t.Errorf("once Codex has told, %s is up", m.provider().Name)
	}
	if err := os.WriteFile(file, []byte("Cursor"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m = open(limits...); m.provider().Name != "Claude" {
		t.Errorf("with a provider that is gone, %s is up", m.provider().Name)
	}
}

// A provider that takes long to answer keeps no other from being asked.
func TestEachProviderIsRefreshedByItself(t *testing.T) {
	var asked []string
	ask := func(name string) Provider {
		return Provider{Name: name, Refresh: func(context.Context) error { asked = append(asked, name); return nil }}
	}
	m := newModel(Options{Providers: []Provider{ask("Claude"), {Name: "Cursor"}, ask("Codex")}})
	was := m
	msgs, ok := m.refreshLimits()().(tea.BatchMsg)
	if !ok || len(msgs) != 2 {
		t.Fatalf("%d providers are asked, want 2", len(msgs))
	}
	if was.providers[0].refreshing {
		t.Error("a refresh changes the board that it started from")
	}
	for i := range m.providers {
		m.providers[i].asked = time.Now().Add(-refreshAfter)
	}
	// Codex answers, and Claude does not yet.
	m = update(m, msgs[1]())
	cmd := m.refreshLimits()
	if cmd == nil {
		t.Fatal("Codex is not asked again")
	}
	if cmd(); strings.Join(asked, " ") != "Codex Codex" {
		t.Errorf("asked %q", asked)
	}
}

// A board that ends tells its refreshes, and waits for them, but not for one that goes on.
func TestRefreshesEndWithTheBoard(t *testing.T) {
	ended, forever := false, make(chan struct{})
	defer close(forever)
	for what, refresh := range map[string]func(context.Context) error{
		"one that ends":    func(ctx context.Context) error { <-ctx.Done(); ended = true; return ctx.Err() },
		"one that goes on": func(context.Context) error { <-forever; return nil },
	} {
		started := make(chan struct{})
		m := newModel(Options{Providers: []Provider{{Refresh: func(ctx context.Context) error { close(started); return refresh(ctx) }}}})
		ctx, end := context.WithCancel(t.Context())
		m.refreshes.ctx = ctx
		cmd := m.refreshLimits()
		go cmd()
		<-started
		end()
		start := time.Now()
		m.refreshes.wait()
		if took := time.Since(start); what == "one that ends" && (!ended || took >= refreshesEnd) || took > 3*refreshesEnd {
			t.Errorf("%s: waited %s, and it ended: %v", what, took, ended)
		}
	}
}

// A reader finds the name of one provider in the file while several boards write it, and
// their writing leaves nothing beside it.
func TestBoardsAtOnceWriteAProviderWhole(t *testing.T) {
	file := filepath.Join(t.TempDir(), "provider")
	names := []string{"Claude", "Codex", "Amp"}
	var boards sync.WaitGroup
	for range 3 {
		m := providersBoard(t, strings.Join(names, " "), weekOf("a", 1), weekOf("b", 2), weekOf("c", 3))
		m.opts.ProviderFile = file
		boards.Go(func() {
			for range 500 {
				m.nextProvider()
			}
		})
	}
	over := make(chan struct{})
	go func() { boards.Wait(); close(over) }()
	for reading := true; reading; {
		select {
		case <-over:
			reading = false
		default:
		}
		if got, err := os.ReadFile(file); err == nil && !slices.Contains(names, string(got)) {
			t.Errorf("the file has %q", got)
			break
		}
	}
	<-over
	if left, err := os.ReadDir(filepath.Dir(file)); err != nil || len(left) != 1 {
		t.Errorf("the folder has %v, %v; want the file alone", left, err)
	}
}
