package cli

import (
	"cmp"
	"strings"
)

// separated is implemented by flags and values that split text at the separators
// of the command that parses it. Without a command, they use the default ones.
type separated interface {
	useSeparatorsOf(cmd *Command)
}

// useSeparators makes the flags split text at the separators of cmd.
func (cmd *Command) useSeparators(flags ...Flag) {
	for _, f := range flags {
		if s, ok := f.(separated); ok {
			s.useSeparatorsOf(cmd)
		}
	}
}

func (cmd *Command) sliceFlagSeparator() string {
	c := cmd.nearest(func(c *Command) bool { return c.SliceFlagSeparator != "" })
	return cmp.Or(c.SliceFlagSeparator, defaultSliceFlagSeparator)
}

// mapFlagKeyValueSeparator returns the separator between a map flag's keys and values
func (cmd *Command) mapFlagKeyValueSeparator() string {
	c := cmd.nearest(func(c *Command) bool { return c.MapFlagKeyValueSeparator != "" })
	return cmp.Or(c.MapFlagKeyValueSeparator, defaultMapFlagKeyValueSeparator)
}

// splitElements splits the text of one flag into its elements.
func (cmd *Command) splitElements(text string) []string {
	if cmd != nil && cmd.DisableSliceFlagSeparator {
		return []string{text}
	}
	return strings.Split(text, cmd.sliceFlagSeparator())
}

// trimSeparator drops a separator that is white space from the end of a text from
// Sources: a file with one element per line usually ends in a newline, which does
// not start another element.
func (cmd *Command) trimSeparator(text string) string {
	separator := cmd.sliceFlagSeparator()
	if cmd != nil && cmd.DisableSliceFlagSeparator || strings.TrimSpace(separator) != "" {
		return text
	}
	return strings.TrimSuffix(text, separator)
}

// multiValue is what SliceBase and MapBase have in common: they hold several
// values of type T, which are parsed and printed one by one.
type multiValue[T any, C any, VC ValueCreator[T, C]] struct {
	element    Value    // parses one element
	command    *Command // has the separators, see separated
	hasBeenSet bool     // whether the defaults have been replaced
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
