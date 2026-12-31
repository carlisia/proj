package claude

import (
	"bufio"
	"encoding/json"
	"io"
	"time"
)

// startedAt reads a transcript from its start for the first time that is the session's own,
// which is when the session started: one that is resumed or compacted goes on in the same
// transcript. known is false while the transcript has no such line yet.
//
// A session that was forked off another one has the lines of that one first, with their times.
// Those are passed over. A transcript that begins with a compaction, or with a damaged line, does
// not have its start any more: that is known, and the time is zero.
func startedAt(transcript io.Reader) (at time.Time, known bool) {
	lines := bufio.NewReader(transcript)
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			return time.Time{}, false
		}
		var entry struct {
			Subtype    string    `json:"subtype"`
			Summary    bool      `json:"isCompactSummary"`
			Timestamp  time.Time `json:"timestamp"`
			ForkedFrom *struct{} `json:"forkedFrom"`
		}
		if json.Unmarshal(line, &entry) != nil {
			return time.Time{}, true
		}
		if entry.ForkedFrom != nil {
			continue
		}
		if entry.Summary || entry.Subtype == "compact_boundary" {
			return time.Time{}, true
		}
		if !entry.Timestamp.IsZero() {
			return entry.Timestamp, true
		}
	}
}
