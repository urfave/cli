package cli

import "maps"

type (
	StringMap     = MapBase[string, StringConfig, stringValue]
	StringMapFlag = FlagBase[map[string]string, StringConfig, StringMap]
)

var NewStringMap = NewMapBase[string, StringConfig, stringValue]

// StringMap looks up the value of a local StringMapFlag, returns
// nil if not found
func (cmd *Command) StringMap(name string) map[string]string {
	return maps.Clone(valueAs[map[string]string](cmd.Value(name)))
}
