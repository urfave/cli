package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetupGettersBeforeRun(t *testing.T) {
	var cmd Command
	assert.Zero(t, cmd.Int64("x"))
	assert.Zero(t, cmd.Uint64("x"))
	assert.Zero(t, cmd.Float("x"))
	assert.Zero(t, cmd.String("x"))
	assert.Zero(t, cmd.Duration("x"))
	assert.Zero(t, cmd.Timestamp("x"))
	assert.Zero(t, cmd.Int64Slice("x"))
	assert.Zero(t, cmd.Uint64Slice("x"))
	assert.Zero(t, cmd.FloatSlice("x"))
	assert.Zero(t, cmd.StringSlice("x"))
}

func TestSetupName(t *testing.T) {
	tests := []struct {
		name   string
		cmd    *Command
		osArgs []string
		want   string
	}{
		{name: "from the program path", cmd: &Command{}, osArgs: []string{"/usr/bin/app", "arg"}, want: "app"},
		{name: "already set", cmd: &Command{Name: "tool"}, osArgs: []string{"app"}, want: "tool"},
		{name: "no arguments", cmd: &Command{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.cmd.Action = noop
			require.NoError(t, tt.cmd.Run(t.Context(), tt.osArgs))
			assert.Equal(t, tt.want, tt.cmd.Name)
		})
	}
}

func TestSetupUsageAndMetadata(t *testing.T) {
	sub := &Command{Name: "sub", Action: noop}
	cmd := &Command{Commands: []*Command{sub}}
	mustRun(t, cmd, "sub")
	assert.Equal(t, "A new cli application", cmd.Usage)
	assert.Empty(t, sub.Usage)
	assert.NotNil(t, cmd.Metadata)

	cmd = &Command{Usage: "does it all", Metadata: map[string]any{"key": "value"}, Action: noop}
	mustRun(t, cmd)
	assert.Equal(t, "does it all", cmd.Usage)
	assert.Equal(t, map[string]any{"key": "value"}, cmd.Metadata)
}

