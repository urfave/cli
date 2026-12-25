package cli

import (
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

// EnvValueSource is to specifically detect env sources when
// printing help text
type EnvValueSource interface {
	IsFromEnv() bool
	Key() string
}

// rawValueSource is implemented by sources whose values are already
// typed, such as map sources, as opposed to text input such as
// environment variables or files. Lookup flattens a typed value to
// text, which loses the distinction: a typed number is a value, not
// digits to be re-read in another base or format.
type rawValueSource interface {
	// lookupRaw returns the underlying typed value and whether it
	// was found
	lookupRaw() (any, bool)
}

// textAndRawValueSource is implemented by sources that can report a
// value's text form and its underlying typed form from a single
// lookup. Callers that need both must use this instead of calling
// Lookup and lookupRaw separately: a source is not required to
// return the same value twice, so two lookups could observe two
// different values.
type textAndRawValueSource interface {
	// lookupTextAndRaw returns the text form, the underlying typed
	// value (nil when the source carries no typed value), and
	// whether a value was found, all from one lookup
	lookupTextAndRaw() (string, any, bool)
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

// lookupTextAndRaw resolves the chain in order, like Lookup, and
// carries the typed value of whichever element resolved, so a typed
// value stays typed when it sits behind one or more nested chains.
// Each element is looked up at most once.
func (vsc *ValueSourceChain) lookupTextAndRaw() (string, any, bool) {
	for _, src := range vsc.Chain {
		if rs, ok := src.(textAndRawValueSource); ok {
			if text, raw, found := rs.lookupTextAndRaw(); found {
				return text, raw, true
			}
			continue
		}
		if text, found := src.Lookup(); found {
			return text, nil, true
		}
	}

	return "", nil, false
}

func (vsc *ValueSourceChain) LookupWithSource() (string, ValueSource, bool) {
	for _, src := range vsc.Chain {
		if value, found := src.Lookup(); found {
			return value, src, true
		}
	}

	return "", nil, false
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

// lookupRaw returns the value behind the key in its original typed
// form, before Lookup flattens it to text
func (mvs *mapValueSource) lookupRaw() (any, bool) {
	v, ok := mvs.ms.Lookup(mvs.key)
	if !ok || v == nil {
		return nil, false
	}
	return v, true
}

// lookupTextAndRaw performs a single map lookup and derives both
// the text form and the typed value from that one result
func (mvs *mapValueSource) lookupTextAndRaw() (string, any, bool) {
	v, ok := mvs.ms.Lookup(mvs.key)
	// A key without a value, such as "port:" in YAML, has nothing to parse.
	if !ok || v == nil {
		return "", nil, false
	}
	text, ok := mapValueText(v)
	if !ok {
		return "", nil, false
	}
	return text, v, true
}

// mapValueText flattens a typed map value to the text form a flag
// parses, as Lookup has always done; ok is false for a value that
// has nothing to parse, such as a nil pointer
func mapValueText(v any) (string, bool) {
	// A slice flag parses a serialized list without splitting it, so the value
	// keeps its own separators (a comma inside an element, or a custom
	// SliceFlagSeparator) instead of arriving as Go's "[a b]" formatting.
	// Only a list of scalars has a form a flag can decode: a []byte marshals to
	// a string and a slice of structs to objects, and both would carry the
	// internal prefix into a flag that cannot strip it.
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer && rv.IsNil() {
		return "", false
	}
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		if b, err := marshalList(v); err == nil {
			if _, err := serializedListElements(string(b)); err == nil {
				return slPfx() + string(b), true
			}
		}
	}

	// encoding/json decodes numbers as float64; %+v would print 1000000 as
	// "1e+06", which integer flags cannot parse.
	switch f := v.(type) {
	case float64:
		return strconv.FormatFloat(f, 'f', -1, 64), true
	case float32:
		return strconv.FormatFloat(float64(f), 'f', -1, 32), true
	case time.Time:
		return f.Format(time.RFC3339Nano), true
	}

	return fmt.Sprintf("%+v", v), true
}

func (mvs *mapValueSource) String() string {
	return fmt.Sprintf("key %[1]q from %[2]s", mvs.key, mvs.ms.String())
}

func (mvs *mapValueSource) GoString() string {
	return fmt.Sprintf("&mapValueSource{key:%[1]q, src:%[2]s}", mvs.key, mvs.ms.GoString())
}

func (mvs *mapValueSource) Lookup() (string, bool) {
	v, ok := mvs.ms.Lookup(mvs.key)
	// A key without a value, such as "port:" in YAML, has nothing to parse.
	if !ok || v == nil {
		return "", false
	}

	return mapValueText(v)
}
