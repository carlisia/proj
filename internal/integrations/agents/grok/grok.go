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

// parse reads the one limit that Grok reports.
func parse(text []byte) (usage.Limits, error) {
	var answer struct {
		Status string   `json:"status"`
		Used   *float64 `json:"usedPercent"`
		Resets string   `json:"resetsAt"` // empty when it is not given
		Failed any      `json:"partialFailure"`
		Period any      `json:"period"` // null when Grok does not know it
	}
	if err := json.Unmarshal(text, &answer); err != nil {
		return usage.Limits{}, err
	}
	switch answer.Status {
	case "ok":
	case "": // as from another program of this name
		return usage.Limits{}, errors.New("no status")
	case "managedByTeam", "apiKey", "modelEndpoint", "selfMetered", "noBillingData":
		// Grok documents these as its answers that have no limit in them.
		return usage.Limits{}, nil
	default:
		return usage.Limits{}, usage.Refused(answer.Status)
	}
	if answer.Used == nil {
		if answer.Failed != nil {
			return usage.Limits{}, usage.Refused("it could not read the usage")
		}
		return usage.Limits{}, nil
	}
	resets, _ := time.Parse(time.RFC3339, answer.Resets)
	limit := usage.Limit{Name: usage.AllModels, Used: usage.Percent(*answer.Used), Resets: resets}
	switch {
	case answer.Period == "weekly":
		limit.Window = 7 * 24 * time.Hour
	case answer.Period == "monthly" && !resets.IsZero():
		limit.Window = resets.Sub(resets.AddDate(0, -1, 0))
	}
	return usage.Limits{Each: []usage.Limit{limit}}, nil
}
