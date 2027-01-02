package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Types with their own JSON. A pointer receiver counts for the elements of a
// slice, but not for the values of a map.
type (
	textLevel    uint8
	textPtrLevel uint8
	jsonRaw      string
	jsonPtr      struct{ s string }
	jsonList     []string
	plainByte    uint8
	named        interface{}
	point        struct{ X, Y int }
)

func (l textLevel) MarshalText() ([]byte, error) { return fmt.Appendf(nil, "<%d>", l), nil }

func (l *textPtrLevel) MarshalText() ([]byte, error) { return fmt.Appendf(nil, "level %d", *l), nil }

func (l *textPtrLevel) UnmarshalText(b []byte) error {
	_, err := fmt.Sscanf(string(b), "level %d", l)
	return err
}

func (r jsonRaw) MarshalJSON() ([]byte, error) {
	if r == "" {
		return nil, errors.New("no JSON")
	}
	return []byte(r), nil
}

func (l jsonList) MarshalJSON() ([]byte, error) { return []byte(l[0]), nil }

func (p *jsonPtr) MarshalJSON() ([]byte, error) { return json.Marshal(p.s) }

func (p *jsonPtr) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &p.s) }

// pointValue is a flag value for a type that JSON writes as an object.
type pointValue struct{ p *point }

func (pointValue) Create(v point, p *point, _ NoConfig) Value {
	*p = v
	return pointValue{p}
}

func (pointValue) ToString(p point) string { return fmt.Sprintf("%d/%d", p.X, p.Y) }
func (v pointValue) String() string        { return v.ToString(*v.p) }
func (v pointValue) Get() any              { return *v.p }

func (v pointValue) Set(s string) error {
	_, err := fmt.Sscanf(s, "%d/%d", &v.p.X, &v.p.Y)
	return err
}

func assertSerializedAsJSON[T any](t *testing.T, elems ...T) {
	t.Helper()
	// Serialize has no error to return, so without JSON there is only the prefix
	want, _ := json.Marshal(elems)
	assert.Equal(t, slPfx()+string(want), NewSliceBase[T, NoConfig, anyTextValue[T]](elems...).Serialize(), "%T", elems)

	var dict map[string]T
	for i, elem := range elems {
		if dict == nil {
			dict = map[string]T{}
		}
		dict[fmt.Sprintf("<%d>\"", i)] = elem
	}
	want, _ = json.Marshal(dict)
	assert.Equal(t, slPfx()+string(want), NewMapBase[T, NoConfig, anyTextValue[T]](dict).Serialize(), "%T", dict)
}

func TestSerializeIsJSON(t *testing.T) {
	one := 1
	assertSerializedAsJSON[string](t)
	assertSerializedAsJSON(t, "", "a,b", `"\/`, "\x00\b\f\n\r\t\v\x7f", "<&>\u2028\u2029", "é\ufffd😀")
	assertSerializedAsJSON(t, 0, -1, math.MaxInt)
	assertSerializedAsJSON[int8](t, -128, 127)
	assertSerializedAsJSON[uint64](t, 0, math.MaxUint64)
	assertSerializedAsJSON[uint8](t, 0, 128, 255)
	assertSerializedAsJSON[uintptr](t, 1)
	assertSerializedAsJSON(t, 0, 0.1, -1.5, 1e6, 1e20, 1e21, 1e-6, 1e-7, 1e-10, 1e100, math.Copysign(0, -1), math.MaxFloat64)
	assertSerializedAsJSON[float32](t, 0.1, 1e-7, 1e-6, 1e21, 16777216, math.MaxFloat32)
	assertSerializedAsJSON(t, true, false)
	assertSerializedAsJSON(t, time.Second)
	assertSerializedAsJSON(t, time.Unix(0, 1).UTC())
	assertSerializedAsJSON(t, &one, nil)
	assertSerializedAsJSON[any](t, 1, "a", 1.5, true, nil, &one, []byte("<"), []byte(nil), map[string]int(nil), json.Number("1e3"))
	assertSerializedAsJSON[named](t, "a", nil)
	assertSerializedAsJSON(t, json.Number("5"), "")
	assertSerializedAsJSON(t, json.Number("five"))
	assertSerializedAsJSON[plainByte](t, 1, 2)
	assertSerializedAsJSON[textLevel](t, 1, 2)
	assertSerializedAsJSON[textPtrLevel](t, 1, 2)
	assertSerializedAsJSON(t, new(textPtrLevel))
	assertSerializedAsJSON(t, []byte("a"), nil)
	assertSerializedAsJSON(t, net.IPv4(127, 0, 0, 1))
	assertSerializedAsJSON(t, 1+2i)

	// The versions of encoding/json differ in how they write invalid UTF-8.
	assert.Equal(t, slPfx()+"[\"a\ufffdb\"]", NewStringSlice("a\xffb").Serialize())

	for _, text := range []string{`1`, ` "<a>, \"b\"" `, ` null`, `-1.50E+3`, `true`, ``, `1 2`, `"a`, `"a" "b"`, `x`, `1,2`, `01`, `1.`, `.5`, `-`, `1e`, `+1`} {
		assertSerializedAsJSON(t, jsonRaw(text))
	}
}

