package board

import (
	"fmt"
	"image/color"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/project"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// cell is a character on the screen, with the colors and the attributes that it is drawn in.
type cell struct{ text, ink, ground, attributes string }

// screenCells returns the cells of each line of a drawing.
func screenCells(drawing string) [][]cell {
	var lines [][]cell
	for line := range strings.SplitSeq(drawing, "\n") {
		var cells []cell
		var now cell
		for line != "" {
			if codes, isStyle := strings.CutPrefix(line, "\x1b["); isStyle {
				codes, line, _ = strings.Cut(codes, "m")
				all := strings.Split(codes, ";")
				for i := 0; i < len(all); i++ {
					switch code := all[i]; code {
					case "", "0":
						now = cell{}
					case "38":
						now.ink, i = strings.Join(all[i:i+5], ";"), i+4
					case "48":
						now.ground, i = strings.Join(all[i:i+5], ";"), i+4
					default:
						now.attributes += code + " "
					}
				}
				continue
			}
			char := string([]rune(line)[:1])
			line = line[len(char):]
			now.text = char
			cells = append(cells, now)
		}
		lines = append(lines, cells)
	}
	return lines
}

// inkOf and groundOf are the codes of a color, as a cell has them.
func inkOf(c color.Color) string    { return "38;" + inColors(c) }
func groundOf(c color.Color) string { return "48;" + inColors(c) }

func inColors(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("2;%d;%d;%d", r>>8, g>>8, b>>8)
}

// everyState returns a board that has the projects up, with a card for each thing that a card
// can show, and the names of what was opened from it since.
func everyState(t *testing.T) (model, *[]string) {
	t.Helper()
	opened := new([]string)
	m, _ := newBoard(t, map[string]string{
		"P-001 ask": "active", "P-002 commit": "active", "P-003 fail": "active", "P-004 sign": "active",
		"P-005 read": "waiting", "P-006 work": "backlog", "P-007 rest": "waiting", "P-008 mute": "waiting",
		"P-009 shut": "backlog", "P-010 past": "done",
	}, Options{
		SeenFile: filepath.Join(t.TempDir(), "seen.json"),
		Sessions: func() (map[string]sessions.OpenSession, error) { return nil, nil },
		Open: func(p project.Project, _ bool) (string, error) {
			*opened = append(*opened, p.Name)
			return "", nil
		},
	})
	for i, p := range m.all {
		m.all[i].Session = "s" + p.Name[2:5]
	}
	since := time.Now().Add(-5 * time.Minute)
	m = update(m, sessionsMsg{
		sessions: map[string]sessions.OpenSession{
			"s001": {Label: "A1 - ask", State: "blocked", Kind: "question", Message: "Paint it green?", Since: since, Workers: atWork("measure")},
			"s002": {Label: "A2 - commit", State: string(stateCommit), Message: "feat: Add the index", Since: since},
			"s003": {Label: "A3 - fail", State: "error", Message: "API Error: 529", Since: since},
			"s004": {Label: "A4 - sign", State: "blocked", Kind: "auth", Message: "Sign in again", Since: since},
			"s005": {Label: "B1 - read", State: "done", Since: since},
			"s006": {Label: "B2 - work", State: "working", Since: since, Workers: atWork("watch")},
			"s007": {Label: "B3 - rest", State: "idle", Since: since},
			"s008": {Label: "B4 - mute"},
		},
		did: map[string]claude.Activity{
			"s001": {Dir: "/code/shed", Branch: "main", Model: "Opus 5.6"},
			"s005": {Text: "It is all in the notes.", Dir: "/code/notes", Branch: "main"},
			"s006": {Text: "Kneading now.", Steps: []claude.Step{{Text: "Read recipe.md"}}, Dir: "/code/bread", Branch: "main"},
			"s007": {Goal: "We filed the forms.", Next: "Send them"},
		},
	})
	m = onProjects(update(m, tea.WindowSizeMsg{Width: 160, Height: 60}))
	return m, opened
}

// pick returns the board with the card of a project selected.
func pick(t *testing.T, m model, name string) model {
	t.Helper()
	for column, cards := range m.cards {
		if i := slices.IndexFunc(cards, func(p project.Project) bool { return strings.HasSuffix(p.Name, " "+name) }); i >= 0 {
			m.column = column
			m.selectCard(i)
			m.settle()
			return m
		}
	}
	t.Fatalf("no card %s", name)
	return m
}

// Only the selected card offers the key that opens it, and what it is for. A click in the
// place where another card has none selects that card and opens nothing.
func TestTheButtonIsOnTheSelectedCardAlone(t *testing.T) {
	t.Parallel()
	m, opened := everyState(t)
	buttons := map[string]string{"ask": answerButton, "commit": commitButton, "fail": openButton, "sign": signInButton}
	for _, name := range []string{"ask", "commit", "fail", "sign", "read", "work", "rest", "mute", "shut", "past"} {
		m = pick(t, m, name)
		body := strings.Split(ansi.Strip(m.render()), "\n")[m.headerHeight() : m.headerHeight()+m.bodyHeight()]
		screen, want := strings.Join(body, "\n"), 0
		for of, button := range buttons {
			if of == name {
				want = 1
			}
			if got := strings.Contains(screen, " "+openKey+button); got != (of == name) {
				t.Errorf("with %s selected, the button%sis there: %v", name, button, got)
			}
		}
		if got := strings.Count(screen, openKey); got != want {
			t.Errorf("with %s selected, %q is there %d times, want %d:\n%s", name, openKey, got, want, screen)
		}
	}
	t.Run("clicks", func(t *testing.T) {
		for y := m.headerHeight() + 1; y < m.headerHeight()+m.bodyHeight(); y++ {
			t.Run(fmt.Sprintf("line %d", y), func(t *testing.T) {
				t.Parallel()
				m := onItsOwn(m)
				for x := range m.width {
					clicked, _ := m.click(x, y)
					if clicked.picked == m.picked {
						continue
					}
					if next, cmd := clicked.release(x, y); cmd != nil || next.opening != "" {
						t.Fatalf("one click at %d,%d opens a card that was not selected", x, y)
					}
				}
			})
		}
	})
	if len(*opened) > 0 {
		t.Errorf("the clicks opened %q", *opened)
	}
}

// A selected line and the inside of the selected card have the ground of what is selected, and their
// text as it was, but for the labels of a recap, which are bold on that card and muted on others. The
// outline has no ground, which would show outside it. The stripe is in the same color with the heavy
// signs, and the rest of the outline is in another style, with square corners. It is so on a terminal that does not report its background too.
func TestSelectionChangesTheGroundAndTheOutline(t *testing.T) {
	m, _ := everyState(t)
	for _, background := range []color.Color{nil, color.Black, color.White} {
		m.background = background
		bright := screenCells(m.brightStyle().Render("x"))[0][0]
		ground := screenCells(over(m.deepGround())(normal).Render("x"))[0][0].ground
		muted, strong := screenCells(m.muted().Render("x"))[0][0], screenCells(bold.Render("x"))[0][0]
		for _, p := range m.all {
			plain, picked := screenCells(m.renderCard(p, 40, false)), screenCells(m.renderCard(p, 40, true))
			_, isOpen := m.session(p)
			more := 0
			if isOpen {
				more = 2 // an empty line, and what the keys do
			}
			if len(picked) != len(plain)+more {
				t.Fatalf("on %v, %s has %d lines, and %d when it is selected", background, p.Name, len(plain), len(picked))
			}
			for y, line := range plain {
				at := picked[y]
				if y == len(plain)-1 {
					at = picked[len(picked)-1]
				}
				text, label := "", 0 // the line, and how many cells of its text are a label
				for _, c := range line {
					text += c.text
				}
				for _, l := range []string{goalLabel + ":", nextLabel + ":"} {
					if isOpen && strings.HasPrefix(text, "\u2502 "+l) {
						label = len(l)
					}
				}
				for x, was := range line {
					want := was
					isEdge := x == 0 || y == 0 || y == len(plain)-1 || x == len(line)-1
					if !isOpen || !isEdge {
						want.ground = ground
					}
					switch {
					case !isOpen:
					case x >= cardEdge && x < cardEdge+label:
						if was.ink != muted.ink || was.attributes != muted.attributes {
							t.Fatalf("on %v, a label of %s is %+v when it is not selected", background, p.Name, was)
						}
						want.ink, want.attributes = strong.ink, strong.attributes
					case x == 0:
						want.text = map[string]string{"\u256d": "\u250e", "\u2502": "\u2503", "\u2570": "\u2516"}[was.text]
					case isEdge:
						if square, isCorner := map[string]string{"\u256e": "\u2510", "\u256f": "\u2518"}[was.text]; isCorner {
							want.text = square
						}
						want.ink, want.attributes = bright.ink, bright.attributes
						if want.ink == was.ink && want.attributes == was.attributes {
							t.Fatalf("on %v, the outline of %s at %d,%d is no other when it is selected", background, p.Name, x, y)
						}
					}
					if was.ground != "" || at[x] != want {
						t.Fatalf("on %v, %s at %d,%d is %+v, and %+v when it is selected, want %+v", background, p.Name, x, y, was, at[x], want)
					}
				}
			}
		}
	}
}

// The stripe of an idle session, the outline of a card and that of the selected one are three grays
// or whites that differ, in many colors and in 16, on any background.
func TestTheGraysOfACardDiffer(t *testing.T) {
	was := lipgloss.Writer.Profile
	t.Cleanup(func() { lipgloss.Writer.Profile = was })
	for _, few := range []bool{false, true} {
		if few {
			lipgloss.Writer.Profile = 3 // that of 16 colors
		}
		for _, background := range []color.Color{nil, color.Black, color.White} {
			m := model{background: background}
			seen := map[string]bool{}
			for _, style := range []lipgloss.Style{normal.Foreground(m.strong(slate)), m.lineStyle(), m.brightStyle()} {
				ink := style.GetForeground()
				if few {
					ink = lipgloss.Writer.Profile.Convert(ink)
				}
				seen[fmt.Sprint(ink, style.GetFaint(), style.GetBold())] = true
			}
			if len(seen) != 3 {
				t.Errorf("on %v, with 16 colors %v: the three are %v", background, few, seen)
			}
		}
	}
}

// A card has a stripe in the color of its state, whatever that is, cleared or not. It is the left
// side of the outline, as thin as the rest of it, and heavier on a selected card. It is one line
// without a gap, from the corner at the top to the one at the bottom, so the stripes of two cards
// never meet. A line of the list has none. The stripe takes no room of the text.
func TestACardHasTheStripeOfItsState(t *testing.T) {
	m, _ := everyState(t)
	hues := map[state]hue{stateAsks: yellow, stateCommit: yellow, stateFailed: red, stateUnread: green, stateWorking: cyan, stateIdle: slate, stateUnknown: slate}
	for _, background := range []color.Color{nil, color.Black, color.White} {
		m.background = background
		seen := map[state]bool{}
		for _, cleared := range []bool{false, true} {
			for i := range m.sessions {
				if s := &m.sessions[i]; cleared && s.state == stateAsks {
					s.state, s.cleared = stateUnread, true
				}
			}
			for _, p := range m.all {
				s, isOpen := m.session(p)
				for _, picked := range []bool{false, true} {
					cells := screenCells(m.renderCard(p, 40, picked))
					for y, line := range cells {
						stripe := []string{"\u256d", "\u2502", "\u2570"}
						if picked {
							stripe = []string{"\u250e", "\u2503", "\u2516"}
						}
						want := cell{text: stripe[1], ink: inkOf(m.strong(hues[s.state]))}
						switch y {
						case 0:
							want.text = stripe[0]
						case len(cells) - 1:
							want.text = stripe[2]
						}
						if got := line[0]; isOpen && got != want || !isOpen && got.text != " " {
							t.Errorf("on %v, %s in state %q, selected %v: line %d starts with %+v, a stripe is %+v", background, p.Name, s.state, picked, y, got, want)
						}
						if len(line) != 40 || isOpen && y > 0 && y < len(cells)-1 && line[1].text != " " {
							t.Errorf("on %v, %s, selected %v: line %d has %d columns, and %+v after its edge", background, p.Name, picked, y, len(line), line[1])
						}
					}
					if isOpen {
						seen[s.state] = true
					}
				}
			}
		}
		m, _ = everyState(t)
		if len(seen) != len(hues) {
			t.Fatalf("the cards have the states %v alone", seen)
		}
	}
}

// Yellow is for what needs the user, and for nothing else: it is on the stripe and the state of such a
// card, and on the marks of their counts. A limit that is close has a softer one on its line. A limit
// that will last has neither, and nor has a failure, whose stripe is red.
func TestYellowIsForWhatNeedsTheUser(t *testing.T) { atHours(t, yellowOnTheProjects, widestHours...) }

func yellowOnTheProjects(t *testing.T) {
	m, _ := everyState(t)
	near := ofWindow("5h", 78, 5*time.Hour, time.Hour)
	m.providers = []provider{{Provider: Provider{Name: "Claude"}, given: true, limits: toldNow(near, ofWindow("All models", 20, 7*aDay, 2*aDay))}}
	for _, background := range []color.Color{nil, color.Black, color.White} {
		m.background = background
		amber, soft, alarm := m.strong(yellow), m.strong(straw), m.strong(red)
		for _, on := range []filter{everything, needsYou} {
			m.setFilter(on)
			for _, name := range []string{"ask", "commit"} {
				m = pick(t, m, name)
				words := map[string][]string{} // in each ink
				stripes, failed := 0, 0
				lines := screenCells(m.render())
				for _, line := range lines[:m.headerHeight()+m.bodyHeight()] {
					word, ink := "", ""
					for _, c := range append(line, cell{ink: "none"}) {
						isStripe := strings.Contains("\u256d\u2502\u2570\u250e\u2503\u2516", c.text) && c.text != ""
						if c.ground == groundOf(amber) || c.ground == groundOf(alarm) {
							t.Errorf("on %v, %q is on the color of a state", background, c.text)
						}
						if isStripe && c.ink == inkOf(amber) {
							stripes++
							continue
						}
						if isStripe && c.ink == inkOf(alarm) {
							failed++
						}
						if c.ink != ink {
							words[ink] = append(words[ink], strings.TrimSpace(word))
							word, ink = "", c.ink
						}
						word += c.text
					}
				}
				for ink, want := range map[color.Color][]string{
					amber: {"!", "!", "! asks", "! asks", "$ commit ready"},
					soft:  {"78%", "tight until " + clock(near.Resets, time.Now()), strings.Repeat("\u2501", 6)},
				} {
					got := words[inkOf(ink)]
					if slices.Sort(got); !slices.Equal(got, want) {
						t.Errorf("on %v, filter %d, with %s selected: %q is in %v, want %q", background, on, name, got, ink, want)
					}
				}
				// Each card has a line for its title and its state, what it asks for and its tab, and
				// one above and below them. One names a worker, and the selected one has two more
				// for its button.
				if stripes != 3*5+1+2 || failed != 5 {
					t.Errorf("on %v, with %s selected: %d cells of the yellow stripes and %d of the red one, want %d and 5", background, name, stripes, failed, 3*5+1+2)
				}
			}
		}
	}
}

// The word of a failure is lighter on a dark terminal than its stripe in the list, on the selected
// card as on any other, and no other state has two colors.
func TestAFailureHasALighterWord(t *testing.T) {
	m, _ := everyState(t)
	m.background = color.Black
	for _, p := range m.all {
		s, isOpen := m.session(p)
		if !isOpen {
			continue
		}
		for _, picked := range []bool{false, true} {
			word := inkOf(m.strong(s.state.wordHue()))
			if want := map[bool]string{true: inkOf(rgb(0xff8a8f)), false: inkOf(m.strong(s.state.traits().hue))}[s.state == stateFailed]; word != want {
				t.Errorf("the state of %s is in %s, want %s", p.Name, word, want)
			}
			cells := screenCells(m.renderCard(p, 40, picked))
			badge, right := s.state.traits(), ""
			if !s.since.IsZero() {
				right = " " + age(time.Since(s.since))
			}
			if at := cells[1][40-cardEdge-len(badge.mark+" "+badge.word+right)]; at.text != badge.mark || at.ink != word {
				t.Errorf("%s, selected %v, has %+v for its mark, want it in %s", p.Name, picked, at, word)
			}
		}
	}
}

// The state of every card, with the time after it where there is one, ends in the column where the
// word of a project without an open session does. It is on the line of the title, which is cut for
// it, or on the next one where that would leave the title less than 12 columns. On a cleared card
// it is there too.
func TestTheStateOfACardIsAtItsRight(t *testing.T) {
	m, _ := everyState(t)
	m.all = append(m.all, project.Project{Name: "P-099 Shut", Session: "gone"})
	for i := range m.all[:len(m.all)-1] {
		m.all[i].Name += strings.Repeat(" long", 30)
	}
	for _, after := range []string{" 4h", ""} {
		for id, s := range m.sessions {
			s.cleared = s.state == stateUnread
			if s.since = (time.Time{}); after != "" {
				s.since = time.Now().Add(-4*time.Hour - time.Minute)
			}
			m.sessions[id] = s
		}
		for _, p := range m.all {
			s, isOpen := m.session(p)
			badge := s.state.traits()
			for width := 20; width <= 60; width++ {
				for _, picked := range []bool{false, true} {
					lines := strings.Split(ansi.Strip(m.renderCard(p, width, picked)), "\n")
					ends := func(line, with string) bool { return strings.HasSuffix(string([]rune(line)[:width-cardEdge]), with) }
					if !isOpen {
						if !ends(lines[0], "  closed") {
							t.Fatalf("in %d columns, the line of %s is %q", width, p.Name, lines[0])
						}
						continue
					}
					at, word, all := 1, badge.mark+" "+badge.word+after, badge.mark+" "+badge.word+after
					if s.cleared {
						all = clearedNote + "  " + word
					}
					if len(all) > width-2*cardEdge { // the state never goes
						word = badge.mark + " " + badge.word
					}
					if width-2*cardEdge-rowGap-len(all) < 12 {
						at = 1 + slices.IndexFunc(lines[1:], func(l string) bool { return strings.Contains(l, badge.mark+" ") })
						if at < 2 || strings.Contains(lines[at], "long") {
							t.Fatalf("in %d columns, %s has no line for its state:\n%s", width, p.Name[:5], strings.Join(lines, "\n"))
						}
					}
					if again := strings.Count(strings.Join(lines, ""), badge.mark+" "+badge.word); again != 1 {
						t.Fatalf("in %d columns, %s has its state %d times", width, p.Name[:5], again)
					}
					if !ends(lines[at], " "+word) {
						t.Fatalf("in %d columns, line %d of %s is %q, want %q at its end", width, at, p.Name[:5], lines[at], word)
					}
				}
			}
		}
	}
}

// The text of a card starts and ends two columns from its edges, whatever it is, and a long one
// uses every column between. A line of the list does the same.
func TestTextKeepsOffTheEdges(t *testing.T) {
	m, _ := everyState(t)
	m.background = color.Black
	long := strings.Repeat("abcdefghi", 30)
	for i := range m.all {
		m.all[i].Name += " " + long
		for id, s := range m.sessions {
			s.message, s.did.Text, s.did.Dir = long, long, "/code/"+strings.Repeat("shed", 20)
			m.sessions[id] = s
		}
	}
	for _, p := range m.all {
		_, isOpen := m.session(p)
		for width := 16; width <= 60; width++ {
			full := false
			for _, picked := range []bool{false, true} {
				cells := screenCells(m.renderCard(p, width, picked))
				if isOpen {
					cells = cells[1 : len(cells)-1]
				}
				for y, line := range cells {
					edges := []cell{line[1], line[width-2]}
					if !isOpen {
						edges = append(edges, line[0], line[width-1])
					}
					if len(line) != width || slices.ContainsFunc(edges, func(c cell) bool { return c.text != " " || c.ground != cells[0][2].ground }) {
						t.Fatalf("%s in %d columns, selected %v: line %d has the edges %+v", p.Name[:5], width, picked, y, edges)
					}
					full = full || line[width-3].text != " "
				}
			}
			if !full {
				t.Errorf("%s in %d columns: no line is full", p.Name[:5], width)
			}
		}
	}
}

// Unsorted is the first column without a card too, and the keys that select pass it by. A key moves a
// card there and back.
func TestAnEmptyUnsortedIsAColumn(t *testing.T) {
	m, root := newBoard(t, map[string]string{"P-001 a": "backlog", "P-002 b": "backlog", "P-003 c": "active"}, Options{})
	heads := func(m model) string { return strings.Split(ansi.Strip(m.render()), "\n")[m.headerHeight()] }
	m = pick(t, m, "a")
	for _, width := range []int{60, 80, 100, 130, 200} {
		m = update(m, tea.WindowSizeMsg{Width: width, Height: 30})
		if at := heads(m); !strings.HasPrefix(at, "  UNSORTED 0     BACKLOG 2 ") || m.column != backlog {
			t.Errorf("%d columns: column %d is selected under %q", width, m.column, at)
		}
		if left := press(m, leftKey); left.column != backlog || left.selected() == nil {
			t.Errorf("%d columns: %s goes to column %d", width, leftKey, left.column)
		}
	}
	m = press(update(m, tea.WindowSizeMsg{Width: 130, Height: 30}), moveLeftKey)
	if p, err := project.Load(filepath.Join(root, "P-001 a")); err != nil || p.Status != "" || !strings.HasPrefix(heads(m), "  UNSORTED 1 ") || m.column != unsorted || m.selected().Name != "P-001 a" {
		t.Fatalf("after %s: status %q, %v, column %d:\n%s", moveLeftKey, p.Status, err, m.column, ansi.Strip(m.render()))
	}
	m = press(m, moveRightKey)
	if p, err := project.Load(filepath.Join(root, "P-001 a")); err != nil || p.Status != project.Backlog || !strings.HasPrefix(heads(m), "  UNSORTED 0 ") || m.selected().Name != "P-001 a" {
		t.Errorf("after %s: status %q, %v:\n%s", moveRightKey, p.Status, err, ansi.Strip(m.render()))
	}

	empty, _ := newBoard(t, nil, Options{})
	for _, key := range []string{"", leftKey, rightKey, downKey, moveLeftKey, moveRightKey, stateKey, openKey} {
		if key != "" {
			empty = press(empty, key)
		}
		if screen := ansi.Strip(empty.render()); !strings.Contains(screen, "UNSORTED 0") || !strings.Contains(screen, "BACKLOG 0") || !strings.Contains(screen, "DONE 0") {
			t.Fatalf("after %q on a board without cards:\n%s", key, screen)
		}
	}
	for x := range empty.width {
		at := tea.MouseClickMsg{X: x, Y: empty.headerHeight() + 3, Button: tea.MouseLeft}
		empty = update(update(update(empty, at), tea.MouseMotionMsg{X: x, Y: at.Y + 1, Button: tea.MouseLeft}), tea.MouseReleaseMsg(at))
	}
	// The first project of such a board is selected, wherever it goes.
	first := project.Project{Name: "P-001 a", Dir: filepath.Join(root, "P-001 a"), Status: project.Backlog}
	if empty.place([]project.Project{first}); empty.selected() == nil {
		t.Error("the first card of an empty board is not selected")
	}
}

// What is lit in the header has round ends on a board that is Rounded, and square ones on
// another. Nothing else differs between the two: not a width, and not where a click goes.
func TestRoundEndsTakeThePlaceOfTheSpaces(t *testing.T) {
	t.Parallel()
	const left, right = "\ue0b6", "\ue0b4"
	m, _ := filedBoard(t, openIn("a", "b"), "career/P-001 a", "work/P-001 b", "work/P-002 c")
	m = onProjects(update(m, m.loadSessions()()))
	round := m
	round.opts.Rounded = true
	for _, background := range []color.Color{nil, color.Black, color.White} {
		for _, size := range [][2]int{{160, 40}, {100, 30}, {80, 24}, {60, 12}} {
			t.Run(fmt.Sprintf("%v on %v", size, background), func(t *testing.T) {
				t.Parallel()
				m, round := onItsOwn(m), onItsOwn(round)
				m.background, round.background = background, background
				for on := range filters {
					m, round := update(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]}), update(round, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
					m.filter, round.filter = on, on
					squares, rounds := screenCells(m.header()), screenCells(round.header())
					ends := 0
					for y, line := range squares {
						for x, was := range line {
							now := rounds[y][x]
							if now == was {
								continue
							}
							ends++
							if side := map[bool]string{true: left, false: right}[ends%2 == 1]; was.text != " " || now.text != side || now.ground != "" || strings.TrimPrefix(now.ink, "3") != strings.TrimPrefix(was.ground, "4") {
								t.Fatalf("%v, filter %d: at %d,%d is %+v, and %+v without round ends", size, on, x, y, now, was)
							}
						}
					}
					want := 0 // the pills of three lines have corners of their own
					if m.short() {
						want = 4 + 2*min(1, int(on)) // of the view and the category, and of the filter
					}
					if ends != want {
						t.Errorf("%v, filter %d: %d ends are round, want %d", size, on, ends, want)
					}
					for y := range squares {
						for x := range size[0] {
							a, _ := m.click(x, y)
							if b, _ := round.click(x, y); a.view != b.view || a.filter != b.filter || a.category != b.category {
								t.Fatalf("%v: a click at %d,%d does not do the same with round ends", size, x, y)
							}
						}
					}
				}
			})
		}
	}
	round.background = color.White
	if body := strings.Join(strings.Split(round.render(), "\n")[round.headerHeight():], "\n"); strings.Contains(body, left) || strings.Contains(body, right) {
		t.Error("there are round ends under the header")
	}
}

