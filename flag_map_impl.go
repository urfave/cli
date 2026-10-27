package cli

import (
	"fmt"
	"maps"
	"reflect"
	"strings"
)

// MapBase wraps map[string]T to satisfy flag.Value
type MapBase[T any, C any, VC ValueCreator[T, C]] struct {
	dict         *map[string]T
	trimKeySpace bool
	elems        multiValue[T, C, VC]
}

func (i MapBase[T, C, VC]) Create(val map[string]T, p *map[string]T, c C) Value {
	*p = map[string]T{}
	maps.Copy(*p, val)
	// The key is always a string, so it answers to StringConfig.TrimSpace just
	// like the value does.
	sc, _ := any(c).(StringConfig)
	return &MapBase[T, C, VC]{p, sc.TrimSpace, newMultiValue[T, C, VC](c)}
}

// NewMapBase makes a *MapBase with default values
func NewMapBase[T any, C any, VC ValueCreator[T, C]](defaults map[string]T) *MapBase[T, C, VC] {
	var c C
	return &MapBase[T, C, VC]{&defaults, false, newMultiValue[T, C, VC](c)}
}

func (i *MapBase[T, C, VC]) setMultiValueParsingConfig(c multiValueParsingConfig) {
	i.elems.config = c
}

// Set parses the value and appends it to the list of values
func (i *MapBase[T, C, VC]) Set(value string) error {
	if i.dict == nil {
		// The zero value has no destination or element parser yet.
		empty := NewMapBase[T, C, VC](map[string]T{})
		i.dict, i.elems.element = empty.dict, empty.elems.element
	}

	s, serialized := strings.CutPrefix(value, slPfx())
	items, _ := listTexts(value)
	switch {
	case len(items) > 0:
		// Each element of a list, as from a map source, is one pair.
	case serialized:
		// Deserializing assumes overwrite, as it does for a list.
		parsed, err := i.deserialize(s)
		if err != nil {
			return fmt.Errorf("could not parse serialized map value %q: %w", s, err)
		}
		*i.dict = parsed
		i.elems.hasBeenSet = true
		return nil
	default:
		tracef("splitting map value %[1]q with %+[2]v", value, i.elems.config)
		items = i.elems.config.split(value)
	}

	separator := i.elems.config.mapKeyValueSeparator()
	// Don't change the destination until every pair has parsed successfully.
	parsed := map[string]T{}
	for _, item := range items {
		key, value, ok := strings.Cut(item, separator)
		if !ok {
			return fmt.Errorf("item %q is missing separator %q", item, separator)
		}
		// Like slice elements, pairs of a non-string map are trimmed, so
		// "a=1, b= 2" does not create a " b" key or fail to parse " 2".
		// String values keep their spaces unless TrimSpace is set.
		if i.trimKeySpace || !isStringType[T]() {
			key = strings.TrimSpace(key)
		}
		elem, err := i.elems.parse(value)
		if err != nil {
			return err
		}
		parsed[key] = elem
	}

	if serialized || !i.elems.hasBeenSet || *i.dict == nil {
		*i.dict = parsed
	} else {
		maps.Copy(*i.dict, parsed)
	}
	i.elems.hasBeenSet = true
	return nil
}

// rollback returns a function that undoes every Set after it. Set adds to the map
// in place, so its old content is put back there, for other references to it.
func (i *MapBase[T, C, VC]) rollback() func() {
	before, dict := *i, i.Value()
	saved := maps.Clone(dict)
	return func() {
		clear(dict)
		maps.Copy(dict, saved)
		*i = before
		if i.dict != nil {
			*i.dict = dict
		}
	}
}

func (i *MapBase[T, C, VC]) deserialize(s string) (map[string]T, error) {
	s = compactJSON(s)
	if s == "null" {
		return nil, nil
	}
	keys, values, err := splitDict(s)
	if err != nil {
		return nil, err
	}
	parsed := map[string]T{}
	for n, tok := range values {
		var elem T
		err := decodeScalar(tok, &elem)
		if text, textErr := tokenText(tok); err != nil && textErr == nil && isString(tok) && (!isScalarType[T]() || isNotFinite(text)) {
			// Serialize wrote the text of an element that JSON has no form for.
			elem, err = i.elems.parseExact(text)
		}
		if err != nil {
			return nil, err
		}
		parsed[keys[n]] = elem
	}
	return parsed, nil
}

// String returns a readable representation of this value (for usage defaults)
func (i *MapBase[T, C, VC]) String() string {
	v := i.Value()
	if isStringType[T]() {
		return fmt.Sprintf("%v", v)
	}
	return fmt.Sprintf("%T{%s}", v, i.ToString(v))
}

// Serialize allows MapBase to fulfill Serializer
func (i *MapBase[T, C, VC]) Serialize() string {
	text, _ := i.serialize()
	return slPfx() + text
}

func (i *MapBase[T, C, VC]) serialize() (string, error) {
	if i.dict == nil || *i.dict == nil {
		return "null", nil
	}
	keys := sortedKeys(*i.dict, strings.Compare)
	nested := func(n int) string { return i.elems.toString((*i.dict)[keys[n]]) }
	b := []byte{'{'}
	for n, k := range keys {
		if n > 0 {
			b = append(b, ',')
		}
		b = append(appendString(b, k), ':')
		// T can be any type of the user
		var err error
		if b, err = appendElement(b, reflect.ValueOf((*i.dict)[k]), n, nested); err != nil {
			return "", err
		}
	}
	return string(append(b, '}')), nil
}

// Value returns the mapping of values set by this flag
func (i *MapBase[T, C, VC]) Value() map[string]T {
	if i.dict == nil {
		return map[string]T{}
	}
	return *i.dict
}

// Get returns the mapping of values set by this flag
func (i *MapBase[T, C, VC]) Get() any {
	return i.Value()
}

func (i MapBase[T, C, VC]) ToString(t map[string]T) string {
	var defaultVals []string
	for _, k := range sortedKeys(t, strings.Compare) {
		defaultVals = append(defaultVals, k+i.elems.config.mapKeyValueSeparator()+i.elems.format(t[k]))
	}
	return strings.Join(defaultVals, ", ")
}