// JSON writes these elements as an array or an object, which the parser of an
// element can't read, so they are written as the text that it can.
func TestSerializeNestedElement(t *testing.T) {
	want := []point{{1, 2}, {3, 4}}
	list := NewSliceBase[point, NoConfig, pointValue](want...)
	assert.Equal(t, slPfx()+`["1/2","3/4"]`, list.Serialize())
	got := NewSliceBase[point, NoConfig, pointValue]()
	require.NoError(t, got.Set(list.Serialize()))
	assert.Equal(t, want, got.Value())

	dict := NewMapBase[point, NoConfig, pointValue](map[string]point{"b": {3, 4}, "a": {1, 2}})
	assert.Equal(t, slPfx()+`{"a":"1/2","b":"3/4"}`, dict.Serialize())
	gotDict := NewMapBase[point, NoConfig, pointValue](nil)
	require.NoError(t, gotDict.Set(dict.Serialize()))
	assert.Equal(t, dict.Value(), gotDict.Value())
	require.Error(t, gotDict.Set(slPfx()+`{"a":"one"}`))
	require.Error(t, gotDict.Set(slPfx()+`{"a":"\q"}`))
	assert.Equal(t, dict.Value(), gotDict.Value())

	assert.Equal(t, slPfx()+`["",""]`, NewSliceBase[any, NoConfig, anyTextValue[any]]([]int{}, [1]int{}).Serialize())
	assert.Equal(t, slPfx()+`[""]`, NewSliceBase[jsonRaw, NoConfig, anyTextValue[jsonRaw]](` {"a": 1}`).Serialize())
}

func assertSetAsJSON[T any](t *testing.T, texts ...string) {
	t.Helper()
	for _, text := range texts {
		var want map[string]T
		wantErr := json.Unmarshal([]byte(text), &want)

		dict := NewMapBase[T, NoConfig, anyTextValue[T]](nil)
		err := dict.Set(slPfx() + text)
		if wantErr != nil {
			require.ErrorContains(t, err, fmt.Sprintf("could not parse serialized map value %q: ", text), "%T", want)
			continue
		}
		require.NoError(t, err, "%T %s", want, text)
		assert.Equal(t, want, dict.Value(), text)
	}
}

func TestMapFlagSerializedIsJSON(t *testing.T) {
	scalars := []string{
		`null`, ` null `, `{}`, ` { } `, `{"a":null}`, `{"a":"b"}`, `{"a":""}`, `{"a":5}`, `{"a":-5}`, `{"a":-0}`, `{"a":300}`,
		`{"a":1.5}`, `{"a":1e2}`, `{"a":1e400}`, `{"a":true}`, `{"a":false}`, `{"a":"5"}`, `{"a":"AQI="}`, `{"a":"level 7"}`,
		"{ \"b\" :\t2 ,\r\n\"a\": 1 , \"a\" :3}", `{"a:\",":1,"\u00e9\n\\":2}`,
		``, `x`, `[]`, `"a"`, `5`, `{`, `}`, `{"a"}`, `{"a":}`, `{"a":1,}`, `{,}`, `{"a":1 2}`, `{"a":1 "b":2}`, `{"a":"b" 1}`,
		`{"a" 1}`, `{a:1}`, `{1:1}`, `{"a:1}`, `{"a":"b}`, `{"a":"\q"}`, `{"\q":1}`, `{"a":x}`, `{"a":01}`, `{"a":0x1}`, `{"a":NaN}`, `{[]:1}`,
	}
	assertSetAsJSON[string](t, scalars...)
	assertSetAsJSON[int8](t, scalars...)
	assertSetAsJSON[uint8](t, scalars...)
	assertSetAsJSON[float32](t, scalars...)
	assertSetAsJSON[float64](t, scalars...)
	assertSetAsJSON[bool](t, scalars...)
	assertSetAsJSON[*int](t, `{"a":5,"b":null}`)
	assertSetAsJSON[any](t, scalars...)
	assertSetAsJSON[json.Number](t, scalars...)
	assertSetAsJSON[[]byte](t, `{"a":"AQI=","b":null}`, `{"a":5}`)
	assertSetAsJSON[textPtrLevel](t, `{"a":"level 7"}`, `{"a":7}`, `{"a":null}`)
	assertSetAsJSON[jsonPtr](t, `{"a":"b"}`, `{"a":"\ud83d\ude00"}`)
	assertSetAsJSON[time.Time](t, `{"a":"2006-01-02T15:04:05Z"}`)

	// not flat
	for _, text := range []string{`{"a":[1]}`, `{"a":{"b":1}}`} {
		require.ErrorContains(t, NewMapBase[any, NoConfig, anyTextValue[any]](nil).Set(slPfx()+text), "is not a scalar")
	}
}

