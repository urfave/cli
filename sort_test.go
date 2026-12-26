package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLexicographicLess(t *testing.T) {
	sorted := []string{"", "A", "Aa", "a", "aa", "B", "b", "Ä", "ä"}

	for i, a := range sorted {
		for j, b := range sorted {
			assert.Equal(t, i < j, lexicographicLess(a, b), "%q before %q", a, b)
		}
	}
}
