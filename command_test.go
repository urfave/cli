package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommandLookupSubcommand(t *testing.T) {
	foobar := &Command{Name: "foobar", Aliases: []string{"f"}}
	batbaz := &Command{Name: "batbaz", Aliases: []string{"b"}}
	cmd := &Command{Commands: []*Command{foobar, batbaz}}

	assert.Equal(t, []string{"foobar", "f"}, foobar.Names())
	assert.Same(t, foobar, cmd.Command("foobar"))
	assert.Same(t, foobar, cmd.Command("f"))
	assert.Same(t, batbaz, cmd.Command("batbaz"))
	assert.Same(t, batbaz, cmd.Command("b"))
	assert.Nil(t, cmd.Command("bat"))
	assert.Nil(t, cmd.Command("nothing"))
}

func BenchmarkCommandLookupByAlias(b *testing.B) {
	for _, count := range []int{1, 10, 100} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			root := &Command{}
			for i := range count {
				root.Commands = append(root.Commands, &Command{
					Name:    fmt.Sprintf("command-%d", i),
					Aliases: []string{fmt.Sprintf("c%d", i)},
				})
			}
			last := root.Commands[count-1]
			alias := last.Aliases[0]
			b.ReportAllocs()
			for b.Loop() {
				if root.Command(alias) != last {
					b.Fatalf("could not find command by alias %q", alias)
				}
			}
		})
	}
}

func TestCommandVisibleCommands(t *testing.T) {
	first := &Command{Name: "first"}
	last := &Command{Name: "last"}
	cmd := &Command{Commands: []*Command{first, {Name: "secret", Hidden: true}, last}}

	assert.Equal(t, []*Command{first, last}, cmd.VisibleCommands())

	mustRun(t, cmd)
	require.NotNil(t, cmd.Command("help"))
	assert.Equal(t, []*Command{first, last}, cmd.VisibleCommands())
}

func TestCommandVisibleFlags(t *testing.T) {
	plain := &StringFlag{Name: "plain"}
	grouped := &StringFlag{Name: "grouped"}
	cmd := &Command{
		Flags: []Flag{plain, &StringFlag{Name: "secret", Hidden: true}},
		MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{
			Flags: [][]Flag{{grouped}, {&StringFlag{Name: "grouped-secret", Hidden: true}}},
		}},
	}

	assert.Equal(t, []Flag{plain, grouped}, cmd.VisibleFlags())
}

func TestCommandVisiblePersistentFlags(t *testing.T) {
	fromRoot := &StringFlag{Name: "from-root"}
	fromParent := &StringFlag{Name: "from-parent"}
	leaf := &Command{
		Name:  "leaf",
		Flags: []Flag{&StringFlag{Name: "own", Aliases: []string{"o"}}},
	}
	cmd := &Command{
		Flags: []Flag{
			fromRoot,
			&StringFlag{Name: "secret", Hidden: true},
			&StringFlag{Name: "local", Local: true},
			&StringFlag{Name: "output", Aliases: []string{"o"}}, // leaf has its own -o
			&stubFlag{name: "not-a-local-flag"},
		},
		Commands: []*Command{{
			Name:     "parent",
			Flags:    []Flag{fromParent},
			Commands: []*Command{leaf},
		}},
	}
	mustRun(t, cmd, "parent", "leaf")

	assert.Equal(t, []Flag{fromRoot, fromParent}, leaf.VisiblePersistentFlags())
	assert.Empty(t, cmd.VisiblePersistentFlags())
}

// testCommandAccessor checks which flags get finds from a subcommand. The flag
// argument only selects the flag type.
func testCommandAccessor[T, C any, VC ValueCreator[T, C]](
	t *testing.T, get func(*Command, string) T, _ FlagBase[T, C, VC], own, inherited T,
) {
	t.Helper()

	sub := &Command{Name: "sub", Flags: []Flag{&FlagBase[T, C, VC]{Name: "own", Value: own}}}
	cmd := &Command{
		Flags:    []Flag{&FlagBase[T, C, VC]{Name: "inherited", Value: inherited}},
		Commands: []*Command{sub},
	}
	// A default can be read before the run.
	assert.Equal(t, own, get(sub, "own"))

	mustRun(t, cmd, "sub")
	assert.Equal(t, own, get(sub, "own"))
	assert.Equal(t, inherited, get(sub, "inherited"))
	assert.Zero(t, get(sub, "unknown"))
	assert.Zero(t, get(sub, ""))
	assert.Zero(t, get(cmd, "own"), "a parent does not see the flags of its subcommand")
}

