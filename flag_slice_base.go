package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// SliceBase wraps []T to satisfy flag.Value
type SliceBase[T any, C any, VC ValueCreator[T, C]] struct {
	slice                 *[]T
	hasBeenSet            bool
	value                 Value
	sliceSeparator        string
	disableSliceSeparator bool
}

func (i SliceBase[T, C, VC]) Create(val []T, p *[]T, c C) Value {
	*p = []T{}
	*p = append(*p, val...)
	var t T
	np := new(T)
	var vc VC
	return &SliceBase[T, C, VC]{
		slice: p,
		value: vc.Create(t, np, c),
	}
}

// NewSliceBase makes a *SliceBase with default values
func NewSliceBase[T any, C any, VC ValueCreator[T, C]](defaults ...T) *SliceBase[T, C, VC] {
	var t T
	var c C
	var vc VC
	return &SliceBase[T, C, VC]{
		slice: &defaults,
		value: vc.Create(t, new(T), c),
	}
}

// configuration of slicing
func (i *SliceBase[T, C, VC]) setMultiValueParsingConfig(c multiValueParsingConfig) {
	i.disableSliceSeparator = c.DisableSliceFlagSeparator
	i.sliceSeparator = c.SliceFlagSeparator
	tracef("set slice parsing config - slice separator '%s', disable separator:%v", i.sliceSeparator, i.disableSliceSeparator)
}

// Set parses the value and appends it to the list of values
func (i *SliceBase[T, C, VC]) Set(value string) error {
	if s, ok := strings.CutPrefix(value, slPfx()); ok {
		// encoding/json marshals []uint8 as a base64 string. Arrays from
		// value sources still need the element parser below.
		if dest, ok := any(i.slice).(*[]uint8); ok && strings.HasPrefix(strings.TrimLeft(s, " \t\r\n"), `"`) {
			if err := json.Unmarshal([]byte(s), dest); err != nil {
				return err
			}
			i.hasBeenSet = true
			return nil
		}
		elems, err := serializedListElements(s)
		if err != nil {
			return err
		}
		if elems == nil {
			*i.slice = nil
			i.hasBeenSet = true
			return nil
		}
		// Deserializing assumes overwrite, as it always has. The elements are
		// built aside so a rejected one leaves the current list untouched.
		parsed := make([]T, 0, len(elems))
		for _, tok := range elems {
			// A JSON string is text input for the flag's parser. A bare number or
			// bool is a value, decoded in T, so the flag's input config (e.g.
			// IntegerConfig.Base) cannot re-read a decimal token in another base.
			var elem T
			if tok[0] != '"' {
				err := json.Unmarshal([]byte(tok), &elem)
				if err == nil {
					parsed = append(parsed, elem)
					continue
				}
				// Retrying an overflowing number as text can make it fit in
				// another base (e.g. decimal 1000 becomes 8 in base 2).
				if kind := reflect.TypeFor[T]().Kind(); kind >= reflect.Int && kind <= reflect.Uintptr {
					return err
				}
			}
			if err := i.value.Set(listTokenText(tok)); err != nil {
				return err
			}
			parsed = append(parsed, i.value.Get().(T))
		}
		*i.slice = parsed
		i.hasBeenSet = true
		return nil
	}

	// String elements handle whitespace according to StringConfig.
	trimSpace := reflect.TypeFor[T]().Kind() != reflect.String

	// Only the first successful Set replaces the defaults. Keep the new
	// length local until every element has parsed, so a retry starts clean.
	var parsed []T
	if i.hasBeenSet {
		parsed = *i.slice
	}
	tracef("splitting slice value '%s', separator '%s', disable separator:%v", value, i.sliceSeparator, i.disableSliceSeparator)
	for _, s := range flagSplitMultiValues(value, i.sliceSeparator, i.disableSliceSeparator) {
		if trimSpace {
			s = strings.TrimSpace(s)
		}
		if err := i.value.Set(s); err != nil {
			return err
		}
		parsed = append(parsed, i.value.Get().(T))
	}

	*i.slice = parsed
	i.hasBeenSet = true
	return nil
}

func (i *SliceBase[T, C, VC]) snapshot() func() {
	prevSet := i.hasBeenSet
	prevSlice := slices.Clone(*i.slice)
	return func() {
		i.hasBeenSet = prevSet
		*i.slice = prevSlice
	}
}

// String returns a readable representation of this value (for usage defaults)
func (i *SliceBase[T, C, VC]) String() string {
	var defaultVals []string
	var v VC
	toString := v.ToString
	// The element value was created with the flag's Config (e.g. IntegerConfig.Base)
	if cv, ok := i.value.(interface{ ToString(T) string }); ok {
		toString = cv.ToString
	}
	for _, s := range *i.slice {
		// keep an empty element visible in the list
		defaultVals = append(defaultVals, cmp.Or(toString(s), `""`))
	}
	return strings.Join(defaultVals, ", ")
}

// Serialize allows SliceBase to fulfill Serializer
func (i *SliceBase[T, C, VC]) Serialize() string {
	jsonBytes, _ := marshalList(i.Value())
	return fmt.Sprintf("%s%s", slPfx(), string(jsonBytes))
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
	return *i.slice
}

func (i SliceBase[T, C, VC]) ToString(t []T) string {
	i.slice = &t
	return i.String()
}
