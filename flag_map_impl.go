package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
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

	if s, ok := strings.CutPrefix(value, slPfx()); ok {
		// Deserializing assumes overwrite: decode into a temporary map so
		// malformed input is rejected and keys absent from the serialized
		// value do not linger, then assign through the destination pointer.
		var tmp map[string]T
		if err := json.Unmarshal([]byte(s), &tmp); err != nil {
			return fmt.Errorf("could not parse serialized map value %q: %w", s, err)
		}
		*i.dict = tmp
		i.elems.hasBeenSet = true
		return nil
	}

	separator := i.elems.config.mapKeyValueSeparator()
	tracef("splitting map value %[1]q with %+[2]v", value, i.elems.config)
	// Don't change the destination until every pair has parsed successfully.
	parsed := map[string]T{}
	for _, item := range i.elems.config.split(value) {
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

	if !i.elems.hasBeenSet || *i.dict == nil {
		*i.dict = parsed
	} else {
		maps.Copy(*i.dict, parsed)
	}
	i.elems.hasBeenSet = true
	return nil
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
	jsonBytes, _ := json.Marshal(i.dict)
	return slPfx() + string(jsonBytes)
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
	for _, k := range slices.Sorted(maps.Keys(t)) {
		defaultVals = append(defaultVals, k+i.elems.config.mapKeyValueSeparator()+i.elems.format(t[k]))
	}
	return strings.Join(defaultVals, ", ")
}
