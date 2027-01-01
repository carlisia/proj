package board

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/carlisia/rex-proj/internal/integrations/agents/claude"
	"github.com/carlisia/rex-proj/internal/sessions"
)

// A session shows the model that Claude Code saved under any other name, and a name longer than
// maxModel columns is cut to the room that the line has for it, so that the state and the start
// stay in view.
func TestASavedModelNameIsCutToFit(t *testing.T) {
	now := time.Now()
	const state = "* working  for 14 minutes"
	of := func(name string) model {
		look := detailLook()
		look.sessions["s2"] = sessions.OpenSession{State: "working", Label: "A2 - P-002 Bread", Since: now.Add(-14 * time.Minute)}
		look.did["s2"] = claude.Activity{Dir: "/code/bread", Branch: "main", Model: name, Started: now.Add(-3 * 24 * time.Hour)}
		return detailOn(t, update(detailBoard(t), look), "A2")
	}
	// The state and the start stay, and the name has the room that is left.
	lines := detailLines(of("gateway/example-large-2"), detailWide, detailHigh)
	if got, want := strings.TrimPrefix(lines[1], strings.Repeat(" ", detailEdge)), state+"   started 3d ago  gateway/exam..."; got != want {
		t.Errorf("in %d columns of text the line of the state is %q, want %q", detailRoom(detailWide), got, want)
	}
	// On the narrowest board with a detail the state keeps its room, and the name is cut beside it.
	text := detailRoom(minDetailWidth - ruleWidth)
	lines = detailLines(of("gateway/example-large-2"), detailEdge+text, detailHigh)
	if got := strings.TrimPrefix(lines[1], strings.Repeat(" ", detailEdge)); got != state+"  gateway/example-l..." || ansi.StringWidth(got) > text {
		t.Errorf("in %d columns of text the line of the state is %q", text, got)
	}
}
