package cli

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestZeroValueSourceChain(t *testing.T) {
	var vc ValueSourceChain
	assert.Empty(t, vc.EnvKeys())
	assert.NotEmpty(t, vc.GoString())
	assert.Empty(t, vc.Chain)
	assert.Empty(t, vc.String())
}

func TestEnvVarValueSource(t *testing.T) {
	t.Run("implements ValueSource", func(t *testing.T) {
		src := EnvVar("foo")
		require.Implements(t, (*ValueSource)(nil), src)

		t.Run("not found", func(t *testing.T) {
			t.Setenv("foo", "bar")

			src := EnvVar("foo_1")
			_, ok := src.Lookup()
			require.False(t, ok)
		})

		t.Run("found", func(t *testing.T) {
			t.Setenv("foo", "bar")

			r := require.New(t)
			src := EnvVar("foo")

			str, ok := src.Lookup()
			r.True(ok)
			r.Equal(str, "bar")
		})
	})

	t.Run("implements fmt.Stringer", func(t *testing.T) {
		src := EnvVar("foo")
		r := require.New(t)

		r.Implements((*fmt.Stringer)(nil), src)
		r.Equal("environment variable \"foo\"", src.String())
	})

	t.Run("implements fmt.GoStringer", func(t *testing.T) {
		src := EnvVar("foo")
		r := require.New(t)

		r.Implements((*fmt.GoStringer)(nil), src)
		r.Equal("&envVarValueSource{Key:\"foo\"}", src.GoString())
	})
}

func TestEnvVars(t *testing.T) {
	t.Setenv("myfoo", "mybar")

	source := EnvVars("foo1", "myfoo")
	str, src, ok := source.LookupWithSource()

	r := require.New(t)
	r.True(ok)
	r.Equal(str, "mybar")
	r.Contains(src.String(), "\"myfoo\"")
}

func TestFileValueSource(t *testing.T) {
	t.Run("implements ValueSource", func(t *testing.T) {
		r := require.New(t)

		r.Implements((*ValueSource)(nil), &fileValueSource{})

		t.Run("not found", func(t *testing.T) {
			src := File(filepath.Join(t.TempDir(), "junk_file_name"))
			_, ok := src.Lookup()
			r.False(ok)
		})

		fileName := filepath.Join(t.TempDir(), "existing_file")
		r.Nil(os.WriteFile(fileName, []byte("pita"), 0o644))

		t.Run("found", func(t *testing.T) {
			src := File(fileName)
			str, ok := src.Lookup()
			r.True(ok)
			r.Equal("pita", str)
		})
	})

	t.Run("implements fmt.Stringer", func(t *testing.T) {
		src := File("/dev/null")
		r := require.New(t)

		r.Implements((*ValueSource)(nil), src)
		r.Equal("file \"/dev/null\"", src.String())
	})

	t.Run("implements fmt.GoStringer", func(t *testing.T) {
		src := File("/dev/null")
		r := require.New(t)

		r.Implements((*ValueSource)(nil), src)
		r.Equal("&fileValueSource{Path:\"/dev/null\"}", src.GoString())
	})
}

func TestFilePaths(t *testing.T) {
	r := require.New(t)

	fileName := filepath.Join(t.TempDir(), "some_file_name")
	r.Nil(os.WriteFile(fileName, []byte("Hello"), 0o644))

	sources := Files("junk_file_name", fileName)
	str, src, ok := sources.LookupWithSource()
	r.True(ok)
	r.Equal(str, "Hello")
	r.Contains(src.String(), fmt.Sprintf("%[1]q", fileName))
}

func TestValueSourceChainEnvKeys(t *testing.T) {
	chain := NewValueSourceChain(
		&staticValueSource{"hello"},
	)
	chain.Append(EnvVars("foo", "bar"))

	r := require.New(t)
	r.Equal([]string{"foo", "bar"}, chain.EnvKeys())
}

func TestValueSourceChain(t *testing.T) {
	t.Run("implements ValueSource", func(t *testing.T) {
		vsc := &ValueSourceChain{}
		r := require.New(t)

		r.Implements((*ValueSource)(nil), vsc)

		_, ok := vsc.Lookup()
		r.False(ok)
	})

	t.Run("implements fmt.GoStringer", func(t *testing.T) {
		vsc := &ValueSourceChain{}
		r := require.New(t)

		r.Implements((*fmt.GoStringer)(nil), vsc)
		r.Equal("&ValueSourceChain{Chain:{}}", vsc.GoString())

		vsc1 := NewValueSourceChain(&staticValueSource{v: "yahtzee"},
			&staticValueSource{v: "matzoh"},
		)
		r.Equal("&ValueSourceChain{Chain:{&staticValueSource{v:\"yahtzee\"},&staticValueSource{v:\"matzoh\"}}}", vsc1.GoString())
	})

	t.Run("implements fmt.Stringer", func(t *testing.T) {
		vsc := &ValueSourceChain{}
		r := require.New(t)

		r.Implements((*fmt.Stringer)(nil), vsc)
		r.Equal("", vsc.String())

		vsc1 := NewValueSourceChain(
			&staticValueSource{v: "soup"},
			&staticValueSource{v: "salad"},
			&staticValueSource{v: "pumpkins"},
		)
		r.Equal("soup,salad,pumpkins", vsc1.String())
	})
}