// contrast is how much two colors differ in brightness, from 1 to 21, as WCAG 2 has it.
func contrast(a, b color.Color) float64 {
	bright := func(c color.Color) float64 {
		sum := 0.0
		r, g, b, _ := c.RGBA()
		for i, part := range []uint32{r, g, b} {
			x := float64(part) / 0xffff
			if x <= 0.03928 {
				x /= 12.92
			} else {
				x = math.Pow((x+0.055)/1.055, 2.4)
			}
			sum += x * []float64{0.2126, 0.7152, 0.0722}[i]
		}
		return sum
	}
	return (max(bright(a), bright(b)) + 0.05) / (min(bright(a), bright(b)) + 0.05)
}

// Every text of a card and of the header reads on each ground that it can be on, dark or light.
func TestTheColorsReadOnTheirGrounds(t *testing.T) {
	for _, tt := range []struct {
		look       string
		background color.RGBA
	}{{"dark", rgb(0x1a1a1d)}, {"navy", rgb(0x12161f)}, {"light", rgb(0xffffff)}, {"cream", rgb(0xfbf7ee)}} {
		m := model{background: tt.background}
		grounds := map[string]color.RGBA{"the background": tt.background, "the selected card": m.ink(deep)}
		inks := map[string]color.Color{
			"needs you": m.strong(yellow), "unread": m.strong(green), "working": m.strong(cyan), "failed": m.strong(stateFailed.wordHue()),
			"idle, and what is muted": m.strong(slate), "lit": m.ink(paper), "a model": m.ink(pink), "a tight limit": m.strong(straw),
			"a title, in the ink of a usual terminal": m.ink(hue{rgb(0xe4e4e7), rgb(0x1c1c20)}),
		}
		for on, ground := range grounds {
			for name, ink := range inks {
				const least = 4.5
				if name == "lit" && on != "the selected card" || (name == "a model" || name == "a tight limit") && on == "the selected card" {
					continue
				}
				got := contrast(ink, ground)
				t.Logf("%s: %s on %s: %.1f", tt.look, name, on, got)
				if got < least {
					t.Errorf("%s: %s on %s has a contrast of %.2f, want %.1f", tt.look, name, on, got, least)
				}
			}
		}
	}
}

