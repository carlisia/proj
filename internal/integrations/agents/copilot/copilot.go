// Package copilot reads how much is used of what GitHub Copilot lets the user use.
package copilot

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/carlisia/rex-proj/internal/usage"
)

// ReadLimits and RefreshLimits are those of a usage.Command. To ask Copilot for the limits starts no
// conversation, so it uses none of them.
var ReadLimits, RefreshLimits = command.Read, command.Refresh

// command has Copilot answer requests on its input. It writes a new log at every run, at any level of
// logging, and that would be one every few minutes among the user's own.
var command = usage.Command{
	Name:     "Copilot",
	Args:     []string{"--headless", "--stdio", "--no-auto-update", "--log-dir", usage.Folder},
	Refusals: []usage.Refusal{{Says: "Not authenticated", Means: "signed out"}},
	Talk:     ask,
	Stays:    true,
	Parse:    parse,
}

func ask(in io.Writer, out io.Reader) ([]byte, error) {
	const request = `{"jsonrpc":"2.0","id":1,"method":"account.getQuota","params":{}}`
	if _, err := fmt.Fprintf(in, "Content-Length: %d\r\n\r\n%s", len(request), request); err != nil {
		return nil, err
	}
	return usage.Answer(messages(out), "1")
}

// messages returns what reads the next message into a value. Before each is a line with its length
// and an empty one. Any other line there is passed over.
func messages(out io.Reader) func(message any) error {
	from := bufio.NewReader(out)
	return func(message any) error {
		for length := -1; ; {
			line, err := from.ReadString('\n')
			if err != nil {
				return err
			}
			line = strings.TrimSpace(line)
			if name, value, _ := strings.Cut(line, ":"); strings.EqualFold(name, "Content-Length") {
				length, err = strconv.Atoi(strings.TrimSpace(value))
				if err != nil || length < 0 || length > 1<<20 {
					return usage.ErrForm
				}
			}
			if line == "" && length >= 0 {
				text := make([]byte, length)
				if _, err := io.ReadFull(from, text); err != nil {
					return err
				}
				return json.Unmarshal(text, message)
			}
		}
	}
}

// parse reads the answer to account.getQuota: a quota for each kind of request, in the order of their
// names there. Copilot does not say how long the window of one is.
//
// hasQuota is false for a quota that is used up and for one that the plan does not have, and only the
// second entitles to nothing. The types that Copilot publishes leave the field out.
func parse(result []byte) (usage.Limits, error) {
	var answer struct {
		Quotas map[string]struct {
			Has       bool     `json:"hasQuota"`
			Entitled  float64  `json:"entitlementRequests"`
			Unlimited bool     `json:"isUnlimitedEntitlement"`
			Left      *float64 `json:"remainingPercentage"`
			Resets    string   `json:"resetDate"` // empty when it is not given
		} `json:"quotaSnapshots"`
	}
	if err := json.Unmarshal(result, &answer); err != nil {
		return usage.Limits{}, err
	}
	if answer.Quotas == nil {
		return usage.Limits{}, errors.New("no quotaSnapshots")
	}
	var limits usage.Limits
	unlimited := false
	for _, kind := range slices.Sorted(maps.Keys(answer.Quotas)) {
		switch q := answer.Quotas[kind]; {
		case q.Unlimited:
			unlimited = true
		case (q.Has || q.Entitled > 0) && q.Left != nil:
			resets, _ := time.Parse(time.RFC3339, q.Resets)
			limits.Each = append(limits.Each, usage.Limit{Name: nameOf(kind), Used: usage.Percent(100 - *q.Left), Resets: resets})
		}
	}
	if unlimited && limits.Each == nil {
		limits.Balance = "unlimited requests"
	}
	return limits, nil
}

// nameOf makes "Chat" of "chat", and words of any other name that Copilot has for a kind of request.
func nameOf(kind string) string {
	if kind == "premium_interactions" {
		return "Premium requests"
	}
	name := []rune(strings.ReplaceAll(kind, "_", " "))
	if len(name) > 0 {
		name[0] = unicode.ToUpper(name[0])
	}
	return string(name)
}
