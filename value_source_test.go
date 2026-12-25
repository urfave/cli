package cli

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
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

func TestMapValueSourcePointerValues(t *testing.T) {
	port, name, debug, ratio := 8080, "app", true, 1e6
	tags := []string{"a,b", "c"}
	start := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	timeout := 90 * time.Second
	portPtr := &port
	var noPort *int
	var noValue any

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
		{name: "pointer to nil pointer", value: &noPort},
		{name: "pointer to nil interface", value: &noValue},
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
	cmd := &Command{
		Flags:  []Flag{&IntFlag{Name: "port", Sources: NewValueSourceChain(NewMapValueSource("server.port", config))}},
		Action: func(context.Context, *Command) error { return nil },
	}

	require.NoError(t, cmd.Run(buildTestContext(t), []string{"app"}))
	require.Equal(t, 8080, cmd.Int("port"))
}
