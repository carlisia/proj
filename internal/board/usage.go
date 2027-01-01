package board

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/carlisia/rex-proj/internal/usage"
)

// Provider is whose limits the header can show. Both functions run in the background, and one
// can be called while the other runs, but neither while it runs itself.
type Provider struct {
	// Name is what the board calls the provider, such as "Claude". Each has another.
	Name string

	// Read returns what is known of the limits. It is called at every look, so it starts no
	// process and waits for nothing. It gets the age from which limits count as old.
	Read func(old time.Duration) usage.Limits

	// Refresh makes Read return new ones. It can be nil. It is called when they are old. The
	// board does not show its error: Read gives the reason. Its context ends with the
	// board. It then ends what it started and returns, and leaves what Read returns as it was.
	Refresh func(context.Context) error
}

// refreshes are the calls of Refresh that a board has under way.
type refreshes struct {
	ctx     context.Context
	running sync.RWMutex // held for reading by each of them
}

// refreshesEnd is how long a board that ends waits for its refreshes to end what they started.
const refreshesEnd = time.Second

// wait returns once none is under way, or after refreshesEnd.
func (r *refreshes) wait() {
	none := make(chan struct{})
	go func() {
		r.running.Lock()
		defer r.running.Unlock()
		close(none)
	}()
	select {
	case <-none:
	case <-time.After(refreshesEnd):
	}
}

// provider is one of Options.Providers, with what the board knows of it.
type provider struct {
	Provider
	limits usage.Limits

	// given means that it has given its limits since the board came up. One that has not is
	// left out of the cycle, and one that has stays in it when it stops.
	given bool

	asked      time.Time // when the limits were last refreshed
	refreshing bool      // whether they are being refreshed
}

func providersOf(all []Provider) []provider {
	providers := make([]provider, len(all))
	for i, p := range all {
		providers[i].Provider = p
	}
	return providers
}

// learn takes in what a look read of each provider, in the order of Options.Providers.
func (m *model) learn(limits []usage.Limits) {
	m.providers = slices.Clone(m.providers)
	for i, l := range limits {
		// Limits that are not known any more, as after a change of accounts, are asked for at once.
		if m.providers[i].limits.Known() && !l.Known() {
			m.providers[i].asked = time.Time{}
		}
		m.providers[i].limits = l
		m.providers[i].given = m.providers[i].given || l.Known()
	}
}

// cycle returns the providers that usageKey goes through, by name, and the place among them
// of the one whose limits the header shows: the one that the user went to last, or else the
// first of Options.Providers. It returns none while no provider has given its limits.
func (m model) cycle() (providers []provider, at int) {
	for _, p := range m.providers {
		if p.given {
			providers = append(providers, p)
		}
	}
	if len(providers) == 0 {
		return nil, 0
	}
	up := providers[max(0, slices.IndexFunc(providers, func(p provider) bool { return p.Name == m.shown }))].Name
	slices.SortFunc(providers, func(a, b provider) int { return cmp.Compare(a.Name, b.Name) })
	return providers, slices.IndexFunc(providers, func(p provider) bool { return p.Name == up })
}

// provider returns the one whose limits the header shows. It is the zero one when there is none.
func (m model) provider() provider {
	providers, at := m.cycle()
	if len(providers) == 0 {
		return provider{}
	}
	return providers[at]
}

// cycles tells whether usageKey does anything: there is another provider to go to, and the
// terminal has room for the limits.
func (m model) cycles() bool {
	providers, _ := m.cycle()
	return len(providers) > 1 && m.width >= minMetersWidth && m.height >= minHeight
}

// nextProvider shows the limits of the provider after the one that is up, and round the end,
// and notes it for the next board.
func (m *model) nextProvider() {
	if !m.cycles() {
		return
	}
	providers, at := m.cycle()
	m.showProvider(providers[(at+1)%len(providers)].Name)
}

// showProvider shows the limits of a provider, and notes it for the next board.
func (m *model) showProvider(name string) {
	m.shown = name
	keepChoice(m.opts.ProviderFile, m.shown)
}

// keepChoice writes what the user chose to a file, for the next board to come up on. Without a file
// it does nothing.
func keepChoice(file, choice string) {
	if file == "" {
		return
	}
	// One that cannot be written costs the next board its start, which is not worth an error.
	if os.MkdirAll(filepath.Dir(file), 0o755) != nil {
		return
	}
	// Each board writes a file of its own first, since two that share one mix their names.
	tmp, err := os.CreateTemp(filepath.Dir(file), "."+filepath.Base(file)+"-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(choice)
	if errors.Join(err, tmp.Close()) == nil {
		_ = os.Rename(tmp.Name(), file)
	}
}

// lastProvider returns the name of the provider that a board showed last, or "" when no board
// has noted one.
func lastProvider(file string) string {
	if file == "" {
		return ""
	}
	name, _ := os.ReadFile(file)
	return string(name)
}

// isDue reports whether refreshAfter has passed since a time. It goes by the clock on the wall, since
// the other one that Go has stands still while a Mac sleeps. A time to come is from before the clock
// was set back, and keeps nothing waiting.
func isDue(since time.Time) bool {
	ago := time.Since(since.Round(0))
	return ago < 0 || ago >= refreshAfter
}

// refreshLimits looks for new limits of each provider whose last look at all of them is too
// old. One that fails says nothing here: old limits show their age, with the reason that Read
// gives, and the next try is refreshAfter later.
func (m *model) refreshLimits() tea.Cmd {
	m.providers = slices.Clone(m.providers)
	var cmds []tea.Cmd
	for i := range m.providers {
		p := &m.providers[i]
		if p.Refresh == nil || p.refreshing || !isDue(p.limits.Looked) || !isDue(p.asked) {
			continue
		}
		p.refreshing, p.asked = true, time.Now()
		refresh, all := p.Refresh, m.refreshes
		cmds = append(cmds, func() tea.Msg {
			all.running.RLock()
			defer all.running.RUnlock()
			_ = refresh(all.ctx)
			return refreshedMsg{i}
		})
	}
	return tea.Batch(cmds...)
}

// refreshed notes that a provider's limits are not being refreshed any more.
func (m *model) refreshed(msg refreshedMsg) {
	m.providers = slices.Clone(m.providers)
	m.providers[msg.provider].refreshing = false
}
