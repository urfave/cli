package cli

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// FlagBase implements every optional flag interface.
var _ interface {
	Flag
	ActionableFlag
	CategorizableFlag
	Countable
	DeprecatedFlag
	DocGenerationMultiValueFlag
	LocalFlag
	RequiredFlag
	SchemaItemsTyper
	SchemaTyper
	StringerSetter
	VisibleFlag
} = (*GenericFlag)(nil)

func TestFlagTypes(t *testing.T) {
	date := func(year int) time.Time { return time.Date(year, time.March, 4, 0, 0, 0, 0, time.UTC) }
	dates := TimestampFlag{Config: TimestampConfig{Layouts: []string{time.DateOnly}}}

	t.Run("bool", flagTypeTest(BoolFlag{}, (*Command).Bool, "true", true, "false", false))
	t.Run("string", flagTypeTest(StringFlag{}, (*Command).String, "a", "a", "b c", "b c"))
	t.Run("int", flagTypeTest(IntFlag{}, (*Command).Int, "-234567", -234567, "42", 42))
	t.Run("int8", flagTypeTest(Int8Flag{}, (*Command).Int8, "-8", -8, "42", 42))
	t.Run("int16", flagTypeTest(Int16Flag{}, (*Command).Int16, "-16", -16, "42", 42))
	t.Run("int32", flagTypeTest(Int32Flag{}, (*Command).Int32, "-32", -32, "42", 42))
	t.Run("int64", flagTypeTest(Int64Flag{}, (*Command).Int64, "-64", -64, "42", 42))
	t.Run("uint", flagTypeTest(UintFlag{}, (*Command).Uint, "234567", 234567, "42", 42))
	t.Run("uint8", flagTypeTest(Uint8Flag{}, (*Command).Uint8, "8", 8, "42", 42))
	t.Run("uint16", flagTypeTest(Uint16Flag{}, (*Command).Uint16, "16", 16, "42", 42))
	t.Run("uint32", flagTypeTest(Uint32Flag{}, (*Command).Uint32, "32", 32, "42", 42))
	t.Run("uint64", flagTypeTest(Uint64Flag{}, (*Command).Uint64, "64", 64, "42", 42))
	t.Run("float", flagTypeTest(FloatFlag{}, (*Command).Float, "-1.25", -1.25, "43.33333", 43.33333))
	t.Run("float32", flagTypeTest(Float32Flag{}, (*Command).Float32, "-1.25", -1.25, "2147483647", 2147483647))
	t.Run("float64", flagTypeTest(Float64Flag{}, (*Command).Float64, "-1.25", -1.25, "43.33333", 43.33333))
	t.Run("duration", flagTypeTest(DurationFlag{}, (*Command).Duration, "30s", 30*time.Second, "30h", 30*time.Hour))
	t.Run("timestamp", flagTypeTest(dates, (*Command).Timestamp, "2006-03-04", date(2006), "2010-03-04", date(2010)))
}