func TestCommandAccessors(t *testing.T) {
	t.Run("Bool", func(t *testing.T) {
		testCommandAccessor(t, (*Command).Bool, BoolFlag{}, true, true)
	})
	t.Run("Int64", func(t *testing.T) {
		testCommandAccessor(t, (*Command).Int64, Int64Flag{}, 12, 13)
	})
	t.Run("Uint64", func(t *testing.T) {
		testCommandAccessor(t, (*Command).Uint64, Uint64Flag{}, 12, 13)
	})
	t.Run("Float", func(t *testing.T) {
		testCommandAccessor(t, (*Command).Float, FloatFlag{}, 1.5, 2.5)
	})
	t.Run("Duration", func(t *testing.T) {
		testCommandAccessor(t, (*Command).Duration, DurationFlag{}, time.Second, time.Minute)
	})
	t.Run("Timestamp", func(t *testing.T) {
		testCommandAccessor(t, (*Command).Timestamp, TimestampFlag{}, time.Unix(1, 0), time.Unix(2, 0))
	})
	t.Run("String", func(t *testing.T) {
		testCommandAccessor(t, (*Command).String, StringFlag{}, "one", "two")
	})
}

func TestCommandValue(t *testing.T) {
	sub := &Command{
		Name:  "sub",
		Flags: []Flag{&Int64Flag{Name: "own", Aliases: []string{"o", "ow"}}},
	}
	cmd := &Command{
		Flags:    []Flag{&Int64Flag{Name: "top", Aliases: []string{"t", "tp"}}},
		Commands: []*Command{sub},
	}

	tests := []struct {
		name string
		args []string
		top  int64
		own  int64
	}{
		{name: "set by name", args: []string{"--top", "13", "sub", "--own", "14"}, top: 13, own: 14},
		{name: "set by alias", args: []string{"-tp", "15", "sub", "-o", "16"}, top: 15, own: 16},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mustRun(t, cmd, tt.args...)

			for _, name := range []string{"top", "t", "tp"} {
				assert.Equal(t, tt.top, cmd.Value(name), name)
				assert.Equal(t, tt.top, sub.Value(name), name)
			}
			for _, name := range []string{"own", "o", "ow"} {
				assert.Equal(t, tt.own, sub.Value(name), name)
			}
			assert.Nil(t, sub.Value("unknown"))
		})
	}

	t.Run("nearest flag wins", func(t *testing.T) {
		sub := &Command{Name: "sub", Flags: []Flag{&StringFlag{Name: "name"}}}
		cmd := &Command{Flags: []Flag{&StringFlag{Name: "name"}}, Commands: []*Command{sub}}
		mustRun(t, cmd, "--name", "outer", "sub", "--name", "inner")

		assert.Equal(t, "outer", cmd.Value("name"))
		assert.Equal(t, "inner", sub.Value("name"))
	})
}

func TestCommandInvalidFlagAccessHandler(t *testing.T) {
	var calls []string
	record := func(_ context.Context, cmd *Command, name string) {
		calls = append(calls, cmd.Name+": "+name)
	}
	leaf := &Command{Name: "leaf"}
	parent := &Command{Name: "parent", Commands: []*Command{leaf}}
	cmd := &Command{Name: "root", InvalidFlagAccessHandler: record, Commands: []*Command{parent}}
	mustRun(t, cmd, "parent", "leaf")

	assert.Nil(t, leaf.Value("value"))
	assert.False(t, leaf.IsSet("is-set"))
	assert.Zero(t, leaf.Count("count"))
	assert.EqualError(t, leaf.Set("set", ""), "no such flag -set")
	assert.Equal(t, []string{"root: value", "root: is-set", "root: count", "root: set"}, calls)

	// Only the nearest handler is called.
	calls = nil
	parent.InvalidFlagAccessHandler = record
	leaf.Value("value")
	assert.Equal(t, []string{"parent: value"}, calls)
}

func TestCommandIsSet(t *testing.T) {
	sub := &Command{
		Name: "sub",
		Flags: []Flag{
			&BoolFlag{Name: "one"},
			&BoolFlag{Name: "two"},
			&StringFlag{Name: "three", Value: "default"},
			&StringFlag{Name: "unset", Value: "default"},
		},
	}
	cmd := &Command{
		Flags:    []Flag{&BoolFlag{Name: "top", Value: true}},
		Commands: []*Command{sub},
	}
	mustRun(t, cmd, "sub", "--one", "--top", "--two", "--three", "value")

	for _, name := range []string{"one", "two", "three", "top"} {
		assert.True(t, sub.IsSet(name), name)
	}
	assert.False(t, sub.IsSet("unset"))
	assert.False(t, sub.IsSet("bogus"))
}