type staticValueSource struct {
	v string
}

func (svs *staticValueSource) GoString() string {
	return fmt.Sprintf("&staticValueSource{v:%[1]q}", svs.v)
}
func (svs *staticValueSource) String() string         { return svs.v }
func (svs *staticValueSource) Lookup() (string, bool) { return svs.v, true }

func TestMapValueSource(t *testing.T) {
	tests := []struct {
		name  string
		m     map[any]any
		key   string
		val   string
		found bool
	}{
		{
			name: "No map no key",
		},
		{
			name: "No map with key",
			key:  "foo",
		},
		{
			name: "Empty map no key",
			m:    map[any]any{},
		},
		{
			name: "Empty map with key",
			key:  "foo",
			m:    map[any]any{},
		},
		{
			name: "Level 1 no key",
			key:  ".foob",
			m: map[any]any{
				"foo": 10,
			},
		},
		{
			name: "Level 1",
			key:  "foobar",
			m: map[any]any{
				"foobar": 10,
			},
			val:   "10",
			found: true,
		},
		{
			name: "Level 2",
			key:  "foo.bar",
			m: map[any]any{
				"foo": map[any]any{
					"bar": 10,
				},
			},
			val:   "10",
			found: true,
		},
		{
			name: "Level 2 invalid key",
			key:  "foo.bar1",
			m: map[any]any{
				"foo": map[any]any{
					"bar": "10",
				},
			},
		},
		{
			name: "Level 2 string map type",
			key:  "foo.bar1",
			m: map[any]any{
				"foo": map[string]any{
					"bar": "10",
				},
			},
		},
		{
			name: "Level 3 no entry",
			key:  "foo.bar.t",
			m: map[any]any{
				"foo": map[any]any{
					"bar": "sss",
				},
			},
		},
		{
			name: "Level 3",
			key:  "foo.bar.t",
			m: map[any]any{
				"foo": map[any]any{
					"bar": map[any]any{
						"t": "sss",
					},
				},
			},
			val:   "sss",
			found: true,
		},
		{
			name: "Level 3 invalid key",
			key:  "foo.bar.t",
			m: map[any]any{
				"foo": map[any]any{
					"bar": map[any]any{
						"t1": 10,
					},
				},
			},
		},
		{
			name: "Level 4 no entry",
			key:  "foo.bar.t.gh",
			m: map[any]any{
				"foo": map[any]any{
					"bar": map[any]any{
						"t1": 10,
					},
				},
			},
		},
		{
			name: "Level 4 slice entry",
			key:  "foo.bar.t.gh",
			m: map[any]any{
				"foo": map[any]any{
					"bar": map[string]any{
						"t": map[any]any{
							"gh": []int{10},
						},
					},
				},
			},
			val:   slPfx() + "[10]",
			found: true,
		},
	}

	for _, test := range tests {
		t.Run(test.key, func(t *testing.T) {
			ms := NewMapSource("test", test.m)
			m := NewMapValueSource(test.key, ms)
			val, b := m.Lookup()
			if !test.found {
				assert.False(t, b)
			} else {
				assert.True(t, b)
				assert.Equal(t, val, test.val)
			}
		})
	}
}

func TestMapSourceLookupTypedSections(t *testing.T) {
	type key string
	source := NewMapSource("config", map[any]any{
		"server": map[string]int{"port": 8080},
		"client": map[any]int{"port": 9090},
		"labels": map[key]string{"name": "api"},
		"codes":  map[int]string{1: "one"},
	})
	port, ok := source.Lookup("server.port")
	require.True(t, ok)
	assert.Equal(t, 8080, port)
	port, ok = source.Lookup("client.port")
	require.True(t, ok)
	assert.Equal(t, 9090, port)
	name, ok := NewMapValueSource("labels.name", source).Lookup()
	require.True(t, ok)
	assert.Equal(t, "api", name)
	for _, path := range []string{"server.missing", "server.port.extra", "codes.1"} {
		_, ok := source.Lookup(path)
		assert.False(t, ok, path)
	}
}