// flagTypeTest returns a test of where a flag of one type takes its value from,
// and where that can be read. It uses two values, a and b, each with the text
// that sets it.
func flagTypeTest[T, C any, V ValueCreator[T, C]](
	base FlagBase[T, C, V], get func(*Command, string) T, aText string, a T, bText string, b T,
) func(*testing.T) {
	names := []string{"flag", "f", "alias"}

	newCommand := func() (*Command, *T) {
		f := base
		f.Name = names[0]
		f.Aliases = names[1:]
		f.Value = a
		f.Destination = new(T)
		f.Sources = EnvVars("APP_UNSET", "APP_FLAG")
		return &Command{Flags: []Flag{&f, &GenericFlag{Name: "other"}}, Action: noop}, f.Destination
	}

	return func(t *testing.T) {
		t.Run("default", func(t *testing.T) {
			cmd, destination := newCommand()
			assert.Equal(t, a, get(cmd, "flag"))

			mustRun(t, cmd)
			assert.Equal(t, a, get(cmd, "flag"))
			assert.Equal(t, a, *destination)
			assert.False(t, cmd.IsSet("flag"))
		})

		t.Run("arguments", func(t *testing.T) {
			t.Setenv("APP_FLAG", aText)
			cmd, destination := newCommand()
			mustRun(t, cmd, "--flag="+aText, "-f="+aText, "--alias="+bText)
			for _, name := range names {
				assert.Equal(t, b, get(cmd, name))
				assert.Equal(t, 3, cmd.Count(name))
				assert.True(t, cmd.IsSet(name))
			}
			assert.Equal(t, b, *destination)
		})

		t.Run("environment", func(t *testing.T) {
			t.Setenv("APP_FLAG", bText)
			cmd, destination := newCommand()
			mustRun(t, cmd)
			for _, name := range names {
				assert.Equal(t, b, get(cmd, name))
				assert.True(t, cmd.IsSet(name))
			}
			assert.Equal(t, b, *destination)
		})

		t.Run("Set before running", func(t *testing.T) {
			cmd, destination := newCommand()
			require.NoError(t, cmd.Set("flag", bText))
			assert.Equal(t, b, get(cmd, "flag"))
			assert.Equal(t, b, *destination)
		})

		t.Run("Set replaces the environment", func(t *testing.T) {
			t.Setenv("APP_FLAG", aText)
			cmd, destination := newCommand()
			mustRun(t, cmd)
			require.NoError(t, cmd.Set("flag", bText))
			assert.Equal(t, b, get(cmd, "flag"))
			assert.Equal(t, b, *destination)
			assert.Equal(t, 1, cmd.Count("flag"))
		})

		t.Run("flag of another type", func(t *testing.T) {
			cmd, _ := newCommand()
			assert.Zero(t, get(cmd, "other"))
		})

		t.Run("unknown flag", func(t *testing.T) {
			cmd, _ := newCommand()
			assert.Zero(t, get(cmd, "missing"))
		})
	}
}

func TestFlagFromEnv(t *testing.T) {
	src := EnvVars("APP_FLAG")
	trim := StringConfig{TrimSpace: true}

	tests := []struct {
		name string
		flag Flag
		env  string
		want any
	}{
		{"bool from a number", &BoolFlag{Name: "flag", Sources: src}, "1", true},
		{"empty bool is false", &BoolFlag{Name: "flag", Value: true, Sources: src}, "", false},
		{"empty bool with inverse is false", &BoolWithInverseFlag{Name: "flag", Value: true, Sources: src}, "", false},
		{"string", &StringFlag{Name: "flag", Sources: src}, " a ", " a "},
		{"trimmed string", &StringFlag{Name: "flag", Sources: src, Config: trim}, " a ", "a"},
		{"empty string", &StringFlag{Name: "flag", Value: "default", Sources: src}, "", ""},
		{"hexadecimal int", &Int64Flag{Name: "flag", Sources: src, Config: IntegerConfig{Base: 16}}, "deadBEEF", int64(0xdeadbeef)},
		{"hexadecimal uint", &Uint64Flag{Name: "flag", Sources: src, Config: IntegerConfig{Base: 16}}, "deadBEEF", uint64(0xdeadbeef)},
		{"octal uint", &Uint64Flag{Name: "flag", Sources: src, Config: IntegerConfig{Base: 8}}, "755", uint64(0o755)},
		{"decimal uint with a leading zero", &Uint64Flag{Name: "flag", Sources: src, Config: IntegerConfig{Base: 10}}, "08", uint64(8)},
		{"float from an integer", &FloatFlag{Name: "flag", Sources: src}, "1", 1.0},
		{"generic", &GenericFlag{Name: "flag", Value: &genericStub{}, Sources: src}, "a,b", "a,b"},
		{"string slice", &StringSliceFlag{Name: "flag", Sources: src}, "a , b ", []string{"a ", " b "}},
		{"trimmed string slice", &StringSliceFlag{Name: "flag", Sources: src, Config: trim}, "a , b ", []string{"a", "b"}},
		{"int slice", &Int64SliceFlag{Name: "flag", Sources: src}, "1,2", []int64{1, 2}},
		{"uint slice", &Uint64SliceFlag{Name: "flag", Sources: src}, "1,2", []uint64{1, 2}},
		{"float slice", &FloatSliceFlag{Name: "flag", Sources: src}, "1.0,2", []float64{1, 2}},
		{"string map", &StringMapFlag{Name: "flag", Sources: src}, "a=1,empty=", map[string]string{"a": "1", "empty": ""}},
		{"trimmed string map", &StringMapFlag{Name: "flag", Sources: src, Config: trim}, "a= 1 ", map[string]string{"a": "1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_FLAG", tt.env)
			cmd := &Command{Flags: []Flag{tt.flag}, Action: noop}
			mustRun(t, cmd)
			assert.Equal(t, tt.want, cmd.Value("flag"))
			assert.True(t, cmd.IsSet("flag"))
			assert.Equal(t, tt.flag.Names(), cmd.FlagNames())
		})
	}
}

