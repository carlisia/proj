package board

import (
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The rows of the list name the model of each session in a column of its own, before the
// folder and branch, and in an ink that only the model has. A row gives way by itself: its
// name first, then its folder and branch, then its model, and its time stays. The column of
// the folders is as wide as leaves the fewest names cut and folders left out.
func TestListHasAColumnOfModels(t *testing.T) {
	m, _ := listBoard(t)
	look := listLook()
	models := map[string]string{"P-001 Garden shed": "fable 5.2", "P-002 Bread": "opus 5.6", "tax forms": "sonnet 5.6", "seed list": "haiku 5.5"}
	for session, model := range map[string]string{"s1": "Fable 5.2", "s2": "Opus 5.6", "s5": "Sonnet 5.6", "s6": "Haiku 5.5"} {
		did := look.did[session]
		if did.Model = model; session == "s5" {
			did.Dir, did.Branch = "/home/taxes", "returns-of-2026"
		}
		look.did[session] = did
	}
	since := time.Now().Add(-5 * time.Minute)
	for session, open := range look.sessions {
		open.Since = since
		look.sessions[session] = open
	}
	m = update(update(m, look), tea.WindowSizeMsg{Width: 169, Height: 46})
	if m.listWidth() != 87 || m.detailWidth() != 82 {
		t.Fatalf("of 169 columns the list has %d and the detail %d, want 87 and 82", m.listWidth(), m.detailWidth())
	}
	listInk := dim.Foreground(m.ink(brick))
	// The rows as they are drawn, without the detail beside them.
	var raw []string
	for _, line := range strings.Split(m.render(), "\n")[m.headerHeight():] {
		raw = append(raw, ansi.Truncate(line, m.listWidth(), ""))
	}
	column := -1
	for _, name := range []string{"P-001 Garden shed", "P-002 Bread", "tax forms", "seed list", "P-004 Kiln", "fence quote", "old notes"} {
		at := slices.IndexFunc(raw, func(line string) bool { return strings.Contains(ansi.Strip(line), " "+name) })
		if at < 0 {
			t.Fatalf("no row of %s", name)
		}
		line := raw[at]
		text := ansi.Strip(line)
		if column < 0 {
			column = ansi.StringWidth(text[:strings.Index(text, models[name])])
		}
		// A session whose model is not known leaves the column empty.
		cell := ansi.Cut(text, column, column+len("sonnet 5.6"))
		if want := models[name]; strings.TrimRight(cell, " ") != want {
			t.Errorf("the row of %s has %q in the column of the models, want %q:\n%s", name, cell, want, text)
			continue
		}
		if !strings.HasSuffix(text, "   5m ") {
			t.Errorf("the row of %s does not end with its time: %q", name, text)
		}
		if models[name] == "" {
			continue
		}
		// The selected row is on a band, which is under the ink.
		if inked := listInk.Render(models[name]); name != "P-001 Garden shed" && (inked == models[name] || !strings.Contains(line, inked)) {
			t.Errorf("the model of %s is not in its ink:\n%q", name, line)
		}
	}
	// The folders and branches end at one column, before the times.
	for name, chip := range map[string]string{"tax forms": "sonnet 5.6   taxes/ @ returns-of-2026    5m ", "seed list": "haiku 5.5               seeds/ @ main    5m "} {
		at := slices.IndexFunc(raw, func(line string) bool { return strings.Contains(ansi.Strip(line), " "+name) })
		if text := ansi.Strip(raw[at]); !strings.HasSuffix(text, chip) {
			t.Errorf("the row of %s does not end with %q:\n%s", name, chip, text)
		}
	}

	// A row has 8 columns before its name and 6 for its time. A model takes 12 with what sets
	// it apart, the folder of the seed list 17, that of the tax forms 28, and the count beside
	// the seed list 14. From 77 columns every row has its place in both columns. Under that
	// the seed list has none beside the wider folder, and the tax forms none in a column as
	// wide as the other: each leaves one folder out, and the narrower leaves no model out of
	// line. Under 66 the seed list has room beside neither, and the tax forms beside theirs
	// down to 63.
	for width, chip := range map[int]int{120: 26, 77: 26, 76: 15, 66: 15, 65: 26, 63: 26, 62: 0, 20: 0} {
		got := m.widths(width)
		if want := (widths{tab: 3, model: 10, chip: chip, age: 2}); got != want {
			t.Errorf("in %d columns the list has the columns %+v, want %+v", width, got, want)
		}
		for _, p := range m.rows {
			line := m.rowLines(p, width, got, false)[0]
			if text := ansi.Strip(line); lipgloss.Width(line) != width || !strings.HasSuffix(text, "5m ") && width >= 30 {
				t.Errorf("in %d columns a row is %d wide: %q", width, lipgloss.Width(line), text)
			}
		}
	}
	rowOf := func(m model, width int, name string) string {
		t.Helper()
		for _, p := range m.rows {
			if line := ansi.Strip(m.rowLines(p, width, m.widths(width), false)[0]); strings.Contains(line, " "+name) {
				return line
			}
		}
		t.Fatalf("no row of %s in %d columns", name, width)
		return ""
	}
	// What a row has when it cannot have it all. In 65 columns the tax forms have both, and
	// the bread has its model in line beside the place of a folder. The garden shed would be
	// cut there, so its model is at its end, and so is that of the seed list, which has no
	// room for its folder. In fewer, a row that has no room for its model has none.
	for width, rows := range map[int][]string{
		65: {
			" o A1   tax forms    sonnet 5.6   taxes/ @ returns-of-2026    5m ",
			" " + spinner[0] + " A2   P-002 Bread  opus 5.6                                 5m ",
			" ! B1   P-001 Garden shed                        fable 5.2    5m ",
			" " + spinner[0] + " AA1  seed list                  " + workerMark + "2, 1 waits  haiku 5.5    5m ",
		},
		48: {
			" ! B1   P-001 Garden shed       fable 5.2    5m ",
			" " + spinner[0] + " AA1  seed list             " + workerMark + "2, 1 waits   5m ",
		},
		40: {
			" " + spinner[0] + " A2   P-002 Bread     opus 5.6     5m ",
			" ! B1   P-001 Garden shed            5m ",
		},
	} {
		for _, want := range rows {
			name := strings.TrimSpace(want[7:25])
			if got := rowOf(m, width, name[:9]); got != want {
				t.Errorf("in %d columns:\n%q\nwant:\n%q", width, got, want)
			}
		}
	}

	// The garden shed has a model and no folder. Beside a column of 26 for the folders its
	// name is whole from 71 columns, and its model is in line there. In 70 it is at its end.
	for width, want := range map[int]string{
		71: " ! B1   P-001 Garden shed  fable 5.2 " + strings.Repeat(" ", 28) + "   5m ",
		70: " ! B1   P-001 Garden shed" + strings.Repeat(" ", 27) + "  fable 5.2    5m ",
	} {
		for _, p := range m.rows {
			line := ansi.Strip(m.rowLines(p, width, widths{tab: 3, model: 10, chip: 26, age: 2}, false)[0])
			if strings.Contains(line, " B1 ") && line != want {
				t.Errorf("beside a column of 26, in %d columns:\n%q\nwant:\n%q", width, line, want)
			}
		}
	}

	// Three sessions get names of 40 columns, and a folder of 5 with its sides. In 94 columns
	// they are whole beside the widest folder and branch. In fewer, that column would cut the
	// three for the one row that has it, so it is as wide as the folder of the seed list, and
	// under 83 columns as wide as theirs: that leaves two folders out and cuts no name. Under
	// 73 every column cuts the three, and the one of the seed list leaves the fewest out.
	wide := func(name string) string { return (name + strings.Repeat(" more", 8))[:40] }
	for session, tab := range map[string]string{"s7": "C1", "s8": "D1", "s9": "E1"} {
		open := look.sessions[session]
		_, name, _ := strings.Cut(open.Label, " - ")
		open.Label = tab + " - " + wide(name)
		look.sessions[session] = open
		did := look.did[session]
		did.Dir = "/home/" + strings.ToLower(tab)
		look.did[session] = did
	}
	long := update(m, look)
	for width, want := range map[int]int{120: 26, 94: 26, 93: 15, 83: 15, 82: 5, 73: 5, 72: 15} {
		got := long.widths(width)
		if got.chip != want || got.model != 10 {
			t.Errorf("with three long names, in %d columns the list has the columns %+v, want the folders in %d", width, got, want)
		}
		cut := 0
		for _, p := range long.rows {
			if line := ansi.Strip(long.rowLines(p, width, got, false)[0]); strings.Contains(line, " more") && strings.Contains(line, "...") {
				cut++
			}
		}
		if whole := width >= 73; whole != (cut == 0) || !whole && cut != 3 {
			t.Errorf("with three long names, in %d columns %d names are cut", width, cut)
		}
	}

	// Of two widths that leave as much out, and as many models out of line, the list has
	// the wider. With a long name for the seed list too, in 100 columns the wider cuts that
	// name, and the narrower leaves the folder of the tax forms out.
	open := look.sessions["s6"]
	open.Label = "AA1 - " + wide("seed list")
	look.sessions["s6"] = open
	if got := update(long, look).widths(100); got.chip != 26 {
		t.Errorf("with a long name for the seed list, in 100 columns the list has the columns %+v, want the folders in 26", got)
	}

	// The detail names the model last on the line of where the session is, as its row does.
	detail := strings.Split(m.render(), "\n")[m.headerHeight()+1]
	_, detail, _ = strings.Cut(detail, rule)
	if text := strings.TrimSpace(ansi.Strip(detail)); text != "tab B1"+keyGap+"fable 5.2" || !strings.Contains(detail, listInk.Render("fable 5.2")) {
		t.Errorf("the line of where the session is reads %q, or its model is not in the ink of a row:\n%q", text, detail)
	}
	// A card has it the same. The picked card has its colors swapped, so its model is in the
	// red made for that ground, and the other has it in the ink of a row.
	cards := onProjects(m).render()
	swapped := bold.Background(m.onPicked(brick)).Reverse(true)
	if !strings.Contains(cards, swapped.Render("  fable 5.2")) || !strings.Contains(cards, listInk.Render("  opus 5.6")) {
		t.Errorf("the picked card lacks its model, or the other one lacks it in the ink of a row:\n%q", cards)
	}
	for view, drawn := range map[string]string{"the sessions": m.render(), "the projects": cards} {
		if text := ansi.Strip(drawn); strings.Contains(text, "Fable 5.2") || strings.Contains(text, "Opus 5.6") {
			t.Errorf("%s have a model with its capital:\n%s", view, text)
		}
	}
	// No state has that ink: a session that failed has another red, on a dark terminal and on
	// a light one.
	for _, ground := range []color.Color{nil, color.Black, color.White} {
		on := m
		if on.background = ground; on.ink(brick) == on.ink(red) {
			t.Errorf("on %v the model is in the red of a session that failed", ground)
		}
	}

	// The model reads smaller than the name of its session does: a terminal has one size of
	// text, so its name is in lower case wherever the board has it, and in less of its ink.
	// On a terminal that tells its background, that is the ink mixed into the background.
	for name, want := range map[string]string{"Fable 5.2": "fable 5.2", "Opus 5.6": "opus 5.6", "Sonnet 5.6": "sonnet 5.6", "": ""} {
		if got := modelText(name); got != want {
			t.Errorf("the board has %q as %q, want %q", name, got, want)
		}
	}
	for _, ground := range []color.Color{color.Black, color.White} {
		on := update(m, tea.BackgroundColorMsg{Color: ground})
		full := on.ink(brick)
		mixed, isRGBA := on.modelInk().GetForeground().(color.RGBA)
		if !isRGBA || mixed == full || on.modelInk().GetFaint() {
			t.Fatalf("on %v the model of a row is in %v, faint %v", ground, on.modelInk().GetForeground(), on.modelInk().GetFaint())
		}
		// It is between its ink and the ground, and nearer to the ink.
		edge, _, _, _ := ground.RGBA()
		if near, far := int(mixed.R)-int(full.R), int(mixed.R)-int(edge>>8); near == 0 || near*near >= far*far {
			t.Errorf("on %v the model of a row is in %v, between %v and the ground", ground, mixed, full)
		}
		// The selected row is on a band, so the detail is what has the model of the garden shed
		// in that ink alone.
		if drawn := on.render(); !strings.Contains(drawn, on.modelInk().Render("opus 5.6")) || !strings.Contains(drawn, on.modelInk().Render("fable 5.2")) {
			t.Errorf("on %v a row or the detail lacks its model in the mixed ink:\n%q", ground, drawn)
		}
	}
}
