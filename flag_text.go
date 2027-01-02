package cli

import (
	"encoding"
	"strings"
)

// TextMarshalUnmarshaler is the interface implemented by types that can marshal
// themselves to and from a textual form. It is the value type used by TextFlag,
// mirroring the standard library's flag.TextVar, and is satisfied by types such
// as *slog.LevelVar, *net/netip.Addr, and *time.Time.
type TextMarshalUnmarshaler interface {
	encoding.TextMarshaler
	encoding.TextUnmarshaler
}

type TextFlag = FlagBase[TextMarshalUnmarshaler, StringConfig, textValue]

// -- TextMarshalUnmarshaler Value
type textValue struct {
	destination TextMarshalUnmarshaler
	trimSpace   bool
}

// Below functions are to satisfy the ValueCreator interface

func (t textValue) Create(val TextMarshalUnmarshaler, p *TextMarshalUnmarshaler, c StringConfig) Value {
	// Only overwrite the target when a non-nil default value is given, so that
	// a Destination pointing at an existing target is preserved (unlike the
	// concrete flag types, T here is an interface whose nil default would
	// otherwise clobber the destination). A nil pointer, such as an unset
	// *time.Time, is no default either, but it is kept if there is no target,
	// so that callbacks get it.
	if !isNil(val) || *p == nil {
		*p = val
	}
	return &textValue{
		destination: *p,
		trimSpace:   c.TrimSpace,
	}
}

func (t textValue) ToString(val TextMarshalUnmarshaler) string {
	if isNil(val) {
		return ""
	}
	text, err := val.MarshalText()
	if err != nil {
		return ""
	}
	return string(text)
}

// Below functions are to satisfy the flag.Value interface

func (t *textValue) Set(val string) error {
	if isNil(t.destination) {
		return nil
	}
	if t.trimSpace {
		val = strings.TrimSpace(val)
	}
	orig := t.String()
	err := t.destination.UnmarshalText([]byte(val))
	// time.Time and other types can write a value even on error.
	if err != nil && t.String() != orig {
		_ = t.destination.UnmarshalText([]byte(orig))
	}
	return err
}

func (t *textValue) snapshot() func() {
	if isNil(t.destination) {
		return nil
	}
	text, err := t.destination.MarshalText()
	if err != nil {
		return nil
	}
	orig := string(text) // the type can reuse text
	// Set keeps the current value if the type rejects its own text.
	exact := &textValue{destination: t.destination}
	return func() { _ = exact.Set(orig) }
}

func (t *textValue) Get() any { return t.destination }

func (t *textValue) String() string {
	return t.ToString(t.destination)
}

// Text looks up the value of a local TextFlag, returns nil if not found
func (cmd *Command) Text(name string) TextMarshalUnmarshaler {
	return valueAs[TextMarshalUnmarshaler](cmd.Value(name))
}
