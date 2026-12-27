package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// MapBase wraps map[string]T to satisfy flag.Value
type MapBase[T any, C any, VC ValueCreator[T, C]] struct {
	dict             *map[string]T
	hasBeenSet       bool
	value            Value
	trimKeySpace     bool
	multiValueConfig multiValueParsingConfig
}

func (i MapBase[T, C, VC]) Create(val map[string]T, p *map[string]T, c C) Value {
	*p = map[string]T{}
	maps.Copy(*p, val)
	var t T
	np := new(T)
	var vc VC
	// The key is always a string, so it answers to StringConfig.TrimSpace just
	// like the value does.
	trimKeySpace := false
	if sc, ok := any(c).(StringConfig); ok {
		trimKeySpace = sc.TrimSpace
	}
	return &MapBase[T, C, VC]{
		dict:         p,
		value:        vc.Create(t, np, c),
		trimKeySpace: trimKeySpace,
	}
}

// NewMapBase makes a *MapBase with default values
func NewMapBase[T any, C any, VC ValueCreator[T, C]](defaults map[string]T) *MapBase[T, C, VC] {
	var t T
	var c C
	var vc VC
	return &MapBase[T, C, VC]{
		dict:  &defaults,
		value: vc.Create(t, new(T), c),
	}
}

// configuration of slicing
func (i *MapBase[T, C, VC]) setMultiValueParsingConfig(c multiValueParsingConfig) {
	i.multiValueConfig = c
	mvc := &i.multiValueConfig
	tracef(
		"set map parsing config - keyValueSeparator '%s', slice separator '%s', disable separator:%v",
		mvc.MapFlagKeyValueSeparator,
		mvc.SliceFlagSeparator,
		mvc.DisableSliceFlagSeparator,
	)
}

// Set parses the value and appends it to the list of values
func (i *MapBase[T, C, VC]) Set(value string) error {
	if i.dict == nil {
		// The zero value has no destination or element parser yet.
		empty := NewMapBase[T, C, VC](map[string]T{})
		i.dict, i.value = empty.dict, empty.value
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
		i.hasBeenSet = true
		return nil
	}

	mvc := &i.multiValueConfig
	keyValueSeparator := mvc.mapKeyValueSeparator()

	tracef(
		"splitting map value '%s', keyValueSeparator '%s', slice separator '%s', disable separator:%v",
		value,
		keyValueSeparator,
		mvc.SliceFlagSeparator,
		mvc.DisableSliceFlagSeparator,
	)
	// Like slice elements, pairs of a non-string map are trimmed, so
	// "a=1, b= 2" does not create a " b" key or fail to parse " 2".
	// String values keep their spaces unless TrimSpace is set.
	trimSpace := reflect.TypeFor[T]().Kind() != reflect.String
	// Don't change the destination until every pair has parsed successfully.
	parsed := map[string]T{}
	for _, item := range flagSplitMultiValues(value, mvc.SliceFlagSeparator, mvc.DisableSliceFlagSeparator) {
		key, value, ok := strings.Cut(item, keyValueSeparator)
		if !ok {
			return fmt.Errorf("item %q is missing separator %q", item, keyValueSeparator)
		}
		if i.trimKeySpace || trimSpace {
			key = strings.TrimSpace(key)
		}
		if trimSpace {
			value = strings.TrimSpace(value)
		}
		if err := i.value.Set(value); err != nil {
			return err
		}
		parsed[key] = i.value.Get().(T)
	}

	if !i.hasBeenSet || *i.dict == nil {
		*i.dict = parsed
	} else {
		maps.Copy(*i.dict, parsed)
	}
	i.hasBeenSet = true
	return nil
}

// String returns a readable representation of this value (for usage defaults)
func (i *MapBase[T, C, VC]) String() string {
	v := i.Value()
	if reflect.TypeFor[T]().Kind() == reflect.String {
		return fmt.Sprintf("%v", v)
	}
	return fmt.Sprintf("%T{%s}", v, i.ToString(v))
}

// Serialize allows MapBase to fulfill Serializer
func (i *MapBase[T, C, VC]) Serialize() string {
	jsonBytes, _ := json.Marshal(i.dict)
	return fmt.Sprintf("%s%s", slPfx(), string(jsonBytes))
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
	var vc VC
	toString := vc.ToString
	// The element value was created with the flag's Config (e.g. IntegerConfig.Base)
	if cv, ok := i.value.(interface{ ToString(T) string }); ok {
		toString = cv.ToString
	}
	for _, k := range sortedKeys(t) {
		// quote an empty value like the other string values
		defaultVals = append(defaultVals, k+i.multiValueConfig.mapKeyValueSeparator()+cmp.Or(toString(t[k]), `""`))
	}
	return strings.Join(defaultVals, ", ")
}

func sortedKeys[T any](dict map[string]T) []string {
	keys := make([]string, 0, len(dict))
	for k := range dict {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
