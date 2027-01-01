package cli

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSliceFlag(t *testing.T) {
	t.Run("string", func(t *testing.T) {
		testSliceFlag(t, StringSliceFlag{}, NewStringSlice, (*Command).StringSlice, "a b", "c")
	})

	t.Run("int", func(t *testing.T) {
		testSliceFlag(t, IntSliceFlag{}, NewIntSlice, (*Command).IntSlice, math.MinInt, math.MaxInt)
	})
	t.Run("int8", func(t *testing.T) {
		testSliceFlag(t, Int8SliceFlag{}, NewInt8Slice, (*Command).Int8Slice, math.MinInt8, math.MaxInt8)
	})
	t.Run("int16", func(t *testing.T) {
		testSliceFlag(t, Int16SliceFlag{}, NewInt16Slice, (*Command).Int16Slice, math.MinInt16, math.MaxInt16)
	})
	t.Run("int32", func(t *testing.T) {
		testSliceFlag(t, Int32SliceFlag{}, NewInt32Slice, (*Command).Int32Slice, math.MinInt32, math.MaxInt32)
	})
	t.Run("int64", func(t *testing.T) {
		testSliceFlag(t, Int64SliceFlag{}, NewInt64Slice, (*Command).Int64Slice, math.MinInt64, math.MaxInt64)
	})

	t.Run("uint", func(t *testing.T) {
		testSliceFlag(t, UintSliceFlag{}, NewUintSlice, (*Command).UintSlice, 1, math.MaxUint)
	})
	t.Run("uint8", func(t *testing.T) {
		testSliceFlag(t, Uint8SliceFlag{}, NewUint8Slice, (*Command).Uint8Slice, 1, math.MaxUint8)
	})
	t.Run("uint16", func(t *testing.T) {
		testSliceFlag(t, Uint16SliceFlag{}, NewUint16Slice, (*Command).Uint16Slice, 1, math.MaxUint16)
	})
	t.Run("uint32", func(t *testing.T) {
		testSliceFlag(t, Uint32SliceFlag{}, NewUint32Slice, (*Command).Uint32Slice, 1, math.MaxUint32)
	})
	t.Run("uint64", func(t *testing.T) {
		testSliceFlag(t, Uint64SliceFlag{}, NewUint64Slice, (*Command).Uint64Slice, 1, math.MaxUint64)
	})

	t.Run("float", func(t *testing.T) {
		testSliceFlag(t, FloatSliceFlag{}, NewFloatSlice, (*Command).FloatSlice, 0.1234, -10.5)
	})
	t.Run("float32", func(t *testing.T) {
		testSliceFlag(t, Float32SliceFlag{}, NewFloat32Slice, (*Command).Float32Slice, 0.1234, -10.5)
	})
	t.Run("float64", func(t *testing.T) {
		testSliceFlag(t, Float64SliceFlag{}, NewFloat64Slice, (*Command).Float64Slice, 0.1234, -10.5)
	})
}

