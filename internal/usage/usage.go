// Package usage has what the reader of every provider returns: how much is used of what the
// provider lets the user use.
package usage

import "time"

// Limits is what is known of a provider. The zero value of a field means "not known".
type Limits struct {
	// Each has the limits, in the order in which they are shown.
	Each []Limit

	// Balance is what is left to use in words, such as "$17.46 of credit left", for a provider
	// that tells of an amount and not of a share.
	Balance string

	// Unknown is why there is neither a limit nor a balance, in a few words for the user, such
	// as "signed out". It is empty when there is one of them, or when the reason is not known.
	Unknown string

	At time.Time // about when the provider told of them

	// Looked is when the provider was last asked for all that it tells. It is before At when
	// what is here came another way, which leaves something out.
	Looked time.Time
}

// Known reports whether there is anything to show but a reason.
func (l Limits) Known() bool { return len(l.Each) > 0 || l.Balance != "" }

// Limit is what is used of a provider's allowance for one window of time.
type Limit struct {
	Name string // what counts toward it, such as "All models"
	Used int    // percent, from 0 to 100

	// Resets is when the window ends and the next one begins. It is the zero time when the
	// provider does not tell.
	Resets time.Time

	// Window is how long the window is, up to Resets. The title that a limit is shown under
	// comes from it: a week is one length among others.
	Window time.Duration
}
