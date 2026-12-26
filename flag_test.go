package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"sort"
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

func TestFlagValidatorErrorPreservesState(t *testing.T) {
	t.Run("IntFlag OnlyOnce retry", func(t *testing.T) {
		var dest int
		cmd := &Command{
			Flags: []Flag{
				&IntFlag{
					Name:        "port",
					Value:       8080,
					Destination: &dest,
					OnlyOnce:    true,
					Validator: func(p int) error {
						if p < 1024 {
							return errors.New("port must be >= 1024")
						}
						return nil
					},
				},
			},
		}

		require.ErrorContains(t, cmd.Set("port", "80"), "port must be >= 1024")
		assert.Equal(t, 8080, cmd.Int("port"))
		assert.Equal(t, 8080, dest)
		assert.False(t, cmd.IsSet("port"))
		assert.Zero(t, cmd.Count("port"))

		require.NoError(t, cmd.Set("port", "9090"))
		assert.Equal(t, 9090, cmd.Int("port"))
		assert.Equal(t, 9090, dest)
		assert.True(t, cmd.IsSet("port"))
		assert.Equal(t, 1, cmd.Count("port"))

		require.ErrorContains(t, cmd.Set("port", "9091"), "can't duplicate this flag")
		assert.Equal(t, 9090, cmd.Int("port"))
	})

	t.Run("IntFlag rejected CLI override keeps source value", func(t *testing.T) {
		t.Setenv("TEST_VALIDATOR_PORT", "8080")
		var dest int
		var seenPort int
		var seenSet bool
		var seenCount int
		fl := &IntFlag{
			Name:        "port",
			Value:       3000,
			Destination: &dest,
			Sources:     EnvVars("TEST_VALIDATOR_PORT"),
			Validator: func(p int) error {
				if p < 1024 {
					return errors.New("port must be >= 1024")
				}
				return nil
			},
		}
		cmd := &Command{
			Name:      "app",
			Flags:     []Flag{fl},
			Writer:    io.Discard,
			ErrWriter: io.Discard,
			Commands: []*Command{
				{
					Name: "serve",
					OnUsageError: func(_ context.Context, c *Command, err error, _ bool) error {
						seenPort = c.Int("port")
						seenSet = c.IsSet("port")
						seenCount = c.Count("port")
						return err
					},
				},
			},
		}

		// Subcommand override runs after the parent's PostParse loaded the source value.
		err := cmd.Run(t.Context(), []string{"app", "serve", "--port", "80"})
		require.ErrorContains(t, err, "port must be >= 1024")
		assert.Equal(t, 8080, seenPort)
		assert.Equal(t, 8080, dest)
		assert.True(t, seenSet)
		assert.Equal(t, 1, seenCount)
		assert.True(t, fl.isFromSource())
	})

	t.Run("StringSliceFlag default and subsequent retry", func(t *testing.T) {
		cmd := &Command{
			Flags: []Flag{
				&StringSliceFlag{
					Name:  "tags",
					Value: []string{"default"},
					Validator: func(s []string) error {
						if slices.Contains(s, "bad") {
							return errors.New("bad tag")
						}
						return nil
					},
				},
			},
		}

		require.ErrorContains(t, cmd.Set("tags", "bad"), "bad tag")
		assert.Equal(t, []string{"default"}, cmd.StringSlice("tags"))
		assert.False(t, cmd.IsSet("tags"))
		assert.Zero(t, cmd.Count("tags"))

		require.NoError(t, cmd.Set("tags", "ok"))
		assert.Equal(t, []string{"ok"}, cmd.StringSlice("tags"))
		assert.True(t, cmd.IsSet("tags"))
		assert.Equal(t, 1, cmd.Count("tags"))

		require.ErrorContains(t, cmd.Set("tags", "bad"), "bad tag")
		assert.Equal(t, []string{"ok"}, cmd.StringSlice("tags"))
		assert.Equal(t, 1, cmd.Count("tags"))

		require.NoError(t, cmd.Set("tags", "ok2"))
		assert.Equal(t, []string{"ok", "ok2"}, cmd.StringSlice("tags"))
		assert.Equal(t, 2, cmd.Count("tags"))
	})

	t.Run("StringSliceFlag rejected CLI override keeps source value", func(t *testing.T) {
		t.Setenv("TEST_VALIDATOR_TAGS", "env1,env2")
		fl := &StringSliceFlag{
			Name:    "tags",
			Value:   []string{"default"},
			Sources: EnvVars("TEST_VALIDATOR_TAGS"),
			Validator: func(s []string) error {
				if slices.Contains(s, "bad") {
					return errors.New("bad tag")
				}
				return nil
			},
		}
		cmd := &Command{
			Name:      "app",
			Flags:     []Flag{fl},
			Writer:    io.Discard,
			ErrWriter: io.Discard,
			Commands:  []*Command{{Name: "run"}},
		}

		err := cmd.Run(t.Context(), []string{"app", "run", "--tags", "bad"})
		require.ErrorContains(t, err, "bad tag")
		assert.Equal(t, []string{"env1", "env2"}, cmd.StringSlice("tags"))
		assert.Equal(t, 1, cmd.Count("tags"))
		assert.True(t, fl.isFromSource())
	})

	t.Run("StringMapFlag default and subsequent retry", func(t *testing.T) {
		cmd := &Command{
			Flags: []Flag{
				&StringMapFlag{
					Name:  "labels",
					Value: map[string]string{"d": "0"},
					Validator: func(m map[string]string) error {
						if _, bad := m["bad"]; bad {
							return errors.New("bad key")
						}
						return nil
					},
				},
			},
		}

		require.ErrorContains(t, cmd.Set("labels", "bad=x"), "bad key")
		assert.Equal(t, map[string]string{"d": "0"}, cmd.StringMap("labels"))
		assert.False(t, cmd.IsSet("labels"))
		assert.Zero(t, cmd.Count("labels"))

		require.NoError(t, cmd.Set("labels", "a=1"))
		assert.Equal(t, map[string]string{"a": "1"}, cmd.StringMap("labels"))
		assert.Equal(t, 1, cmd.Count("labels"))

		require.ErrorContains(t, cmd.Set("labels", "a=changed,bad=y"), "bad key")
		assert.Equal(t, map[string]string{"a": "1"}, cmd.StringMap("labels"))
		assert.Equal(t, 1, cmd.Count("labels"))
	})

	t.Run("BoolFlag Count on rejected set and source override", func(t *testing.T) {
		cnt := 0
		cmd := &Command{
			Flags: []Flag{
				&BoolFlag{
					Name:   "debug",
					Value:  true,
					Config: BoolConfig{Count: &cnt},
					Validator: func(b bool) error {
						if !b {
							return errors.New("must be true")
						}
						return nil
					},
				},
			},
		}

		require.ErrorContains(t, cmd.Set("debug", "false"), "must be true")
		assert.True(t, cmd.Bool("debug"))
		assert.False(t, cmd.IsSet("debug"))
		assert.Zero(t, cmd.Count("debug"))
		assert.Zero(t, cnt)

		t.Setenv("TEST_VALIDATOR_DEBUG", "true")
		cnt2 := 0
		fl2 := &BoolFlag{
			Name:    "debug",
			Sources: EnvVars("TEST_VALIDATOR_DEBUG"),
			Config:  BoolConfig{Count: &cnt2},
			Validator: func(b bool) error {
				if !b {
					return errors.New("must be true")
				}
				return nil
			},
		}
		cmd2 := &Command{
			Name:      "app",
			Flags:     []Flag{fl2},
			Writer:    io.Discard,
			ErrWriter: io.Discard,
			Commands:  []*Command{{Name: "run"}},
		}
		require.ErrorContains(t, cmd2.Run(t.Context(), []string{"app", "run", "--debug=false"}), "must be true")
		assert.True(t, cmd2.Bool("debug"))
		assert.Equal(t, 1, cmd2.Count("debug"))
		assert.Equal(t, 1, cnt2)
		assert.True(t, fl2.isFromSource())
	})

	t.Run("BoolWithInverseFlag OnlyOnce, polarity, and Count", func(t *testing.T) {
		cnt := 0
		cmd := &Command{
			Flags: []Flag{
				&BoolWithInverseFlag{
					Name:     "color",
					Value:    true,
					OnlyOnce: true,
					Config:   BoolConfig{Count: &cnt},
					Validator: func(b bool) error {
						if !b {
							return errors.New("must be true")
						}
						return nil
					},
				},
			},
		}

		require.ErrorContains(t, cmd.Set("no-color", "true"), "must be true")
		assert.True(t, cmd.Bool("color"))
		assert.False(t, cmd.IsSet("color"))
		assert.Zero(t, cmd.Count("color"))
		assert.Zero(t, cnt)

		require.NoError(t, cmd.Set("color", "true"))
		assert.True(t, cmd.Bool("color"))
		assert.True(t, cmd.IsSet("color"))
		assert.Equal(t, 1, cmd.Count("color"))
		assert.Equal(t, 1, cnt)

		t.Setenv("TEST_VALIDATOR_COLOR", "true")
		cnt2 := 0
		fl2 := &BoolWithInverseFlag{
			Name:    "color",
			Sources: EnvVars("TEST_VALIDATOR_COLOR"),
			Config:  BoolConfig{Count: &cnt2},
			Validator: func(b bool) error {
				if !b {
					return errors.New("must be true")
				}
				return nil
			},
		}
		cmd2 := &Command{
			Name:      "app",
			Flags:     []Flag{fl2},
			Writer:    io.Discard,
			ErrWriter: io.Discard,
			Commands:  []*Command{{Name: "run"}},
		}
		require.ErrorContains(t, cmd2.Run(t.Context(), []string{"app", "run", "--no-color"}), "must be true")
		assert.True(t, cmd2.Bool("color"))
		assert.Equal(t, 1, cmd2.Count("color"))
		assert.Equal(t, 1, cnt2)
		assert.True(t, fl2.isFromSource())
	})

	t.Run("GenericFlag preserves value and saved default", func(t *testing.T) {
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		workers := fs.Int("workers", 5, "")
		gv := fs.Lookup("workers").Value.(Value)
		fl := &GenericFlag{
			Name:  "workers",
			Value: gv,
			Validator: func(v Value) error {
				if v.Get().(int) < 1 {
					return errors.New("workers must be >= 1")
				}
				return nil
			},
		}
		cmd := &Command{Flags: []Flag{fl}}

		require.ErrorContains(t, cmd.Set("workers", "0"), "workers must be >= 1")
		assert.Equal(t, 5, *workers)
		assert.Equal(t, "5", fl.GetValue())
		assert.False(t, cmd.IsSet("workers"))
		assert.Zero(t, cmd.Count("workers"))

		require.NoError(t, cmd.Set("workers", "4"))
		assert.Equal(t, 4, *workers)
		assert.Equal(t, "5", fl.GetValue())
		assert.Equal(t, 1, cmd.Count("workers"))
	})

	t.Run("TextFlag preserves value and saved default", func(t *testing.T) {
		orig := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
		val := orig
		fl := &TextFlag{
			Name:  "since",
			Value: &val,
			Validator: func(u TextMarshalUnmarshaler) error {
				if u.(*time.Time).Before(orig) {
					return errors.New("must not be before default")
				}
				return nil
			},
		}
		cmd := &Command{Flags: []Flag{fl}}

		require.ErrorContains(t, cmd.Set("since", "2020-01-01T00:00:00Z"), "must not be before default")
		assert.True(t, val.Equal(orig))
		assert.Equal(t, orig.Format(time.RFC3339), fl.GetValue())
		assert.False(t, cmd.IsSet("since"))
		assert.Zero(t, cmd.Count("since"))
	})

	t.Run("StringFlag rejected override restores Destination", func(t *testing.T) {
		t.Setenv("TEST_VALIDATOR_MODE", "prod")
		var dest string
		cmd := &Command{
			Name:      "app",
			Writer:    io.Discard,
			ErrWriter: io.Discard,
			Commands:  []*Command{{Name: "run"}},
			Flags: []Flag{
				&StringFlag{
					Name:        "mode",
					Value:       "dev",
					Destination: &dest,
					Sources:     EnvVars("TEST_VALIDATOR_MODE"),
					Validator: func(s string) error {
						if s == "invalid" {
							return errors.New("invalid mode")
						}
						return nil
					},
				},
			},
		}

		require.ErrorContains(t, cmd.Run(t.Context(), []string{"app", "run", "--mode", "invalid"}), "invalid mode")
		assert.Equal(t, "prod", dest)
		assert.Equal(t, "prod", cmd.String("mode"))
	})

	t.Run("GenericFlag preserves value when source override rejected", func(t *testing.T) {
		t.Setenv("TEST_VALIDATOR_GWORKERS", "8")
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		workers := fs.Int("workers", 5, "")
		gv := fs.Lookup("workers").Value.(Value)
		fl := &GenericFlag{
			Name:    "workers",
			Value:   gv,
			Sources: EnvVars("TEST_VALIDATOR_GWORKERS"),
			Validator: func(v Value) error {
				if v.Get().(int) < 1 {
					return errors.New("workers must be >= 1")
				}
				return nil
			},
		}
		cmd := &Command{
			Name:      "app",
			Writer:    io.Discard,
			ErrWriter: io.Discard,
			Flags:     []Flag{fl},
			Commands:  []*Command{{Name: "run"}},
		}

		require.ErrorContains(t, cmd.Run(t.Context(), []string{"app", "run", "--workers", "0"}), "workers must be >= 1")
		assert.Equal(t, 8, *workers)
		assert.True(t, fl.isFromSource())
		assert.Equal(t, 1, cmd.Count("workers"))
	})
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

func TestHasFlag(t *testing.T) {
	f := &StringFlag{Name: "flag"}
	flags := []Flag{&StringFlag{Name: "other"}, f}
	assert.True(t, hasFlag(flags, f))
	assert.False(t, hasFlag(flags, &StringFlag{Name: "flag"}))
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