// testSliceFlag checks what the slice flags of all types have in common. It
// gets the flag type as an empty flag, the functions that belong to it, and two
// elements.
func testSliceFlag[T, C any, VC ValueCreator[T, C]](
	t *testing.T,
	empty FlagBase[[]T, C, SliceBase[T, C, VC]],
	newSlice func(...T) *SliceBase[T, C, VC],
	get func(*Command, string) []T,
	a, b T,
) {
	textA, textB := fmt.Sprint(a), fmt.Sprint(b)
	textAB := textA + "," + textB

	tests := []struct {
		name  string
		value []T
		env   string
		args  []string
		want  []T
	}{
		{name: "not set", want: []T{}},
		{name: "default", value: []T{b, a}, want: []T{b, a}},
		{name: "separated elements", args: []string{"--list", textAB}, want: []T{a, b}},
		{
			name: "repeated under all names",
			args: []string{"--list", textAB, "-l", textB, "--items", textA},
			want: []T{a, b, b, a},
		},
		{name: "arguments replace the default", value: []T{b}, args: []string{"-l", textA, "-l", textB}, want: []T{a, b}},
		{name: "env", env: textAB, want: []T{a, b}},
		{name: "env replaces the default", value: []T{b}, env: textAB, want: []T{a, b}},
		{name: "arguments replace env", env: textAB, args: []string{"-l", textB, "-l", textB}, want: []T{b, b}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// An empty variable is skipped.
			t.Setenv("APP_LIST", tt.env)
			value, destination := slices.Clone(tt.value), []T{a}

			fl := empty
			fl.Name = "list"
			fl.Aliases = []string{"l", "items"}
			fl.Value = value
			fl.Destination = &destination
			fl.Sources = EnvVars("APP_LIST_UNSET", "APP_LIST")
			cmd := &Command{Flags: []Flag{&fl}}

			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, get(cmd, "list"))
			assert.Equal(t, tt.want, get(cmd, "l"))
			assert.Equal(t, tt.want, destination)
			assert.Equal(t, tt.value, value)
		})
	}

	t.Run("in a subcommand", func(t *testing.T) {
		fl := empty
		fl.Name = "list"
		fl.Value = []T{a, b}

		var got []T
		cmd := &Command{
			Flags: []Flag{&fl},
			Commands: []*Command{{
				Name: "sub",
				Action: func(_ context.Context, cmd *Command) error {
					got = get(cmd, "list")
					return nil
				},
			}},
		}
		mustRun(t, cmd, "sub")
		assert.Equal(t, []T{a, b}, got)
	})

	t.Run("no such flag", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{&BoolFlag{Name: "bool"}}}
		assert.Nil(t, get(cmd, "list"))
		assert.Nil(t, get(cmd, "bool"))
	})

	t.Run("Command.Set", func(t *testing.T) {
		fl := empty
		fl.Name = "list"
		cmd := &Command{Flags: []Flag{&fl}}

		require.NoError(t, cmd.Set("list", textA))
		require.NoError(t, cmd.Set("list", textB))
		assert.Equal(t, []T{a, b}, get(cmd, "list"))

		mustRun(t, cmd)
		require.NoError(t, cmd.Set("list", textB))
		require.NoError(t, cmd.Set("list", textA))
		assert.Equal(t, []T{b, a}, get(cmd, "list"))
	})

	t.Run("standalone value", func(t *testing.T) {
		zero := new(SliceBase[T, C, VC])
		assert.Nil(t, zero.Value())
		assert.Equal(t, []T(nil), zero.Get())
		assert.Empty(t, zero.String())
		require.NoError(t, zero.Set(textAB))
		assert.Equal(t, []T{a, b}, zero.Get())

		assert.Nil(t, newSlice().Value())

		value := newSlice(b)
		assert.Equal(t, []T{b}, value.Value())
		require.NoError(t, value.Set(textAB))
		assert.Equal(t, []T{a, b}, value.Get())
	})

	t.Run("serialized", func(t *testing.T) {
		for _, want := range [][]T{{a, b}, {}, nil} {
			value := newSlice(b)
			require.NoError(t, value.Set(newSlice(want...).Serialize()))
			assert.Equal(t, want, value.Value())

			require.NoError(t, value.Set(textA))
			assert.Equal(t, append(want, a), value.Value())
		}
	})
}

func TestSliceFlagString(t *testing.T) {
	tests := []struct {
		name string
		flag Flag
		want string
	}{
		{"empty default", &StringSliceFlag{Name: "f", Value: []string{}}, "-f string [ -f string ]\t"},
		{"empty string", &StringSliceFlag{Name: "f", Value: []string{""}}, "-f string [ -f string ]\t" + `(default: "")`},
		{
			"empty string between others", &StringSliceFlag{Name: "f", Value: []string{"a", "", "b"}},
			"-f string [ -f string ]\t" + `(default: "a", "", "b")`,
		},
		{
			"string", &StringSliceFlag{Name: "dee", Aliases: []string{"d"}, Value: []string{"Inka", "Dinka", "dooo"}},
			"--dee string, -d string [ --dee string, -d string ]\t" + `(default: "Inka", "Dinka", "dooo")`,
		},
		{
			"non-decimal base", &IntSliceFlag{Name: "n", Value: []int{255, 16}, Config: IntegerConfig{Base: 16}},
			"-n int [ -n int ]\t(default: ff, 10)",
		},
		{
			"env", &IntSliceFlag{Name: "n", Value: []int{9, 3}, Sources: EnvVars("APP_NUMBERS")},
			withEnvHint([]string{"APP_NUMBERS"}, "-n int [ -n int ]\t(default: 9, 3)"),
		},
		{
			"env without a default", &IntSliceFlag{Name: "n", Sources: EnvVars("APP_NUMBERS")},
			withEnvHint([]string{"APP_NUMBERS"}, "-n int [ -n int ]\t"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.flag.String())
		})
	}
}