// A list in a map source can have a JSON of its own.
func TestMapValueSourceMarshalers(t *testing.T) {
	for _, tt := range []struct {
		name  string
		value any
		want  string
	}{
		{"JSON array", jsonList{` [ "a, <b>" , 2 ] `}, slPfx() + `["a, \u003cb\u003e",2]`},
		{"JSON object", jsonList{`{}`}, "[{}]"},
		{"text", net.IPv4(127, 0, 0, 1), "127.0.0.1"},
		{"elements with a text", []textLevel{1}, slPfx() + `["\u003c1\u003e"]`},
		{"nested", []any{1, []int{2}}, "[1 [2]]"},
		{"bytes", []byte("a"), slPfx() + "[97]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := NewMapValueSource("k", NewMapSource("m", map[any]any{"k": tt.value})).Lookup()
			assert.True(t, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

// strconv.Unquote rejects surrogates and "\/", which JSON allows.
func TestMapValueSourceStringEscapes(t *testing.T) {
	raw := json.RawMessage(`[
		"backup-\ud83d\uDE80.zip", "a,b", "\\ud83d\\ude80", "\uD800\uDF48\ud83d\ude80",
		"\udcff.txt", "\ud83d\ud83d\ude80\ud83d\u0041",
		"a\/b", "a\\/b", "a\\\/b"
	]`)
	f := &StringSliceFlag{Name: "files", Sources: mapSourceValue(raw)}
	require.NoError(t, f.PreParse())
	require.NoError(t, f.PostParse())
	assert.Equal(t, []string{
		"backup-🚀.zip", "a,b", `\ud83d\ude80`, "𐍈🚀",
		"\ufffd.txt", "\ufffd🚀\ufffdA",
		"a/b", `a\/b`, `a\/b`,
	}, f.Get())
}

// JSON has no form for these floats, so they are written as text.
func TestMapFlagSerializedNotFinite(t *testing.T) {
	dict := NewMapBase[float64, NoConfig, floatValue[float64]](map[string]float64{"a": math.Inf(1), "b": math.Inf(-1), "c": 1.5, "d": math.NaN()})
	assert.Equal(t, slPfx()+`{"a":"+Inf","b":"-Inf","c":1.5,"d":"NaN"}`, dict.Serialize())

	got := NewMapBase[float64, NoConfig, floatValue[float64]](nil)
	require.NoError(t, got.Set(dict.Serialize()))
	assert.True(t, math.IsNaN(got.Value()["d"]))
	delete(got.Value(), "d")
	assert.Equal(t, map[string]float64{"a": math.Inf(1), "b": math.Inf(-1), "c": 1.5}, got.Value())
}

// Serialize writes any list of bytes in base64.
func TestSliceFlagSerializedBytes(t *testing.T) {
	list := NewSliceBase[plainByte, NoConfig, anyTextValue[plainByte]](1, 2)
	assert.Equal(t, slPfx()+`"AQI="`, list.Serialize())

	got := NewSliceBase[plainByte, NoConfig, anyTextValue[plainByte]]()
	require.NoError(t, got.Set(list.Serialize()))
	assert.Equal(t, []plainByte{1, 2}, got.Value())
}

// The parser of an element of an interface type can return nil.
func TestNilElement(t *testing.T) {
	list := NewSliceBase[any, NoConfig, anyTextValue[any]]()
	require.NoError(t, list.Set("null"))
	assert.Equal(t, []any{nil}, list.Value())

	dict := NewMapBase[any, NoConfig, anyTextValue[any]](nil)
	require.NoError(t, dict.Set("a=null"))
	assert.Equal(t, map[string]any{"a": nil}, dict.Value())

	arg := &ArgumentBase[any, NoConfig, anyTextValue[any]]{Name: "arg", Value: 1}
	_, err := arg.Parse([]string{"null"})
	require.NoError(t, err)
	assert.Nil(t, arg.Get())

	args := &ArgumentsBase[any, NoConfig, anyTextValue[any]]{Name: "args", Max: -1}
	_, err = args.Parse([]string{"null"})
	require.NoError(t, err)
	assert.Equal(t, []any{nil}, args.Get())
}
