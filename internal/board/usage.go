package board

import (
	"slices"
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
	// board does not show its error: Read tells why there are none.
	Refresh func() error
}

// provider is one of Options.Providers, with what the board knows of it.
type provider struct {
	Provider
	limits usage.Limits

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
		m.providers[i].limits = l
	}
}

// provider returns the one whose limits the header shows. It is the zero one when there is none.
func (m model) provider() provider {
	if len(m.providers) == 0 {
		return provider{}
	}
	return m.providers[0]
}

// refreshLimits looks for new limits of each provider whose last look at all of them is too
// old. One that fails says nothing: old limits show their age, and the next try is
// refreshAfter later.
func (m *model) refreshLimits() tea.Cmd {
	m.providers = slices.Clone(m.providers)
	var cmds []tea.Cmd
	for i := range m.providers {
		p := &m.providers[i]
		if p.Refresh == nil || p.refreshing || time.Since(p.limits.Looked) < refreshAfter || time.Since(p.asked) < refreshAfter {
			continue
		}
		p.refreshing, p.asked = true, time.Now()
		refresh := p.Refresh
		cmds = append(cmds, func() tea.Msg {
			_ = refresh()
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
