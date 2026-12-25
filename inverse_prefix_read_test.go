package cli

import "testing"

func TestInverseNamesPreserveConfiguration(t *testing.T) {
	f := &BoolWithInverseFlag{Name: "cache"}
	if got := f.Names(); len(got) != 2 || got[1] != DefaultInverseBoolPrefix+"cache" {
		t.Fatalf("unexpected names: %v", got)
	}
	if f.InversePrefix != "" {
		t.Fatal("Names changed the configured prefix")
	}
}
