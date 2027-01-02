package claude

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// The entries of a transcript that say what became of a checkpoint, each at a minute past ten.
func at(minute int, format string, args ...any) string {
	return fmt.Sprintf(`{"timestamp":"2026-12-28T10:%02d:00Z",`, minute) + fmt.Sprintf(format, args...) + "}\n"
}

func human(minute int, text string) string {
	return at(minute, `"type":"user","origin":{"kind":"human"},"message":{"content":%q}`, text)
}

func says(minute int, id, stop string) string {
	return at(minute, `"type":"assistant","message":{"id":%q,"stop_reason":%q,"content":[{"type":"text","text":"Saved."}]}`, id, stop)
}

func recorded(minute int, session, readme string) string {
	return at(minute, `"type":"user","message":{"content":[{"type":"tool_result","content":"recorded session %s (~/x (y)) in %s\nP-001 x: status active"}]}`, session, readme)
}

func TestAfter(t *testing.T) {
	const readme = "/work/P-001 x/README.md"
	began := time.Date(2026, 12, 28, 10, 10, 0, 0, time.UTC)
	before := human(1, "hello") + recorded(2, "s1", "/old/README.md") + says(3, "m0", "end_turn")
	saved := human(10, "/rex-proj-checkpoint 1") + says(11, "m1", "tool_use") + recorded(12, "s1", readme) + says(13, "m2", "end_turn")
	block := at(12, `"type":"user","message":{"content":[{"type":"tool_result","content":[{"type":"text","text":"recorded session s1 (/x) in %s"}]}]}`, readme)
	for name, tt := range map[string]struct {
		text string
		want After
	}{
		"nothing yet":            {before, After{}},
		"taken up":               {before + human(10, "/rex-proj-checkpoint 1"), After{Sent: 1}},
		"saved":                  {before + saved, After{Sent: 1, Recorded: true, Readme: readme, Ended: true}},
		"saved, told in parts":   {before + human(10, "/rex-proj-checkpoint 1") + block + says(13, "m2", "end_turn"), After{Sent: 1, Recorded: true, Readme: readme, Ended: true}},
		"saved, and at work":     {before + strings.TrimSuffix(saved, says(13, "m2", "end_turn")), After{Sent: 1, Recorded: true, Readme: readme}},
		"nothing saved":          {before + human(10, "/rex-proj-checkpoint 1") + says(13, "m2", "end_turn"), After{Sent: 1, Ended: true}},
		"of another session":     {before + human(10, "/rex-proj-checkpoint 1") + recorded(12, "s2", readme) + says(13, "m2", "end_turn"), After{Sent: 1, Ended: true}},
		"two parts of an answer": {before + saved + says(13, "m2", "end_turn"), After{Sent: 1, Recorded: true, Readme: readme, Ended: true}},
		"a turn of its own":      {before + saved + says(14, "m3", "tool_use"), After{Sent: 1, Recorded: true, Readme: readme, More: true}},
		"two of them":            {before + saved + says(14, "m3", "end_turn"), After{Sent: 1, Recorded: true, Readme: readme, Ended: true, More: true}},
		"another message":        {before + saved + human(15, "and now?"), After{Sent: 2, Recorded: true, Readme: readme}},
		"another message, with its parts in another order": {
			before + saved + at(15, `"type": "user", "origin": {"from": "x", "kind": "human"}, "message": {"content": "and now?"}`),
			After{Sent: 2, Recorded: true, Readme: readme},
		},
		"interrupted": {
			before + human(10, "/rex-proj-checkpoint 1") + at(11, `"type":"user","message":{"content":[{"type":"text","text":"[Request interrupted by user]"}]}`),
			After{Sent: 1, Interrupted: true},
		},
		"a request that failed": {before + human(10, "/rex-proj-checkpoint 1") + says(11, "m1", "stop_sequence"), After{Sent: 1}},
		"a subagent":            {before + saved + strings.Replace(says(14, "m3", "tool_use"), `"type"`, `"isSidechain":true,"type"`, 1), After{Sent: 1, Recorded: true, Readme: readme, Ended: true}},
		"a line half written":   {before + saved + `{"type":"assist`, After{Sent: 1, Recorded: true, Readme: readme, Ended: true}},
	} {
		// What came before the time can be longer than one part of the file that is read.
		long := strings.Repeat(says(0, "m", "tool_use"), (1<<18)/len(says(0, "m", "tool_use")))
		for _, text := range []string{tt.text, long + tt.text, strings.Replace(tt.text, saved, strings.Replace(saved, human(10, "/rex-proj-checkpoint 1"), human(10, "/rex-proj-checkpoint 1")+strings.ReplaceAll(long, ":00:00Z", ":10:30Z"), 1), 1)} {
			writeTranscript(t, text)
			got, err := WhatCameAfter("s1", began)
			if err != nil || got != tt.want {
				t.Errorf("%s, in %d bytes: got %+v, %v; want %+v", name, len(text), got, err, tt.want)
			}
		}
	}
	writeTranscript(t, before+saved)
	if at, file, err := LastRecord("s1"); err != nil || file != readme || at.Minute() != 12 {
		t.Errorf("the last record is of %v in %q, %v", at, file, err)
	}
	writeTranscript(t, human(1, "recorded session s1 (/x) in /y"))
	if at, file, err := LastRecord("s1"); err != nil || file != "" || !at.IsZero() {
		t.Errorf("without a record: %v in %q, %v", at, file, err)
	}
	if _, _, err := LastRecord("gone"); err == nil {
		t.Error("no error for a session without a transcript")
	}
}
