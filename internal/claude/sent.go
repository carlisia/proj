package claude

import (
	"bytes"
	"encoding/json"
	"io"
	"time"
)

// sentMark is in the line of a transcript that holds a message of the user. Claude Code writes
// who a message is from into the entries of the messages alone. The results of tools, what
// hooks and skills add, and the output of its own commands have the type of the user too, but
// name nobody, and the notice of a task or a message of another session names another kind.
var sentMark = []byte(`"origin":{"kind":"human"`)

// sentBefore returns when the user sent the newest of the messages whose mark is in the bytes
// of a transcript from start to end. It is zero when there is none.
func sentBefore(f io.ReaderAt, start, end int64) (at time.Time) {
	last := func(text []byte) int { return bytes.LastIndex(text, sentMark) }
	searchBack(f, start, end, len(sentMark), last, func(line []byte) bool {
		at = readSent(line)
		return !at.IsZero()
	})
	return at
}

// readSent reads the line of a transcript that holds a message of the user, and returns when
// they sent it. It is zero for any other line.
//
// A message is an entry of the user's own type, or an attachment when the user sent it while
// Claude was at work.
func readSent(line []byte) time.Time {
	type origin struct {
		Kind string `json:"kind"`
	}
	var entry struct {
		Type       string    `json:"type"`
		Sidechain  bool      `json:"isSidechain"`
		Timestamp  time.Time `json:"timestamp"`
		Origin     origin    `json:"origin"`
		Attachment struct {
			Type   string `json:"type"`
			Origin origin `json:"origin"`
		} `json:"attachment"`
	}
	if json.Unmarshal(line, &entry) != nil || entry.Sidechain {
		return time.Time{}
	}
	from := entry.Origin
	if entry.Type == "attachment" && entry.Attachment.Type == "queued_command" {
		from = entry.Attachment.Origin
	} else if entry.Type != "user" {
		return time.Time{}
	}
	if from.Kind != "human" {
		return time.Time{}
	}
	return entry.Timestamp
}
