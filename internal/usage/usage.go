// Package usage has what the reader of every provider returns: how much is used of what the
// provider lets the user use.
package usage

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// Limits is what is known of a provider. The zero value of a field means "not known".
type Limits struct {
	// Each has the limits, in the order in which they are shown.
	Each []Limit

	// Balance is what is left to use in words, such as "$17.46 of credit left", for a provider
	// that reports an amount and not a share.
	Balance string

	// Unknown is why the provider gave nothing when it was last asked, in a few words for the
	// user, such as "signed out". What it gave before can stand beside it. It is empty when
	// the provider did answer, or when the reason is not known.
	Unknown string

	At time.Time // about when the provider gave them

	// Looked is when the provider was last asked for all that it gives. It is before At when
	// what is here came another way, which leaves something out.
	Looked time.Time
}

// AllModels is the Name of a limit that every model counts toward.
const AllModels = "All models"

// Kept reads the limits that a reader kept as JSON. A file that is damaged gives nothing, and
// neither does a time still to come, which is from before the clock was set back. What is used
// is held to a percentage, since the board draws it as a part of a bar.
func Kept(text []byte) Limits {
	var l Limits
	if json.Unmarshal(text, &l) != nil {
		return Limits{}
	}
	for i := range l.Each {
		l.Each[i].Used = min(100, max(0, l.Each[i].Used))
	}
	return l.past()
}

// past returns the limits without a time still to come.
func (l Limits) past() Limits {
	now := time.Now()
	if l.At.After(now) {
		l.At = time.Time{}
	}
	if l.Looked.After(now) {
		l.Looked = time.Time{}
	}
	return l
}

// Keep writes limits to a file as JSON, for Kept to read.
func Keep(file string, limits Limits) error {
	text, err := json.Marshal(limits)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	// A board can read the file at any moment, so it is never there in part.
	if err := os.WriteFile(file+".tmp", text, 0o600); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}

// Head keeps the first MiB of what is written to it.
type Head []byte

func (h *Head) Write(p []byte) (int, error) {
	*h = append(*h, p[:min(len(p), 1<<20-len(*h))]...)
	return len(p), nil
}

// End returns what ends a command that leads a process group, and all that it started. It asks
// first, so that one that is writing a file of its own can finish.
func End(cmd *exec.Cmd) func() error {
	return func() error {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		time.Sleep(200 * time.Millisecond)
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// Known reports whether there is anything to show but a reason.
func (l Limits) Known() bool { return len(l.Each) > 0 || l.Balance != "" }

// Limit is what is used of a provider's allowance for one window of time.
type Limit struct {
	Name string // what counts toward it, such as AllModels
	Used int    // percent, from 0 to 100

	// Resets is when the window ends and the next one begins. It is the zero time when the
	// provider does not say.
	Resets time.Time

	// Window is how long the window is, up to Resets. The title that a limit is shown under
	// comes from it: a week is one length among others.
	Window time.Duration
}
