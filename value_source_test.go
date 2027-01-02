package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValueSourceString(t *testing.T) {
	empty := NewValueSourceChain()
	chain := NewValueSourceChain(EnvVar("foo"), File("/dev/null"))

	tests := []struct {
		name         string
		source       ValueSource
		wantString   string
		wantGoString string
	}{
		{"env", EnvVar("foo"), `environment variable "foo"`, `&envVarValueSource{Key:"foo"}`},
		{"file", File("/dev/null"), `file "/dev/null"`, `&fileValueSource{Path:"/dev/null"}`},
		{
			"map", NewMapValueSource("bar", NewMapSource("test", nil)),
			`key "bar" from map source "test"`,
			`&mapValueSource{key:"bar", src:&mapSource{name:"test"}}`,
		},
		{"zero chain", &ValueSourceChain{}, "", "&ValueSourceChain{Chain:{}}"},
		{"empty chain", &empty, "", "&ValueSourceChain{Chain:{}}"},
		{
			"chain", &chain,
			`environment variable "foo",file "/dev/null"`,
			`&ValueSourceChain{Chain:{&envVarValueSource{Key:"foo"},&fileValueSource{Path:"/dev/null"}}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantString, tt.source.String())
			assert.Equal(t, tt.wantGoString, tt.source.GoString())
		})
	}
}

func TestValueSourceLookup(t *testing.T) {
	t.Setenv("APP_SET", "from env")
	t.Setenv("APP_EMPTY", "")
	missing := filepath.Join(t.TempDir(), "missing")
	existing := filepath.Join(t.TempDir(), "existing")
	require.NoError(t, os.WriteFile(existing, []byte("from file\n"), 0o600))

	tests := []struct {
		name       string
		chain      ValueSourceChain
		want       string
		wantSource ValueSource
	}{
		{name: "empty chain"},
		{name: "nothing found", chain: NewValueSourceChain(EnvVar("APP_UNSET"), File(missing))},
		{name: "env", chain: EnvVars("APP_UNSET", "APP_SET", "APP_EMPTY"), want: "from env", wantSource: EnvVar("APP_SET")},
		{name: "env name with spaces", chain: EnvVars(" APP_SET "), want: "from env", wantSource: EnvVar(" APP_SET ")},
		{name: "empty env", chain: EnvVars("APP_EMPTY", "APP_SET"), wantSource: EnvVar("APP_EMPTY")},
		{name: "file", chain: Files(missing, existing), want: "from file\n", wantSource: File(existing)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, source, ok := tt.chain.LookupWithSource()
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantSource, source)
			assert.Equal(t, tt.wantSource != nil, ok)

			got, ok = tt.chain.Lookup()
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantSource != nil, ok)
		})
	}
}

func TestValueSourceChainEnvKeys(t *testing.T) {
	var chain ValueSourceChain
	assert.Empty(t, chain.EnvKeys())

	chain = NewValueSourceChain(File("hello"))
	chain.Append(EnvVars("foo", "bar"))
	assert.Equal(t, []string{"foo", "bar"}, chain.EnvKeys())
}

// The help hint for a file, which FlagFileHinter offers to custom stringers.
func TestValueSourceFileHint(t *testing.T) {
	assert.Empty(t, FlagFileHinter("", ""))
	assert.Equal(t, " [/tmp/foo.txt]", FlagFileHinter("/tmp/foo.txt", ""))
	assert.Equal(t, "foo", FlagFileHinter("", "foo"))
	assert.Equal(t, "bar [/tmp/foo.txt]", FlagFileHinter("/tmp/foo.txt", "bar"))
}

// A file usually ends in a newline. Only a string can contain it, so other
// types drop it.
func TestValueSourceFileTrailingNewline(t *testing.T) {
	file := func(content string) ValueSourceChain {
		path := filepath.Join(t.TempDir(), "value")
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		return Files(path)
	}
	dateOnly := TimestampConfig{Layouts: []string{time.DateOnly}}

	tests := []struct {
		name string
		flag Flag
		want any
	}{
		{"int", &IntFlag{Name: "f", Sources: file("8080\n")}, 8080},
		{"uint", &UintFlag{Name: "f", Sources: file("8080\r\n")}, uint(8080)},
		{"float", &FloatFlag{Name: "f", Sources: file("1.5\n")}, 1.5},
		{"bool", &BoolFlag{Name: "f", Sources: file("true\n")}, true},
		{"bool with inverse", &BoolWithInverseFlag{Name: "f", Sources: file("true\n")}, true},
		{"duration", &DurationFlag{Name: "f", Sources: file("5s\n")}, 5 * time.Second},
		{
			"timestamp", &TimestampFlag{Name: "f", Config: dateOnly, Sources: file("2024-03-15\n")},
			time.Date(2024, time.March, 15, 0, 0, 0, 0, time.UTC),
		},
		{"string", &StringFlag{Name: "f", Sources: file("secret\n")}, "secret\n"},
		{"string with TrimSpace", &StringFlag{Name: "f", Config: StringConfig{TrimSpace: true}, Sources: file("secret\n")}, "secret"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tt.flag}}
			mustRun(t, cmd)
			assert.Equal(t, tt.want, cmd.Value("f"))
		})
	}
}

// An empty file is skipped like an empty environment variable.
func TestValueSourceFileEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "port")
	require.NoError(t, os.WriteFile(path, nil, 0o600))

	_, err := run(t, &Command{Flags: []Flag{&IntFlag{Name: "port", Required: true, Sources: Files(path)}}})
	assert.EqualError(t, err, `Required flag "port" not set`)
}

// A file that holds only a newline is skipped like an empty one for a number, a
// number slice or a map. A string slice keeps it.
func TestValueSourceFileBlank(t *testing.T) {
	path := filepath.Join(t.TempDir(), "value")
	require.NoError(t, os.WriteFile(path, []byte("\n"), 0o600))
	src := Files(path)

	tests := []struct {
		name string
		flag Flag
		want any
	}{
		{"int", &IntFlag{Name: "f", Value: 1, Sources: src}, 1},
		{"int slice", &IntSliceFlag{Name: "f", Value: []int{1}, Sources: src}, []int{1}},
		{"uint slice", &UintSliceFlag{Name: "f", Value: []uint{1}, Sources: src}, []uint{1}},
		{"float slice", &FloatSliceFlag{Name: "f", Value: []float64{1}, Sources: src}, []float64{1}},
		{"string map", &StringMapFlag{Name: "f", Value: map[string]string{"a": "b"}, Sources: src}, map[string]string{"a": "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tt.flag}}
			mustRun(t, cmd)
			assert.Equal(t, tt.want, cmd.Value("f"))
			assert.False(t, cmd.IsSet("f"))
		})
	}

	t.Run("does not hide a later source", func(t *testing.T) {
		t.Setenv("APP_FLAG", "8080")
		later := NewValueSourceChain(File(path), EnvVar("APP_FLAG"))
		cmd := &Command{Flags: []Flag{&IntSliceFlag{Name: "f", Value: []int{80}, Sources: later}}}
		mustRun(t, cmd)
		assert.Equal(t, []int{8080}, cmd.IntSlice("f"))
	})

	t.Run("string slice", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{&StringSliceFlag{Name: "f", Value: []string{"a"}, Sources: src}}}
		mustRun(t, cmd)
		assert.Equal(t, []string{"\n"}, cmd.StringSlice("f"))
	})

	t.Run("custom parsers", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{
			&FlagBase[[]byte, NoConfig, anyTextValue[[]byte]]{Name: "slice", Sources: src},
			&FlagBase[map[string]int, NoConfig, anyTextValue[map[string]int]]{Name: "map", Sources: src},
		}}
		mustRun(t, cmd)
		assert.True(t, cmd.IsSet("slice"))
		assert.True(t, cmd.IsSet("map"))
	})
}

// anyTextValue is a custom value that accepts any text, even only whitespace.
type anyTextValue[T any] struct{ dest *T }

func (anyTextValue[T]) Create(_ T, p *T, _ NoConfig) Value { return anyTextValue[T]{p} }
func (anyTextValue[T]) ToString(T) string                  { return "" }
func (anyTextValue[T]) String() string                     { return "" }
func (anyTextValue[T]) Set(string) error                   { return nil }
func (v anyTextValue[T]) Get() any                         { return *v.dest }

// The newline at the end of a file with one number per line does not add an
// empty number.
func TestValueSourceFileNumberPerLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ports")
	require.NoError(t, os.WriteFile(path, []byte("80\n443\n"), 0o600))

	cmd := &Command{
		SliceFlagSeparator: "\n",
		Flags:              []Flag{&IntSliceFlag{Name: "ports", Sources: Files(path)}},
	}
	mustRun(t, cmd)
	assert.Equal(t, []int{80, 443}, cmd.IntSlice("ports"))
}

// Nor does it add an empty string. Other white space is part of a string.
func TestValueSourceFileStringPerLine(t *testing.T) {
	for content, want := range map[string][]string{
		"a\n b \n": {"a", " b "},
		"a\nb":     {"a", "b"},
		"a\n\n":    {"a", ""},
		"\n":       {},
	} {
		t.Run(content, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "names")
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

			cmd := &Command{SliceFlagSeparator: "\n", Flags: []Flag{&StringSliceFlag{Name: "names", Sources: Files(path)}}}
			mustRun(t, cmd)
			assert.Equal(t, want, cmd.StringSlice("names"))
			assert.Equal(t, len(want) > 0, cmd.IsSet("names"))
		})
	}
}

// Nor does it add an empty pair to a map. Other white space is part of a value.
func TestValueSourceFilePairPerLine(t *testing.T) {
	tests := []struct {
		name    string
		cmd     Command
		content string
		want    map[string]string
		wantErr string
	}{
		{name: "newline", cmd: Command{SliceFlagSeparator: "\n"}, content: "a=1\nb= 2 \n", want: map[string]string{"a": "1", "b": " 2 "}},
		{name: "no newline at the end", cmd: Command{SliceFlagSeparator: "\n"}, content: "a=1\nb=2", want: map[string]string{"a": "1", "b": "2"}},
		{name: "empty line at the end", cmd: Command{SliceFlagSeparator: "\n"}, content: "a=1\n\n", wantErr: `item "" is missing separator "="`},
		{name: "default separator", content: "a=1,b=2\n", want: map[string]string{"a": "1", "b": "2\n"}},
		{name: "separator that is no white space", cmd: Command{SliceFlagSeparator: ";"}, content: "a=1;", wantErr: `item "" is missing separator "="`},
		{name: "no separator", cmd: Command{SliceFlagSeparator: "\n", DisableSliceFlagSeparator: true}, content: "a=1\n", want: map[string]string{"a": "1\n"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "labels")
			require.NoError(t, os.WriteFile(path, []byte(tt.content), 0o600))

			cmd := tt.cmd
			cmd.Flags = []Flag{&StringMapFlag{Name: "labels", Sources: Files(path)}}
			_, err := run(t, &cmd)
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, cmd.StringMap("labels"))
		})
	}
}

func TestValueSourceMapLookup(t *testing.T) {
	type name string
	config := map[any]any{
		"port":  8080,
		"typed": map[string]map[name]int{"ports": {"http": 80}},
		"anys":  map[any]int{"port": 9090},
		"codes": map[int]string{1: "one"},
		"server": map[any]any{
			"name": "web",
			"tls":  map[string]any{"port": 443, "cert": nil, "keys": map[any]any{"main": "k1"}},
		},
	}
	tests := []struct {
		name   string
		config map[any]any
		key    string
		want   any
		wantOK bool
	}{
		{name: "nil map, empty key"},
		{name: "nil map", key: "port"},
		{name: "empty map, empty key", config: map[any]any{}},
		{name: "empty map", config: map[any]any{}, key: "port"},
		{name: "empty key", config: config},
		{name: "empty first section", config: config, key: ".port"},
		{name: "missing key", config: config, key: "host"},
		{name: "first level", config: config, key: "port", want: 8080, wantOK: true},
		{name: "map[any]any", config: config, key: "server.name", want: "web", wantOK: true},
		{name: "missing in map[any]any", config: config, key: "server.host"},
		{name: "map[string]any", config: config, key: "server.tls.port", want: 443, wantOK: true},
		{name: "missing in map[string]any", config: config, key: "server.tls.host"},
		{name: "map in map[string]any", config: config, key: "server.tls.keys.main", want: "k1", wantOK: true},
		{name: "map of another type", config: config, key: "typed.ports.http", want: 80, wantOK: true},
		{name: "missing in a map of another type", config: config, key: "typed.ports.https"},
		{name: "below a value in a map of another type", config: config, key: "typed.ports.http.x"},
		{name: "map[any]int", config: config, key: "anys.port", want: 9090, wantOK: true},
		{name: "map without string keys", config: config, key: "codes.1"},
		{name: "nil value", config: config, key: "server.tls.cert", wantOK: true},
		{name: "below a value", config: config, key: "server.name.first"},
		{name: "below a missing key", config: config, key: "server.host.name"},
		{name: "below a nil value", config: config, key: "server.tls.cert.path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := NewMapSource("config", tt.config).Lookup(tt.key)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantOK, ok)
		})
	}
}

func BenchmarkMapSourceLookup(b *testing.B) {
	for _, size := range []int{1, 10, 100} {
		b.Run(fmt.Sprintf("keys=%d", size), func(b *testing.B) {
			server := map[string]any{"port": 8080}
			for i := 1; i < size; i++ {
				server[fmt.Sprint(i)] = i
			}
			source := NewMapSource("config", map[any]any{"server": server})

			b.ReportAllocs()
			for b.Loop() {
				if value, ok := source.Lookup("server.port"); !ok || value != 8080 {
					b.Fatalf("got (%v, %t), want (8080, true)", value, ok)
				}
			}
		})
	}
}

// mapSourceValue returns the sources of a flag whose value is v in a map
// source.
func mapSourceValue(v any) ValueSourceChain {
	return NewValueSourceChain(NewMapValueSource("key", NewMapSource("config", map[any]any{"key": v})))
}

// Named float types that format themselves.
type (
	formatterFloat float32
	stringerFloat  float64
	errorFloat     float64
)

func (formatterFloat) Format(s fmt.State, _ rune) { fmt.Fprint(s, "formatter") }
func (stringerFloat) String() string              { return "stringer" }
func (errorFloat) Error() string                  { return "error" }

type formattedBytes []byte

func (formattedBytes) String() string { return "5,6" }

func TestValueSourceMapValue(t *testing.T) {
	// A slice flag gets its elements in a serialized form, which must keep them.
	tricky := []string{"a,b", `he said "hi"`, `back\slash`, "emoji 🎉", "", "[brackets]", "line\nbreak", "tab\there"}
	type point struct{ X int }
	type percentiles []uint8
	type limit float64
	type ratio float32

	tests := []struct {
		name string
		flag Flag
		want any
	}{
		// encoding/json decodes every number into a float64, which fmt prints
		// with an exponent from 1e+06 on.
		{"float64 to int", &IntFlag{Name: "f", Sources: mapSourceValue(float64(1000000))}, 1000000},
		{"float64 to int64", &Int64Flag{Name: "f", Sources: mapSourceValue(float64(123456789))}, int64(123456789)},
		{"float64 to uint", &UintFlag{Name: "f", Sources: mapSourceValue(float64(123456789))}, uint(123456789)},
		{"float64 to string", &StringFlag{Name: "f", Sources: mapSourceValue(float64(1000000))}, "1000000"},
		{"float32 to int", &IntFlag{Name: "f", Sources: mapSourceValue(float32(2000000))}, 2000000},
		{"small float", &FloatFlag{Name: "f", Sources: mapSourceValue(0.000001)}, 0.000001},
		{"fraction", &FloatFlag{Name: "f", Sources: mapSourceValue(1.5)}, 1.5},
		{"named float64 to int", &IntFlag{Name: "f", Sources: mapSourceValue(limit(1000000))}, 1000000},
		{"named float32 to string", &StringFlag{Name: "f", Sources: mapSourceValue(ratio(0.1))}, "0.1"},
		{"float with a Format method", &StringFlag{Name: "f", Sources: mapSourceValue(formatterFloat(1))}, "formatter"},
		{"float with a String method", &StringFlag{Name: "f", Sources: mapSourceValue(stringerFloat(1))}, "stringer"},
		{"float with an Error method", &StringFlag{Name: "f", Sources: mapSourceValue(errorFloat(1))}, "error"},

		{"ints", &IntSliceFlag{Name: "f", Sources: mapSourceValue([]any{80, 443})}, []int{80, 443}},
		{"array", &IntSliceFlag{Name: "f", Sources: mapSourceValue([2]int{80, 443})}, []int{80, 443}},
		{"bytes to a byte slice", &Uint8SliceFlag{Name: "f", Sources: mapSourceValue([]uint8{0, 10, 255}), Config: IntegerConfig{Base: 2}}, []uint8{0, 10, 255}},
		{"bytes to ints", &IntSliceFlag{Name: "f", Sources: mapSourceValue([]uint8{50, 90})}, []int{50, 90}},
		{"named byte slice", &Uint8SliceFlag{Name: "f", Sources: mapSourceValue(percentiles{50, 90, 99})}, []uint8{50, 90, 99}},
		{"byte slice with a String method", &Uint8SliceFlag{Name: "f", Sources: mapSourceValue(formattedBytes{1, 2})}, []uint8{5, 6}},
		{"empty byte slice", &Uint8SliceFlag{Name: "f", Sources: mapSourceValue([]byte{}), Value: []byte{1}}, []byte{}},
		{"strings", &StringSliceFlag{Name: "f", Sources: mapSourceValue([]string{"x", "y"})}, []string{"x", "y"}},
		{"special characters", &StringSliceFlag{Name: "f", Sources: mapSourceValue(tricky)}, tricky},
		{"empty list", &StringSliceFlag{Name: "f", Sources: mapSourceValue([]any{})}, []string{}},
		{"ints to strings", &StringSliceFlag{Name: "f", Sources: mapSourceValue([]any{80, 443})}, []string{"80", "443"}},
		{"strings to ints", &IntSliceFlag{Name: "f", Sources: mapSourceValue([]string{"80", "443"})}, []int{80, 443}},
		{"mixed types", &StringSliceFlag{Name: "f", Sources: mapSourceValue([]any{"a", 2, true})}, []string{"a", "2", "true"}},

		// The internal form of a list must not reach a flag that can't read it.
		{"list to a scalar", &StringFlag{Name: "f", Sources: mapSourceValue([]string{"x", "y"})}, "x,y"},
		{"bytes to a scalar", &StringFlag{Name: "f", Sources: mapSourceValue([]byte{1, 2})}, "1,2"},
		{"bytes to a list", &StringSliceFlag{Name: "f", Sources: mapSourceValue([]byte{1, 2})}, []string{"1", "2"}},
		{"structs to a scalar", &StringFlag{Name: "f", Sources: mapSourceValue([]any{point{1}})}, "[{X:1}]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tt.flag}}
			mustRun(t, cmd)
			assert.Equal(t, tt.want, cmd.Value("f"))
			assert.True(t, cmd.IsSet("f"))
		})
	}
}

// JSON has no number for NaN or an infinity, so a list passes them as text.
func TestValueSourceMapNonFiniteFloats(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	tests := []struct {
		name string
		flag Flag
		want string // NaN is not equal to itself
	}{
		{"any list", &FloatSliceFlag{Name: "f", Sources: mapSourceValue([]any{1.5, nan, inf, -inf})}, "[1.5 NaN +Inf -Inf]"},
		{"float64 list", &FloatSliceFlag{Name: "f", Sources: mapSourceValue([]float64{1.5, nan, inf, -inf})}, "[1.5 NaN +Inf -Inf]"},
		{"float32 array", &Float32SliceFlag{Name: "f", Sources: mapSourceValue([2]float32{0.1, float32(inf)})}, "[0.1 +Inf]"},
		{"strings", &StringSliceFlag{Name: "f", Sources: mapSourceValue([]any{1000000.0, inf})}, "[1000000 +Inf]"},
		{"scalar", &StringFlag{Name: "f", Sources: mapSourceValue([]any{1.5, inf})}, "1.5,+Inf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tt.flag}}
			mustRun(t, cmd)
			assert.Equal(t, tt.want, fmt.Sprint(cmd.Value("f")))
		})
	}
}

// Named integer types that format themselves.
type (
	stringerInt  int
	stringerUint uint
)

func (stringerInt) String() string  { return "stringer" }
func (stringerUint) String() string { return "stringer" }

func TestValueSourceIntegerBase(t *testing.T) {
	t.Setenv("APP_N", "10")
	type level int
	base2, base10, base16 := IntegerConfig{Base: 2}, IntegerConfig{Base: 10}, IntegerConfig{Base: 16}
	nested := func(chains ...ValueSourceChain) (outer ValueSourceChain) {
		for _, c := range chains {
			outer.Chain = append(outer.Chain, &c)
		}
		return outer
	}

	tests := []struct {
		name string
		flag Flag
		want any
	}{
		// A number is a value, not digits in the base of the flag.
		{"int in base 2", &IntFlag{Name: "n", Config: base2, Sources: mapSourceValue(10)}, 10},
		{"int in base 16", &IntFlag{Name: "n", Config: base16, Sources: mapSourceValue(255)}, 255},
		{"negative int", &IntFlag{Name: "n", Config: base2, Sources: mapSourceValue(-10)}, -10},
		{"int to uint8", &Uint8Flag{Name: "n", Config: base2, Sources: mapSourceValue(10)}, uint8(10)},
		{"uint", &UintFlag{Name: "n", Config: base2, Sources: mapSourceValue(uint(10))}, uint(10)},
		{"float64", &IntFlag{Name: "n", Config: base2, Sources: mapSourceValue(float64(10))}, 10},
		{"large float64", &IntFlag{Name: "n", Config: base16, Sources: mapSourceValue(float64(1000000))}, 1000000},
		{"float64 to uint8", &Uint8Flag{Name: "n", Config: base2, Sources: mapSourceValue(float64(10))}, uint8(10)},
		{"json.Number", &IntFlag{Name: "n", Config: base2, Sources: mapSourceValue(json.Number("10"))}, 10},
		{"named int", &IntFlag{Name: "n", Config: base2, Sources: mapSourceValue(level(10))}, 10},

		// A String method doesn't matter, whatever the base is.
		{"int with a String method", &IntFlag{Name: "n", Sources: mapSourceValue(stringerInt(10))}, 10},
		{"int with a String method in base 2", &IntFlag{Name: "n", Config: base2, Sources: mapSourceValue(stringerInt(10))}, 10},
		{"int with a String method in base 10", &IntFlag{Name: "n", Config: base10, Sources: mapSourceValue(stringerInt(10))}, 10},
		{"uint with a String method", &UintFlag{Name: "n", Sources: mapSourceValue(stringerUint(10))}, uint(10)},
		{"uint with a String method in base 2", &UintFlag{Name: "n", Config: base2, Sources: mapSourceValue(stringerUint(10))}, uint(10)},

		// Text is digits that someone wrote in the base of the flag.
		{"text", &IntFlag{Name: "n", Config: base2, Sources: mapSourceValue("10")}, 2},
		{"environment variable", &IntFlag{Name: "n", Config: base2, Sources: EnvVars("APP_N")}, 2},

		{"chain in a chain", &IntFlag{Name: "n", Config: base2, Sources: nested(mapSourceValue(nil), mapSourceValue(10))}, 10},
		{"text from a chain in a chain", &IntFlag{Name: "n", Config: base2, Sources: nested(EnvVars("APP_N"))}, 2},
		{"chain in a chain without a value", &IntFlag{Name: "n", Value: 7, Config: base2, Sources: nested(mapSourceValue(nil))}, 7},

		// Other flags get the text. They can't read a serialized number.
		{"int to string", &StringFlag{Name: "n", Sources: mapSourceValue(8080)}, "8080"},
		{"int with a String method to string", &StringFlag{Name: "n", Sources: mapSourceValue(stringerInt(10))}, "stringer"},
		{"int to float", &FloatFlag{Name: "n", Sources: mapSourceValue(3)}, 3.0},
		{"int to bool", &BoolFlag{Name: "n", Sources: mapSourceValue(1)}, true},
		{"int to duration", &DurationFlag{Name: "n", Sources: mapSourceValue(0)}, time.Duration(0)},
		{"int to a list of strings", &StringSliceFlag{Name: "n", Sources: mapSourceValue(7)}, []string{"7"}},
		{"int with a String method to a list of strings", &StringSliceFlag{Name: "n", Sources: mapSourceValue(stringerInt(10))}, []string{"stringer"}},

		// One number for a list flag is a list of one.
		{"int to a list of ints", &IntSliceFlag{Name: "n", Value: []int{1}, Sources: mapSourceValue(7)}, []int{7}},
		{"int to a list of ints in base 2", &IntSliceFlag{Name: "n", Config: base2, Sources: mapSourceValue(10)}, []int{10}},
		{"int to a list of uint8 in base 2", &Uint8SliceFlag{Name: "n", Config: base2, Sources: mapSourceValue(10)}, []uint8{10}},
		{"float64 to a list of ints in base 2", &IntSliceFlag{Name: "n", Config: base2, Sources: mapSourceValue(float64(10))}, []int{10}},
		{"int with a String method to a list of ints", &IntSliceFlag{Name: "n", Sources: mapSourceValue(stringerInt(10))}, []int{10}},
		{"text to a list of ints in base 2", &IntSliceFlag{Name: "n", Config: base2, Sources: mapSourceValue("10,11")}, []int{2, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tt.flag}}
			mustRun(t, cmd)
			assert.Equal(t, tt.want, cmd.Value("n"))
		})
	}
}

func TestValueSourceMapNumberIsNotSplit(t *testing.T) {
	cmd := &Command{
		SliceFlagSeparator: "0",
		Flags:              []Flag{&IntSliceFlag{Name: "n", Sources: mapSourceValue(101)}},
	}
	mustRun(t, cmd)
	assert.Equal(t, []int{101}, cmd.IntSlice("n"))
}

func TestValueSourceIntegerBaseError(t *testing.T) {
	base2 := IntegerConfig{Base: 2}
	tests := []struct {
		name    string
		flag    Flag
		want    any
		wantErr error
	}{
		// 1000 doesn't fit, but as binary text it would be 8.
		{"int8 overflow", &Int8Flag{Name: "n", Value: 7, Config: base2, Sources: mapSourceValue(1000)}, int8(7), strconv.ErrRange},
		{"int8 overflow without a base", &Int8Flag{Name: "n", Value: 7, Sources: mapSourceValue(1000)}, int8(7), strconv.ErrRange},
		{"uint8 overflow", &Uint8Flag{Name: "n", Value: 7, Config: base2, Sources: mapSourceValue(1000)}, uint8(7), strconv.ErrRange},
		{"float64 above int", &IntFlag{Name: "n", Value: 7, Config: base2, Sources: mapSourceValue(1e21)}, 7, strconv.ErrRange},
		{"float64 below int", &IntFlag{Name: "n", Value: 7, Config: base2, Sources: mapSourceValue(-2e19)}, 7, strconv.ErrRange},
		{"float64 above uint", &UintFlag{Name: "n", Value: 7, Config: base2, Sources: mapSourceValue(2e19)}, uint(7), strconv.ErrRange},
		{"int8 overflow in a list", &Int8SliceFlag{Name: "n", Value: []int8{7}, Config: base2, Sources: mapSourceValue(1000)}, []int8{7}, strconv.ErrRange},
		{"negative to uint", &UintFlag{Name: "n", Value: 7, Config: base2, Sources: mapSourceValue(-1)}, uint(7), strconv.ErrSyntax},
		{"fraction", &IntFlag{Name: "n", Value: 7, Config: base2, Sources: mapSourceValue(10.5)}, 7, strconv.ErrSyntax},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tt.flag}}
			_, err := run(t, cmd)
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, cmd.Value("n"))
		})
	}

	t.Run("message", func(t *testing.T) {
		_, err := run(t, &Command{Flags: []Flag{&Int8Flag{Name: "n", Config: base2, Sources: mapSourceValue(1000)}}})
		assert.EqualError(t, err, `could not parse "1000" as int8 value from key "key" from map source "config" for flag n: strconv.ParseInt: parsing "1000": value out of range`)
	})
}

// changingMapSource has another value on every lookup.
type changingMapSource struct{ values []any }

func (*changingMapSource) String() string   { return "changing" }
func (*changingMapSource) GoString() string { return "changing" }

func (s *changingMapSource) Lookup(string) (any, bool) {
	v := s.values[0]
	s.values = s.values[1:]
	return v, true
}

func TestValueSourceMapSingleLookup(t *testing.T) {
	src := &changingMapSource{values: []any{10, "10"}}
	cmd := &Command{Flags: []Flag{&IntFlag{
		Name: "n", Config: IntegerConfig{Base: 2}, Sources: NewValueSourceChain(NewMapValueSource("key", src)),
	}}}
	mustRun(t, cmd)
	assert.Equal(t, 10, cmd.Int("n"))
	assert.Len(t, src.values, 1)
}

func TestValueSourceMapTimestamp(t *testing.T) {
	want := time.Date(2020, time.January, 2, 3, 4, 5, 600, time.FixedZone("", 2*60*60))
	cmd := &Command{Flags: []Flag{&TimestampFlag{
		Name:    "since",
		Config:  TimestampConfig{Layouts: []string{time.RFC3339}},
		Sources: mapSourceValue(want),
	}}}
	mustRun(t, cmd)
	assert.WithinDuration(t, want, cmd.Timestamp("since"), 0)
}

func TestValueSourceMapSeparator(t *testing.T) {
	custom := &Command{
		SliceFlagSeparator: ";",
		Flags:              []Flag{&IntSliceFlag{Name: "ports", Sources: mapSourceValue([]any{80, 443})}},
	}
	mustRun(t, custom)
	assert.Equal(t, []int{80, 443}, custom.IntSlice("ports"))

	disabled := &Command{
		DisableSliceFlagSeparator: true,
		Flags:                     []Flag{&IntSliceFlag{Name: "ports", Sources: mapSourceValue([]any{80, 443})}},
	}
	mustRun(t, disabled)
	assert.Equal(t, []int{80, 443}, disabled.IntSlice("ports"))
}

// Each element of a list is one pair of a map flag, whatever separates the pairs
// on the command line.
func TestValueSourceMapListToMap(t *testing.T) {
	pairs := []any{"a=1,2", "b=3"}
	want := map[string]string{"a": "1,2", "b": "3"}

	tests := []struct {
		name  string
		cmd   Command
		value any
		want  map[string]string
	}{
		{"default separator", Command{}, pairs, want},
		{"custom separator", Command{SliceFlagSeparator: ";"}, pairs, want},
		{"disabled separator", Command{DisableSliceFlagSeparator: true}, pairs, want},
		{"custom key-value separator", Command{MapFlagKeyValueSeparator: ":"}, []string{"a:1", "b:x=y"}, map[string]string{"a": "1", "b": "x=y"}},
		{"array", Command{SliceFlagSeparator: ";"}, [2]string{"a=1;2", "b=3"}, map[string]string{"a": "1;2", "b": "3"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.cmd.Flags = []Flag{&StringMapFlag{Name: "f", Value: map[string]string{"default": ""}, Sources: mapSourceValue(tt.value)}}
			mustRun(t, &tt.cmd)
			assert.Equal(t, tt.want, tt.cmd.StringMap("f"))
		})
	}

	t.Run("no pairs", func(t *testing.T) {
		for _, value := range []any{[]string{}, []string{""}, []string{" "}} {
			cmd := &Command{Flags: []Flag{&StringMapFlag{Name: "f", Value: map[string]string{"a": "b"}, Sources: mapSourceValue(value)}}}
			mustRun(t, cmd)
			assert.Equal(t, map[string]string{"a": "b"}, cmd.StringMap("f"))
			assert.False(t, cmd.IsSet("f"))
		}
	})

	t.Run("replaces earlier pairs", func(t *testing.T) {
		list, _ := mapSourceValue([]string{"b=2"}).Chain[0].Lookup()
		f := &StringMapFlag{Name: "f"}
		require.NoError(t, f.Set("f", "a=1"))
		require.NoError(t, f.Set("f", list))
		assert.Equal(t, map[string]string{"b": "2"}, f.Get())
	})

	t.Run("malformed pair", func(t *testing.T) {
		_, err := run(t, &Command{Flags: []Flag{&StringMapFlag{Name: "f", Sources: mapSourceValue([]any{"a=1", "b"})}}})
		assert.EqualError(t, err, `could not parse "a=1,b" as map[string]string value from key "key" from map source "config" for flag f: item "b" is missing separator "="`)
	})
}

func TestValueSourceMapListError(t *testing.T) {
	base2 := IntegerConfig{Base: 2}
	tests := []struct {
		name    string
		flag    Flag
		want    any
		wantErr string
	}{
		{
			"negative number to uint",
			&UintSliceFlag{Name: "f", Value: []uint{7}, Sources: mapSourceValue([]any{-1})},
			[]uint{7},
			"cannot unmarshal number -1 into Go value of type uint",
		},
		{
			"nil element",
			&IntSliceFlag{Name: "f", Value: []int{7}, Sources: mapSourceValue([]any{80, nil})},
			[]int{7},
			`could not parse "[80,null]" as []int value from key "key" from map source "config" for flag f: could not decode serialized list: null element in "[80,null]"`,
		},
		{
			"nil element of a string list",
			&StringSliceFlag{Name: "f", Value: []string{"b"}, Sources: mapSourceValue([]any{"a", nil})},
			[]string{"b"},
			`null element in "[\"a\",null]"`,
		},
		{
			"nil pointer as an element",
			&StringSliceFlag{Name: "f", Value: []string{"b"}, Sources: mapSourceValue([]*string{nil})},
			[]string{"b"},
			`null element in "[null]"`,
		},
		{
			"nil element of a list for a map",
			&StringMapFlag{Name: "f", Value: map[string]string{"b": "2"}, Sources: mapSourceValue([]any{"a=1", nil})},
			map[string]string{"b": "2"},
			`null element in "[\"a=1\",null]"`,
		},
		{
			"nil element of a list for a single value",
			&StringFlag{Name: "f", Value: "b", Sources: mapSourceValue([]any{"a", nil})},
			"b",
			`null element in "[\"a\",null]"`,
		},
		// 1000 doesn't fit, but as binary text it would be 8.
		{
			"int8 overflow",
			&Int8SliceFlag{Name: "f", Value: []int8{7}, Config: base2, Sources: mapSourceValue([]any{10, 1000})},
			[]int8{7},
			"cannot unmarshal number 1000 into Go value of type int8",
		},
		{
			"uint8 overflow",
			&Uint8SliceFlag{Name: "f", Value: []uint8{7}, Config: base2, Sources: mapSourceValue([]any{10, 1000})},
			[]uint8{7},
			"cannot unmarshal number 1000 into Go value of type uint8",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tt.flag}}
			_, err := run(t, cmd)
			require.ErrorContains(t, err, tt.wantErr)
			assert.Equal(t, tt.want, cmd.Value("f"))
		})
	}

	// The error shows the list as text, not in its serialized form.
	_, err := run(t, &Command{Flags: []Flag{&IntSliceFlag{Name: "f", Sources: mapSourceValue([]any{80, "http"})}}})
	assert.EqualError(t, err, `could not parse "80,http" as []int value from key "key" from map source "config" for flag f: strconv.ParseInt: parsing "http": invalid syntax`)

	// Only a string is parsed in the base of the flag.
	cmd := &Command{Flags: []Flag{&Int8SliceFlag{Name: "f", Config: base2, Sources: mapSourceValue([]any{10, "1000"})}}}
	mustRun(t, cmd)
	assert.Equal(t, []int8{10, 8}, cmd.Int8Slice("f"))
}

// A pointer that only leads back to itself has no text of its own.
func TestValueSourceMapEndlessPointer(t *testing.T) {
	var endless any
	endless = &endless
	src := NewMapValueSource("key", NewMapSource("map", map[any]any{"key": []any{endless}}))

	text, ok := src.Lookup()
	assert.True(t, ok)
	assert.Regexp(t, `^\[0x[0-9a-f]+\]$`, text)
}

// A key without a value, such as "port:" in YAML, is not found.
func TestValueSourceMapNil(t *testing.T) {
	tests := []struct {
		name string
		flag Flag
		want any
	}{
		{"string", &StringFlag{Name: "f", Value: "default", Sources: mapSourceValue(nil)}, "default"},
		{"int", &IntFlag{Name: "f", Value: 8080, Sources: mapSourceValue(nil)}, 8080},
		{"bool", &BoolFlag{Name: "f", Value: true, Sources: mapSourceValue(nil)}, true},
		{"bool with inverse", &BoolWithInverseFlag{Name: "f", Value: true, Sources: mapSourceValue(nil)}, true},
		{"slice", &StringSliceFlag{Name: "f", Value: []string{"default"}, Sources: mapSourceValue(nil)}, []string{"default"}},
		{"nil pointer", &StringFlag{Name: "f", Value: "default", Sources: mapSourceValue((*int)(nil))}, "default"},
		{"nil slice", &StringSliceFlag{Name: "f", Value: []string{"default"}, Sources: mapSourceValue([]string(nil))}, []string{"default"}},
		{"nil map", &StringMapFlag{Name: "f", Value: map[string]string{"a": "b"}, Sources: mapSourceValue(map[string]string(nil))}, map[string]string{"a": "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tt.flag}}
			mustRun(t, cmd)
			assert.Equal(t, tt.want, cmd.Value("f"))
			assert.False(t, cmd.IsSet("f"))
		})
	}

	t.Run("later source", func(t *testing.T) {
		sources := mapSourceValue(nil)
		sources.Append(mapSourceValue("value"))
		cmd := &Command{Flags: []Flag{&StringFlag{Name: "f", Sources: sources}}}
		mustRun(t, cmd)
		assert.Equal(t, "value", cmd.String("f"))
	})

	t.Run("required flag", func(t *testing.T) {
		_, err := run(t, &Command{Flags: []Flag{&StringFlag{Name: "f", Required: true, Sources: mapSourceValue(nil)}}})
		assert.EqualError(t, err, `Required flag "f" not set`)
	})
}

// A serialized map starts like a serialized list, but only a list is joined for
// a scalar flag.
func TestValueSourceSerializedMap(t *testing.T) {
	serialized := NewStringMap(map[string]string{"key": "value"}).Serialize()
	t.Setenv("APP_CONFIG", serialized)

	cmd := &Command{Flags: []Flag{&StringFlag{Name: "config", Sources: EnvVars("APP_CONFIG")}}}
	mustRun(t, cmd)
	assert.Equal(t, serialized, cmd.String("config"))
}

type pointerError struct{ msg string }

func (e *pointerError) Error() string { return e.msg }

type pointerFormatter struct{ msg string }

func (f *pointerFormatter) Format(s fmt.State, _ rune) { fmt.Fprint(s, f.msg) }

type selfPointer *selfPointer

func TestMapValueSourcePointerValues(t *testing.T) {
	port, name, debug, ratio := 8080, "app", true, 1e6
	tags := []string{"a,b", "c"}
	start := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	timeout := 90 * time.Second
	portPtr := &port
	var noPort *int
	var noValue any
	errPtr := &pointerError{msg: "boom"}

	// Pointers that only lead back to themselves.
	var self selfPointer
	self = &self
	var cycle, first, second any
	cycle = &cycle
	first, second = &second, &first

	tests := []struct {
		name  string
		value any
		want  string
		found bool
	}{
		{name: "int", value: &port, want: "8080", found: true},
		{name: "string", value: &name, want: "app", found: true},
		{name: "bool", value: &debug, want: "true", found: true},
		{name: "float", value: &ratio, want: "1000000", found: true},
		{name: "slice", value: &tags, want: slPfx() + `["a,b","c"]`, found: true},
		{name: "time", value: &start, want: "2026-01-02T03:04:05Z", found: true},
		{name: "duration", value: &timeout, want: "1m30s", found: true},
		{name: "pointer to pointer", value: &portPtr, want: "8080", found: true},
		{name: "String method on the pointer", value: &url.URL{Scheme: "https", Host: "example.com"}, want: "https://example.com", found: true},
		{name: "Error method on the pointer", value: errPtr, want: "boom", found: true},
		{name: "Error method behind two pointers", value: &errPtr, want: "boom", found: true},
		{name: "Format method on the pointer", value: &pointerFormatter{msg: "custom"}, want: "custom", found: true},
		{name: "pointer to nil pointer", value: &noPort},
		{name: "pointer to nil interface", value: &noValue},
		{name: "pointer to itself", value: self},
		{name: "pointer to itself through an interface", value: cycle},
		{name: "two pointers to each other", value: first},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := NewMapValueSource("key", NewMapSource("test", map[any]any{"key": tt.value}))
			got, found := src.Lookup()
			require.Equal(t, tt.found, found)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestMapValueSourcePointerSetsFlag(t *testing.T) {
	port := 8080
	config := NewMapSource("config", map[any]any{"server": map[string]*int{"port": &port}})
	cmd := &Command{Flags: []Flag{&IntFlag{Name: "port", Sources: NewValueSourceChain(NewMapValueSource("server.port", config))}}}

	mustRun(t, cmd)
	require.Equal(t, 8080, cmd.Int("port"))
}
