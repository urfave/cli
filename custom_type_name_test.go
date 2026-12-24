package cli

import "testing"

func TestGenericFlagNumericPrefixTypeName(t *testing.T) {
	type interval struct{ Value }
	flag := &GenericFlag{Name: "window", Value: interval{}}
	if got := flag.TypeName(); got != "interval" {
		t.Fatalf("TypeName() = %q, want interval", got)
	}
}