func TestSetupReaderAndWriters(t *testing.T) {
	t.Run("standard streams", func(t *testing.T) {
		cmd := &Command{Action: noop}
		require.NoError(t, cmd.Run(t.Context(), []string{"app"}))
		assert.Same(t, os.Stdin, cmd.Reader)
		assert.Same(t, os.Stdout, cmd.Writer)
		assert.Same(t, os.Stderr, cmd.ErrWriter)
	})

	t.Run("standard streams only for those not set", func(t *testing.T) {
		var errOut bytes.Buffer
		cmd := &Command{ErrWriter: &errOut, Action: noop}
		require.NoError(t, cmd.Run(t.Context(), []string{"app"}))
		assert.Same(t, os.Stdout, cmd.Writer)
		assert.Same(t, &errOut, cmd.ErrWriter)
	})

	echo := func(_ context.Context, cmd *Command) error {
		in, err := io.ReadAll(cmd.Reader)
		fmt.Fprintf(cmd.Writer, "%s out", in)
		fmt.Fprintf(cmd.ErrWriter, "%s err", in)
		return err
	}

	// https://github.com/urfave/cli/issues/2325
	for _, args := range [][]string{nil, {"sub"}, {"sub", "leaf"}} {
		t.Run("of the root command in "+strings.Join(append([]string{"app"}, args...), " "), func(t *testing.T) {
			var errOut bytes.Buffer
			out := mustRun(t, &Command{
				Reader:    strings.NewReader("root"),
				ErrWriter: &errOut,
				Action:    echo,
				Commands: []*Command{{
					Name:     "sub",
					Action:   echo,
					Commands: []*Command{{Name: "leaf", Action: echo}},
				}},
			}, args...)
			assert.Equal(t, "root out", out)
			assert.Equal(t, "root err", errOut.String())
		})
	}

	t.Run("of the subcommand", func(t *testing.T) {
		var subOut, subErrOut bytes.Buffer
		out := mustRun(t, &Command{
			Reader: strings.NewReader("root"),
			Commands: []*Command{{
				Name:      "sub",
				Reader:    strings.NewReader("sub"),
				Writer:    &subOut,
				ErrWriter: &subErrOut,
				Action:    echo,
			}},
		}, "sub")
		assert.Empty(t, out)
		assert.Equal(t, "sub out", subOut.String())
		assert.Equal(t, "sub err", subErrOut.String())
	})

	t.Run("new ones of the root command in each run", func(t *testing.T) {
		cmd := &Command{Commands: []*Command{{
			Name:     "sub",
			Commands: []*Command{{Name: "leaf", Action: echo}},
		}}}
		for _, in := range []string{"first", "second"} {
			var errOut bytes.Buffer
			cmd.Reader = strings.NewReader(in)
			cmd.ErrWriter = &errOut
			assert.Equal(t, in+" out", mustRun(t, cmd, "sub", "leaf"))
			assert.Equal(t, in+" err", errOut.String())
		}
	})

	t.Run("new ones of the subcommand between runs", func(t *testing.T) {
		sub := &Command{Name: "sub", Action: echo}
		cmd := &Command{Reader: strings.NewReader("root"), Commands: []*Command{sub}}
		assert.Equal(t, "root out", mustRun(t, cmd, "sub"))

		var subOut, subErrOut bytes.Buffer
		sub.Reader, sub.Writer, sub.ErrWriter = strings.NewReader("sub"), &subOut, &subErrOut
		assert.Empty(t, mustRun(t, cmd, "sub"))
		assert.Equal(t, "sub out", subOut.String())
		assert.Equal(t, "sub err", subErrOut.String())
	})

	t.Run("standard streams for a command that an action runs again", func(t *testing.T) {
		inner := &Command{Action: noop}
		mustRun(t, &Command{Action: func(ctx context.Context, _ *Command) error {
			for range 2 {
				require.NoError(t, inner.Run(ctx, []string{"inner"}))
				assert.Same(t, os.Stdin, inner.Reader)
				assert.Same(t, os.Stdout, inner.Writer)
				assert.Same(t, os.Stderr, inner.ErrWriter)
			}
			return nil
		}})
	})

	t.Run("not comparable", func(t *testing.T) {
		var errOut bytes.Buffer
		cmd := &Command{
			Reader:    strings.NewReader("root"),
			ErrWriter: writerFunc(errOut.Write),
			Commands:  []*Command{{Name: "sub", Action: echo}},
		}
		mustRun(t, cmd, "sub")
		mustRun(t, cmd, "sub") // must not panic
		assert.Equal(t, "root err err", errOut.String())
	})
}

// writerFunc is an io.Writer of a type that == can't compare.
type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// commandAndFlagNames returns the names and aliases of the subcommands and flags
// of cmd.
func commandAndFlagNames(cmd *Command) []string {
	var got []string
	for _, c := range cmd.Commands {
		got = append(got, strings.Join(c.Names(), " "))
	}
	for _, f := range cmd.Flags {
		got = append(got, "--"+strings.Join(f.Names(), " -"))
	}
	return got
}

func TestSetupBuiltInCommandsAndFlags(t *testing.T) {
	tests := []struct {
		name string
		cmd  *Command
		want []string
	}{
		{name: "default", cmd: &Command{}, want: []string{"sub", "idle", "help h", "--help -h"}},
		{name: "Version", cmd: &Command{Version: "1"}, want: []string{"sub", "idle", "help h", "--help -h", "--version -v"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Only the root command gets a version flag.
			sub := &Command{Name: "sub", Version: "1", Action: noop}
			// Help can show a subcommand that does not run.
			idle := &Command{Name: "idle"}
			tt.cmd.Commands = []*Command{sub, idle}
			mustRun(t, tt.cmd, "sub")

			assert.Equal(t, tt.want, commandAndFlagNames(tt.cmd))
			assert.Equal(t, []string{"help h", "--help -h"}, commandAndFlagNames(sub))
			assert.Equal(t, []string{"help h", "--help -h"}, commandAndFlagNames(idle))
		})
	}
}

