package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A custom ValueCreator can return a zero SliceBase or MapBase. It gets the
// separators of the command before the first value.
func TestMultiValueZeroValueKeepsSeparators(t *testing.T) {
	config := multiValueParsingConfig{SliceFlagSeparator: ";", MapFlagKeyValueSeparator: ":"}

	var list StringSlice
	list.setMultiValueParsingConfig(config)
	require.NoError(t, list.Set("a,b;c"))
	assert.Equal(t, []string{"a,b", "c"}, list.Value())

	var dict StringMap
	dict.setMultiValueParsingConfig(config)
	require.NoError(t, dict.Set("a:1,2;b:3"))
	assert.Equal(t, map[string]string{"a": "1,2", "b": "3"}, dict.Value())
}