func TestCommandIsSetFromEnv(t *testing.T) {
	t.Setenv("APP_TIMEOUT", "15.5")
	t.Setenv("APP_PASSWORD", "")
	cmd := &Command{
		Flags: []Flag{
			&FloatFlag{Name: "timeout", Aliases: []string{"t"}, Sources: EnvVars("APP_TIMEOUT")},
			&StringFlag{Name: "password", Aliases: []string{"p"}, Sources: EnvVars("APP_PASSWORD")},
			&FloatFlag{Name: "ratio", Aliases: []string{"r"}, Sources: EnvVars("APP_RATIO")},
			&FloatFlag{Name: "no-env", Aliases: []string{"n"}},
		},
	}

	mustRun(t, cmd)
	for _, name := range []string{"timeout", "t", "password", "p"} {
		assert.True(t, cmd.IsSet(name), name)
	}
	for _, name := range []string{"ratio", "r", "no-env", "n"} {
		assert.False(t, cmd.IsSet(name), name)
	}

	t.Setenv("APP_RATIO", "foobar")
	_, err := run(t, cmd)
	require.ErrorContains(t, err, `could not parse "foobar" as float64 value from environment variable "APP_RATIO" for flag ratio`)
	assert.False(t, cmd.IsSet("ratio"))
	assert.False(t, cmd.IsSet("r"))
}

func TestCommandFlagNames(t *testing.T) {
	sub := &Command{
		Name: "sub",
		Flags: []Flag{
			&BoolFlag{Name: "own", Aliases: []string{"o"}},
			&StringFlag{Name: "other"},
			&StringFlag{Name: "unset", Value: "default"},
		},
	}
	cmd := &Command{
		Flags:    []Flag{&StringFlag{Name: "top"}, &StringFlag{Name: "top-unset"}},
		Commands: []*Command{sub},
	}
	mustRun(t, cmd, "--top", "value", "sub", "--own", "--other=value")

	assert.Equal(t, []string{"top"}, cmd.LocalFlagNames())
	assert.Equal(t, []string{"top"}, cmd.FlagNames())
	assert.Equal(t, 1, cmd.NumFlags())

	assert.Equal(t, []string{"own", "o", "other"}, sub.LocalFlagNames())
	assert.Equal(t, []string{"top", "own", "o", "other"}, sub.FlagNames())
	assert.Equal(t, 3, sub.NumFlags(), "the inherited flag is counted too")
}

// A subcommand reads its own flag by a name it shares with a flag of its
// parent, so the parent's flag must not put that name in FlagNames. Its other
// names still reach the parent's flag.
func TestCommandFlagNamesShadowedFlag(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{name: "only the parent's flag is set", args: []string{"--verbose", "sub"}, want: []string{"v"}},
		{name: "only the subcommand's flag is set", args: []string{"sub", "--verbose"}, want: []string{"verbose"}},
		{name: "both flags are set", args: []string{"--verbose", "sub", "--verbose"}, want: []string{"v", "verbose"}},
		{name: "an alias of the parent's flag is shadowed", args: []string{"--debug", "sub", "-d", "out"}, want: []string{"debug", "dir", "d"}},
		{name: "an alias of the parent's flag is shadowed by an unset flag", args: []string{"--debug", "sub"}, want: []string{"debug"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := &Command{
				Name: "sub",
				Flags: []Flag{
					&BoolFlag{Name: "verbose"},
					&StringFlag{Name: "dir", Aliases: []string{"d"}},
				},
			}
			cmd := &Command{
				Flags: []Flag{
					&BoolFlag{Name: "verbose", Aliases: []string{"v"}},
					&BoolFlag{Name: "debug", Aliases: []string{"d"}, Local: true},
				},
				Commands: []*Command{sub},
			}
			mustRun(t, cmd, tt.args...)

			names := sub.FlagNames()
			assert.Equal(t, tt.want, names)
			for _, name := range names {
				assert.True(t, sub.IsSet(name), "flag %q is listed but not set", name)
			}
		})
	}
}

func TestCommandCount(t *testing.T) {
	cmd := &Command{Flags: []Flag{
		&BoolFlag{Name: "verbose", Aliases: []string{"v"}},
		&stubFlag{name: "not-countable"},
	}}
	mustRun(t, cmd, "-v", "--verbose")

	assert.Equal(t, 2, cmd.Count("verbose"))
	assert.Equal(t, 2, cmd.Count("v"))
	assert.Zero(t, cmd.Count("not-countable"))
	assert.Zero(t, cmd.Count("missing"))
}