// A flag with a name of the help or version flag works on every command that
// accepts it.
func TestSetupBuiltInFlagNameTaken(t *testing.T) {
	host := &StringFlag{Name: "host", Aliases: []string{"h"}}
	verbose := &BoolFlag{Name: "verbose", Aliases: []string{"v"}}
	tests := []struct {
		name string
		flag Flag
		args []string
		want string
	}{
		{name: "string named h", flag: &StringFlag{Name: "h"}, args: []string{"-h", "a"}, want: "app a"},
		{name: "bool named h", flag: &BoolFlag{Name: "h"}, args: []string{"-h"}, want: "app true"},
		{name: "alias h before the subcommand", flag: host, args: []string{"-h", "a", "sub"}, want: "sub a"},
		{name: "alias h after the subcommand", flag: host, args: []string{"sub", "-h", "a"}, want: "sub a"},
		{name: "alias h after a nested subcommand", flag: host, args: []string{"sub", "leaf", "-h", "a"}, want: "leaf a"},
		{name: "name of the flag with alias h", flag: host, args: []string{"sub", "--host", "a"}, want: "sub a"},
		{name: "string named help", flag: &StringFlag{Name: "help"}, args: []string{"sub", "--help", "a"}, want: "sub a"},
		{name: "alias v after the subcommand", flag: verbose, args: []string{"sub", "-v"}, want: "sub true"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			action := func(_ context.Context, cmd *Command) error {
				_, err := fmt.Fprint(cmd.Writer, cmd.Name, " ", cmd.Value(tt.flag.Names()[0]))
				return err
			}
			assert.Equal(t, tt.want, mustRun(t, &Command{
				Version: "1.2.3",
				Flags:   []Flag{tt.flag},
				Action:  action,
				Commands: []*Command{{
					Name:     "sub",
					Action:   action,
					Commands: []*Command{{Name: "leaf", Action: action}},
				}},
			}, tt.args...))
		})
	}
}

// The help flag gives up only the alias that another flag of the command has,
// so --help still shows help. So does a flag with the name of the help flag.
func TestSetupHelpFlagNameTaken(t *testing.T) {
	// Some cases list HelpFlag itself in Flags, and a run changes the flags it
	// parses.
	help := *HelpFlag.(*BoolFlag)
	swap(t, &HelpFlag, Flag(&help))

	host := &StringFlag{Name: "host", Aliases: []string{"h", "address"}, Usage: "server host"}
	customHelp := &BoolFlag{Name: "help", Usage: "custom help"}

	tests := []struct {
		name     string
		hideHelp bool
		flags    []Flag
		subFlags []Flag
		args     []string
		want     string // the flags in the help output
	}{
		{
			name:  "alias taken",
			flags: []Flag{&StringFlag{Name: "h", Usage: "server host"}},
			args:  []string{"--help"},
			want: `   -h string  server host
   --help     show help
`,
		},
		{
			name:  "alias taken by an inherited flag",
			flags: []Flag{host},
			args:  []string{"sub", "--help"},
			want: `   --help  show help

GLOBAL OPTIONS:
   --host string, -h string, --address string  server host
`,
		},
		{
			name:  "alias of a local flag of the parent",
			flags: []Flag{&StringFlag{Name: "host", Aliases: []string{"h"}, Local: true}},
			args:  []string{"sub", "-h"},
			want:  "   --help, -h  show help\n",
		},
		{
			name:     "alias of an inherited flag that the command redefines",
			flags:    []Flag{host},
			subFlags: []Flag{&StringFlag{Name: "host", Usage: "other host"}},
			args:     []string{"sub", "-h"},
			want: `   --host string  other host
   --help, -h     show help
`,
		},
		{
			// The clash on "address" excludes the whole host flag on leaf.
			name:     "alias of an inherited flag that the parent redefines",
			flags:    []Flag{host},
			subFlags: []Flag{&StringFlag{Name: "address", Usage: "other address"}},
			args:     []string{"sub", "leaf", "-h"},
			want: `   --help, -h  show help

GLOBAL OPTIONS:
   --address string  other address
`,
		},
		{
			name:  "name taken",
			flags: []Flag{customHelp},
			args:  []string{"--help"},
			want:  "   --help  custom help\n",
		},
		{
			name:  "name taken by an inherited flag",
			flags: []Flag{customHelp},
			args:  []string{"sub", "--help"},
			want:  "   --help  custom help\n",
		},
		{
			name:     "name taken with HideHelp",
			hideHelp: true,
			flags:    []Flag{customHelp},
			args:     []string{"--help"},
			want:     "   --help  custom help\n",
		},
		{
			name:  "HelpFlag listed",
			flags: []Flag{HelpFlag},
			args:  []string{"--help"},
			want:  "   --help, -h  show help\n",
		},
		{
			name:     "HelpFlag listed on a subcommand too",
			flags:    []Flag{HelpFlag},
			subFlags: []Flag{HelpFlag},
			args:     []string{"sub", "--help"},
			want:     "   --help, -h  show help\n",
		},
		{
			name:     "HelpFlag listed on a subcommand too, by alias",
			flags:    []Flag{HelpFlag},
			subFlags: []Flag{HelpFlag},
			args:     []string{"sub", "-h"},
			want:     "   --help, -h  show help\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := mustRun(t, &Command{
				HideHelp: tt.hideHelp,
				Flags:    tt.flags,
				Action:   noop,
				Commands: []*Command{{
					Name:     "sub",
					Flags:    tt.subFlags,
					Action:   noop,
					Commands: []*Command{{Name: "leaf", Action: noop}},
				}},
			}, tt.args...)

			_, got, _ := strings.Cut(out, "OPTIONS:\n")
			assert.Equal(t, tt.want, got)
		})
	}
}

