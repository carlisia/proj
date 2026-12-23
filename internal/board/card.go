package board

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/proj/internal/project"
	"github.com/carlisia/proj/internal/rex"
)

const (
	answerButton = " Answer "
	cardEdge     = 1 // columns left of a card's text
)

var spinner = []string{"|", "/", "-", "\\"}

// span is a piece of text in one style.
type span struct {
	text  string
	style lipgloss.Style
}

func spanWidth(spans []span) int {
	width := 0
	for _, s := range spans {
		width += lipgloss.Width(s.text)
	}
	return width
}

// row lays out one line of a width: text on the left, cut off to leave room for the text on
// the right. The ground, when there is one, fills the whole line.
func row(width int, ground color.Color, left, right []span) string {
	on := func(s lipgloss.Style) lipgloss.Style {
		if _, none := s.GetBackground().(lipgloss.NoColor); none && ground != nil {
			return s.Background(ground)
		}
		return s
	}
	draw := func(spans []span) string {
		var b strings.Builder
		for _, s := range spans {
			b.WriteString(on(s.style).Render(s.text))
		}
		return b.String()
	}
	end := ansi.Truncate(draw(right), width, "")
	room := width - lipgloss.Width(end)
	start := ansi.Truncate(draw(left), room, "...")
	gap := on(normal).Render(strings.Repeat(" ", max(0, room-lipgloss.Width(start))))
	return start + gap + end
}

// mix puts a share of a color into the terminal's background. It is nil while that is
// unknown, which leaves a fill out.
func (m model) mix(with color.RGBA, share float64) color.Color {
	if m.background == nil {
		return nil
	}
	r, g, b, _ := m.background.RGBA()
	part := func(from uint32, to uint8) uint8 {
		return uint8(float64(from>>8)*(1-share) + float64(to)*share)
	}
	return color.RGBA{part(r, with.R), part(g, with.G), part(b, with.B), 0xff}
}

// renderCard draws a card, and an empty line below it.
func (m model) renderCard(p project.Project, width int, picked bool) string {
	ground := m.mix(gray.fill, 0.13)
	edge := span{" ", normal}
	if picked {
		ground = m.mix(cyan.fill, 0.22)
		edge = span{"\u258c", accent}
	}
	line := func(left ...span) string {
		return row(width, ground, append([]span{edge}, left...), nil)
	}

	number, title := "", p.Name
	pattern := namePattern
	if isLoose(p) {
		pattern = labelPattern
	}
	if parts := pattern.FindStringSubmatch(p.Name); parts != nil {
		number, title = parts[1], parts[2]
	}
	inner := max(1, width-2*cardEdge)
	var lines []string
	pane, isOpen := m.pane(p)
	if isOpen {
		lines = append(lines, m.titleBar(p, pane, number, width, edge))
	} else {
		title = strings.TrimSpace(number + " " + title)
	}
	for _, text := range wrap(title, inner, maxTitleLines) {
		lines = append(lines, line(span{text, bold}))
	}
	if isOpen {
		for _, spans := range m.sessionLines(p, pane, inner) {
			lines = append(lines, line(spans...))
		}
	} else {
		note := noSession
		if p.Session != "" {
			note = "session saved"
		} else if p.Checkpoint != "" {
			note = "checkpoint only"
		}
		if p.Status != "" && columnOf(p.Status) == unsorted {
			note = p.Status + ", " + note
		}
		lines = append(lines, line(span{note, dim}))
	}
	return strings.Join(lines, "\n") + "\n"
}

// titleBar is the top line of a card whose session is open: what Claude Code is doing, the
// model, and for how long.
func (m model) titleBar(p project.Project, pane rex.Pane, number string, width int, edge span) string {
	badge, known := badges[pane.State]
	if !known {
		badge = badges[""]
	}
	left := []span{edge}
	if number != "" {
		left = append(left, span{number + "  ", bold})
	}
	left = append(left, span{badge.text, bold.Foreground(badge.hue.text)})
	var right []span
	if !pane.Since.IsZero() {
		right = []span{{" " + age(time.Since(pane.Since)) + " ", dim}}
	}
	if model := m.did[p.Session].Model; model != "" {
		with := append(slices.Clone(left), span{"  " + model, dim})
		if spanWidth(with)+spanWidth(right) <= width {
			left = with
		}
	}
	return row(width, m.mix(badge.hue.fill, 0.35), left, right)
}

// sessionLines is what a card tells about its open session: what Claude asks for, what it
// is doing, or what it said last.
func (m model) sessionLines(p project.Project, pane rex.Pane, width int) [][]span {
	did := m.did[p.Session]
	var lines [][]span
	switch {
	case pane.State == "blocked":
		for _, text := range wrap(cmp.Or(strings.TrimPrefix(pane.Message, "answer: "), did.Text), width, maxAskLines) {
			lines = append(lines, []span{{text, bold.Foreground(yellow.text)}})
		}
		button := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Black).Background(lipgloss.Yellow)
		lines = append(lines, nil, []span{{answerButton, button}, {"  enter", dim}})
	case pane.State == "working":
		for i := len(did.Steps) - 1; i >= 0; i-- {
			step := did.Steps[i]
			var more [][]span
			if step.Command {
				text := ansi.Truncate(step.Text, max(1, width-2), "...")
				more = [][]span{{{"$ ", normal.Foreground(cyan.text)}, {text, dim}}}
			} else {
				for _, text := range wrap(step.Text, width, 2) {
					more = append(more, []span{{text, normal}})
				}
			}
			if len(more)+len(lines) > maxStepLines {
				break
			}
			lines = append(more, lines...)
		}
		frame := spinner[m.frame%len(spinner)]
		lines = append(lines, []span{{frame + " ", accent}, {"at work", dim}})
	case did.Text != "":
		for _, text := range wrap(did.Text, width, maxSaidLines) {
			lines = append(lines, []span{{text, dim}})
		}
	}
	return lines
}

// age is a duration in its largest unit.
func age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", max(0, int(d.Seconds())))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}
