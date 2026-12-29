package board

import (
	"context"
	"io"
	"os"
	"reflect"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// resizedAtStart is a model whose terminal gets another size while it starts, when Bubble Tea has
// read the size and does not listen for changes yet. It quits once the size is read again.
type resizedAtStart struct{ asked bool }

func (m resizedAtStart) Init() tea.Cmd {
	_ = syscall.Kill(os.Getpid(), syscall.SIGWINCH)
	time.Sleep(50 * time.Millisecond) // the signal has come by then
	return nil
}

func (m resizedAtStart) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if reflect.TypeOf(msg) == reflect.TypeOf(tea.RequestWindowSize()) {
		m.asked = true
		return m, tea.Quit
	}
	return m, nil
}

func (m resizedAtStart) View() tea.View { return tea.NewView("") }

// A new pane of Rex can get its size at any moment while the board starts in it.
func TestASizeThatComesAtTheStartIsRead(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	final, err := run(ctx, resizedAtStart{}, tea.WithInput(nil), tea.WithOutput(io.Discard))
	if m, ok := final.(resizedAtStart); err != nil || !ok || !m.asked {
		t.Errorf("the size was not read again: %v", err)
	}
}
