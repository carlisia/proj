package rex

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// The commands that describe this Mac, by their paths: what Rex starts can have a PATH that
// lacks them.
var (
	lsappinfo = "/usr/bin/lsappinfo"
	ioreg     = "/usr/sbin/ioreg"
)

// useLimit is how long LastUse may take in all, since a look waits for it. The commands
// answer in a few hundredths of a second, and later on a computer that is busy.
var useLimit = time.Second

// rexInFront is what lsappinfo says about the app in front when that is Rex.
const rexInFront = `"CFBundleIdentifier"="com.superlogical.rex"`

// idleTime finds the nanoseconds since the last key or mouse move in what ioreg prints.
var idleTime = regexp.MustCompile(`"HIDIdleTime" = (\d+)`)

// LastUse returns when a key or the mouse of this Mac was last used, while Rex is the app in
// front. It is the zero time when another app is, and when anything keeps it from knowing.
func LastUse() time.Time {
	// macOS can take its time, and Rex may not be in front by the end of it. So the count goes
	// back from before the first question, which gives a use too early, and never too late.
	asked := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), useLimit)
	defer cancel()
	tell := func(name string, args ...string) string {
		cmd := exec.CommandContext(ctx, name, args...)
		// What the command started can hold its output open after the command is ended.
		cmd.WaitDelay = useLimit / 10
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	front := tell(lsappinfo, "front")
	if front == "" || tell(lsappinfo, "info", "-only", "bundleid", front) != rexInFront {
		return time.Time{}
	}
	found := idleTime.FindStringSubmatch(tell(ioreg, "-c", "IOHIDSystem", "-d", "4", "-r", "-k", "HIDIdleTime"))
	if found == nil {
		return time.Time{}
	}
	idle, err := strconv.ParseInt(found[1], 10, 64)
	if err != nil {
		return time.Time{}
	}
	used := asked.Add(-time.Duration(idle))
	// The count can stand still while the Mac sleeps, and then puts a use from before the sleep
	// too late. Only one since the Mac woke has a sure time.
	woke, err := unix.SysctlTimeval("kern.waketime")
	if err != nil || used.Before(time.Unix(woke.Unix())) {
		return time.Time{}
	}
	return used
}