func TestMapSourceLookupNilValue(t *testing.T) {
	source := NewMapSource("config", map[any]any{
		"server": map[string]any{"host": nil},
	})

	value, ok := source.Lookup("server.host")
	require.True(t, ok)
	assert.Nil(t, value)

	_, ok = source.Lookup("server.port")
	assert.False(t, ok)
	_, ok = source.Lookup("server.host.name")
	assert.False(t, ok)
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

// A nil value, such as "port:" in YAML, used to reach the flag as the text
// "<nil>".
func TestMapValueSourceNilValue(t *testing.T) {
	empty := NewMapValueSource("key", NewMapSource("empty", map[any]any{"key": nil}))
	sources := NewValueSourceChain(empty)

	for _, tc := range []struct {
		name string
		flag Flag
		want any
	}{
		{name: "string", flag: &StringFlag{Name: "f", Value: "default", Sources: sources}, want: "default"},
		{name: "int", flag: &IntFlag{Name: "f", Value: 8080, Sources: sources}, want: 8080},
		{name: "bool", flag: &BoolFlag{Name: "f", Value: true, Sources: sources}, want: true},
		{name: "bool with inverse", flag: &BoolWithInverseFlag{Name: "f", Value: true, Sources: sources}, want: true},
		{name: "string slice", flag: &StringSliceFlag{Name: "f", Value: []string{"default"}, Sources: sources}, want: []string{"default"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tc.flag}}
			require.NoError(t, cmd.Run(buildTestContext(t), []string{"app"}))
			assert.Equal(t, tc.want, cmd.Value("f"))
			assert.False(t, cmd.IsSet("f"))
		})
	}

	t.Run("later source", func(t *testing.T) {
		next := NewMapValueSource("key", NewMapSource("next", map[any]any{"key": "value"}))
		cmd := &Command{Flags: []Flag{&StringFlag{Name: "f", Sources: NewValueSourceChain(empty, next)}}}
		require.NoError(t, cmd.Run(buildTestContext(t), []string{"app"}))
		assert.Equal(t, "value", cmd.String("f"))
	})

	t.Run("required", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{&StringFlag{Name: "f", Required: true, Sources: sources}}, Writer: io.Discard}
		require.ErrorContains(t, cmd.Run(buildTestContext(t), []string{"app"}), `Required flag "f" not set`)
	})
}

// encoding/json decodes every number into a float64, which Go formats with an
// exponent from 1e+06 on. Such a number must still reach an integer flag.
func TestMapValueSourceFloatWithoutExponent(t *testing.T) {
	ms := NewMapSource("config", map[any]any{
		"million": float64(1000000),
		"large":   float64(123456789),
		"float32": float32(2000000),
		"small":   0.000001,
		"half":    1.5,
	})
	source := func(key string) ValueSourceChain {
		return NewValueSourceChain(NewMapValueSource(key, ms))
	}

	for _, tc := range []struct {
		name string
		flag Flag
		want any
	}{
		{name: "int", flag: &IntFlag{Name: "million", Sources: source("million")}, want: 1000000},
		{name: "int64", flag: &Int64Flag{Name: "large", Sources: source("large")}, want: int64(123456789)},
		{name: "uint", flag: &UintFlag{Name: "large", Sources: source("large")}, want: uint(123456789)},
		{name: "float32 into int", flag: &IntFlag{Name: "float32", Sources: source("float32")}, want: 2000000},
		{name: "string", flag: &StringFlag{Name: "million", Sources: source("million")}, want: "1000000"},
		{name: "small float", flag: &FloatFlag{Name: "small", Sources: source("small")}, want: 0.000001},
		{name: "fraction", flag: &FloatFlag{Name: "half", Sources: source("half")}, want: 1.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := &Command{
				Flags:  []Flag{tc.flag},
				Action: func(context.Context, *Command) error { return nil },
			}
			require.NoError(t, cmd.Run(buildTestContext(t), []string{"app"}))
			assert.Equal(t, tc.want, cmd.Value(tc.flag.Names()[0]))
		})
	}
}

func TestMapValueSourceTimestamp(t *testing.T) {
	want := time.Date(2020, time.January, 2, 3, 4, 5, 600, time.FixedZone("", 2*60*60))
	ms := NewMapSource("config", map[any]any{"since": want})

	cmd := &Command{
		Flags: []Flag{&TimestampFlag{
			Name:    "since",
			Config:  TimestampConfig{Layouts: []string{time.RFC3339}},
			Sources: NewValueSourceChain(NewMapValueSource("since", ms)),
		}},
		Action: func(context.Context, *Command) error { return nil },
	}
	require.NoError(t, cmd.Run(buildTestContext(t), []string{"app"}))
	assert.True(t, want.Equal(cmd.Timestamp("since")), "got %v", cmd.Timestamp("since"))
}

func TestMapValueSourceStringer(t *testing.T) {
	m := map[any]any{
		"foo": map[any]any{
			"bar": 10,
		},
	}
	mvs := NewMapValueSource("bar", NewMapSource("test", m))

	assert.Equal(t, `&mapValueSource{key:"bar", src:&mapSource{name:"test"}}`, mvs.GoString())
	assert.Equal(t, `key "bar" from map source "test"`, mvs.String())
}

func TestStringFlagPreservesSerializedMapSourceText(t *testing.T) {
	// Serialized maps share the list prefix, but only lists should be joined.
	raw := NewStringMap(map[string]string{"key": "value"}).Serialize()
	t.Setenv("CLI_CONFIG", raw)
	f := &StringFlag{Name: "config", Sources: EnvVars("CLI_CONFIG")}
	require.NoError(t, f.PostParse())
	assert.Equal(t, raw, f.Get())
}

