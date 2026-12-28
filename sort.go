package cli

import (
	"cmp"
	"slices"
	"unicode"
)

// lexicographicCompare compares strings alphabetically considering case. As
// with [cmp.Compare], the result is negative if a sorts before b.
func lexicographicCompare(a, b string) int {
	aRunes := []rune(a)
	bRunes := []rune(b)

	for i := range min(len(aRunes), len(bRunes)) {
		ar, br := aRunes[i], bRunes[i]
		if ar != br {
			return cmp.Or(cmp.Compare(unicode.ToLower(ar), unicode.ToLower(br)), cmp.Compare(ar, br))
		}
	}

	return cmp.Compare(a, b)
}

// sortedKeys returns the keys of m in order.
func sortedKeys[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