func TestCommandSet(t *testing.T) {
	t.Run("before the run", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{&Int64Flag{Name: "int", Value: 5}}}
		assert.False(t, cmd.IsSet("int"))

		require.NoError(t, cmd.Set("int", "1"))
		assert.Equal(t, int64(1), cmd.Int64("int"))
		assert.True(t, cmd.IsSet("int"))
	})

	t.Run("before the run with separators", func(t *testing.T) {
		cmd := &Command{
			SliceFlagSeparator:       ";",
			MapFlagKeyValueSeparator: ":",
			Flags:                    []Flag{&IntSliceFlag{Name: "ports"}, &StringMapFlag{Name: "labels"}},
		}
		require.NoError(t, cmd.Set("ports", "80;443"))
		require.NoError(t, cmd.Set("ports", "8080;8443"))
		assert.Equal(t, []int{80, 443, 8080, 8443}, cmd.IntSlice("ports"))
		require.NoError(t, cmd.Set("labels", "os:linux;arch:arm64"))
		assert.Equal(t, map[string]string{"os": "linux", "arch": "arm64"}, cmd.StringMap("labels"))
	})

	t.Run("before the run without a separator", func(t *testing.T) {
		cmd := &Command{DisableSliceFlagSeparator: true, Flags: []Flag{&StringSliceFlag{Name: "tags"}}}
		require.NoError(t, cmd.Set("tags", "a,b"))
		assert.Equal(t, []string{"a,b"}, cmd.StringSlice("tags"))
	})

	t.Run("flag of the parent", func(t *testing.T) {
		sub := &Command{Name: "sub", SliceFlagSeparator: ";"}
		cmd := &Command{
			Flags:    []Flag{&StringSliceFlag{Name: "tags"}},
			Commands: []*Command{sub},
		}
		mustRun(t, cmd, "sub")

		// The value is split by the command that Set is called on.
		require.NoError(t, sub.Set("tags", "a;b"))
		assert.Equal(t, []string{"a", "b"}, cmd.StringSlice("tags"))
	})

	t.Run("replaces a source value", func(t *testing.T) {
		t.Setenv("APP_TAGS", "a,b")
		cmd := &Command{
			Flags: []Flag{&StringSliceFlag{Name: "tags", Sources: EnvVars("APP_TAGS")}},
			Before: func(ctx context.Context, cmd *Command) (context.Context, error) {
				return ctx, cmd.Set("tags", "c")
			},
		}
		mustRun(t, cmd)
		assert.Equal(t, []string{"c"}, cmd.StringSlice("tags"))
	})
}

// A value that does not parse must not use up an OnlyOnce flag, and must leave
// the previous value in place.
func TestCommandSetParseError(t *testing.T) {
	t.Run("default value", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{&IntFlag{Name: "workers", Value: 2, OnlyOnce: true}}}

		require.ErrorContains(t, cmd.Set("workers", "many"), `parsing "many"`)
		assert.Equal(t, 2, cmd.Int("workers"))
		assert.Zero(t, cmd.Count("workers"))
		assert.False(t, cmd.IsSet("workers"))

		require.NoError(t, cmd.Set("workers", "4"))
		assert.Equal(t, 4, cmd.Int("workers"))
		assert.Equal(t, 1, cmd.Count("workers"))
		assert.EqualError(t, cmd.Set("workers", "8"), "can't duplicate this flag")
	})

	t.Run("inverse bool", func(t *testing.T) {
		cmd := &Command{Flags: []Flag{&BoolWithInverseFlag{Name: "cache", OnlyOnce: true}}}

		require.EqualError(t, cmd.Set("no-cache", "maybe"), "parse error")
		assert.False(t, cmd.IsSet("cache"))
		assert.Zero(t, cmd.Count("cache"))

		require.NoError(t, cmd.Set("cache", "true"))
		assert.True(t, cmd.IsSet("cache"))
		assert.True(t, cmd.Bool("cache"))
		assert.Equal(t, 1, cmd.Count("cache"))
	})

	t.Run("source value", func(t *testing.T) {
		t.Setenv("APP_PORTS", "80:443")
		var ports []int
		cmd := &Command{
			SliceFlagSeparator: ":",
			Flags: []Flag{&IntSliceFlag{
				Name:        "ports",
				Sources:     EnvVars("APP_PORTS"),
				Destination: &ports,
				OnlyOnce:    true,
			}},
		}
		mustRun(t, cmd)
		require.Equal(t, []int{80, 443}, ports)

		require.ErrorContains(t, cmd.Set("ports", "8080:bad"), `parsing "bad"`)
		assert.Equal(t, []int{80, 443}, cmd.IntSlice("ports"))
		assert.Equal(t, []int{80, 443}, ports)
		assert.Equal(t, 1, cmd.Count("ports"))

		require.NoError(t, cmd.Set("ports", "8080:8443"))
		assert.Equal(t, []int{8080, 8443}, ports)
		assert.Equal(t, 1, cmd.Count("ports"))
		assert.EqualError(t, cmd.Set("ports", "9090"), "can't duplicate this flag")
	})
}

