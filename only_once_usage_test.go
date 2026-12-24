package cli

import (
	"strings"
	"testing"
)

func TestOnlyOnceCollectionUsage(t *testing.T) {
	for _, f := range []Flag{
		&StringSliceFlag{Name: "tag", OnlyOnce: true},
		&StringMapFlag{Name: "tag", OnlyOnce: true},
	} {
		if got := f.String(); strings.Count(got, "--tag") != 1 {
			t.Errorf("unexpected repeated option in %q", got)
		}
	}
	if got := (&StringSliceFlag{Name: "tag"}).String(); strings.Count(got, "--tag") != 2 {
		t.Errorf("missing repeated option in %q", got)
	}
}