func TestFlagFromEnvError(t *testing.T) {
	src := EnvVars("APP_FLAG")
	octal := IntegerConfig{Base: 8}

	tests := []struct {
		name     string
		flag     Flag
		env      string
		wantType string
	}{
		{"bool", &BoolFlag{Name: "flag", Sources: src}, "a", "bool"},
		{"duration", &DurationFlag{Name: "flag", Sources: src}, "a", "time.Duration"},
		{"int", &Int64Flag{Name: "flag", Sources: src}, "a", "int64"},
		{"int from a float", &Int64Flag{Name: "flag", Sources: src}, "1.2", "int64"},
		{"octal int", &Int64Flag{Name: "flag", Sources: src, Config: octal}, "08", "int64"},
		{"uint", &Uint64Flag{Name: "flag", Sources: src}, "a", "uint64"},
		{"uint from a float", &Uint64Flag{Name: "flag", Sources: src}, "1.2", "uint64"},
		{"octal uint", &Uint64Flag{Name: "flag", Sources: src, Config: octal}, "08", "uint64"},
		{"float", &FloatFlag{Name: "flag", Sources: src}, "a", "float64"},
		{"int slice", &Int64SliceFlag{Name: "flag", Sources: src}, "a", "[]int64"},
		{"int slice from a float", &Int64SliceFlag{Name: "flag", Sources: src}, "1.2,2", "[]int64"},
		{"uint slice", &Uint64SliceFlag{Name: "flag", Sources: src}, "a", "[]uint64"},
		{"uint slice from a float", &Uint64SliceFlag{Name: "flag", Sources: src}, "1.2,2", "[]uint64"},
		{"float slice", &FloatSliceFlag{Name: "flag", Sources: src}, "a", "[]float64"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_FLAG", tt.env)
			_, err := run(t, &Command{Flags: []Flag{tt.flag}, Action: noop})
			assert.ErrorContains(t, err, fmt.Sprintf(
				`could not parse %q as %s value from environment variable "APP_FLAG" for flag flag: `, tt.env, tt.wantType))
		})
	}
}

// Only a string or a bool can have an empty value. For any other type, an empty
// source must not count as setting the flag.
func TestFlagFromEmptyEnv(t *testing.T) {
	src := EnvVars("APP_EMPTY", "APP_FLAG")

	t.Run("keeps the default", func(t *testing.T) {
		t.Setenv("APP_EMPTY", "")
		cmd := &Command{
			Flags: []Flag{
				&IntFlag{Name: "int", Value: 80, Sources: src},
				&StringSliceFlag{Name: "slice", Value: []string{"a"}, Sources: src},
				&GenericFlag{Name: "generic", Sources: src},
			},
			Action: noop,
		}
		mustRun(t, cmd)
		assert.Equal(t, 80, cmd.Int("int"))
		assert.Equal(t, []string{"a"}, cmd.StringSlice("slice"))
		assert.Nil(t, cmd.Generic("generic"))
		assert.Empty(t, cmd.FlagNames())
	})

	t.Run("does not satisfy Required", func(t *testing.T) {
		t.Setenv("APP_EMPTY", "")
		for _, f := range []Flag{
			&IntFlag{Name: "flag", Required: true, Sources: src},
			&DurationFlag{Name: "flag", Required: true, Sources: src},
		} {
			_, err := run(t, &Command{Flags: []Flag{f}, Action: noop})
			assert.EqualError(t, err, `Required flag "flag" not set`)
		}
	})

	t.Run("does not hide a later source", func(t *testing.T) {
		t.Setenv("APP_EMPTY", "")
		t.Setenv("APP_FLAG", "8080")
		cmd := &Command{Flags: []Flag{&IntFlag{Name: "flag", Value: 80, Sources: src}}, Action: noop}
		mustRun(t, cmd)
		assert.Equal(t, 8080, cmd.Int("flag"))
		assert.True(t, cmd.IsSet("flag"))
	})
}