func TestSliceFlagTrimsElements(t *testing.T) {
	tests := []struct {
		name string
		flag Flag
		want any
	}{
		{"int", &IntSliceFlag{Name: "list"}, []int{1, 2}},
		{"uint", &UintSliceFlag{Name: "list"}, []uint{1, 2}},
		{"float", &FloatSliceFlag{Name: "list"}, []float64{1, 2}},
		{"string", &StringSliceFlag{Name: "list"}, []string{" 1 ", " 2 "}},
		{"string with TrimSpace", &StringSliceFlag{Name: "list", Config: StringConfig{TrimSpace: true}}, []string{"1", "2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tt.flag}}
			mustRun(t, cmd, "--list", " 1 , 2 ")
			assert.Equal(t, tt.want, cmd.Value("list"))
		})
	}
}

// The elements must not be added twice when a group of short options follows.
// https://github.com/urfave/cli/issues/1254
func TestSliceFlagShortOptionHandling(t *testing.T) {
	cmd := &Command{
		UseShortOptionHandling: true,
		Flags:                  []Flag{&StringSliceFlag{Name: "net"}, &BoolFlag{Name: "i"}, &BoolFlag{Name: "t"}},
	}
	mustRun(t, cmd, "--net=foo", "-it")
	assert.Equal(t, []string{"foo"}, cmd.StringSlice("net"))
	assert.True(t, cmd.Bool("i"))
	assert.True(t, cmd.Bool("t"))
}

func TestSliceFlagParseError(t *testing.T) {
	const errBad = `strconv.ParseInt: parsing "bad": invalid syntax`
	tests := []struct {
		name, value, wantErr string
	}{
		{"separated", "1,bad", errBad},
		{"serialized", NewStringSlice("1", "bad").Serialize(), errBad},
		{"malformed", slPfx() + "[1", `could not decode serialized list: "[1" is not a JSON array`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ports []int
			cmd := &Command{Flags: []Flag{&IntSliceFlag{Name: "ports", Value: []int{80}, Destination: &ports}}}

			require.ErrorContains(t, cmd.Set("ports", tt.value), tt.wantErr)
			assert.Equal(t, []int{80}, ports)
			assert.False(t, cmd.IsSet("ports"))

			require.NoError(t, cmd.Set("ports", "443"))
			require.ErrorContains(t, cmd.Set("ports", tt.value), tt.wantErr)
			assert.Equal(t, []int{443}, ports)

			require.NoError(t, cmd.Set("ports", "8080"))
			assert.Equal(t, []int{443, 8080}, ports)
		})
	}
}

// Serialized numbers are always decimal. Only text is parsed in the base of the
// flag.
func TestSliceFlagSerializedNonDecimalBase(t *testing.T) {
	tests := []struct {
		name  string
		value Value
		want  any
	}{
		{"int in base 2", IntSlice{}.Create([]int{16}, new([]int), IntegerConfig{Base: 2}), []int{16, 2}},
		{"int in base 16", IntSlice{}.Create([]int{16}, new([]int), IntegerConfig{Base: 16}), []int{16, 16}},
		{"uint in base 16", UintSlice{}.Create([]uint{16}, new([]uint), IntegerConfig{Base: 16}), []uint{16, 16}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, tt.value.Set(tt.value.(Serializer).Serialize()))
			require.NoError(t, tt.value.Set("10"))
			assert.Equal(t, tt.want, tt.value.Get())
		})
	}
}

// encoding/json writes []uint8 as a base64 string, but a serialized slice of
// another type or a value source has an array.
func TestSliceFlagSerializedUint8(t *testing.T) {
	tests := []struct {
		name, serialized string
		want             []uint8
	}{
		{"base64", `"AID/"`, []uint8{0, 128, 255}},
		{"base64 after whitespace", " \t\r\n" + `"AID/"`, []uint8{0, 128, 255}},
		{"array of numbers", "[0,128,255]", []uint8{0, 128, 255}},
		{"array of strings", `["1","2"]`, []uint8{1, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := NewUint8Slice(42)
			require.NoError(t, value.Set(slPfx()+tt.serialized))
			assert.Equal(t, tt.want, value.Value())

			require.ErrorContains(t, value.Set(slPfx()+`"!"`), "illegal base64 data")
			require.NoError(t, value.Set("7"))
			assert.Equal(t, append(tt.want, 7), value.Value())
		})
	}
}

