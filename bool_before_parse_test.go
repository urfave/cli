package cli

import "testing"

func TestBoolFlagBeforeParse(t *testing.T) {
	f := &BoolFlag{Name: "verbose"}
	if !f.IsBoolFlag() || f.TakesValue() {
		t.Fatal("expected a boolean switch before parsing")
	}
	if (&StringFlag{Name: "name"}).IsBoolFlag() {
		t.Fatal("string flag reported as boolean")
	}
}
