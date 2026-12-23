package cli

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// ValueSource is a source which can be used to look up a value,
// typically for use with a cli.Flag
type ValueSource interface {
	fmt.Stringer
	fmt.GoStringer

	// Lookup returns the value from the source and if it was found
	// or returns an empty string and false
	Lookup() (string, bool)
}

// numberSource is implemented by sources that can tell a number from text.
type numberSource interface {
	// lookupNumber is Lookup, but returns a number in its serialized form.
	lookupNumber() (string, bool)
}

// lookupNumber looks src up for a flag that reads serialized numbers.
func lookupNumber(src ValueSource) (string, bool) {
	if s, ok := src.(numberSource); ok {
		return s.lookupNumber()
	}
	return src.Lookup()
}

// EnvValueSource is to specifically detect env sources when
// printing help text
type EnvValueSource interface {
	IsFromEnv() bool
	Key() string
}

// MapSource is a source which can be used to look up a value
// based on a key
// typically for use with a cli.Flag
type MapSource interface {
	fmt.Stringer
	fmt.GoStringer

	// Lookup returns the value from the source based on key
	// and if it was found
	// or returns an empty string and false
	Lookup(string) (any, bool)
}

// ValueSourceChain contains an ordered series of ValueSource that
// allows for lookup where the first ValueSource to resolve is
// returned
type ValueSourceChain struct {
	Chain []ValueSource
}

func NewValueSourceChain(src ...ValueSource) ValueSourceChain {
	return ValueSourceChain{
		Chain: src,
	}
}

func (vsc *ValueSourceChain) Append(other ValueSourceChain) {
	vsc.Chain = append(vsc.Chain, other.Chain...)
}

func (vsc *ValueSourceChain) EnvKeys() []string {
	vals := []string{}

	for _, src := range vsc.Chain {
		if v, ok := src.(EnvValueSource); ok && v.IsFromEnv() {
			vals = append(vals, v.Key())
		}
	}

	return vals
}

func (vsc *ValueSourceChain) String() string {
	s := []string{}

	for _, vs := range vsc.Chain {
		s = append(s, vs.String())
	}

	return strings.Join(s, ",")
}

func (vsc *ValueSourceChain) GoString() string {
	s := []string{}

	for _, vs := range vsc.Chain {
		s = append(s, vs.GoString())
	}

	return fmt.Sprintf("&ValueSourceChain{Chain:{%[1]s}}", strings.Join(s, ","))
}

func (vsc *ValueSourceChain) Lookup() (string, bool) {
	s, _, ok := vsc.LookupWithSource()
	return s, ok
}

func (vsc *ValueSourceChain) LookupWithSource() (string, ValueSource, bool) {
	for _, src := range vsc.Chain {
		if value, found := src.Lookup(); found {
			return value, src, true
		}
	}

	return "", nil, false
}

func (vsc *ValueSourceChain) lookupNumber() (string, bool) {
	for _, src := range vsc.Chain {
		if value, found := lookupNumber(src); found {
			return value, true
		}
	}
	return "", false
}

// envVarValueSource encapsulates a ValueSource from an environment variable
type envVarValueSource struct {
	key string
}

func (e *envVarValueSource) Lookup() (string, bool) {
	return os.LookupEnv(strings.TrimSpace(e.key))
}

func (e *envVarValueSource) IsFromEnv() bool {
	return true
}

func (e *envVarValueSource) Key() string {
	return e.key
}

func (e *envVarValueSource) String() string { return fmt.Sprintf("environment variable %[1]q", e.key) }

func (e *envVarValueSource) GoString() string {
	return fmt.Sprintf("&envVarValueSource{Key:%[1]q}", e.key)
}

func EnvVar(key string) ValueSource {
	return &envVarValueSource{
		key: key,
	}
}

// EnvVars is a helper function to encapsulate a number of
// envVarValueSource together as a ValueSourceChain
func EnvVars(keys ...string) ValueSourceChain {
	vsc := ValueSourceChain{Chain: []ValueSource{}}

	for _, key := range keys {
		vsc.Chain = append(vsc.Chain, EnvVar(key))
	}

	return vsc
}

// fileValueSource encapsulates a ValueSource from a file
type fileValueSource struct {
	Path string
}

func (f *fileValueSource) Lookup() (string, bool) {
	data, err := os.ReadFile(f.Path)
	return string(data), err == nil
}

func (f *fileValueSource) String() string { return fmt.Sprintf("file %[1]q", f.Path) }
func (f *fileValueSource) GoString() string {
	return fmt.Sprintf("&fileValueSource{Path:%[1]q}", f.Path)
}

func File(path string) ValueSource {
	return &fileValueSource{Path: path}
}

// Files is a helper function to encapsulate a number of
// fileValueSource together as a ValueSourceChain
func Files(paths ...string) ValueSourceChain {
	vsc := ValueSourceChain{Chain: []ValueSource{}}

	for _, path := range paths {
		vsc.Chain = append(vsc.Chain, File(path))
	}

	return vsc
}

type mapSource struct {
	name string
	m    map[any]any
}

func NewMapSource(name string, m map[any]any) MapSource {
	return &mapSource{
		name: name,
		m:    m,
	}
}