func TestFlagFromEnvErrorBeforeLaterSource(t *testing.T) {
	t.Setenv("APP_BAD", "abc")
	t.Setenv("APP_FLAG", "8080")
	_, err := run(t, &Command{
		Flags:  []Flag{&IntFlag{Name: "flag", Sources: EnvVars("APP_BAD", "APP_FLAG")}},
		Action: noop,
	})
	assert.ErrorContains(t, err, `could not parse "abc" as int value from environment variable "APP_BAD" for flag flag: `)
}

func TestFlagActionFromEnv(t *testing.T) {
	t.Setenv("APP_FLAG", "42")
	var got []int
	mustRun(t, &Command{
		Flags: []Flag{&IntFlag{
			Name:    "flag",
			Sources: EnvVars("APP_FLAG"),
			Action: func(_ context.Context, _ *Command, v int) error {
				got = append(got, v)
				return nil
			},
		}},
		Action: noop,
	})
	assert.Equal(t, []int{42}, got)
}

func TestFlagValidator(t *testing.T) {
	src := EnvVars("APP_FLAG")
	positive := func(v int64) error {
		if v <= 0 {
			return errors.New("must be positive")
		}
		return nil
	}
	enabled := func(v bool) error {
		if !v {
			return errors.New("must be true")
		}
		return nil
	}

	tests := []struct {
		name    string
		flag    Flag
		args    []string
		wantErr string
	}{
		{
			name: "valid argument",
			flag: &Int64Flag{Name: "flag", Validator: positive},
			args: []string{"--flag=1"},
		},
		{
			name:    "invalid argument",
			flag:    &Int64Flag{Name: "flag", Value: 5, Validator: positive},
			args:    []string{"--flag=-1"},
			wantErr: `invalid value "-1" for flag -flag: must be positive`,
		},
		{
			name: "default is not validated",
			flag: &Int64Flag{Name: "flag", Value: -1, Validator: positive},
		},
		{
			name:    "ValidateDefaults",
			flag:    &Int64Flag{Name: "flag", Value: -1, Validator: positive, ValidateDefaults: true},
			args:    []string{"--flag=1"},
			wantErr: "must be positive",
		},
		{
			// An empty source reads as false.
			name:    "empty source of a bool",
			flag:    &BoolFlag{Name: "flag", Value: true, Sources: src, Validator: enabled},
			wantErr: `could not parse "false" as bool value from environment variable "APP_FLAG" for flag flag: must be true`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_FLAG", "")
			_, err := run(t, &Command{Flags: []Flag{tt.flag}, Action: noop}, tt.args...)
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			assert.NoError(t, err)
		})
	}

	t.Run("Set before running validates the default", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{&Int64Flag{Name: "flag", Value: -1, Validator: positive, ValidateDefaults: true}}}
		assert.EqualError(t, cmd.Set("flag", "1"), "must be positive")
	})
}