// Every command has its own copy of HelpFlag, so subcommands don't inherit the
// one of the root command, even if it is persistent.
func TestSetupPersistentHelpFlag(t *testing.T) {
	swap(t, &HelpFlag, Flag(&BoolFlag{Name: "help", Aliases: []string{"x"}, Usage: "show help"}))

	assert.Equal(t, `NAME:
   app sub

USAGE:
   app sub [options]

OPTIONS:
   --help, -x  show help
`, mustRun(t, &Command{Commands: []*Command{{Name: "sub", Action: noop}}}, "sub", "-x"))
}

// The version flag is local, so -v is free on a subcommand.
func TestSetupVersionFlagAliasOnSubcommand(t *testing.T) {
	v := &BoolFlag{Name: "v"}
	out := mustRun(t, &Command{
		Version:  "1.2.3",
		Commands: []*Command{{Name: "sub", Flags: []Flag{v}, Action: noop}},
	}, "sub", "-v")
	assert.Empty(t, out)
	assert.Equal(t, true, v.Get())
}

func TestSetupHelpCommandAliasTaken(t *testing.T) {
	newCommand := func() *Command {
		return &Command{Commands: []*Command{{
			Name:    "history",
			Aliases: []string{"h"},
			Usage:   "show history",
			Action: func(_ context.Context, cmd *Command) error {
				_, err := fmt.Fprint(cmd.Writer, "history ran")
				return err
			},
		}}}
	}

	assert.Equal(t, "history ran", mustRun(t, newCommand(), "h"))

	for _, arg := range []string{"help", "--help"} {
		assert.Equal(t, `NAME:
   app - A new cli application

USAGE:
   app [global options] [command [command options]]

COMMANDS:
   history, h  show history
   help        Shows a list of commands or help for one command

GLOBAL OPTIONS:
   --help, -h  show help
`, mustRun(t, newCommand(), arg))
	}
}

