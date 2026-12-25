package cli

import "testing"

func TestZeroStringSliceReads(t *testing.T) {
	var values StringSlice
	if got := values.String(); got != "" {
		t.Fatalf("unexpected default: %q", got)
	}
	if got, ok := values.Get().([]string); !ok || got != nil {
		t.Fatalf("unexpected values: %v", got)
	}
}