// The value from the source is counted in BoolConfig.Count. Only a value that
// parses takes it back out.
func TestCommandSetBoolSourceCount(t *testing.T) {
	t.Setenv("APP_CACHE", "true")
	count := 0
	config := BoolConfig{Count: &count}
	sources := EnvVars("APP_CACHE")

	tests := []struct {
		name     string
		flag     Flag
		setName  string
		setFalse string
	}{
		{
			name:     "bool",
			flag:     &BoolFlag{Name: "cache", Sources: sources, Config: config, OnlyOnce: true},
			setName:  "cache",
			setFalse: "false",
		},
		{
			name:     "inverse bool",
			flag:     &BoolWithInverseFlag{Name: "cache", Sources: sources, Config: config, OnlyOnce: true},
			setName:  "no-cache",
			setFalse: "true",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			count = 3
			cmd := &Command{Flags: []Flag{tt.flag}}
			mustRun(t, cmd)
			require.Equal(t, 4, count)

			require.EqualError(t, cmd.Set(tt.setName, "maybe"), "parse error")
			assert.True(t, cmd.Bool("cache"))
			assert.Equal(t, 1, cmd.Count("cache"))
			assert.Equal(t, 4, count)

			require.NoError(t, cmd.Set(tt.setName, tt.setFalse))
			assert.False(t, cmd.Bool("cache"))
			assert.Equal(t, 1, cmd.Count("cache"))
			assert.Equal(t, 4, count)
		})
	}
}

func TestCommandRequiredFlags(t *testing.T) {
	one := &StringFlag{Name: "one", Required: true, Sources: EnvVars("APP_ONE")}
	two := &StringFlag{Name: "two", Required: true}
	names := &StringSliceFlag{Name: "names", Aliases: []string{"N", "n"}, Required: true}
	optional := &StringFlag{Name: "optional", Sources: EnvVars("APP_OPTIONAL")}
	nameless := &namelessFlag{StringFlag{Required: true, Sources: EnvVars("APP_NAMELESS")}}

	tests := []struct {
		name    string
		flags   []Flag
		env     string
		args    []string
		wantErr string
	}{
		{name: "no flags"},
		{name: "optional", flags: []Flag{optional}},
		{name: "missing", flags: []Flag{one}, wantErr: `Required flag "one" not set`},
		{name: "given", flags: []Flag{one}, args: []string{"--one", "x"}},
		{name: "given in the environment", flags: []Flag{one}, env: "APP_ONE"},
		{name: "missing with an optional flag", flags: []Flag{one, optional}, wantErr: `Required flag "one" not set`},
		{
			name:    "only the optional flag given",
			flags:   []Flag{one, optional},
			args:    []string{"--optional", "x"},
			wantErr: `Required flag "one" not set`,
		},
		{
			name:    "only the optional flag given in the environment",
			flags:   []Flag{one, optional},
			env:     "APP_OPTIONAL",
			wantErr: `Required flag "one" not set`,
		},
		{name: "only the required flag given", flags: []Flag{one, optional}, args: []string{"--one", "x"}},
		{name: "two missing", flags: []Flag{one, two}, wantErr: `Required flags "one, two" not set`},
		{
			name:    "one of two missing",
			flags:   []Flag{one, two},
			args:    []string{"--one", "x"},
			wantErr: `Required flag "two" not set`,
		},
		{name: "two given", flags: []Flag{one, two}, args: []string{"--one", "x", "--two", "x"}},
		{name: "given by the first alias", flags: []Flag{names}, args: []string{"-N", "x", "-N", "y"}},
		{name: "given by the second alias", flags: []Flag{names}, args: []string{"-n", "x", "-n", "y"}},
		{name: "alias not in the error", flags: []Flag{names}, wantErr: `Required flag "names" not set`},
		{
			name:    "one-letter name",
			flags:   []Flag{&StringFlag{Name: "n", Required: true}},
			wantErr: `Required flag "n" not set`,
		},
		{name: "custom flag without names missing", flags: []Flag{nameless}, wantErr: `Required flag "" not set`},
		{name: "custom flag without names given in the environment", flags: []Flag{nameless}, env: "APP_NAMELESS"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.env != "" {
				t.Setenv(tt.env, "x")
			}

			_, err := run(t, &Command{Flags: tt.flags}, tt.args...)
			if tt.wantErr == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tt.wantErr)
			}
		})
	}
}

// commandCustomFlag is a flag type from outside the package. It records the
// calls that use it.
type commandCustomFlag struct {
	stubFlag
	calls []string
}

func (f *commandCustomFlag) Set(name, value string) error {
	f.calls = append(f.calls, name+"="+value)
	return nil
}

