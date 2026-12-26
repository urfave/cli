package cli

import (
	"testing"
	"time"
)

func TestTextFlagTypedNilDefault(t *testing.T) {
	var unset *time.Time
	var dst TextMarshalUnmarshaler = new(time.Time)
	f := &TextFlag{Name: "when", Value: unset, Destination: &dst}
	if got := f.GetValue(); got != "" {
		t.Fatalf("unexpected default %q", got)
	}
	if err := f.PreParse(); err != nil {
		t.Fatal(err)
	}
	if err := f.Set("when", "2025-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if got, ok := dst.(*time.Time); !ok || got == nil || got.Year() != 2025 {
		t.Fatalf("unexpected destination: %v", dst)
	}
}
