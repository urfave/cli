package cli

import (
	"fmt"
	"testing"
)

func TestSuggestFlagHelpTie(t *testing.T) {
	// Both "help" and "held" score equally for "hel". Help follows
	// the first flag in the order used to break ties.
	held := &BoolFlag{Name: "held"}
	hidden := &BoolFlag{Name: "other", Hidden: true}
	for _, tc := range []struct {
		flags []Flag
		want  string
	}{
		{[]Flag{held, hidden}, "--held"},
		{[]Flag{hidden, held}, "--help"},
	} {
		if got := suggestFlag(tc.flags, "hel", false); got != tc.want {
			t.Errorf("suggestFlag() = %q, want %q", got, tc.want)
		}
	}
}

func BenchmarkSuggestFlagWithHelp(b *testing.B) {
	flags := make([]Flag, 100)
	for i := range flags {
		flags[i] = &BoolFlag{Name: fmt.Sprintf("option-%d", i)}
	}
	b.ReportAllocs()
	for b.Loop() {
		suggestFlag(flags, "opton-42", false)
	}
}

func TestSuggestFlagEmptyFlags(t *testing.T) {
	if got := SuggestFlag(nil, "hlp", false); got != "--help" {
		t.Errorf("SuggestFlag(nil, %q, false) = %q, want %q", "hlp", got, "--help")
	}
	if got := SuggestFlag([]Flag{}, "hlp", false); got != "--help" {
		t.Errorf("SuggestFlag([]Flag{}, %q, false) = %q, want %q", "hlp", got, "--help")
	}
	if got := SuggestFlag(nil, "hlp", true); got != "" {
		t.Errorf("SuggestFlag(nil, %q, true) = %q, want %q", "hlp", got, "")
	}
}