func TestSetupDuplicateFlagNames(t *testing.T) {
	tests := []struct {
		name  string
		flags []Flag
		group [][]Flag
		want  string
	}{
		{
			name:  "name",
			flags: []Flag{&BoolFlag{Name: "config"}, &StringFlag{Name: "config"}},
			want:  `flag "config" defined multiple times in command "app"`,
		},
		{
			name: "alias",
			flags: []Flag{
				&BoolFlag{Name: "verbose", Aliases: []string{"v"}},
				&StringFlag{Name: "value", Aliases: []string{"v"}},
			},
			want: `flag "v" defined multiple times in command "app"`,
		},
		{
			name:  "flag and mutually exclusive flag",
			flags: []Flag{&StringFlag{Name: "config"}},
			group: [][]Flag{{&BoolFlag{Name: "config"}}, {&BoolFlag{Name: "other"}}},
			want:  `flag "config" defined multiple times in command "app"`,
		},
		{
			name:  "mutually exclusive flags",
			group: [][]Flag{{&BoolFlag{Name: "config"}}, {&StringFlag{Name: "config"}}},
			want:  `flag "config" defined multiple times in command "app"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := run(t, &Command{
				Flags:                  tt.flags,
				MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{Flags: tt.group}},
				Action:                 noop,
			})
			require.EqualError(t, err, tt.want)
		})
	}

	// Every run reports them, not only a run of the subcommand.
	for _, args := range [][]string{nil, {"--help"}, {"sub"}, {"sub", "--help"}, {"help", "sub"}} {
		t.Run("in a subcommand of "+strings.Join(append([]string{"app"}, args...), " "), func(t *testing.T) {
			_, err := run(t, &Command{Commands: []*Command{{
				Name:  "sub",
				Flags: []Flag{&BoolFlag{Name: "help"}, &BoolFlag{Name: "help"}},
			}}}, args...)
			require.EqualError(t, err, `flag "help" defined multiple times in command "app sub"`)
		})
	}
}

// A value is split with the settings of the command that parses it, which may be
// a subcommand of the one that defines the flag. A command that does not set a
// separator uses the one of its nearest ancestor that does, but it does not
// inherit DisableSliceFlagSeparator.
// https://github.com/urfave/cli/issues/1541
// https://github.com/urfave/cli/issues/1856
func TestSetupSeparatorInheritance(t *testing.T) {
	type input struct {
		newFlag func(name string) Flag
		value   string
	}

	slice := input{func(name string) Flag { return &StringSliceFlag{Name: name} }, "a,b;c|d"}
	comma, semicolon, pipe := []string{"a", "b;c|d"}, []string{"a,b", "c|d"}, []string{"a,b;c", "d"}
	whole := []string{"a,b;c|d"}

	pair := input{func(name string) Flag { return &StringMapFlag{Name: name} }, "a=b:c@d"}
	equals, colon, at := map[string]string{"a": "b:c@d"}, map[string]string{"a=b": "c@d"}, map[string]string{"a=b:c": "d"}

	tests := []struct {
		name      string
		root, sub Command
		input     input
		// The values of a root flag given before "sub", a root flag given after
		// it, a flag of sub, and a flag of leaf, which is a subcommand of sub.
		want []any
	}{
		{
			name:  "slice default",
			input: slice,
			want:  []any{comma, comma, comma, comma},
		},
		{
			name:  "slice separator on root",
			root:  Command{SliceFlagSeparator: ";"},
			input: slice,
			want:  []any{semicolon, semicolon, semicolon, semicolon},
		},
		{
			name:  "slice separator on root and sub",
			root:  Command{SliceFlagSeparator: ";"},
			sub:   Command{SliceFlagSeparator: "|"},
			input: slice,
			want:  []any{semicolon, pipe, pipe, pipe},
		},
		{
			name:  "slice separator on root, default on sub",
			root:  Command{SliceFlagSeparator: ";"},
			sub:   Command{SliceFlagSeparator: ","},
			input: slice,
			want:  []any{semicolon, comma, comma, comma},
		},
		{
			name:  "disabled on root",
			root:  Command{DisableSliceFlagSeparator: true},
			input: slice,
			want:  []any{whole, comma, comma, comma},
		},
		{
			name:  "slice separator on root, disabled on root",
			root:  Command{SliceFlagSeparator: ";", DisableSliceFlagSeparator: true},
			input: slice,
			want:  []any{whole, semicolon, semicolon, semicolon},
		},
		{
			name:  "slice separator on root, disabled on sub",
			root:  Command{SliceFlagSeparator: ";"},
			sub:   Command{DisableSliceFlagSeparator: true},
			input: slice,
			want:  []any{semicolon, whole, whole, semicolon},
		},
		{
			name:  "key-value default",
			input: pair,
			want:  []any{equals, equals, equals, equals},
		},
		{
			name:  "key-value separator on root",
			root:  Command{MapFlagKeyValueSeparator: ":"},
			input: pair,
			want:  []any{colon, colon, colon, colon},
		},
		{
			name:  "key-value separator on root and sub",
			root:  Command{MapFlagKeyValueSeparator: ":"},
			sub:   Command{MapFlagKeyValueSeparator: "@"},
			input: pair,
			want:  []any{colon, at, at, at},
		},
		{
			name:  "key-value separator on root, default on sub",
			root:  Command{MapFlagKeyValueSeparator: ":"},
			sub:   Command{MapFlagKeyValueSeparator: "="},
			input: pair,
			want:  []any{colon, equals, equals, equals},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []any
			tt.root.Flags = []Flag{tt.input.newFlag("before"), tt.input.newFlag("after")}
			tt.root.Commands = []*Command{&tt.sub}
			tt.sub.Name = "sub"
			tt.sub.Flags = []Flag{tt.input.newFlag("sub")}
			tt.sub.Commands = []*Command{{
				Name:  "leaf",
				Flags: []Flag{tt.input.newFlag("leaf")},
				Action: func(_ context.Context, cmd *Command) error {
					got = []any{cmd.Value("before"), cmd.Value("after"), cmd.Value("sub"), cmd.Value("leaf")}
					return nil
				},
			}}

			v := tt.input.value
			mustRun(t, &tt.root, "--before", v, "sub", "--after", v, "--sub", v, "leaf", "--leaf", v)
			assert.Equal(t, tt.want, got)
		})
	}
}

// The separators apply to every type of flag that takes several values, and
// wherever the value comes from.
func TestSetupSeparatorUse(t *testing.T) {
	t.Setenv("APP_LIST", "a b,c")

	got := map[string]any{}
	mustRun(t, &Command{
		SliceFlagSeparator:       " ",
		MapFlagKeyValueSeparator: ":",
		Flags:                    []Flag{&StringSliceFlag{Name: "root-env", Sources: EnvVars("APP_LIST")}},
		Commands: []*Command{{
			Name: "sub",
			Flags: []Flag{
				&StringSliceFlag{Name: "strings"},
				&IntSliceFlag{Name: "ints"},
				&StringMapFlag{Name: "map"},
				&StringSliceFlag{Name: "env", Sources: EnvVars("APP_LIST")},
				&StringSliceFlag{Name: "set"},
			},
			Action: func(_ context.Context, cmd *Command) error {
				err := cmd.Set("set", "a b,c")
				for _, name := range cmd.FlagNames() {
					got[name] = cmd.Value(name)
				}
				return err
			},
		}},
	}, "sub", "--strings", "a b,c", "--strings", "d", "--ints", "1 2", "--map", "a:1,2 b:", "--map", "c:3")

	assert.Equal(t, map[string]any{
		"root-env": []string{"a", "b,c"},
		"strings":  []string{"a", "b,c", "d"},
		"ints":     []int{1, 2},
		"map":      map[string]string{"a": "1,2", "b": "", "c": "3"},
		"env":      []string{"a", "b,c"},
		"set":      []string{"a", "b,c"},
	}, got)
}

func BenchmarkSubcommandHelpFlagSetup(b *testing.B) {
	for _, count := range []int{1, 10, 100} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			root := &Command{Name: "app"}
			for i := range count {
				root.Flags = append(root.Flags, &StringFlag{
					Name:    fmt.Sprintf("option-%d", i),
					Aliases: []string{fmt.Sprintf("o%d", i)},
				})
			}
			b.ReportAllocs()
			for b.Loop() {
				sub := &Command{Name: "sub", parent: root}
				sub.ensureHelp()
				if sub.helpFlag == nil {
					b.Fatal("missing subcommand help flag")
				}
			}
		})
	}
}