func (f *commandCustomFlag) RunAction(context.Context, *Command) error {
	f.calls = append(f.calls, "action")
	return nil
}

func TestCommandCustomFlag(t *testing.T) {
	custom := &commandCustomFlag{stubFlag: stubFlag{name: "custom"}}
	cmd := &Command{Flags: []Flag{custom}}

	mustRun(t, cmd)
	assert.Empty(t, custom.calls)

	mustRun(t, cmd, "--custom=bar")
	assert.Equal(t, []string{"custom=bar", "action"}, custom.calls)
}

func TestCommandLineage(t *testing.T) {
	leaf := &Command{Name: "baz"}
	parent := &Command{Name: "bar", Commands: []*Command{leaf}}
	root := &Command{Name: "foo", Commands: []*Command{parent}}
	mustRun(t, root, "bar", "baz")

	tests := []struct {
		cmd      *Command
		lineage  []*Command
		path     []string
		fullName string
	}{
		{cmd: root, lineage: []*Command{root}, path: []string{"foo"}, fullName: "foo"},
		{cmd: parent, lineage: []*Command{parent, root}, path: []string{"foo", "bar"}, fullName: "foo bar"},
		{cmd: leaf, lineage: []*Command{leaf, parent, root}, path: []string{"foo", "bar", "baz"}, fullName: "foo bar baz"},
	}
	for _, tt := range tests {
		t.Run(tt.fullName, func(t *testing.T) {
			assert.Equal(t, tt.lineage, tt.cmd.Lineage())
			assert.Equal(t, tt.path, tt.cmd.Path())
			assert.Equal(t, tt.fullName, tt.cmd.FullName())
			assert.Same(t, root, tt.cmd.Root())
		})
	}

	// The caller gets a new slice each time and can change it.
	leaf.Lineage()[1] = nil
	assert.Equal(t, []*Command{leaf, parent, root}, leaf.Lineage())
	leaf.Path()[0] = "changed"
	assert.Equal(t, []string{"foo", "bar", "baz"}, leaf.Path())
}

func BenchmarkCommandPath(b *testing.B) {
	var cmd *Command
	for _, name := range []string{"cloud", "compute", "instances", "list"} {
		cmd = &Command{Name: name, parent: cmd}
		b.Run(cmd.FullName(), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				cmd.Path()
			}
		})
	}
}

func BenchmarkCommandLineage(b *testing.B) {
	for _, depth := range []int{1, 4, 16} {
		b.Run(strconv.Itoa(depth), func(b *testing.B) {
			var cmd *Command
			for range depth {
				cmd = &Command{parent: cmd}
			}
			b.ReportAllocs()
			for b.Loop() {
				cmd.Lineage()
			}
		})
	}
}

func TestCommand_HasHiddenParent(t *testing.T) {
	t.Run("nil command", func(t *testing.T) {
		var cmd *Command
		assert.False(t, cmd.HasHiddenParent())
	})

	t.Run("root command", func(t *testing.T) {
		cmd := &Command{Name: "root"}
		assert.False(t, cmd.HasHiddenParent())
	})

	t.Run("direct hidden parent", func(t *testing.T) {
		parent := &Command{Name: "parent", Hidden: true}
		child := &Command{Name: "child", parent: parent}
		assert.True(t, child.HasHiddenParent())
	})

	t.Run("non-hidden parent", func(t *testing.T) {
		parent := &Command{Name: "parent"}
		child := &Command{Name: "child", parent: parent}
		assert.False(t, child.HasHiddenParent())
	})

	t.Run("grandparent is hidden", func(t *testing.T) {
		grandparent := &Command{Name: "grandparent", Hidden: true}
		parent := &Command{Name: "parent", parent: grandparent}
		child := &Command{Name: "child", parent: parent}
		assert.True(t, child.HasHiddenParent())
	})

	t.Run("toggling parent Hidden updates HasHiddenParent dynamically", func(t *testing.T) {
		parent := &Command{Name: "parent", Hidden: true}
		child := &Command{Name: "child", parent: parent}
		assert.True(t, child.HasHiddenParent())

		parent.Hidden = false
		assert.False(t, child.HasHiddenParent())
	})
}

