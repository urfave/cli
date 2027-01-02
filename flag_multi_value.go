package cli

import (
	"cmp"
	"strings"
)

// multiValueParsingConfig is how a command wants the text of slice and map
// flags to be split.
type multiValueParsingConfig struct {
	// SliceFlagSeparator is used to customize the separator for SliceFlag, the default is ","
	SliceFlagSeparator string
	// DisableSliceFlagSeparator is used to disable SliceFlagSeparator, the default is false
	DisableSliceFlagSeparator bool
	// MapFlagKeyValueSeparator is used to customize the separator for MapFlag, the default is "="
	MapFlagKeyValueSeparator string
}

// mapKeyValueSeparator returns the separator between a map flag's keys and values
func (c multiValueParsingConfig) mapKeyValueSeparator() string {
	return cmp.Or(c.MapFlagKeyValueSeparator, defaultMapFlagKeyValueSeparator)
}

// split splits the text of one flag into its elements.
func (c multiValueParsingConfig) split(text string) []string {
	if c.DisableSliceFlagSeparator {
		return []string{text}
	}
	return strings.Split(text, cmp.Or(c.SliceFlagSeparator, defaultSliceFlagSeparator))
}

// trimMapText prepares the text of a map from one of the Sources. A map's values
// can be strings, so white space can be part of them, but text of nothing else
// is empty. A separator that is white space is dropped from the end: a file with
// one pair per line usually ends in a newline, which does not start another pair.
func (c multiValueParsingConfig) trimMapText(text string) string {
	if strings.TrimSpace(scalarSourceText(text)) == "" {
		return ""
	}
	if c.DisableSliceFlagSeparator || strings.TrimSpace(c.SliceFlagSeparator) != "" {
		return text
	}
	return strings.TrimSuffix(text, c.SliceFlagSeparator)
}

type multiValueParsingConfigSetter interface {
	// configuration of parsing
	setMultiValueParsingConfig(c multiValueParsingConfig)
}

// multiValue is what SliceBase and MapBase have in common: they hold several
// values of type T, which are parsed and printed one by one.
type multiValue[T any, C any, VC ValueCreator[T, C]] struct {
	element    Value // parses one element
	config     multiValueParsingConfig
	hasBeenSet bool // whether the defaults have been replaced
}

func newMultiValue[T any, C any, VC ValueCreator[T, C]](c C) multiValue[T, C, VC] {
	var t T
	var vc VC
	return multiValue[T, C, VC]{element: vc.Create(t, new(T), c)}
}

// parse parses the text of one element. Strings handle white space according
// to StringConfig. Around anything else it means nothing.
func (m *multiValue[T, C, VC]) parse(text string) (T, error) {
	if !isStringType[T]() {
		text = strings.TrimSpace(text)
	}
	return m.parseExact(text)
}

func (m *multiValue[T, C, VC]) parseExact(text string) (T, error) {
	if err := m.element.Set(text); err != nil {
		var zero T
		return zero, err
	}
	return typedValue[T](m.element.Get()), nil
}

// format returns the text of one element for help. An empty element is quoted,
// to keep it visible in the list.
func (m *multiValue[T, C, VC]) format(t T) string {
	return cmp.Or(m.toString(t), `""`)
}

func (m *multiValue[T, C, VC]) toString(t T) string {
	// The element value was created with the flag's Config (e.g. IntegerConfig.Base)
	if e, ok := m.element.(interface{ ToString(T) string }); ok {
		return e.ToString(t)
	}
	var vc VC
	return vc.ToString(t)
}
