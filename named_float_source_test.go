package cli

import "testing"

type formattedLimit float64

func (formattedLimit) String() string { return "custom" }

func TestNamedFloatMapSource(t *testing.T) {
	type limit float64
	type ratio float32
	src := NewMapSource("config", map[any]any{
		"limit":  limit(1000000),
		"ratio":  ratio(0.1),
		"custom": formattedLimit(1),
	})
	for key, want := range map[string]string{"limit": "1000000", "ratio": "0.1", "custom": "custom"} {
		if got, ok := NewMapValueSource(key, src).Lookup(); !ok || got != want {
			t.Errorf("%s returned %q, want %q", key, got, want)
		}
	}
}
