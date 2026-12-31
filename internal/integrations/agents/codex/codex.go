// Package codex reads how much is used of what Codex lets the user use.
package codex

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/carlisia/rex-proj/internal/usage"
)

// ReadLimits and RefreshLimits are those of a usage.Command. To ask Codex for the limits starts no
// conversation, so it uses none of them.
var ReadLimits, RefreshLimits = command.Read, command.Refresh

var command = usage.Command{
	Name: "Codex",
	Args: []string{"app-server"},
	Refusals: []usage.Refusal{
		{Says: "codex account authentication required", Means: "signed out"},
		{Says: "chatgpt authentication required", Means: "signed in without a ChatGPT plan"},
	},
	Talk:  ask,
	Parse: parse,
}

// ask asks the app server of Codex, which has a message on each line.
func ask(in io.Writer, out io.Reader) ([]byte, error) {
	next := json.NewDecoder(out).Decode
	if _, err := io.WriteString(in, `{"id":0,"method":"initialize","params":{"clientInfo":{"name":"proj","version":"0"}}}`+"\n"); err != nil {
		return nil, err
	}
	if _, err := usage.Answer(next, "0"); err != nil {
		return nil, err
	}
	// The details of the credits that reset a limit would cost Codex one more request.
	if _, err := io.WriteString(in, `{"method":"initialized"}`+"\n"+
		`{"id":1,"method":"account/rateLimits/read","params":{"excludeResetCreditDetails":true}}`+"\n"); err != nil {
		return nil, err
	}
	return usage.Answer(next, "1")
}

// bucket is what one group of models may use: up to two windows, and credits.
type bucket struct {
	ID        string  `json:"limitId"`
	Name      string  `json:"limitName"` // empty for the group of all models
	Primary   *window `json:"primary"`
	Secondary *window `json:"secondary"`
	Credits   struct {
		Has       bool   `json:"hasCredits"`
		Unlimited bool   `json:"unlimited"`
		Balance   string `json:"balance"`
	} `json:"credits"`

	// Capped is whether what a workspace lets its member spend is used up. Codex then does no
	// work, whatever the windows say.
	Capped bool `json:"spendControlReached"`

	// Reached is why Codex does no work, once it does none. It ends in "_credits_depleted" for a
	// workspace that is out of credits.
	Reached string `json:"rateLimitReachedType"`
}

// spendCap is the Name of the limit that a workspace sets on what its member spends.
const spendCap = "Spend cap"

type window struct {
	Used    *float64 `json:"usedPercent"`
	Minutes int64    `json:"windowDurationMins"`
	Resets  int64    `json:"resetsAt"` // in Unix seconds; zero when it is not given
}

// parse reads the answer to account/rateLimits/read. The main group comes first, and then the
// others by their ID.
func parse(result []byte) (usage.Limits, error) {
	var answer struct {
		Main *bucket           `json:"rateLimits"`
		All  map[string]bucket `json:"rateLimitsByLimitId"` // the main one too
	}
	if err := json.Unmarshal(result, &answer); err != nil {
		return usage.Limits{}, err
	}
	if answer.Main == nil {
		return usage.Limits{}, errors.New("no rateLimits")
	}
	limits := usage.Limits{Balance: answer.Main.balance()}
	buckets := []bucket{*answer.Main}
	for _, id := range slices.Sorted(maps.Keys(answer.All)) {
		if id != cmp.Or(answer.Main.ID, "codex") {
			buckets = append(buckets, answer.All[id])
		}
	}
	for _, b := range buckets {
		for _, w := range []*window{b.Primary, b.Secondary} {
			if w == nil || w.Used == nil {
				continue
			}
			l := usage.Limit{Used: usage.Percent(*w.Used), Window: time.Duration(w.Minutes) * time.Minute}
			l.Name = nameOf(b.Name, l.Window)
			// One past the year 5000 is no count of seconds, and JSON has no years over 9999.
			if w.Resets > 0 && w.Resets < 1e11 {
				l.Resets = time.Unix(w.Resets, 0)
			}
			limits.Each = append(limits.Each, l)
		}
	}
	if answer.Main.Capped {
		limits.Each = append(limits.Each, usage.Limit{Name: spendCap, Used: 100})
	}
	return limits, nil
}

// nameOf names a limit for the models that count toward it, which is all when models is empty.
// A window of up to a day has its length in the name, as Claude's has.
func nameOf(models string, window time.Duration) string {
	if window <= 0 || window > 24*time.Hour {
		return cmp.Or(models, usage.AllModels)
	}
	length := fmt.Sprintf("%dh", window/time.Hour)
	if window%time.Hour != 0 {
		length = fmt.Sprintf("%dm", window/time.Minute)
	}
	return strings.TrimSpace(models + " " + length)
}

// balance is what is left of the user's credits, in words. Codex counts them in a unit of its
// own, and reports parts of one that say nothing to a person.
func (b bucket) balance() string {
	if b.Credits.Unlimited {
		return "unlimited credits"
	}
	if strings.HasSuffix(b.Reached, "_credits_depleted") {
		return "credits left: 0"
	}
	left, err := strconv.ParseFloat(b.Credits.Balance, 64)
	if !b.Credits.Has || err != nil {
		return ""
	}
	return fmt.Sprintf("credits left: %d", int(left))
}
