package claude

import "testing"

func TestModelName(t *testing.T) {
	for id, want := range map[string]string{
		"claude-opus-5-6": "Opus 5.6", "claude-haiku-4-5-20251001": "Haiku 4.5",
		"claude-sonnet-4-20250514": "Sonnet 4", "<synthetic>": "",
	} {
		if got := modelName(id); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}