// The scanner for the serialized form is hand-written. Anything but the flat
// array that Serialize writes must be an error, not a shorter list.
func TestSliceFlagSerializedElements(t *testing.T) {
	errSyntax := strconv.ErrSyntax.Error()
	tests := []struct {
		name, serialized string
		want             []string
		wantErr          string
	}{
		{name: "strings", serialized: `["a","b"]`, want: []string{"a", "b"}},
		{name: "escapes", serialized: `["a,b","he said \"hi\"","back\\slash",""]`, want: []string{"a,b", `he said "hi"`, `back\slash`, ""}},
		{name: "numbers and bools", serialized: `[80,-1,true]`, want: []string{"80", "-1", "true"}},
		{name: "white space", serialized: `[ 1, "a b" ]`, want: []string{"1", "a b"}},
		{name: "empty array", serialized: `[]`, want: []string{}},
		{name: "null", serialized: `null`},
		{name: "null element", serialized: `[80,null]`, wantErr: `null element in "[80,null]"`},
		{name: "trailing comma", serialized: `[1,]`, wantErr: `empty element in "[1,]"`},
		{name: "bare word", serialized: `[abc]`, wantErr: `"[abc]" is not a JSON array`},
		{name: "extra bracket", serialized: `[1]]`, wantErr: `"[1]]" is not a JSON array`},
		{name: "empty element", serialized: `[1,,2]`, wantErr: `empty element in "[1,,2]"`},
		{name: "object", serialized: `{"a":1}`, wantErr: `"{\"a\":1}" is not a JSON array`},
		{name: "nested object", serialized: `[{"a":1}]`, wantErr: `"{\"a\":1}" is not a scalar`},
		{name: "unterminated string", serialized: `["abc]`, wantErr: `unterminated string in "[\"abc]"`},
		{name: "invalid escape", serialized: `["\q"]`, wantErr: errSyntax},
		{name: "missing comma", serialized: `["a" "b"]`, wantErr: `"[\"a\" \"b\"]" is not a JSON array`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := NewStringSlice("old")
			err := value.Set(slPfx() + tt.serialized)
			if tt.wantErr != "" {
				require.EqualError(t, err, "could not decode serialized list: "+tt.wantErr)
				assert.Equal(t, []string{"old"}, value.Value())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, value.Value())
		})
	}
}

// JSON has no number for these values.
func TestSliceFlagSerializedNonFinite(t *testing.T) {
	f64 := NewFloat64Slice()
	require.NoError(t, f64.Set(NewFloat64Slice(1.25, math.NaN(), math.Inf(1), math.Inf(-1)).Serialize()))
	// NaN is not equal to itself.
	assert.Equal(t, "[1.25 NaN +Inf -Inf]", fmt.Sprint(f64.Value()))

	want := []float32{0.1, float32(math.Inf(1))}
	f32 := NewFloat32Slice()
	require.NoError(t, f32.Set(NewFloat32Slice(want...).Serialize()))
	assert.Equal(t, want, f32.Value())
}

// celsius is a number whose text its own parser rejects.
type celsius float64

func (c celsius) String() string { return fmt.Sprintf("%gC", float64(c)) }

type celsiusValue struct{ floatValue[float64] }

func (celsiusValue) Create(v celsius, p *celsius, _ NoConfig) Value {
	*p = v
	return &celsiusValue{floatValue[float64]{val: (*float64)(p)}}
}

func (celsiusValue) ToString(c celsius) string { return c.String() }

func (v *celsiusValue) Get() any { return celsius(*v.val) }

func TestSliceFlagSerializedNonFiniteCustomType(t *testing.T) {
	want := []celsius{20.5, celsius(math.Inf(1))}
	value := NewSliceBase[celsius, NoConfig, celsiusValue]()
	require.NoError(t, value.Set(NewSliceBase[celsius, NoConfig, celsiusValue](want...).Serialize()))
	assert.Equal(t, want, value.Value())
}

// anyValue creates elements of an interface type, which are strings.
type anyValue struct{}

func (anyValue) Create(any, *any, NoConfig) Value {
	return &stringValue{destination: new(string)}
}

func (anyValue) ToString(v any) string { return fmt.Sprint(v) }

func TestSliceFlagInterfaceElements(t *testing.T) {
	value := NewSliceBase[any, NoConfig, anyValue]("x")
	require.NoError(t, value.Set("a, b"))
	assert.Equal(t, []any{"a", "b"}, value.Value())
	assert.Equal(t, `a, "", b`, NewSliceBase[any, NoConfig, anyValue]("a", "", "b").String())
}
