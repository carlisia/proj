package board

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// callsEnd is how long a board that ends waits for what it is still opening or making.
var callsEnd = 30 * time.Second

// callsSlow is how long it waits before it says so.
var callsSlow = 200 * time.Millisecond

// call is one of Options.Open, Options.Create or Options.CloseTab. Its outcome is there once over is closed.
type call struct {
	text string
	err  error
	over chan struct{}
}

// calls are those that a board has begun and whose outcome it has not shown. Bubble Tea waits for
// none of them when the board quits, and the end of the process would cut them off halfway: a
// session on record without its tab, or a project without its session.
type calls struct {
	mu    sync.Mutex
	ended bool // the board is over, and nothing more begins
	all   []*call
}

// do makes a call and returns it with its outcome, or nil when the board is over.
func (c *calls) do(run func() (string, error)) *call {
	c.mu.Lock()
	if c.ended {
		c.mu.Unlock()
		return nil
	}
	one := &call{over: make(chan struct{})}
	c.all = append(c.all, one)
	c.mu.Unlock()
	defer close(one.over)
	one.text, one.err = run()
	return one
}

// shown notes that the user has the outcome of a call on the board.
func (c *calls) shown(one *call) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.all = slices.DeleteFunc(c.all, func(o *call) bool { return o == one })
}

// wait lets nothing more begin, waits for each call that is left, and gives late its outcome. A wait
// that lasts for callsSlow gives late a line that says so first.
func (c *calls) wait(late func(text string, err error)) {
	c.mu.Lock()
	c.ended = true
	left := slices.Clone(c.all)
	c.mu.Unlock()
	limit, stop := context.WithTimeout(context.Background(), callsEnd)
	defer stop()
	slow := time.After(callsSlow)
	for _, one := range left {
		for waits := true; waits; {
			select {
			case <-one.over:
				waits = false
			case <-limit.Done():
				waits = false
			case <-slow:
				late("finishing what was opened, made or closed; Ctrl-C stops that", nil)
			}
		}
		select {
		case <-one.over:
			late(one.text, one.err)
		default:
			late("", errors.New("the board closed before it had an answer; look whether what you opened, made or closed is as you want it"))
		}
	}
}
