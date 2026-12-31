// Package grok reads how much is used of what Grok lets the user use.
package grok

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/carlisia/rex-proj/internal/usage"
)

// ReadLimits and RefreshLimits are those of a usage.Command. To ask Grok for the limit starts no
// conversation, so it uses none of it.
var ReadLimits, RefreshLimits = command.Read, command.Refresh

var command = usage.Command{
	Name:     "Grok",
	Args:     []string{"usage", "--json"},
	Refusals: []usage.Refusal{{Says: "Not signed in", Means: "signed out"}},
	Parse:    parse,
}

// parse reads the one limit that Grok reports. The length of its window is not known: the field for
// it, period, is null in the answers that this was made from.
func parse(text []byte) (usage.Limits, error) {
	var answer struct {
		Status string   `json:"status"`
		Used   *float64 `json:"usedPercent"`
		Resets string   `json:"resetsAt"` // empty when it is not given
	}
	if err := json.Unmarshal(text, &answer); err != nil {
		return usage.Limits{}, err
	}
	switch {
	case answer.Status == "": // as from another program of this name
		return usage.Limits{}, errors.New("no status")
	case answer.Status != "ok":
		return usage.Limits{}, usage.Refused(answer.Status)
	case answer.Used == nil:
		return usage.Limits{}, nil
	}
	resets, _ := time.Parse(time.RFC3339, answer.Resets)
	return usage.Limits{Each: []usage.Limit{{Name: usage.AllModels, Used: usage.Percent(*answer.Used), Resets: resets}}}, nil
}
