package cli

import (
	"reflect"
	"slices"
	"strings"
)

// SliceBase wraps []T to satisfy flag.Value
type SliceBase[T any, C any, VC ValueCreator[T, C]] struct {
	slice *[]T
	elems multiValue[T, C, VC]
}

func (i SliceBase[T, C, VC]) Create(val []T, p *[]T, c C) Value {
	*p = []T{}
	*p = append(*p, val...)
	return &SliceBase[T, C, VC]{p, newMultiValue[T, C, VC](c)}
}

// NewSliceBase makes a *SliceBase with default values
func NewSliceBase[T any, C any, VC ValueCreator[T, C]](defaults ...T) *SliceBase[T, C, VC] {
	var c C
	return &SliceBase[T, C, VC]{&defaults, newMultiValue[T, C, VC](c)}
}

func (i *SliceBase[T, C, VC]) useSeparatorsOf(cmd *Command) {
	i.elems.command = cmd
}

// Set parses the value and appends it to the list of values
func (i *SliceBase[T, C, VC]) Set(value string) error {
	if i.slice == nil {
		// The zero value has no destination or element parser yet.
		empty := NewSliceBase[T, C, VC]()
		i.slice, i.elems.element = empty.slice, empty.elems.element
	}

	s, serialized := strings.CutPrefix(value, slPfx())
	if serialized && !isNumber(s) {
		// Deserializing assumes overwrite, as it always has.
		parsed, err := i.deserialize(s)
		if err != nil {
			return err
		}
		*i.slice = parsed
		i.elems.hasBeenSet = true
		return nil
	}

	// Only the first successful Set replaces the defaults. Keep the new
	// length local until every element has parsed, so a retry starts clean.
	var parsed []T
	if i.elems.hasBeenSet {
		parsed = *i.slice
	}
	texts := []string{value} // a number from a source, which the element reads
	if !serialized {
		texts = i.elems.command.splitElements(value)
	}
	for _, s := range texts {
		elem, err := i.elems.parse(s)
		if err != nil {
			return err
		}
		parsed = append(parsed, elem)
	}

	*i.slice = parsed
	i.elems.hasBeenSet = true
	return nil
}

func (i SliceBase[T, C, VC]) readsNumbers() bool { return readsNumbers[VC]() }

// rollback returns a function that undoes every Set after it. An append can write
// to the spare capacity of the slice, which the caller can see through a longer
// one.
func (i *SliceBase[T, C, VC]) rollback() func() {
	before, list := *i, i.Value()
	spare := list[len(list):cap(list)]
	saved := slices.Clone(spare)
	return func() {
		copy(spare, saved)
		*i = before
		if i.slice != nil {
			*i.slice = list
		}
	}
}

func (i *SliceBase[T, C, VC]) deserialize(s string) ([]T, error) {
	s = compactJSON(s)
	// JSON has a list of bytes as a base64 string. Arrays from value sources
	// still need the element parser below.
	var parsed []T
	if isBytes(reflect.ValueOf(parsed)) {
		if isString(s) {
			err := decodeScalar(s, &parsed)
			return parsed, err
		}
	}
	elems, err := splitList(s)
	if elems == nil {
		return nil, err
	}
	parsed = make([]T, 0, len(elems))
	for _, tok := range elems {
		// A JSON string is text input for the flag's parser. A bare number or
		// bool is a value, decoded in T, so the flag's input config (e.g.
		// IntegerConfig.Base) cannot re-read a decimal token in another base.
		var elem T
		if !isString(tok) {
			err := decodeScalar(tok, &elem)
			if err == nil {
				parsed = append(parsed, elem)
				continue
			}
			// Retrying an overflowing number as text can make it fit in
			// another base (e.g. decimal 1000 becomes 8 in base 2).
			if k, _ := kindOf(elem); k == kindInteger || k == kindUintptr {
				return nil, err
			}
		}
		text, _ := tokenText(tok) // splitList has checked it
		if elem, err = i.elems.parseExact(text); err != nil {
			return nil, err
		}
		parsed = append(parsed, elem)
	}
	return parsed, nil
}

// String returns a readable representation of this value (for usage defaults)
func (i *SliceBase[T, C, VC]) String() string {
	var defaultVals []string
	for _, s := range i.Value() {
		defaultVals = append(defaultVals, i.elems.format(s))
	}
	return strings.Join(defaultVals, ", ")
}

// Serialize allows SliceBase to fulfill Serializer
func (i *SliceBase[T, C, VC]) Serialize() string {
	list := i.Value()
	text, _ := serializeList(list, func(n int) string { return i.elems.toString(list[n]) })
	return slPfx() + text
}

// Value returns the slice of values set by this flag
func (i *SliceBase[T, C, VC]) Value() []T {
	if i.slice == nil {
		return nil
	}
	return *i.slice
}

// Get returns the slice of values set by this flag
func (i *SliceBase[T, C, VC]) Get() any {
	return i.Value()
}

func (i SliceBase[T, C, VC]) ToString(t []T) string {
	i.slice = &t
	return i.String()
}
