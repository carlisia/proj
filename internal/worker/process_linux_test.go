package worker

import "testing"

func TestStarted(t *testing.T) {
	const rest = " 1 2 3 0 -1 4194304 100 0 0 0 5 6 0 0 20 0 1 0 987654 1000 10 18446744073709551615"
	for name, tt := range map[string]struct {
		stat string
		born string
		runs bool
	}{
		"a process that sleeps":       {"42 (sleep) S" + rest, "987654", true},
		"a name with brackets":        {"42 (a) b (c) R" + rest, "987654", true},
		"one that waits to be reaped": {"42 (sleep) Z" + rest, "", false},
		"a line that is cut off":      {"42 (sleep) S 1 2", "", true},
		"a line without a name":       {"42", "", true},
	} {
		if born, runs := started(tt.stat); born != tt.born || runs != tt.runs {
			t.Errorf("%s: born %q, runs %v, want %q, %v", name, born, runs, tt.born, tt.runs)
		}
	}
}
