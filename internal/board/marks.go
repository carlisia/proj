package board

import (
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// marks are those that Rex has yet to get, see Options.Mark. Only the last one of a pane counts,
// and one call goes on at a time, so that Rex is left with the last one also when a call is slow.
type marks struct {
	calling sync.Mutex // held while the marks go to Rex
	failed  string     // the error of the last call, or "" when that went well

	mu   sync.Mutex // held while what is under it is read or written
	mark func(pane string, unread bool) error
	owed map[string]bool // whether as unread, by the pane
}

// marksEnd is how long a board that ends waits for Rex to get the last marks.
const marksEnd = time.Second

// owe notes that Rex is to mark the panes of sessions, and returns the command that has it do so.
// It is nil when there is nothing to do.
func (k *marks) owe(mark func(pane string, unread bool) error, tabs []session, unread bool) tea.Cmd {
	if mark == nil {
		return nil
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.mark = mark
	if k.owed == nil {
		k.owed = map[string]bool{}
	}
	found := false
	for _, tab := range tabs {
		if tab.pane != "" {
			k.owed[tab.pane], found = unread, true
		}
	}
	if !found {
		return nil
	}
	return func() tea.Msg {
		if err := k.give(); err != nil {
			return unmarkedMsg{err}
		}
		return nil
	}
}

// give has Rex make every mark that is owed. It returns the error of a call unless the call before
// failed in the same way, so that a Rex that cannot do it does not say so at each key.
func (k *marks) give() (failed error) {
	k.calling.Lock()
	defer k.calling.Unlock()
	for {
		mark, pane, unread := k.next()
		if mark == nil {
			return failed
		}
		err := mark(pane, unread)
		said := ""
		if err != nil {
			said = err.Error()
		}
		if said != "" && said != k.failed {
			failed = err
		}
		k.failed = said
	}
}

// next takes one of the marks that are owed, with what makes it, which is nil when there is none.
func (k *marks) next() (mark func(string, bool) error, pane string, unread bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for pane, unread := range k.owed {
		delete(k.owed, pane)
		return k.mark, pane, unread
	}
	return nil, "", false
}

// wait returns once Rex has every mark that is owed, or after marksEnd.
func (k *marks) wait() {
	all := make(chan struct{})
	go func() {
		_ = k.give() // the footer is gone, and the board has the mark
		close(all)
	}()
	select {
	case <-all:
	case <-time.After(marksEnd):
	}
}