// A value the Validator rejects must change nothing, like a value that does
// not parse: the destination keeps its previous value and the flag is not
// marked set or counted.
func TestFlagValidatorRejectedValueNotStored(t *testing.T) {
	notBad := func(v string) error {
		if v == "bad" {
			return errors.New("bad value")
		}
		return nil
	}

	t.Run("string", func(t *testing.T) {
		dest := "orig"
		cmd := &Command{Flags: []Flag{&StringFlag{
			Name: "flag", Value: "def", Destination: &dest, Validator: notBad,
		}}, Action: noop}

		_, err := run(t, cmd, "--flag=bad")
		assert.EqualError(t, err, `invalid value "bad" for flag -flag: bad value`)
		assert.Equal(t, "def", dest)
		assert.Equal(t, "def", cmd.String("flag"))
		assert.False(t, cmd.IsSet("flag"))
		assert.Zero(t, cmd.Count("flag"))

		mustRun(t, cmd, "--flag=good")
		assert.Equal(t, "good", dest)
		assert.True(t, cmd.IsSet("flag"))
		assert.Equal(t, 1, cmd.Count("flag"))
	})

	t.Run("int", func(t *testing.T) {
		var dest int64
		cmd := &Command{Flags: []Flag{&Int64Flag{
			Name: "flag", Value: 5, Destination: &dest,
			Validator: func(v int64) error {
				if v <= 0 {
					return errors.New("must be positive")
				}
				return nil
			},
		}}, Action: noop}

		_, err := run(t, cmd, "--flag=-1")
		assert.EqualError(t, err, `invalid value "-1" for flag -flag: must be positive`)
		assert.EqualValues(t, 5, dest)
		assert.False(t, cmd.IsSet("flag"))
		assert.Zero(t, cmd.Count("flag"))

		mustRun(t, cmd, "--flag=7")
		assert.EqualValues(t, 7, dest)
		assert.True(t, cmd.IsSet("flag"))
		assert.Equal(t, 1, cmd.Count("flag"))
	})

	t.Run("slice", func(t *testing.T) {
		var dest []string
		fl := &StringSliceFlag{
			Name: "flag", Value: []string{"def"}, Destination: &dest,
			Validator: func(v []string) error {
				for _, s := range v {
					if s == "bad" {
						return errors.New("bad value")
					}
				}
				return nil
			},
		}

		assert.EqualError(t, fl.Set("", "bad"), "bad value")
		assert.Equal(t, []string{"def"}, dest)
		assert.False(t, fl.IsSet())
		assert.Zero(t, fl.Count())

		// The first accepted value replaces the default; it does not
		// append to the rejected value.
		require.NoError(t, fl.Set("", "good"))
		assert.Equal(t, []string{"good"}, dest)
		assert.True(t, fl.IsSet())
		assert.Equal(t, 1, fl.Count())

		// A rejected repeat set leaves the accumulated value alone.
		assert.EqualError(t, fl.Set("", "bad"), "bad value")
		assert.Equal(t, []string{"good"}, dest)
		assert.Equal(t, 1, fl.Count())

		require.NoError(t, fl.Set("", "more"))
		assert.Equal(t, []string{"good", "more"}, dest)
		assert.Equal(t, 2, fl.Count())

		// One rejected value appends nothing, not even its valid elements.
		assert.EqualError(t, fl.Set("", "x,bad"), "bad value")
		assert.Equal(t, []string{"good", "more"}, dest)
		assert.Equal(t, 2, fl.Count())
	})

	t.Run("map", func(t *testing.T) {
		var dest map[string]string
		fl := &StringMapFlag{
			Name: "flag", Value: map[string]string{"k": "def"}, Destination: &dest,
			Validator: func(v map[string]string) error {
				for _, s := range v {
					if s == "bad" {
						return errors.New("bad value")
					}
				}
				return nil
			},
		}

		assert.EqualError(t, fl.Set("", "a=bad"), "bad value")
		assert.Equal(t, map[string]string{"k": "def"}, dest)
		assert.False(t, fl.IsSet())
		assert.Zero(t, fl.Count())

		require.NoError(t, fl.Set("", "a=1"))
		assert.Equal(t, map[string]string{"a": "1"}, dest)

		assert.EqualError(t, fl.Set("", "b=bad"), "bad value")
		assert.Equal(t, map[string]string{"a": "1"}, dest)
		assert.Equal(t, 1, fl.Count())

		require.NoError(t, fl.Set("", "b=2"))
		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, dest)
		assert.Equal(t, 2, fl.Count())

		// One rejected value merges nothing, not even its valid pairs.
		assert.EqualError(t, fl.Set("", "c=3,d=bad"), "bad value")
		assert.Equal(t, map[string]string{"a": "1", "b": "2"}, dest)
		assert.Equal(t, 2, fl.Count())
	})

	t.Run("bool config count", func(t *testing.T) {
		var dest bool
		var count int
		cmd := &Command{Flags: []Flag{&BoolFlag{
			Name: "flag", Destination: &dest, Config: BoolConfig{Count: &count},
			Validator: func(v bool) error {
				if !v {
					return errors.New("must be true")
				}
				return nil
			},
		}}, Action: noop}

		_, err := run(t, cmd, "--flag=false")
		assert.EqualError(t, err, `invalid value "false" for flag -flag: must be true`)
		assert.False(t, dest)
		assert.False(t, cmd.IsSet("flag"))
		assert.Zero(t, cmd.Count("flag"))
		assert.Zero(t, count)

		mustRun(t, cmd, "--flag")
		assert.True(t, dest)
		assert.Equal(t, 1, cmd.Count("flag"))
		assert.Equal(t, 1, count)
	})

	t.Run("from source, then rejected override", func(t *testing.T) {
		t.Setenv("APP_FLAG", "from-env")
		dest := "orig"
		cmd := &Command{Flags: []Flag{&StringFlag{
			Name: "flag", Value: "def", Destination: &dest,
			Sources: EnvVars("APP_FLAG"), Validator: notBad,
		}}, Action: noop}

		mustRun(t, cmd)
		assert.Equal(t, "from-env", dest)
		assert.True(t, cmd.IsSet("flag"))
		assert.Equal(t, 1, cmd.Count("flag"))

		// A rejected override keeps the source value and its count.
		assert.EqualError(t, cmd.Set("flag", "bad"), "bad value")
		assert.Equal(t, "from-env", dest)
		assert.True(t, cmd.IsSet("flag"))
		assert.Equal(t, 1, cmd.Count("flag"))

		require.NoError(t, cmd.Set("flag", "good"))
		assert.Equal(t, "good", dest)
		assert.Equal(t, 1, cmd.Count("flag"))
	})

	t.Run("only once can be retried after rejection", func(t *testing.T) {
		dest := "orig"
		cmd := &Command{Flags: []Flag{&StringFlag{
			Name: "flag", Value: "def", Destination: &dest,
			OnlyOnce: true, Validator: notBad,
		}}, Action: noop}

		assert.EqualError(t, cmd.Set("flag", "bad"), "bad value")
		assert.Equal(t, "def", dest)
		assert.Zero(t, cmd.Count("flag"))

		require.NoError(t, cmd.Set("flag", "good"))
		assert.Equal(t, "good", dest)
		assert.Equal(t, 1, cmd.Count("flag"))
	})

	t.Run("rejected source value", func(t *testing.T) {
		t.Setenv("APP_FLAG", "bad")
		dest := "orig"
		cmd := &Command{Flags: []Flag{&StringFlag{
			Name: "flag", Value: "def", Destination: &dest,
			Sources: EnvVars("APP_FLAG"), Validator: notBad,
		}}, Action: noop}

		_, err := run(t, cmd)
		require.Error(t, err)
		assert.Equal(t, "def", dest)
		assert.False(t, cmd.IsSet("flag"))
		assert.Zero(t, cmd.Count("flag"))
	})
}

