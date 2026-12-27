package cli

import (
	"cmp"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLexicographicCompare(t *testing.T) {
	sorted := []string{"", "A", "Aa", "a", "aa", "B", "b", "Ä", "ä"}

	for i, a := range sorted {
		for j, b := range sorted {
			assert.Equal(t, cmp.Compare(i, j), lexicographicCompare(a, b), "%q and %q", a, b)
		}
	}
}