func TestCommand_Hidden_Recursive(t *testing.T) {
	grandchild := &Command{Name: "grandchild"}
	child := &Command{
		Name:     "child",
		Commands: []*Command{grandchild},
	}
	hiddenParent := &Command{
		Name:     "hidden-parent",
		Hidden:   true,
		Commands: []*Command{child},
	}
	visibleSibling := &Command{Name: "visible-sibling"}
	root := &Command{
		Name:     "root",
		Commands: []*Command{hiddenParent, visibleSibling},
	}

	t.Run("VisibleCommands excludes hidden branch without mutating tree", func(t *testing.T) {
		assert.Equal(t, []*Command{visibleSibling}, root.VisibleCommands())
		assert.Empty(t, hiddenParent.VisibleCommands())
		assert.Empty(t, hiddenParent.VisibleCategories())
		// Un-setup tree has nil parent on child, so VisibleCommands does not mutate parent.
		assert.Nil(t, hiddenParent.parent)
		assert.Nil(t, child.parent)
		assert.Equal(t, []*Command{grandchild}, child.VisibleCommands())
	})

	t.Run("Walk resolves HasHiddenParent without mutating Hidden", func(t *testing.T) {
		gc := &Command{Name: "gc"}
		c := &Command{Name: "c", Commands: []*Command{gc}}
		hp := &Command{Name: "hp", Hidden: true, Commands: []*Command{c}}
		vis := &Command{Name: "vis"}
		r := &Command{Name: "r", Commands: []*Command{hp, vis}}

		var visitedNames []string
		var hiddenNames []string
		err := r.Walk(func(cmd *Command) error {
			visitedNames = append(visitedNames, cmd.Name)
			if cmd.Hidden || cmd.HasHiddenParent() {
				hiddenNames = append(hiddenNames, cmd.Name)
			}
			return nil
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"r", "hp", "c", "gc", "vis"}, visitedNames)
		assert.Equal(t, []string{"hp", "c", "gc"}, hiddenNames)
		assert.False(t, c.Hidden)
		assert.False(t, gc.Hidden)
	})

	t.Run("Walk allows skipping hidden commands and their subcommands", func(t *testing.T) {
		gc := &Command{Name: "gc"}
		c := &Command{Name: "c", Commands: []*Command{gc}}
		hp := &Command{Name: "hp", Hidden: true, Commands: []*Command{c}}
		vis := &Command{Name: "vis"}
		r := &Command{Name: "r", Commands: []*Command{hp, vis}}

		var visibleOnly []string
		err := r.Walk(func(cmd *Command) error {
			if cmd.Hidden || cmd.HasHiddenParent() {
				return nil
			}
			visibleOnly = append(visibleOnly, cmd.Name)
			return nil
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"r", "vis"}, visibleOnly)
	})

	t.Run("setupDefaults and setupCommandGraph wire parents for HasHiddenParent", func(t *testing.T) {
		gc := &Command{Name: "gc"}
		c := &Command{Name: "c", Commands: []*Command{gc}}
		hp := &Command{Name: "hp", Hidden: true, Commands: []*Command{c}}
		r := &Command{Name: "r", Commands: []*Command{hp}}

		r.setupDefaults([]string{"r"})
		r.setupCommandGraph()

		assert.True(t, hp.Hidden)
		assert.False(t, c.Hidden)
		assert.False(t, gc.Hidden)
		assert.False(t, hp.HasHiddenParent())
		assert.True(t, c.HasHiddenParent())
		assert.True(t, gc.HasHiddenParent())
		assert.Empty(t, hp.VisibleCommands())
		assert.Empty(t, c.VisibleCommands())
		assert.Empty(t, gc.VisibleCommands())
	})

	t.Run("Walk initializes nil parent without overwriting existing parent", func(t *testing.T) {
		customParent := &Command{Name: "custom"}
		withParent := &Command{Name: "with-parent", parent: customParent}
		withoutParent := &Command{Name: "without-parent"}
		r := &Command{Name: "r", Commands: []*Command{withParent, withoutParent}}

		err := r.Walk(func(*Command) error { return nil })
		require.NoError(t, err)
		assert.Same(t, r, withoutParent.parent)
		assert.Same(t, customParent, withParent.parent)
	})
}

func TestCommandWalk(t *testing.T) {
	cmd := &Command{
		Name: "root",
		Commands: []*Command{
			{Name: "parent", Hidden: true, HideHelp: true, Commands: []*Command{{Name: "child"}}},
			{Name: "sibling"},
		},
	}
	errStop := errors.New("stop")

	tests := []struct {
		name    string
		stopAt  string
		visited []string
		wantErr error
	}{
		{name: "parents before children", visited: []string{"root", "parent", "child", "sibling"}},
		{name: "stops at the root", stopAt: "root", visited: []string{"root"}, wantErr: errStop},
		{name: "stops at a subcommand", stopAt: "parent", visited: []string{"root", "parent"}, wantErr: errStop},
		{name: "stops at a nested subcommand", stopAt: "child", visited: []string{"root", "parent", "child"}, wantErr: errStop},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var visited []string
			err := cmd.Walk(func(c *Command) error {
				visited = append(visited, c.Name)
				if c.Name == tt.stopAt {
					return errStop
				}
				return nil
			})
			assert.Equal(t, tt.wantErr, err)
			assert.Equal(t, tt.visited, visited)
		})
	}

	t.Run("nil function", func(t *testing.T) {
		assert.NoError(t, cmd.Walk(nil))
	})
}

