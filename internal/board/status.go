package board

import (
	"encoding/base64"
	"fmt"
)

// statusReport is what the board tells the terminal about itself, as a report of the Program
// Status Protocol (OSC 7501): blocked while a session needs the user, with how many do, and
// idle otherwise. The terminal decides how to show that, such as on the tab of the board.
// It is empty when the board does not look at sessions, and so has nothing to report.
func (m model) statusReport() string {
	if m.opts.Sessions == nil {
		return ""
	}
	pairs := "state=idle:app=proj"
	if n := len(m.waiting()); n > 0 {
		said := base64.StdEncoding.EncodeToString(fmt.Appendf(nil, "%d need you", n))
		pairs = "state=blocked:kind=question:app=proj:msg=" + said
	}
	return "\x1b]7501;" + pairs + "\x1b\\"
}