func TestBoolWithInverseFlagMapSourceList(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
		want  bool
	}{
		{"boolean", []bool{true}, true},
		{"string", []string{" false "}, false},
		{"empty", []any{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ms := NewMapSource("config", map[any]any{"color": tc.value})
			f := &BoolWithInverseFlag{
				Name:    "color",
				Value:   !tc.want,
				Sources: NewValueSourceChain(NewMapValueSource("color", ms)),
			}
			require.NoError(t, f.PostParse())
			assert.Equal(t, tc.want, f.Get())
		})
	}

	ms := NewMapSource("config", map[any]any{"color": []bool{true, false}})
	f := &BoolWithInverseFlag{Name: "color", Sources: NewValueSourceChain(NewMapValueSource("color", ms))}
	err := f.PostParse()
	require.ErrorContains(t, err, "true,false")
	assert.NotContains(t, err.Error(), slPfx())
}

func TestMapValueSourceLists(t *testing.T) {
	ms := NewMapSource("config", map[any]any{
		"ports": []any{80, 443},
		"hosts": []string{"a.example", "b.example"},
		"empty": []any{},
	})

	var ports []int
	var hosts []string
	cmd := &Command{
		Flags: []Flag{
			&IntSliceFlag{Name: "ports", Sources: NewValueSourceChain(NewMapValueSource("ports", ms))},
			&StringSliceFlag{Name: "hosts", Sources: NewValueSourceChain(NewMapValueSource("hosts", ms))},
		},
		Action: func(_ context.Context, cmd *Command) error {
			ports = cmd.IntSlice("ports")
			hosts = cmd.StringSlice("hosts")
			return nil
		},
	}

	if err := cmd.Run(context.Background(), []string{"app"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assert.Equal(t, []int{80, 443}, ports)
	assert.Equal(t, []string{"a.example", "b.example"}, hosts)

	var empty []string
	cmd = &Command{
		Flags: []Flag{
			&StringSliceFlag{Name: "empty", Sources: NewValueSourceChain(NewMapValueSource("empty", ms))},
		},
		Action: func(_ context.Context, cmd *Command) error {
			empty = cmd.StringSlice("empty")
			return nil
		},
	}
	if err := cmd.Run(context.Background(), []string{"app"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assert.Empty(t, empty)
}

// A value must survive the separator it is not split on: an element that
// contains a comma, and a command that changes or disables the separator.
func TestMapValueSourceListSeparators(t *testing.T) {
	ms := NewMapSource("config", map[any]any{
		"hosts": []string{"a,b.example", "c.example"},
		"ports": []any{80, 443},
	})

	tests := []struct {
		name  string
		cmd   *Command
		check func(t *testing.T, cmd *Command)
	}{
		{
			name: "element with a comma",
			cmd: &Command{
				Flags: []Flag{
					&StringSliceFlag{Name: "hosts", Sources: NewValueSourceChain(NewMapValueSource("hosts", ms))},
				},
			},
			check: func(t *testing.T, cmd *Command) {
				assert.Equal(t, []string{"a,b.example", "c.example"}, cmd.StringSlice("hosts"))
			},
		},
		{
			name: "custom separator",
			cmd: &Command{
				SliceFlagSeparator: ";",
				Flags: []Flag{
					&IntSliceFlag{Name: "ports", Sources: NewValueSourceChain(NewMapValueSource("ports", ms))},
				},
			},
			check: func(t *testing.T, cmd *Command) {
				assert.Equal(t, []int{80, 443}, cmd.IntSlice("ports"))
			},
		},
		{
			name: "separator disabled",
			cmd: &Command{
				DisableSliceFlagSeparator: true,
				Flags: []Flag{
					&IntSliceFlag{Name: "ports", Sources: NewValueSourceChain(NewMapValueSource("ports", ms))},
				},
			},
			check: func(t *testing.T, cmd *Command) {
				assert.Equal(t, []int{80, 443}, cmd.IntSlice("ports"))
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.cmd.Action = func(_ context.Context, cmd *Command) error {
				test.check(t, cmd)
				return nil
			}
			if err := test.cmd.Run(context.Background(), []string{"app"}); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestMapValueSourceIntegerSliceOverflow(t *testing.T) {
	ms := NewMapSource("config", map[any]any{
		"overflow": []any{10, 1000},
		"mixed":    []any{10, "1000"},
	})
	source := func(key string) ValueSourceChain {
		return NewValueSourceChain(NewMapValueSource(key, ms))
	}
	cfg := IntegerConfig{Base: 2}

	// Decimal 1000 overflows both types. Retrying it as binary would yield 8.
	signed := &Int8SliceFlag{Name: "values", Value: []int8{7}, Config: cfg, Sources: source("overflow")}
	assert.Error(t, signed.PostParse())
	assert.Equal(t, []int8{7}, signed.Get())

	unsigned := &Uint8SliceFlag{Name: "values", Value: []uint8{7}, Config: cfg, Sources: source("overflow")}
	assert.Error(t, unsigned.PostParse())
	assert.Equal(t, []uint8{7}, unsigned.Get())

	// Only quoted values use the configured input base.
	signed.Sources = source("mixed")
	require.NoError(t, signed.PostParse())
	assert.Equal(t, []int8{10, 8}, signed.Get())
}

func TestMapValueSourceScalarIntegerBase(t *testing.T) {
	ms := NewMapSource("config", map[any]any{
		"ten":       10,
		"big":       1000,
		"max":       255,
		"ten-float": float64(10),
	})
	source := func(key string) ValueSourceChain {
		return NewValueSourceChain(NewMapValueSource(key, ms))
	}

	// A typed value is not digits written in the configured base:
	// decimal 10 stays 10 instead of being re-read as binary.
	signed := &IntFlag{Name: "ten", Config: IntegerConfig{Base: 2}, Sources: source("ten")}
	require.NoError(t, signed.PostParse())
	assert.Equal(t, 10, signed.Get())

	// Decimal 1000 overflows int8. Re-reading it as binary would
	// silently turn it into 8, so it is rejected and the default
	// is left untouched.
	small := &Int8Flag{Name: "big", Value: 7, Config: IntegerConfig{Base: 2}, Sources: source("big")}
	assert.Error(t, small.PostParse())
	assert.Equal(t, int8(7), small.Get())

	// Base 16: typed 255 stays 255 instead of becoming 0x255.
	hex := &IntFlag{Name: "max", Config: IntegerConfig{Base: 16}, Sources: source("max")}
	require.NoError(t, hex.PostParse())
	assert.Equal(t, 255, hex.Get())

	unsigned := &Uint8Flag{Name: "ten", Config: IntegerConfig{Base: 2}, Sources: source("ten")}
	require.NoError(t, unsigned.PostParse())
	assert.Equal(t, uint8(10), unsigned.Get())

	// Numbers decoded from JSON or YAML arrive as float64 and are
	// treated the same way.
	fromFloat := &IntFlag{Name: "ten-float", Config: IntegerConfig{Base: 2}, Sources: source("ten-float")}
	require.NoError(t, fromFloat.PostParse())
	assert.Equal(t, 10, fromFloat.Get())

	// Text from an environment variable is digits the user wrote,
	// so it is still read in the configured base.
	t.Setenv("TEN", "10")
	fromEnv := &IntFlag{Name: "ten", Config: IntegerConfig{Base: 2}, Sources: NewValueSourceChain(EnvVar("TEN"))}
	require.NoError(t, fromEnv.PostParse())
	assert.Equal(t, 2, fromEnv.Get())
}

// A list from a map source must reach the flag through its own element parser,
// not through a JSON decode that silently produces zero values, and a scalar
// flag must never see the internal serialization prefix.
func TestMapValueSourceListsWithMismatchedTypes(t *testing.T) {
	ms := NewMapSource("config", map[any]any{
		"anyints":  []any{80, 443},
		"strings":  []string{"80", "443"},
		"mixed":    []any{"a", 2, true},
		"negative": []any{-1},
		"withnil":  []any{80, nil},
		"plain":    []string{"x", "y"},
		"bytes":    []byte{1, 2},
		"structs":  []any{struct{ A int }{1}},
	})

	for _, tc := range []struct {
		name    string
		flag    Flag
		want    any
		wantErr bool
	}{
		{
			name: "ints in a string slice read as their digits",
			flag: &StringSliceFlag{Name: "anyints", Sources: NewValueSourceChain(NewMapValueSource("anyints", ms))},
			want: []string{"80", "443"},
		},
		{
			name: "strings in an int slice are parsed",
			flag: &IntSliceFlag{Name: "strings", Sources: NewValueSourceChain(NewMapValueSource("strings", ms))},
			want: []int{80, 443},
		},
		{
			name: "mixed elements all arrive",
			flag: &StringSliceFlag{Name: "mixed", Sources: NewValueSourceChain(NewMapValueSource("mixed", ms))},
			want: []string{"a", "2", "true"},
		},
		{
			name:    "a negative into an unsigned slice is an error, not a zero",
			flag:    &UintSliceFlag{Name: "negative", Sources: NewValueSourceChain(NewMapValueSource("negative", ms))},
			wantErr: true,
		},
		{
			name:    "a null element is an error, not a zero",
			flag:    &IntSliceFlag{Name: "withnil", Sources: NewValueSourceChain(NewMapValueSource("withnil", ms))},
			wantErr: true,
		},
		{
			name: "a list into a scalar flag never carries the prefix",
			flag: &StringFlag{Name: "plain", Sources: NewValueSourceChain(NewMapValueSource("plain", ms))},
			want: "x,y",
		},
		{
			name: "a []byte is not a list of scalars, so it keeps Go's formatting",
			flag: &StringFlag{Name: "bytes", Sources: NewValueSourceChain(NewMapValueSource("bytes", ms))},
			want: "[1 2]",
		},
		{
			name: "a []byte into a slice flag is not decoded either",
			flag: &StringSliceFlag{Name: "bytes", Sources: NewValueSourceChain(NewMapValueSource("bytes", ms))},
			want: []string{"[1 2]"},
		},
		{
			name: "a slice of structs is not a list of scalars",
			flag: &StringFlag{Name: "structs", Sources: NewValueSourceChain(NewMapValueSource("structs", ms))},
			want: "[{A:1}]",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got any
			cmd := &Command{
				Flags: []Flag{tc.flag},
				Action: func(_ context.Context, cmd *Command) error {
					switch f := tc.flag.(type) {
					case *StringSliceFlag:
						got = cmd.StringSlice(f.Name)
					case *IntSliceFlag:
						got = cmd.IntSlice(f.Name)
					case *UintSliceFlag:
						got = cmd.UintSlice(f.Name)
					case *StringFlag:
						got = cmd.String(f.Name)
					}
					return nil
				},
			}
			err := cmd.Run(context.Background(), []string{"app"})
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

// The serialized form is scanned without a JSON decoder, so the elements that
// a decoder would unescape have to arrive intact: the separator inside a
// value, quotes, backslashes, a newline, empty strings and brackets.
func TestMapValueSourceListElementsSurviveTheSerializedForm(t *testing.T) {
	want := []string{
		"a,b",
		`he said "hi"`,
		`back\slash`,
		"emoji 🎉",
		"",
		"[brackets]",
		"line\nbreak",
		"tab\there",
	}
	ms := NewMapSource("tricky", map[any]any{"tricky": want})

	var got []string
	cmd := &Command{
		Flags: []Flag{
			&StringSliceFlag{Name: "tricky", Sources: NewValueSourceChain(NewMapValueSource("tricky", ms))},
		},
		Action: func(_ context.Context, cmd *Command) error {
			got = cmd.StringSlice("tricky")
			return nil
		},
	}
	require.NoError(t, cmd.Run(context.Background(), []string{"app"}))
	assert.Equal(t, want, got)
}

// JSON has no number for NaN or an infinity, so those elements travel as text.
func TestMapValueSourceNonFiniteFloats(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	src := func(v any) ValueSourceChain {
		return NewValueSourceChain(NewMapValueSource("f", NewMapSource("test", map[any]any{"f": v})))
	}
	for _, tc := range []struct {
		name string
		flag Flag
		want string
	}{
		{"any list", &FloatSliceFlag{Name: "f", Sources: src([]any{1.5, nan, inf, -inf})}, "[1.5 NaN +Inf -Inf]"},
		{"float64 list", &FloatSliceFlag{Name: "f", Sources: src([]float64{1.5, nan, inf, -inf})}, "[1.5 NaN +Inf -Inf]"},
		{"float32 array", &Float32SliceFlag{Name: "f", Sources: src([2]float32{0.1, float32(inf)})}, "[0.1 +Inf]"},
		{"finite elements stay numbers", &StringSliceFlag{Name: "f", Sources: src([]any{1000000.0, inf})}, "[1000000 +Inf]"},
		{"scalar flag", &StringFlag{Name: "f", Sources: src([]any{1.5, inf})}, "1.5,+Inf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tc.flag}}
			require.NoError(t, cmd.Run(t.Context(), []string{"app"}))
			assert.Equal(t, tc.want, fmt.Sprint(cmd.Value("f")))
		})
	}
}

// The serialized scanner is hand-written, so its refusals are pinned here: a
// value that is not the flat array Serialize writes must come back as an
// error, never as a silently truncated list.
func TestSerializedListElements(t *testing.T) {
	for _, tc := range []struct {
		name    string
		in      string
		want    []string
		wantErr bool
	}{
		{name: "strings", in: `["a","b"]`, want: []string{`"a"`, `"b"`}},
		{name: "empty array", in: `[]`, want: []string{}},
		{name: "null", in: `null`},
		{name: "numbers and bools", in: `[80,-1,true]`, want: []string{"80", "-1", "true"}},
		{name: "null element", in: `[80,null]`, wantErr: true},
		{name: "empty element", in: `[1,,2]`, wantErr: true},
		{name: "escapes", in: `["a,b","he said \"hi\"","back\\slash",""]`, want: []string{`"a,b"`, `"he said \"hi\""`, `"back\\slash"`, `""`}},
		{name: "object", in: `{"a":1}`, wantErr: true},
		{name: "unterminated string", in: `["abc]`, wantErr: true},
		{name: "bad escape", in: `["\q"]`, wantErr: true},
		{name: "nested value", in: `[{"a":1}]`, wantErr: true},
		{name: "missing comma", in: `["a" "b"]`, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := serializedListElements(tc.in)
			if tc.wantErr {
				require.Error(t, err, "got %q", got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// A malformed serialized value reaches the caller as an error, not as an empty
// list.
func TestSliceBaseRejectsAMalformedSerializedValue(t *testing.T) {
	var dest []string
	v := StringSlice{}.Create([]string{"old"}, &dest, StringConfig{})
	require.NoError(t, v.Set("a,b"))
	require.Error(t, v.Set(slPfx()+`["c"`))
	assert.Equal(t, []string{"a", "b"}, dest)
}

func TestMapValueSourceScalarIntegerBaseEdgeCases(t *testing.T) {
	ms := NewMapSource("config", map[any]any{
		"unsigned":   uint(10),
		"ten-float":  float64(10),
		"neg-float":  float64(-1),
		"frac-float": float64(10.5),
		"huge-float": float64(2e19),
		"digits":     "10",
		"nothing":    nil,
	})
	source := func(key string) ValueSourceChain {
		return NewValueSourceChain(NewMapValueSource(key, ms))
	}

	// A typed unsigned value takes the unsigned rendering path.
	unsigned := &UintFlag{Name: "unsigned", Config: IntegerConfig{Base: 2}, Sources: source("unsigned")}
	require.NoError(t, unsigned.PostParse())
	assert.Equal(t, uint(10), unsigned.Get())

	// A float64 value for an unsigned flag is rendered as unsigned.
	floatUnsigned := &Uint8Flag{Name: "ten-float", Config: IntegerConfig{Base: 2}, Sources: source("ten-float")}
	require.NoError(t, floatUnsigned.PostParse())
	assert.Equal(t, uint8(10), floatUnsigned.Get())

	// A negative float64 cannot stand for an unsigned value, and a
	// fractional or out-of-range float64 cannot stand for a signed
	// one; all keep the text path, which rejects them.
	negUnsigned := &UintFlag{Name: "neg-float", Config: IntegerConfig{Base: 2}, Sources: source("neg-float")}
	assert.Error(t, negUnsigned.PostParse())

	frac := &IntFlag{Name: "frac-float", Config: IntegerConfig{Base: 2}, Sources: source("frac-float")}
	assert.Error(t, frac.PostParse())

	huge := &IntFlag{Name: "huge-float", Config: IntegerConfig{Base: 2}, Sources: source("huge-float")}
	assert.Error(t, huge.PostParse())

	// A string from a map source is text the user wrote, so it is
	// still read in the configured base like an environment value.
	digits := &IntFlag{Name: "digits", Config: IntegerConfig{Base: 2}, Sources: source("digits")}
	require.NoError(t, digits.PostParse())
	assert.Equal(t, 2, digits.Get())

	// Missing and nil-valued keys report no raw value.
	if rs, ok := NewMapValueSource("absent", ms).(rawValueSource); assert.True(t, ok) {
		_, found := rs.lookupRaw()
		assert.False(t, found)
	}
	if rs, ok := NewMapValueSource("nothing", ms).(rawValueSource); assert.True(t, ok) {
		_, found := rs.lookupRaw()
		assert.False(t, found)
	}
}

// stringerInt is a named integer type whose String method does not
// return its digits, to pin how typed values of such types behave.
type stringerInt int

func (s stringerInt) String() string { return "custom" }

// stringerUint is the unsigned counterpart of stringerInt.
type stringerUint uint

func (s stringerUint) String() string { return "custom" }

// countingMapSource returns a different value on each Lookup, to
// pin that a flag reads its source exactly once.
type countingMapSource struct {
	calls  int
	values []any
}

func (c *countingMapSource) String() string   { return "counting map source" }
func (c *countingMapSource) GoString() string { return "&countingMapSource{}" }

func (c *countingMapSource) Lookup(string) (any, bool) {
	v := c.values[min(c.calls, len(c.values)-1)]
	c.calls++
	if v == nil {
		return nil, false
	}
	return v, true
}

func TestMapValueSourceScalarIntegerBaseReviewCases(t *testing.T) {
	ms := NewMapSource("config", map[any]any{
		"ten":      10,
		"neg-huge": float64(-2e19),
		"pos-huge": float64(2e19),
		"s-int":    stringerInt(10),
		"s-uint":   stringerUint(10),
		"nothing":  nil,
		"nilptr":   (*int)(nil),
	})
	source := func(key string) ValueSourceChain {
		return NewValueSourceChain(NewMapValueSource(key, ms))
	}

	// A typed value stays typed behind nested value source chains:
	// the inner chain around the map source must not drop it back
	// to decimal text to be re-read in the configured base.
	inner := NewValueSourceChain(NewMapValueSource("ten", ms))
	outer := ValueSourceChain{Chain: []ValueSource{&inner}}
	nested := &IntFlag{Name: "x", Config: IntegerConfig{Base: 2}, Sources: outer}
	require.NoError(t, nested.PostParse())
	assert.Equal(t, 10, nested.Get())

	// A chain whose first element does not resolve falls through
	// to the next element, typed value included.
	fallThroughFlag := &IntFlag{
		Name:   "x",
		Config: IntegerConfig{Base: 2},
		Sources: NewValueSourceChain(
			NewMapValueSource("absent", ms),
			NewMapValueSource("ten", ms),
		),
	}
	require.NoError(t, fallThroughFlag.PostParse())
	assert.Equal(t, 10, fallThroughFlag.Get())

	// Inside a nested chain, an element that does not resolve is
	// skipped for the next element, a plain text element resolves
	// as text, and a chain in which nothing resolves sets nothing.
	innerFall := NewValueSourceChain(
		NewMapValueSource("absent", ms),
		NewMapValueSource("ten", ms),
	)
	nestedFall := &IntFlag{
		Name:    "x",
		Config:  IntegerConfig{Base: 2},
		Sources: ValueSourceChain{Chain: []ValueSource{&innerFall}},
	}
	require.NoError(t, nestedFall.PostParse())
	assert.Equal(t, 10, nestedFall.Get())

	t.Setenv("TEN", "10")
	innerEnv := NewValueSourceChain(EnvVar("TEN"))
	nestedEnv := &IntFlag{
		Name:    "x",
		Config:  IntegerConfig{Base: 2},
		Sources: ValueSourceChain{Chain: []ValueSource{&innerEnv}},
	}
	require.NoError(t, nestedEnv.PostParse())
	assert.Equal(t, 2, nestedEnv.Get())

	innerAbsent := NewValueSourceChain(NewMapValueSource("absent", ms))
	nestedAbsent := &IntFlag{
		Name:    "x",
		Value:   7,
		Config:  IntegerConfig{Base: 2},
		Sources: ValueSourceChain{Chain: []ValueSource{&innerAbsent}},
	}
	require.NoError(t, nestedAbsent.PostParse())
	assert.Equal(t, 7, nestedAbsent.Get())

	// The source behind a flag is looked up exactly once: a source
	// whose value changes between lookups must be seen as its
	// first value only.
	counting := &countingMapSource{values: []any{int(10), "10"}}
	once := &IntFlag{
		Name:    "x",
		Config:  IntegerConfig{Base: 2},
		Sources: NewValueSourceChain(NewMapValueSource("ten", counting)),
	}
	require.NoError(t, once.PostParse())
	assert.Equal(t, 10, once.Get())
	assert.Equal(t, 1, counting.calls)

	// A named integer type is its numeric value at every base,
	// even when its String method returns something else: base 10
	// must not fail on the String output while base 2 succeeds.
	for _, base := range []int{2, 10} {
		si := &IntFlag{Name: "s-int", Config: IntegerConfig{Base: base}, Sources: source("s-int")}
		require.NoError(t, si.PostParse(), "base %d", base)
		assert.Equal(t, 10, si.Get(), "base %d", base)

		su := &UintFlag{Name: "s-uint", Config: IntegerConfig{Base: base}, Sources: source("s-uint")}
		require.NoError(t, su.PostParse(), "base %d", base)
		assert.Equal(t, uint(10), su.Get(), "base %d", base)
	}

	// Out-of-range float64 values are rejected on both the signed
	// and the unsigned side, and the default is left untouched:
	// without the range checks these would wrap into range.
	negHuge := &IntFlag{Name: "neg-huge", Value: 7, Config: IntegerConfig{Base: 2}, Sources: source("neg-huge")}
	assert.Error(t, negHuge.PostParse())
	assert.Equal(t, 7, negHuge.Get())

	posHugeSigned := &IntFlag{Name: "pos-huge", Value: 7, Config: IntegerConfig{Base: 2}, Sources: source("pos-huge")}
	assert.Error(t, posHugeSigned.PostParse())
	assert.Equal(t, 7, posHugeSigned.Get())

	posHugeUnsigned := &UintFlag{Name: "pos-huge", Value: 7, Config: IntegerConfig{Base: 2}, Sources: source("pos-huge")}
	assert.Error(t, posHugeUnsigned.PostParse())
	assert.Equal(t, uint(7), posHugeUnsigned.Get())

	// The kind guard: a typed integer only renders for an integer
	// flag kind, never for a string or float flag kind.
	if _, ok := integerSourceText(10, IntegerConfig{Base: 2}, reflect.String); ok {
		t.Error("expected no rendering for a string flag kind")
	}
	if _, ok := integerSourceText(10, IntegerConfig{Base: 2}, reflect.Float64); ok {
		t.Error("expected no rendering for a float flag kind")
	}
	if s, ok := integerSourceText(10, IntegerConfig{Base: 2}, reflect.Int); !ok || s != "1010" {
		t.Errorf("expected 1010 for an int flag kind, got %q, %v", s, ok)
	}

	// A typed nil pointer has nothing to parse either: the flag
	// keeps its default and reports no error.
	nilPtr := &IntFlag{Name: "nilptr", Value: 7, Config: IntegerConfig{Base: 2}, Sources: source("nilptr")}
	require.NoError(t, nilPtr.PostParse())
	assert.Equal(t, 7, nilPtr.Get())

	// The single-lookup path reports missing and nil-valued keys
	// as not found.
	for _, key := range []string{"absent", "nothing", "nilptr"} {
		rs, ok := NewMapValueSource(key, ms).(textAndRawValueSource)
		require.True(t, ok)
		_, _, found := rs.lookupTextAndRaw()
		assert.False(t, found, "key %q", key)
	}
}