func TestCommandMarshalJSON(t *testing.T) {
	cmd := &Command{
		Name:                      "app",
		Aliases:                   []string{"a"},
		Usage:                     "usage",
		UsageText:                 "usage text",
		ArgsUsage:                 "args usage",
		Version:                   "1.2.3",
		Description:               "```\nfunc() { ... }\n```",
		DefaultCommand:            "sub",
		Category:                  "category",
		Commands:                  []*Command{{Name: "sub"}},
		Flags:                     []Flag{&StringFlag{Name: "file", Aliases: []string{"f"}, Value: "x", TakesFile: true}},
		HideHelp:                  true,
		HideHelpCommand:           true,
		HideVersion:               true,
		Hidden:                    true,
		Deprecated:                "deprecated",
		Authors:                   []any{"Harrison", mail.Address{Name: "Oliver", Address: "oliver@example.com"}},
		Copyright:                 "copyright",
		Metadata:                  map[string]any{"key": "value"},
		SliceFlagSeparator:        ";",
		DisableSliceFlagSeparator: true,
		MapFlagKeyValueSeparator:  ":",
		UseShortOptionHandling:    true,
		Suggest:                   true,
		AllowExtFlags:             true,
		SkipFlagParsing:           true,
		PrefixMatchCommands:       true,
		MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{
			Flags:    [][]Flag{{&BoolFlag{Name: "quiet", Usage: "say less", Hidden: true}}},
			Required: true,
			Category: "group",
		}},
		Arguments:         []Argument{&IntArgs{Name: "number", Max: -1}},
		ReadArgsFromStdin: true,
		StopOnNthArg:      new(0),
	}

	got, err := json.Marshal(cmd)
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"name": "app",
		"aliases": ["a"],
		"usage": "usage",
		"usageText": "usage text",
		"argsUsage": "args usage",
		"version": "1.2.3",
		"description": "`+"```\\nfunc() { ... }\\n```"+`",
		"defaultCommand": "sub",
		"category": "category",
		"commands": [{
			"name": "sub", "aliases": null, "usage": "", "usageText": "", "argsUsage": "", "version": "",
			"description": "", "defaultCommand": "", "category": "", "commands": null, "flags": null,
			"hideHelp": false, "hideHelpCommand": false, "hideVersion": false, "hidden": false,
			"deprecated": "", "authors": null, "copyright": "", "metadata": null,
			"sliceFlagSeparator": "", "disableSliceFlagSeparator": false, "mapFlagKeyValueSeparator": "",
			"useShortOptionHandling": false, "suggest": false, "allowExtFlags": false,
			"skipFlagParsing": false, "prefixMatchCommands": false, "mutuallyExclusiveFlags": null,
			"arguments": null, "readArgsFromStdin": false, "stopOnNthArg": null
		}],
		"flags": [{
			"name": "file", "aliases": ["f"], "category": "", "usage": "", "defaultValue": "x",
			"defaultText": "", "hideDefault": false, "validateDefaults": false, "required": false,
			"hidden": false, "deprecated": "", "local": false, "takesFileArg": true, "onlyOnce": false,
			"config": {"TrimSpace": false}
		}],
		"hideHelp": true,
		"hideHelpCommand": true,
		"hideVersion": true,
		"hidden": true,
		"deprecated": "deprecated",
		"authors": ["Harrison", {"Name": "Oliver", "Address": "oliver@example.com"}],
		"copyright": "copyright",
		"metadata": {"key": "value"},
		"sliceFlagSeparator": ";",
		"disableSliceFlagSeparator": true,
		"mapFlagKeyValueSeparator": ":",
		"useShortOptionHandling": true,
		"suggest": true,
		"allowExtFlags": true,
		"skipFlagParsing": true,
		"prefixMatchCommands": true,
		"mutuallyExclusiveFlags": [{
			"Flags": [[{
				"name": "quiet", "aliases": null, "category": "", "usage": "say less", "defaultValue": false,
				"defaultText": "", "hideDefault": false, "validateDefaults": false, "required": false,
				"hidden": true, "deprecated": "", "local": false, "takesFileArg": false, "onlyOnce": false,
				"config": {"Count": null}
			}]],
			"Required": true,
			"Category": "group"
		}],
		"arguments": [{
			"name": "number", "value": 0, "usageText": "", "minTimes": 0, "maxTimes": -1, "config": {"Base": 0}
		}],
		"readArgsFromStdin": true,
		"stopOnNthArg": 0
	}`, string(got))
}