// On the board one card alone has the heavy stripe: the selected one, from its top to its bottom, in
// the color of its state, also in a narrow column and at either end of one that scrolls. A project
// without an open session has none.
func TestTheHeavyStripeIsOfTheSelectedCard(t *testing.T) {
	cards, _ := everyState(t)
	for i := range cards.all {
		cards.all[i].Status = project.Active
	}
	cards.place(cards.all)
	for _, size := range [][2]int{{222, 60}, {122, 26}, {62, 20}, {24, 26}} {
		m := update(onItsOwn(cards), tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m.background = color.Black
		folds := map[string]bool{}
		for _, name := range []string{"ask", "commit", "fail", "sign", "read", "work", "rest", "mute", "shut"} {
			m = pick(t, m, name)
			s, isOpen := m.session(*m.selected())
			lines, x, rows := screenCells(m.render()), -1, 0
			plain := unbarred(ansi.Strip(m.render()))
			folds["above"], folds["below"] = folds["above"] || strings.Contains(plain, " above"), folds["below"] || strings.Contains(plain, " below")
			for y, line := range strings.Split(plain, "\n") {
				for at, r := range []rune(line) {
					if !strings.ContainsRune("\u250e\u2503\u2516", r) {
						continue
					}
					if x < 0 && r == '\u250e' {
						x = at
					}
					if at != x || lines[y][at].ink != inkOf(m.strong(s.state.traits().hue)) || (r == '\u2503') == (lines[y][at+1].text == "\u2500") {
						t.Errorf("%v, %s: %q at %d,%d is %+v beside %+v, want it in column %d", size, name, r, at, y, lines[y][at], lines[y][at+1], x)
					}
					rows++
				}
			}
			want := 0
			if isOpen {
				want = strings.Count(m.renderCard(*m.selected(), m.lanes()[slices.IndexFunc(m.lanes(), func(l lane) bool { return l.column == m.column })].width-columnGap, true), "\n") + 1
			}
			if rows != want {
				t.Errorf("%v, %s: %d rows have the heavy stripe, want %d:\n%s", size, name, rows, want, plain)
			}
		}
		if size[1] < 60 && (!folds["above"] || !folds["below"]) {
			t.Errorf("%v: the column does not scroll: %v", size, folds)
		}
	}
}
