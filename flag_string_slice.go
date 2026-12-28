package cli

import "slices"

type (
	StringSlice     = SliceBase[string, StringConfig, stringValue]
	StringSliceFlag = FlagBase[[]string, StringConfig, StringSlice]
)

var NewStringSlice = NewSliceBase[string, StringConfig, stringValue]

// StringSlice looks up the value of a local StringSliceFlag, returns
// nil if not found
func (cmd *Command) StringSlice(name string) []string {
	return slices.Clone(valueAs[[]string](cmd.Value(name)))
}