func (ms *mapSource) String() string { return fmt.Sprintf("map source %[1]q", ms.name) }
func (ms *mapSource) GoString() string {
	return fmt.Sprintf("&mapSource{name:%[1]q}", ms.name)
}

// Lookup returns a value from the map source. The lookup name may be a dot-separated path into the map.
// If that is the case, it will recursively traverse the map based on the '.' delimited sections to find
// a nested value for the key.
func (ms *mapSource) Lookup(name string) (any, bool) {
	if name == "" {
		return nil, false
	}

	var node any = ms.m
	for section := range strings.SplitSeq(name, ".") {
		var ok bool
		switch m := node.(type) {
		case map[any]any:
			node, ok = m[section]
		case map[string]any:
			node, ok = m[section]
		default:
			// Other map types, such as map[string]int. Read just this entry
			// without copying the section.
			rv, key := reflect.ValueOf(node), reflect.ValueOf(section)
			if rv.Kind() != reflect.Map || !key.CanConvert(rv.Type().Key()) {
				return nil, false
			}
			entry := rv.MapIndex(key.Convert(rv.Type().Key()))
			if ok = entry.IsValid(); ok {
				node = entry.Interface()
			}
		}
		if !ok {
			return nil, false
		}
	}
	return node, true
}

type mapValueSource struct {
	key string
	ms  MapSource
}

func NewMapValueSource(key string, ms MapSource) ValueSource {
	return &mapValueSource{
		key: key,
		ms:  ms,
	}
}

func (mvs *mapValueSource) String() string {
	return fmt.Sprintf("key %[1]q from %[2]s", mvs.key, mvs.ms.String())
}

func (mvs *mapValueSource) GoString() string {
	return fmt.Sprintf("&mapValueSource{key:%[1]q, src:%[2]s}", mvs.key, mvs.ms.GoString())
}

// losesMethod reports whether ptr implements T but elem, the value it points to,
// does not.
func losesMethod[T any](ptr, elem any) bool {
	_, ptrOK := ptr.(T)
	_, elemOK := elem.(T)
	return ptrOK && !elemOK
}

func (mvs *mapValueSource) Lookup() (string, bool) {
	v, ok := mvs.value()
	if !ok {
		return "", false
	}
	return mapValueText(v), true
}

func (mvs *mapValueSource) lookupNumber() (string, bool) {
	v, ok := mvs.value()
	if !ok {
		return "", false
	}
	if number, ok := serializeNumber(v); ok {
		return number, true
	}
	return mapValueText(v), true
}

// value returns the value of the key, or false if it has none.
func (mvs *mapValueSource) value() (any, bool) {
	v, ok := mvs.ms.Lookup(mvs.key)

	// An optional field, such as a *int, holds the value it points to; %+v
	// would print its address. A pointer that %+v prints with a method its value
	// lacks, such as *url.URL, is left as it is. A pointer that only leads back
	// to itself has no value.
	rv := reflect.ValueOf(v)
	if isEndless(rv) {
		return nil, false
	}
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, false
		}
		elem := rv.Elem().Interface()
		if losesMethod[fmt.Formatter](v, elem) || losesMethod[error](v, elem) || losesMethod[fmt.Stringer](v, elem) {
			break
		}
		v, rv = elem, reflect.ValueOf(elem)
	}

	// A key without a value, such as "port:" in YAML, has nothing to parse.
	if !ok || v == nil {
		return nil, false
	}
	k, _ := kindOf(v)
	if (k == kindSlice || k == kindMap) && rv.IsNil() {
		return nil, false
	}
	return v, true
}

// mapValueText returns the text that a flag parses for v, a value of a map source.
func mapValueText(v any) string {
	rv := reflect.ValueOf(v)
	k, _ := kindOf(v)

	// A slice flag parses a serialized list without splitting it, so the value
	// keeps its own separators (a comma inside an element, or a custom
	// SliceFlagSeparator) instead of arriving as Go's "[a b]" formatting.
	// Only a list of scalars has a form a flag can decode: a slice of structs
	// marshals to objects, which would carry the internal prefix into a flag
	// that cannot strip it. A []byte marshals to a string; see below.
	var withNull string
	if k == kindSlice || k == kindArray {
		if text, err := serializeList(v, nil); err == nil {
			switch _, err := splitList(text); {
			case err == nil:
				return slPfx() + text
			case errors.Is(err, errNullElement):
				withNull = slPfx() + text
			}
		}
	}

	switch f := v.(type) {
	case time.Time:
		return f.Format(time.RFC3339Nano)
	case fmt.Formatter, fmt.Stringer, error:
		// Respect a custom representation even on a named float type.
	default:
		// encoding/json decodes numbers as float64; %+v would print 1000000 as
		// "1e+06", which integer flags cannot parse.
		if rv.CanFloat() {
			return strconv.FormatFloat(rv.Float(), 'f', -1, rv.Type().Bits())
		}
		// JSON has a []byte as one base64 string, but it is a list like any
		// other.
		if isBytes(rv) {
			text, _ := serializeElements(rv, nil) // a byte is always a number
			return slPfx() + text
		}
		// Lookup can't return an error, so the flag reports the null element.
		if withNull != "" {
			return withNull
		}
	}

	return fmt.Sprintf("%+v", v)
}
