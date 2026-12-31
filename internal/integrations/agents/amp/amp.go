// Package amp reads what is left of the user's credit with Amp.
package amp

import (
	"errors"
	"regexp"

	"github.com/carlisia/rex-proj/internal/usage"
)

// ReadLimits and RefreshLimits are those of a usage.Command. Amp reports a balance, and no limit
// and no reset. To ask for it starts no thread, so it uses none of it.
var ReadLimits, RefreshLimits = command.Read, command.Refresh

var command = usage.Command{
	Name: "Amp",
	Args: []string{"usage"},
	Refusals: []usage.Refusal{
		{Says: "Invalid or missing API key", Means: "signed out"},
		{Says: "amp login", Means: "signed out"}, // the advice in its other texts about the sign-in
		{Says: "Cannot reach Amp servers", Means: "Amp cannot be reached"},
	},
	Parse: parse,
}

// credits is the line of the balance. Amp has no other form of it than this text, made for a
// person, so a line of another form counts as not understood and not as a balance.
var credits = regexp.MustCompile(`(?m)^Individual credits: (-?\$[0-9][0-9,]*(?:\.[0-9]+)?) remaining\b`)

// color is what Amp writes round its words when FORCE_COLOR is set, also where no terminal reads them.
var color = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func parse(text []byte) (usage.Limits, error) {
	found := credits.FindSubmatch(color.ReplaceAll(text, nil))
	if found == nil {
		return usage.Limits{}, errors.New("no line of the individual credits")
	}
	return usage.Limits{Balance: string(found[1]) + " of credit left"}, nil
}
