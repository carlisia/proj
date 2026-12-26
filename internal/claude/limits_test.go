package claude

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestReadLimits(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	if got := ReadLimits(); got != (Limits{}) {
		t.Errorf("without a file: %+v", got)
	}
	path := filepath.Join(config, "state", "rate-limits.json")
	if err := os.Mkdir(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	at, resets := time.Unix(1_700_000_000, 0), time.Unix(1_700_009_000, 0)
	for name, tt := range map[string]struct {
		text string
		want Limits
	}{
		"both": {
			`{"five_hour":{"used_percentage":41.2,"resets_at":1700009000},"seven_day":{"used_percentage":0,"resets_at":1700009000}}`,
			Limits{FiveHour: &Limit{58, resets}, Week: &Limit{100, resets}, At: at},
		},
		"one, and past its end": {
			`{"seven_day":{"used_percentage":104,"resets_at":1700009000}}`, Limits{Week: &Limit{0, resets}, At: at},
		},
		"cut off":       {`{"five_hour":{"used_perc`, Limits{}},
		"another shape": {`{"five_hour":{"used_percentage":"41"}}`, Limits{}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tt.text), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(path, at, at); err != nil {
				t.Fatal(err)
			}
			if got := ReadLimits(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