// plainText is the creator of a value that has nothing but the methods of
// Value. getInt makes Get return a value of another type than the flag's.
type plainText struct{}

type plainTextConfig struct{ getInt bool }

type plainTextValue struct {
	text   *string
	getInt bool
}

func (plainText) Create(v string, p *string, c plainTextConfig) Value {
	*p = v
	return plainTextValue{text: p, getInt: c.getInt}
}

func (plainText) ToString(v string) string { return "<" + v + ">" }

func (v plainTextValue) Set(s string) error { *v.text = s; return nil }
func (v plainTextValue) String() string     { return *v.text }
func (v plainTextValue) Get() any {
	if v.getInt {
		return len(*v.text)
	}
	return *v.text
}

// The creator formats the default of a flag if its value can't.
func TestFlagErrorCause(t *testing.T) {
	errRejected := errors.New("rejected")
	for _, tt := range []struct {
		name, value string
		want        error
	}{
		{name: "value", value: "128", want: strconv.ErrRange},
		{name: "Validator", value: "1", want: errRejected},
	} {
		cmd := &Command{
			Flags: []Flag{&Int8Flag{
				Name:      "flag",
				Sources:   EnvVars("APP_FLAG"),
				Validator: func(int8) error { return errRejected },
			}},
			Action: noop,
		}
		t.Run(tt.name+" from an argument", func(t *testing.T) {
			_, err := run(t, cmd, "--flag="+tt.value)
			assert.ErrorIs(t, err, tt.want)
		})
		t.Run(tt.name+" from a source", func(t *testing.T) {
			t.Setenv("APP_FLAG", tt.value)
			_, err := run(t, cmd)
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestFlagErrorExitCode(t *testing.T) {
	codes := captureExit(t)
	out := captureErrWriter(t)
	cmd := &Command{
		Flags: []Flag{&Int8Flag{
			Name:      "flag",
			Validator: func(int8) error { return Exit("not allowed", 3) },
		}},
		OnUsageError: func(_ context.Context, _ *Command, err error, _ bool) error { return err },
		Action:       noop,
	}

	_, err := run(t, cmd, "--flag=1")
	require.Error(t, err)
	assert.Equal(t, []int{3}, *codes)
	assert.Equal(t, "invalid value \"1\" for flag -flag: not allowed\n", out.String())
}

func TestFlagCustomCreatorDefault(t *testing.T) {
	fl := &FlagBase[string, plainTextConfig, plainText]{Name: "flag", Value: "a"}
	assert.Equal(t, "<a>", fl.GetValue())
	assert.Equal(t, "--flag string\t(default: <a>)", fl.String())
}

func TestFlagCustomValueOfWrongType(t *testing.T) {
	fl := &FlagBase[string, plainTextConfig, plainText]{
		Name:   "flag",
		Config: plainTextConfig{getInt: true},
		Action: func(context.Context, *Command, string) error { return nil },
	}
	cmd := &Command{Flags: []Flag{fl}, Action: noop}

	assert.PanicsWithError(t, "interface conversion: interface {} is int, not string", func() {
		_, _ = run(t, cmd, "--flag", "abc")
	})
	assert.Equal(t, 3, cmd.Value("flag"))
}

func TestFlagFields(t *testing.T) {
	zero := &GenericFlag{}
	assert.Equal(t, []string{""}, zero.Names())
	assert.False(t, zero.IsSet())
	assert.False(t, zero.IsRequired())
	assert.True(t, zero.IsVisible())
	assert.False(t, zero.IsLocal())
	assert.True(t, zero.IsDefaultVisible())
	assert.True(t, zero.TakesValue())
	assert.False(t, zero.IsBoolFlag())
	assert.False(t, zero.IsMultiValueFlag())
	assert.Empty(t, zero.TypeName())
	assert.Empty(t, zero.GetEnvVars())
	assert.NoError(t, zero.RunAction(t.Context(), &Command{}))

	f := &GenericFlag{
		Name:        "flag",
		Aliases:     []string{"f"},
		Category:    "category",
		Usage:       "usage",
		DefaultText: "default",
		Deprecated:  "use another",
		HideDefault: true,
		Hidden:      true,
		Local:       true,
		Required:    true,
		Sources:     EnvVars("APP_FLAG"),
	}
	assert.Equal(t, []string{"flag", "f"}, f.Names())
	assert.Equal(t, "category", f.GetCategory())
	assert.Equal(t, "usage", f.GetUsage())
	assert.Equal(t, "default", f.GetDefaultText())
	assert.Equal(t, "use another", f.GetDeprecated())
	assert.Equal(t, []string{"APP_FLAG"}, f.GetEnvVars())
	assert.False(t, f.IsDefaultVisible())
	assert.False(t, f.IsVisible())
	assert.True(t, f.IsLocal())
	assert.True(t, f.IsRequired())

	f.SetCategory("other")
	assert.Equal(t, "other", f.GetCategory())
}

// A name used to hold the aliases as well, as in "flag, f".
func TestFlagNamesDropV1Aliases(t *testing.T) {
	assert.Equal(t, []string{"flag", "alias"}, FlagNames("flag, f", []string{"alias a"}))
}

func TestFlagsByName(t *testing.T) {
	flags := FlagsByName{
		&StringFlag{Name: "b2"},
		&Int64Flag{Name: "a0"},
		&FloatFlag{Name: "b1"},
	}
	sort.Sort(flags)

	var names []string
	for _, f := range flags {
		names = append(names, f.Names()...)
	}
	assert.Equal(t, []string{"a0", "b1", "b2"}, names)
}

func TestFlagsByNameWithoutNames(t *testing.T) {
	nameless := &namelessFlag{}
	flags := FlagsByName{&StringFlag{Name: "a"}, nameless, &StringFlag{Name: "b"}}
	sort.Sort(flags)
	assert.Same(t, nameless, flags[0])
}

func TestFlagLookupsReturnCopies(t *testing.T) {
	cmd := &Command{Flags: []Flag{
		&StringMapFlag{Name: "labels"},
		&StringSliceFlag{Name: "tags"},
		&IntSliceFlag{Name: "ints"},
		&UintSliceFlag{Name: "uints"},
	}}
	mustRun(t, cmd, "--labels", "env=prod", "--tags", "a,b", "--ints", "1,2", "--uints", "3,4")

	delete(cmd.StringMap("labels"), "env")
	cmd.StringSlice("tags")[0] = "c"
	cmd.IntSlice("ints")[0] = 10
	cmd.UintSlice("uints")[0] = 10

	assert.Equal(t, map[string]string{"env": "prod"}, cmd.StringMap("labels"))
	assert.Equal(t, []string{"a", "b"}, cmd.StringSlice("tags"))
	assert.Equal(t, []int{1, 2}, cmd.IntSlice("ints"))
	assert.Equal(t, []uint{3, 4}, cmd.UintSlice("uints"))
}

func TestHasFlag(t *testing.T) {
	f := &StringFlag{Name: "flag"}
	flags := []Flag{&StringFlag{Name: "other"}, f}
	assert.True(t, hasFlag(flags, f))
	assert.False(t, hasFlag(flags, &StringFlag{Name: "flag"}))
}

func TestAllFlagsKeepsCallerArray(t *testing.T) {
	flags := []Flag{&StringFlag{Name: "a"}, &StringFlag{Name: "b"}}
	group := &StringFlag{Name: "group"}
	cmd := &Command{
		Flags:                  flags[:1],
		MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{Flags: [][]Flag{{group}}}},
	}
	assert.Equal(t, []Flag{flags[0], group}, cmd.allFlags())
	assert.Equal(t, []string{"b"}, flags[1].Names())
}

func TestFlagSchemaType(t *testing.T) {
	tests := []struct {
		name string
		flag interface {
			SchemaTyper
			SchemaItemsTyper
		}
		want      string
		wantItems string
	}{
		{"bool", &BoolFlag{}, "boolean", ""},
		{"string", &StringFlag{}, "string", ""},
		{"int", &IntFlag{}, "integer", ""},
		{"int8", &Int8Flag{}, "integer", ""},
		{"int16", &Int16Flag{}, "integer", ""},
		{"int32", &Int32Flag{}, "integer", ""},
		{"int64", &Int64Flag{}, "integer", ""},
		{"uint", &UintFlag{}, "integer", ""},
		{"uint8", &Uint8Flag{}, "integer", ""},
		{"uint16", &Uint16Flag{}, "integer", ""},
		{"uint32", &Uint32Flag{}, "integer", ""},
		{"uint64", &Uint64Flag{}, "integer", ""},
		{"float", &FloatFlag{}, "number", ""},
		{"float32", &Float32Flag{}, "number", ""},
		{"float64", &Float64Flag{}, "number", ""},
		{"duration", &DurationFlag{Value: time.Second}, "duration", ""},
		{"timestamp", &TimestampFlag{Value: time.Now()}, "date-time", ""},
		{"generic", &GenericFlag{}, "", ""},
		{"text", &TextFlag{}, "", ""},
		{"string slice", &StringSliceFlag{}, "array", "string"},
		{"int slice", &IntSliceFlag{}, "array", "integer"},
		{"int8 slice", &Int8SliceFlag{}, "array", "integer"},
		{"int16 slice", &Int16SliceFlag{}, "array", "integer"},
		{"int32 slice", &Int32SliceFlag{}, "array", "integer"},
		{"int64 slice", &Int64SliceFlag{}, "array", "integer"},
		{"uint slice", &UintSliceFlag{}, "array", "integer"},
		{"uint8 slice", &Uint8SliceFlag{}, "array", "integer"},
		{"uint16 slice", &Uint16SliceFlag{}, "array", "integer"},
		{"uint32 slice", &Uint32SliceFlag{}, "array", "integer"},
		{"uint64 slice", &Uint64SliceFlag{}, "array", "integer"},
		{"float slice", &FloatSliceFlag{}, "array", "number"},
		{"float32 slice", &Float32SliceFlag{}, "array", "number"},
		{"float64 slice", &Float64SliceFlag{}, "array", "number"},
		{"string map", &StringMapFlag{}, "object", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.flag.SchemaType())
			assert.Equal(t, tt.wantItems, tt.flag.SchemaItemsType())
		})
	}
}

func BenchmarkCommandString(b *testing.B) {
	cmd := &Command{Flags: []Flag{
		&StringFlag{Name: "config", Value: "config.yaml"},
		&StringFlag{Name: "host", Value: "localhost"},
		&IntFlag{Name: "port", Value: 8080},
		&BoolFlag{Name: "verbose"},
		&StringFlag{Name: "output", Value: "text"},
	}}
	for _, name := range []string{"config", "host", "output"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				cmd.String(name)
			}
		})
	}
}
