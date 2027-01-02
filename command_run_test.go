package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunOrder(t *testing.T) {
	tests := []struct {
		name string
		args []string
		fail []string // hooks that return an error
		want []string // hooks that run
	}{
		{
			name: "root command",
			args: []string{"--app-flag", "file"},
			want: []string{"validator", "app before", "app flag", "app action", "app after"},
		},
		{
			name: "subcommand",
			args: []string{"--app-flag", "sub", "--sub-flag"},
			want: []string{
				"validator", "app before", "sub before", "app flag", "sub flag",
				"sub action", "sub after", "app after",
			},
		},
		{
			name: "shell completion",
			args: []string{completionFlag},
			want: []string{"app before", "shell complete"},
		},
		{
			name: "validator fails",
			fail: []string{"validator"},
			want: []string{"validator"},
		},
		{
			name: "before fails",
			args: []string{"sub"},
			fail: []string{"app before"},
			want: []string{"validator", "app before", "app after"},
		},
		{
			name: "before of the subcommand fails",
			args: []string{"sub"},
			fail: []string{"sub before"},
			want: []string{"validator", "app before", "sub before", "sub after", "app after"},
		},
		{
			name: "flag action fails",
			args: []string{"--app-flag", "sub", "--sub-flag"},
			fail: []string{"app flag"},
			want: []string{"validator", "app before", "sub before", "app flag", "sub after", "app after"},
		},
		{
			name: "action fails",
			fail: []string{"app action"},
			want: []string{"validator", "app before", "app action", "app after"},
		},
		{
			name: "after fails",
			args: []string{"sub"},
			fail: []string{"app after"},
			want: []string{"validator", "app before", "sub before", "sub action", "sub after", "app after"},
		},
		{
			name: "before and after fail",
			fail: []string{"app before", "app after"},
			want: []string{"validator", "app before", "app after"},
		},
		{
			name: "before and both afters fail",
			args: []string{"sub"},
			fail: []string{"sub before", "sub after", "app after"},
			want: []string{"validator", "app before", "sub before", "sub after", "app after"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ran, handled []string
			call := func(name string) error {
				ran = append(ran, name)
				if slices.Contains(tt.fail, name) {
					return errors.New(name)
				}
				return nil
			}
			hook := func(name string) func(context.Context, *Command) error {
				return func(context.Context, *Command) error { return call(name) }
			}
			before := func(name string) BeforeFunc {
				return func(context.Context, *Command) (context.Context, error) { return nil, call(name) }
			}
			flag := func(name string) Flag {
				return &BoolFlag{
					Name:   strings.ReplaceAll(name, " ", "-"),
					Action: func(context.Context, *Command, bool) error { return call(name) },
				}
			}

			cmd := &Command{
				EnableShellCompletion: true,
				Flags:                 []Flag{flag("app flag")},
				ArgValidator:          hook("validator"),
				Before:                before("app before"),
				Action:                hook("app action"),
				After:                 hook("app after"),
				ShellComplete:         func(context.Context, *Command) { _ = call("shell complete") },
				CommandNotFound:       func(context.Context, *Command, string) { _ = call("command not found") },
				ExitErrHandler: func(_ context.Context, _ *Command, err error) {
					handled = append(handled, err.Error())
				},
				Commands: []*Command{{
					Name:   "sub",
					Flags:  []Flag{flag("sub flag")},
					Before: before("sub before"),
					Action: hook("sub action"),
					After:  hook("sub after"),
				}},
			}

			_, err := run(t, cmd, tt.args...)
			if tt.fail == nil {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, strings.Join(tt.fail, "\n"))
			}
			assert.Equal(t, tt.want, ran)
			assert.Equal(t, tt.fail, handled) // each error once
		})
	}
}

func TestRunAfterHelp(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want bool // whether After runs
	}{
		{name: "root command without an action", want: true},
		{name: "subcommand without an action", args: []string{"sub"}, want: true},
		{name: "help flag", args: []string{"--help"}},
		{name: "help flag of the subcommand", args: []string{"sub", "--help"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ran bool
			out := mustRun(t, &Command{
				After:    func(context.Context, *Command) error { ran = true; return nil },
				Commands: []*Command{{Name: "sub"}},
			}, tt.args...)

			assert.NotEmpty(t, out)
			assert.Equal(t, tt.want, ran)
		})
	}
}

func TestRunParseErrorSkipsHooks(t *testing.T) {
	for name, onUsageError := range map[string]OnUsageErrorFunc{
		"without a handler": nil,
		"with a handler":    func(_ context.Context, _ *Command, err error, _ bool) error { return err },
	} {
		t.Run(name, func(t *testing.T) {
			fail := func(context.Context, *Command) error { return errors.New("hook ran") }
			_, err := run(t, &Command{
				OnUsageError: onUsageError,
				ArgValidator: fail,
				Before:       func(context.Context, *Command) (context.Context, error) { return nil, errors.New("hook ran") },
				After:        fail,
				Commands:     []*Command{{Name: "sub", Action: fail}},
			}, "--unknown", "sub")
			assert.EqualError(t, err, "flag provided but not defined: -unknown")
		})
	}
}

// After cleans up what Before set up, so it does not run if Before had no turn.
func TestRunUsageErrorSkipsAfter(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "invalid flag value", args: []string{"sub", "--port", "abc"}},
		{name: "unknown flag", args: []string{"sub", "--nope"}},
		{name: "invalid flag value from env", args: []string{"env"}},
		{name: "mutually exclusive flags", args: []string{"sub", "--json", "--yaml"}},
		{name: "arg validator error", args: []string{"validated"}},
		{name: "nested subcommand", args: []string{"group", "leaf", "--nope"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_TEST_PORT", "abc")

			var ran []string
			before := func(_ context.Context, cmd *Command) (context.Context, error) {
				ran = append(ran, cmd.Name+" before")
				return nil, nil
			}
			after := func(_ context.Context, cmd *Command) error {
				ran = append(ran, cmd.Name+" after")
				return nil
			}
			cmd := &Command{
				Name:   "app",
				Before: before,
				After:  after,
				Commands: []*Command{
					{
						Name:  "sub",
						Flags: []Flag{&IntFlag{Name: "port"}},
						MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{
							Flags: [][]Flag{{&BoolFlag{Name: "json"}}, {&BoolFlag{Name: "yaml"}}},
						}},
						After:  after,
						Action: noop,
					},
					{
						Name:   "env",
						Flags:  []Flag{&IntFlag{Name: "port", Sources: EnvVars("APP_TEST_PORT")}},
						After:  after,
						Action: noop,
					},
					{
						Name:         "validated",
						ArgValidator: func(context.Context, *Command) error { return errors.New("bad args") },
						After:        after,
						Action:       noop,
					},
					{
						Name:     "group",
						After:    after,
						Commands: []*Command{{Name: "leaf", After: after, Action: noop}},
					},
				},
			}

			// an earlier successful run must not count for the next one
			mustRun(t, cmd, "sub")
			require.Equal(t, []string{"app before", "sub after", "app after"}, ran)
			ran = nil

			_, err := run(t, cmd, tt.args...)
			require.Error(t, err)
			assert.Empty(t, ran)
		})
	}
}

// A usage error handler can run the app again. That run has its own hooks.
func TestRunFromUsageErrorHandlerSkipsOuterAfter(t *testing.T) {
	var ran []string
	cmd := &Command{
		Before: func(context.Context, *Command) (context.Context, error) {
			ran = append(ran, "before")
			return nil, nil
		},
		After: func(context.Context, *Command) error {
			ran = append(ran, "after")
			return nil
		},
		OnUsageError: func(ctx context.Context, cmd *Command, err error, _ bool) error {
			require.NoError(t, cmd.Root().Run(ctx, []string{"app", "help"}))
			return err
		},
		Commands: []*Command{{Name: "sub", Action: noop}},
	}

	_, err := run(t, cmd, "sub", "--nope")
	require.Error(t, err)
	assert.Equal(t, []string{"before", "after"}, ran)
}

// Before of the ancestors also runs if Run is called on a command below them.
func TestRunOfNestedCommandHooks(t *testing.T) {
	var ran []string
	before := func(_ context.Context, cmd *Command) (context.Context, error) {
		ran = append(ran, cmd.Name+" before")
		return nil, nil
	}
	after := func(_ context.Context, cmd *Command) error {
		ran = append(ran, cmd.Name+" after")
		return nil
	}
	leaf := &Command{Name: "leaf", Before: before, After: after, Action: noop}
	other := &Command{Name: "other", Before: before, After: after, Action: noop}
	cmd := &Command{
		Name:   "app",
		Before: before,
		After:  after,
		Action: noop,
		OnUsageError: func(ctx context.Context, _ *Command, err error, _ bool) error {
			require.NoError(t, other.Run(ctx, []string{"other"}))
			return err
		},
		Commands: []*Command{
			{Name: "group", Before: before, After: after, Commands: []*Command{leaf}},
			{Name: "sub", Action: noop},
		},
	}

	mustRun(t, cmd)
	ran = nil
	require.NoError(t, leaf.Run(t.Context(), []string{"leaf"})) // group has never run
	assert.Equal(t, []string{"app before", "group before", "leaf before", "leaf after"}, ran)

	ran = nil
	_, err := run(t, cmd, "sub", "--nope")
	require.Error(t, err)
	assert.Equal(t, []string{"app before", "other before", "other after", "app after"}, ran)
}

func TestRunParentAfterOnceBeforeIsReached(t *testing.T) {
	tests := []struct {
		name      string
		before    BeforeFunc
		action    ActionFunc
		wantPanic bool
	}{
		{
			name:      "action panics",
			action:    func(context.Context, *Command) error { panic("boom") },
			wantPanic: true,
		},
		{
			name:      "before panics",
			before:    func(context.Context, *Command) (context.Context, error) { panic("boom") },
			action:    noop,
			wantPanic: true,
		},
		{
			name: "before returns an unrelated context",
			before: func(context.Context, *Command) (context.Context, error) {
				return context.Background(), nil
			},
			action: noop,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ran bool
			cmd := &Command{
				Before:   tt.before,
				After:    func(context.Context, *Command) error { ran = true; return nil },
				Commands: []*Command{{Name: "sub", Action: tt.action}},
			}

			if tt.wantPanic {
				assert.PanicsWithValue(t, "boom", func() { _, _ = run(t, cmd, "sub") })
			} else {
				mustRun(t, cmd, "sub")
			}
			assert.True(t, ran)
		})
	}
}

func TestRunArgValidatorOfSubcommand(t *testing.T) {
	errSub := errors.New("sub validator")
	_, err := run(t, &Command{
		ArgValidator: func(context.Context, *Command) error { return errors.New("app validator") },
		Commands: []*Command{{
			Name:         "sub",
			ArgValidator: func(context.Context, *Command) error { return errSub },
		}},
	}, "sub")
	assert.Equal(t, errSub, err)
}

// The arguments of the built-in help command name a command, so a validator
// for the arguments of the app does not apply to them.
func TestRunArgValidatorSkipsHelpCommand(t *testing.T) {
	errValidator := errors.New("app validator")
	newCommand := func() *Command {
		return &Command{
			ArgValidator: func(context.Context, *Command) error { return errValidator },
			Action:       noop,
			Commands:     []*Command{{Name: "sub", Action: noop}},
		}
	}

	for _, args := range [][]string{{"help"}, {"h"}, {"help", "sub"}, {"sub", "help"}} {
		out, err := run(t, newCommand(), args...)
		require.NoError(t, err, "%q", args)
		assert.Contains(t, out, "USAGE:", "%q", args)
	}

	for _, args := range [][]string{nil, {"file"}, {"sub"}} {
		_, err := run(t, newCommand(), args...)
		assert.Equal(t, errValidator, err, "%q", args)
	}

	// a user's own help command is validated like any other
	cmd := newCommand()
	cmd.Commands = append(cmd.Commands, &Command{Name: "help", Action: noop})
	_, err := run(t, cmd, "help")
	assert.Equal(t, errValidator, err)
}

func TestRunBeforeContext(t *testing.T) {
	type key struct{}
	before := func(ctx context.Context, cmd *Command) (context.Context, error) {
		return context.WithValue(ctx, key{}, fmt.Sprint(ctx.Value(key{}), " ", cmd.Name)), nil
	}

	got := map[string]any{}
	record := func(name string) func(context.Context, *Command) error {
		return func(ctx context.Context, _ *Command) error {
			got[name] = ctx.Value(key{})
			return nil
		}
	}
	flag := func(name string) Flag {
		return &BoolFlag{Name: name, Action: func(ctx context.Context, _ *Command, _ bool) error {
			got[name] = ctx.Value(key{})
			return nil
		}}
	}

	cmd := &Command{
		Flags:  []Flag{flag("app-flag")},
		Before: before,
		After:  record("app after"),
		Commands: []*Command{{
			Name:   "sub",
			Flags:  []Flag{flag("sub-flag")},
			Before: before,
			Action: record("sub action"),
			After:  record("sub after"),
		}},
	}
	err := cmd.Run(context.WithValue(t.Context(), key{}, "test"), []string{"app", "--app-flag", "sub", "--sub-flag"})

	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"app-flag":   "test app sub",
		"sub-flag":   "test app sub",
		"sub action": "test app sub",
		"sub after":  "test app sub",
		"app after":  "test app sub",
	}, got)
}

func TestRunBeforeMetadata(t *testing.T) {
	var got []any
	record := func(_ context.Context, cmd *Command) error {
		got = append(got, cmd.Metadata["key"])
		return nil
	}

	mustRun(t, &Command{
		Before: func(_ context.Context, cmd *Command) (context.Context, error) {
			cmd.Metadata["key"] = "value"
			return nil, nil
		},
		Action: record,
		After:  record,
	})
	assert.Equal(t, []any{"value", "value"}, got)
}

func TestRunHooksSeeFlagValues(t *testing.T) {
	for _, args := range [][]string{
		{"--opt", "value", "sub"},
		{"sub", "--opt", "value"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var before, after string
			mustRun(t, &Command{
				Flags: []Flag{&StringFlag{Name: "opt"}},
				Before: func(_ context.Context, cmd *Command) (context.Context, error) {
					before = cmd.String("opt")
					return nil, nil
				},
				After: func(_ context.Context, cmd *Command) error {
					after = cmd.String("opt")
					return nil
				},
				Commands: []*Command{{Name: "sub", Action: noop}},
			}, args...)

			assert.Equal(t, "value", before)
			assert.Equal(t, "value", after)
		})
	}
}

func testRunFlagAction[T, C any, VC ValueCreator[T, C]](t *testing.T, f *FlagBase[T, C, VC], value string, want T) {
	t.Helper()
	t.Run(fmt.Sprintf("%T %q", want, value), func(t *testing.T) {
		var got []T
		f.Name = "flag"
		f.Action = func(_ context.Context, _ *Command, v T) error {
			got = append(got, v)
			return nil
		}
		mustRun(t, &Command{Flags: []Flag{f}, Action: noop}, "--flag="+value)
		assert.Equal(t, []T{want}, got)
	})
}

func TestRunFlagActionValue(t *testing.T) {
	testRunFlagAction(t, &StringFlag{}, "a", "a")
	testRunFlagAction(t, &BoolFlag{}, "true", true)
	testRunFlagAction(t, &DurationFlag{}, "1h30m20s", time.Hour+30*time.Minute+20*time.Second)
	testRunFlagAction(t, &FloatFlag{}, "3.14159", 3.14159)
	testRunFlagAction(t, &Int64Flag{}, "-1", int64(-1))
	testRunFlagAction(t, &Uint64Flag{}, "1", uint64(1))
	testRunFlagAction(t, &TimestampFlag{Config: TimestampConfig{Layouts: []string{time.DateTime}}},
		"2006-01-02 15:04:05", time.Date(2006, 1, 2, 15, 4, 5, 0, time.UTC))
	testRunFlagAction(t, &StringSliceFlag{}, "a,b,c", []string{"a", "b", "c"})
	testRunFlagAction(t, &FloatSliceFlag{}, "1.1,-2.2", []float64{1.1, -2.2})
	testRunFlagAction(t, &Int64SliceFlag{}, "1,-2,3", []int64{1, -2, 3})
	testRunFlagAction(t, &StringMapFlag{}, "a=b,c=", map[string]string{"a": "b", "c": ""})

	// The action also runs for a zero value that is set explicitly.
	testRunFlagAction(t, &StringFlag{}, "", "")
	testRunFlagAction(t, &BoolFlag{}, "false", false)
	testRunFlagAction(t, &DurationFlag{}, "0", time.Duration(0))
	testRunFlagAction(t, &Uint64Flag{}, "0", uint64(0))
	testRunFlagAction(t, &TimestampFlag{Config: TimestampConfig{Layouts: []string{time.DateTime}}},
		"0001-01-01 00:00:00", time.Time{})
}

func TestRunFlagActionOrder(t *testing.T) {
	for _, args := range [][]string{
		{"--a", "--b", "--c"},
		{"--b", "--c", "--a"},
		{"--c", "--b", "--a"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var got []string
			flag := func(name string) Flag {
				return &BoolFlag{Name: name, Action: func(context.Context, *Command, bool) error {
					got = append(got, name)
					return nil
				}}
			}
			mustRun(t, &Command{Flags: []Flag{flag("a"), flag("b"), flag("c")}, Action: noop}, args...)

			// Flag actions run in the order of the definitions.
			assert.Equal(t, []string{"a", "b", "c"}, got)
		})
	}
}

func TestRunFlagActionError(t *testing.T) {
	errFirst := errors.New("first")
	_, err := run(t, &Command{
		Flags: []Flag{
			&StringFlag{Name: "first", Action: func(context.Context, *Command, string) error { return errFirst }},
			&BoolFlag{Name: "second", Action: func(context.Context, *Command, bool) error { return errors.New("second") }},
		},
		Action: func(context.Context, *Command) error { return errors.New("action") },
	}, "--second", "--first=")
	assert.Equal(t, errFirst, err)
}

func TestRunFlagActionAfterBeforeReplacesFlag(t *testing.T) {
	var got []string
	flag := func(id string) Flag {
		return &StringFlag{Name: "flag", Action: func(_ context.Context, _ *Command, v string) error {
			got = append(got, id+": "+v)
			return nil
		}}
	}
	mustRun(t, &Command{
		Flags: []Flag{flag("parsed")},
		Before: func(ctx context.Context, cmd *Command) (context.Context, error) {
			cmd.Flags[0] = flag("replacement")
			return ctx, nil
		},
		Action: noop,
	}, "--flag=x")
	assert.Equal(t, []string{"parsed: x"}, got)
}

func TestRunFlagActionOfLocalFlags(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{args: []string{"--flag=x", "sub", "leaf"}, want: "app: x"},
		{args: []string{"sub", "--flag=x", "leaf"}, want: "app sub: x"},
		{args: []string{"sub", "leaf", "--flag=x"}, want: "app sub leaf: x"},
	}

	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			var got []string
			newCmd := func(name string, commands ...*Command) *Command {
				return &Command{
					Name: name,
					Flags: []Flag{&StringFlag{
						Name:  "flag",
						Local: true,
						Action: func(_ context.Context, cmd *Command, v string) error {
							got = append(got, cmd.FullName()+": "+v)
							return nil
						},
					}},
					Commands: commands,
					Action:   noop,
				}
			}
			mustRun(t, newCmd("app", newCmd("sub", newCmd("leaf"))), tt.args...)
			assert.Equal(t, []string{tt.want}, got)
		})
	}
}

// usageErrorCommand returns a command that needs --name, either --json or
// --yaml, and a number. Its Action fails, because no test should reach it.
func usageErrorCommand(name string) *Command {
	return &Command{
		Name: name,
		Flags: []Flag{
			&StringFlag{Name: "name", Required: true},
			&IntFlag{Name: "count"},
		},
		MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{
			Flags:    [][]Flag{{&BoolFlag{Name: "json"}}, {&BoolFlag{Name: "yaml"}}},
			Required: true,
		}},
		Arguments: []Argument{&IntArg{Name: "number", Required: true}},
		Action:    func(context.Context, *Command) error { return errors.New("action ran") },
	}
}

// errParseInt is the error for a value "x" that has to be a number.
var errParseInt = &strconv.NumError{Func: "ParseInt", Num: "x", Err: strconv.ErrSyntax}

type usageErrorTest struct {
	name string
	args []string
	want string
}

// usageErrorTests are command lines that usageErrorCommand rejects.
var usageErrorTests = []usageErrorTest{
	{
		name: "unknown flag",
		args: []string{"--unknown"},
		want: "flag provided but not defined: -unknown",
	},
	{
		name: "invalid flag value",
		args: []string{"--count=x"},
		want: `invalid value "x" for flag -count: ` + errParseInt.Error(),
	},
	{
		name: "missing required flag",
		args: []string{"--json", "1"},
		want: `Required flag "name" not set`,
	},
	{
		name: "missing required argument",
		args: []string{"--json", "--name=a"},
		want: `Required argument "number" not set`,
	},
	{
		name: "mutually exclusive flags",
		args: []string{"--json", "--yaml", "--name=a", "1"},
		want: "option json cannot be set along with option yaml",
	},
	{
		name: "missing required flag group",
		args: []string{"--name=a", "1"},
		want: "one of these flags needs to be provided: json, yaml",
	},
}

// onUsageErrorTests are the command lines whose error goes to OnUsageError.
// Without a handler, the added error is only returned.
var onUsageErrorTests = append(slices.Clone(usageErrorTests), usageErrorTest{
	name: "invalid argument",
	args: []string{"--json", "--name=a", "x"},
	want: `invalid value "x" for argument number: ` + errParseInt.Error(),
})

func TestRunUsageError(t *testing.T) {
	commands := []struct {
		name string
		args []string
		root func() *Command
	}{
		{
			name: "root command",
			root: func() *Command { return usageErrorCommand("app") },
		},
		{
			name: "subcommand",
			args: []string{"sub"},
			root: func() *Command { return &Command{Commands: []*Command{usageErrorCommand("sub")}} },
		},
		{
			name: "subcommand with subcommands",
			args: []string{"sub"},
			root: func() *Command {
				sub := usageErrorCommand("sub")
				sub.Commands = []*Command{{Name: "leaf"}}
				return &Command{Commands: []*Command{sub}}
			},
		},
	}

	for _, cmd := range commands {
		wantHelp := mustRun(t, cmd.root(), append(slices.Clone(cmd.args), "--help")...)

		for _, tt := range usageErrorTests {
			t.Run(cmd.name+"/"+tt.name, func(t *testing.T) {
				var errOut bytes.Buffer
				root := cmd.root()
				root.ErrWriter = &errOut

				out, err := run(t, root, slices.Concat(cmd.args, tt.args)...)

				assert.EqualError(t, err, tt.want)
				assert.Equal(t, "Incorrect Usage: "+tt.want+"\n\n", errOut.String())
				assert.Equal(t, wantHelp, out)
			})
		}
	}
}

func TestRunUsageErrorHideHelp(t *testing.T) {
	commands := []struct {
		name string
		args []string
		root func() *Command
	}{
		{
			name: "root command",
			root: func() *Command {
				app := usageErrorCommand("app")
				app.HideHelp = true
				return app
			},
		},
		{
			name: "subcommand",
			args: []string{"sub"},
			root: func() *Command {
				sub := usageErrorCommand("sub")
				sub.HideHelp = true
				return &Command{Commands: []*Command{sub}}
			},
		},
		{
			name: "inherited from parent",
			args: []string{"sub"},
			root: func() *Command {
				return &Command{
					HideHelp: true,
					Commands: []*Command{usageErrorCommand("sub")},
				}
			},
		},
	}

	for _, cmd := range commands {
		for _, tt := range usageErrorTests {
			t.Run(cmd.name+"/"+tt.name, func(t *testing.T) {
				var errOut bytes.Buffer
				root := cmd.root()
				root.ErrWriter = &errOut

				out, err := run(t, root, slices.Concat(cmd.args, tt.args)...)

				assert.EqualError(t, err, tt.want)
				assert.Equal(t, "Incorrect Usage: "+tt.want+"\n\n", errOut.String())
				assert.Empty(t, out)
			})
		}
	}
}

func TestRunOnUsageError(t *testing.T) {
	type call struct {
		handler      string // the command that sets the handler
		cmd          string // the command that the handler gets
		isSubcommand bool
	}
	var (
		calls    []call
		usageErr error
	)
	handler := func(name string) OnUsageErrorFunc {
		return func(_ context.Context, cmd *Command, err error, isSubcommand bool) error {
			calls = append(calls, call{name, cmd.Name, isSubcommand})
			usageErr = err
			return Exit("handled", 2)
		}
	}

	commands := []struct {
		name string
		args []string
		root func() *Command
		want call
	}{
		{
			name: "set on the root command",
			root: func() *Command {
				app := usageErrorCommand("app")
				app.OnUsageError = handler("app")
				return app
			},
			want: call{"app", "app", false},
		},
		{
			name: "inherited from the parent",
			args: []string{"sub"},
			root: func() *Command {
				return &Command{
					OnUsageError: handler("app"),
					Commands:     []*Command{usageErrorCommand("sub")},
				}
			},
			want: call{"app", "sub", true},
		},
		{
			name: "inherited from the nearest ancestor",
			args: []string{"sub", "leaf"},
			root: func() *Command {
				return &Command{
					OnUsageError: handler("app"),
					Commands: []*Command{{
						Name:         "sub",
						OnUsageError: handler("sub"),
						Commands:     []*Command{usageErrorCommand("leaf")},
					}},
				}
			},
			want: call{"sub", "leaf", true},
		},
		{
			name: "overridden by the subcommand",
			args: []string{"sub"},
			root: func() *Command {
				sub := usageErrorCommand("sub")
				sub.OnUsageError = handler("sub")
				return &Command{OnUsageError: handler("app"), Commands: []*Command{sub}}
			},
			want: call{"sub", "sub", true},
		},
	}

	for _, cmd := range commands {
		for _, tt := range onUsageErrorTests {
			t.Run(cmd.name+"/"+tt.name, func(t *testing.T) {
				calls = nil
				codes := captureExit(t)
				errOut := captureErrWriter(t)
				root := cmd.root()
				root.ErrWriter = errOut

				out, err := run(t, root, slices.Concat(cmd.args, tt.args)...)

				assert.EqualError(t, err, "handled")
				assert.EqualError(t, usageErr, tt.want)
				assert.Equal(t, []call{cmd.want}, calls)
				assert.Equal(t, []int{2}, *codes)
				assert.Equal(t, "handled\n", errOut.String())
				assert.Empty(t, out)
			})
		}
	}
}

func TestRunOnUsageErrorReturnsNil(t *testing.T) {
	for _, tt := range onUsageErrorTests {
		t.Run(tt.name, func(t *testing.T) {
			var errOut bytes.Buffer
			var handled []error
			out, err := run(t, &Command{
				ErrWriter:      &errOut,
				OnUsageError:   func(context.Context, *Command, error, bool) error { return nil },
				ExitErrHandler: func(_ context.Context, _ *Command, err error) { handled = append(handled, err) },
				Commands:       []*Command{usageErrorCommand("sub")},
			}, append([]string{"sub"}, tt.args...)...)

			// The error is handled, but the action does not run.
			require.NoError(t, err)
			assert.Empty(t, handled)
			assert.Empty(t, out)
			assert.Empty(t, errOut.String())
		})
	}
}

func TestRunRequiredFlags(t *testing.T) {
	newCmd := func() *Command {
		return &Command{
			Flags: []Flag{&StringFlag{Name: "app-flag", Required: true}},
			Commands: []*Command{{
				Name:  "sub",
				Flags: []Flag{&StringFlag{Name: "sub-flag", Required: true}},
				Commands: []*Command{{
					Name:  "leaf",
					Flags: []Flag{&StringFlag{Name: "leaf-flag", Required: true}},
				}},
			}},
		}
	}

	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "no flags",
			want: `Required flag "app-flag" not set`,
		},
		{
			name: "no flags on a subcommand",
			args: []string{"sub"},
			want: `Required flags "sub-flag, app-flag" not set`,
		},
		{
			name: "only the flag of the root command",
			args: []string{"--app-flag=a", "sub"},
			want: `Required flag "sub-flag" not set`,
		},
		{
			name: "only the flag of the subcommand",
			args: []string{"sub", "--sub-flag=b"},
			want: `Required flag "app-flag" not set`,
		},
		{
			name: "nested subcommand",
			args: []string{"--app-flag=a", "sub", "--sub-flag=b", "leaf"},
			want: `Required flag "leaf-flag" not set`,
		},
		{
			name: "parse error comes first",
			args: []string{"sub", "--unknown"},
			want: "flag provided but not defined: -unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := run(t, newCmd(), tt.args...)
			assert.EqualError(t, err, tt.want)
		})
	}

	for _, args := range [][]string{
		{"--app-flag=a"},
		{"--app-flag=a", "sub", "--sub-flag=b"},
		{"sub", "--app-flag=a", "--sub-flag=b"},
		{"sub", "--app-flag=a", "--sub-flag=b", "leaf", "--leaf-flag=c"},
		{"sub", "leaf", "--app-flag=a", "--sub-flag=b", "--leaf-flag=c"},
		{"--help"},
		{"sub", "--help"},
		{"sub", "leaf", "--help"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			mustRun(t, newCmd(), args...)
		})
	}
}

func TestRunExitCoder(t *testing.T) {
	exitErr := Exit("boom", 104)
	newCmd := func() *Command {
		return &Command{Commands: []*Command{{
			Name: "sub",
			Commands: []*Command{{
				Name:   "leaf",
				Action: func(context.Context, *Command) error { return exitErr },
			}},
		}}}
	}

	t.Run("default handler", func(t *testing.T) {
		codes := captureExit(t)
		errOut := captureErrWriter(t)

		_, err := run(t, newCmd(), "sub", "leaf")

		assert.Equal(t, exitErr, err)
		assert.Equal(t, []int{104}, *codes)
		assert.Equal(t, "boom\n", errOut.String())
	})

	t.Run("custom handler", func(t *testing.T) {
		codes := captureExit(t)
		errOut := captureErrWriter(t)
		var handled []error
		cmd := newCmd()
		cmd.ExitErrHandler = func(_ context.Context, _ *Command, err error) { handled = append(handled, err) }

		_, err := run(t, cmd, "sub", "leaf")

		assert.Equal(t, exitErr, err)
		assert.Equal(t, []error{exitErr}, handled)
		assert.Empty(t, *codes)
		assert.Empty(t, errOut.String())
	})
}

func TestRunSubcommand(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "no arguments", want: `app []`},
		{name: "name", args: []string{"build", "x"}, want: `app build ["x"]`},
		{name: "alias", args: []string{"b", "x"}, want: `app build ["x"]`},
		{name: "nested", args: []string{"build", "image", "x"}, want: `app build image ["x"]`},
		{name: "part of a name", args: []string{"bui", "x"}, want: `app ["bui" "x"]`},
		{name: "blank argument", args: []string{" "}, want: `app [" "]`},
		{name: "argument with the name of a flag", args: []string{"--tag", "v1", "tag"}, want: `app ["tag"]`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, mustRun(t, &Command{
				Version: "1.0", // shown only for --version
				Flags:   []Flag{&StringFlag{Name: "tag"}},
				Action:  printArgs,
				Commands: []*Command{{
					Name:     "build",
					Aliases:  []string{"b"},
					Action:   printArgs,
					Commands: []*Command{{Name: "image", Action: printArgs}},
				}},
			}, tt.args...))
		})
	}
}

func TestRunCommandNotFound(t *testing.T) {
	newCmd := func() *Command {
		return &Command{Commands: []*Command{{
			Name:     "build",
			Commands: []*Command{{Name: "image", Action: printArgs}},
		}}}
	}

	for _, name := range []string{"unknown", " "} {
		t.Run(name, func(t *testing.T) {
			codes := captureExit(t)
			_, err := run(t, newCmd(), name)
			assert.EqualError(t, err, fmt.Sprintf("No help topic for '%s'", name))
			assert.Equal(t, []int{3}, *codes)
		})
	}

	t.Run("default command", func(t *testing.T) {
		codes := captureExit(t)
		cmd := newCmd()
		cmd.DefaultCommand = "build"
		_, err := run(t, cmd, "unknown")
		assert.EqualError(t, err, "No help topic for 'unknown'")
		assert.Equal(t, []int{3}, *codes)
	})

	t.Run("handler", func(t *testing.T) {
		var got []string
		cmd := newCmd()
		cmd.CommandNotFound = func(_ context.Context, _ *Command, name string) { got = append(got, name) }
		assert.Empty(t, mustRun(t, cmd, "unknown"))
		assert.Equal(t, []string{"unknown"}, got)
	})
}

func TestRunCommandNotFoundOfParent(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "subcommand", args: []string{"remote", "nope"}, want: `root handler: "nope" in "app remote"`},
		{name: "help of a subcommand", args: []string{"remote", "help", "nope"}, want: `root handler: "nope" in "app remote"`},
		{name: "nearest handler", args: []string{"db", "migrate", "nope"}, want: `db handler: "nope" in "app db migrate"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			handler := func(owner string) CommandNotFoundFunc {
				return func(_ context.Context, cmd *Command, name string) {
					got = fmt.Sprintf("%s handler: %q in %q", owner, name, cmd.FullName())
				}
			}
			cmd := &Command{
				CommandNotFound: handler("root"),
				Commands: []*Command{
					{Name: "remote", Commands: []*Command{{Name: "add"}}},
					{
						Name:            "db",
						CommandNotFound: handler("db"),
						Commands:        []*Command{{Name: "migrate", Commands: []*Command{{Name: "up"}}}},
					},
				},
			}
			assert.Empty(t, mustRun(t, cmd, tt.args...))
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunDefaultCommand(t *testing.T) {
	tests := []struct {
		name        string
		prefixMatch bool
		args        []string
		want        string
	}{
		{name: "no arguments", want: `app build []`},
		{name: "empty argument", args: []string{""}, want: `app build [""]`},
		{name: "blank argument", args: []string{" ", "x"}, want: `app build [" " "x"]`},
		{name: "arguments", args: []string{"x", "y"}, want: `app build ["x" "y"]`},
		{name: "own name", args: []string{"build", "x", "y"}, want: `app build ["x" "y"]`},
		{name: "own alias", args: []string{"b"}, want: `app build []`},
		{name: "name of its subcommand", args: []string{"image"}, want: `app build image []`},
		{name: "alias of its subcommand", args: []string{"i", "x"}, want: `app build image ["x"]`},
		{name: "name of another command", args: []string{"test"}, want: `app test []`},
		{name: "part of a name", args: []string{"tes"}, want: `app build ["tes"]`},

		// Arguments after "--" are not flags.
		{name: "flags after a double dash", args: []string{"--", "--force", "--all"}, want: `app build ["--force" "--all"]`},
		{name: "double dash after an argument", args: []string{"x", "--", "--force"}, want: `app build ["x" "--force"]`},
		{name: "own name after a double dash", args: []string{"--", "build", "x"}, want: `app build ["x"]`},
		{
			name:        "part of a name after a double dash with prefix matching",
			prefixMatch: true,
			args:        []string{"--", "bu", "x"},
			want:        `app build ["x"]`,
		},
		{
			name:        "flags after a double dash with prefix matching",
			prefixMatch: true,
			args:        []string{"--", "--force", "--all"},
			want:        `app build ["--force" "--all"]`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, mustRun(t, &Command{
				DefaultCommand:      "build",
				PrefixMatchCommands: tt.prefixMatch,
				Action:              printArgs,
				Commands: []*Command{
					{
						Name:     "build",
						Aliases:  []string{"b"},
						Flags:    []Flag{&BoolFlag{Name: "force"}},
						Action:   printArgs,
						Commands: []*Command{{Name: "image", Aliases: []string{"i"}, Action: printArgs}},
					},
					{Name: "test", Action: printArgs},
				},
			}, tt.args...))
		})
	}
}

// https://github.com/urfave/cli/issues/2249
func TestRunDefaultCommandFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "long flag", args: []string{"--out", "a", "x"}, want: `out=a tag= args=["x"]`},
		{name: "short flag", args: []string{"-o", "a"}, want: `out=a tag= args=[]`},
		{name: "after a flag of the root command", args: []string{"--tag=b", "--out=a"}, want: `out=a tag=b args=[]`},
		{name: "after a short flag of the root command", args: []string{"-t", "b", "-o", "a"}, want: `out=a tag=b args=[]`},
		{name: "after the name", args: []string{"-t", "b", "build", "-o", "a"}, want: `out=a tag=b args=[]`},
	}

	for _, shortOptions := range []bool{false, true} {
		for _, tt := range tests {
			t.Run(fmt.Sprintf("short option handling %t/%s", shortOptions, tt.name), func(t *testing.T) {
				assert.Equal(t, tt.want, mustRun(t, &Command{
					DefaultCommand:         "build",
					UseShortOptionHandling: shortOptions,
					Flags:                  []Flag{&StringFlag{Name: "tag", Aliases: []string{"t"}}},
					Commands: []*Command{{
						Name:  "build",
						Flags: []Flag{&StringFlag{Name: "out", Aliases: []string{"o"}, Required: true}},
						Action: func(_ context.Context, cmd *Command) error {
							_, err := fmt.Fprintf(cmd.Writer, "out=%s tag=%s args=%q",
								cmd.String("out"), cmd.String("tag"), cmd.Args().Slice())
							return err
						},
					}},
				}, tt.args...))
			})
		}
	}
}

func TestRunDefaultCommandThatDoesNotExist(t *testing.T) {
	cmd := &Command{DefaultCommand: "unknown", Action: printArgs}
	assert.Equal(t, `app []`, mustRun(t, cmd))
	assert.Equal(t, `app ["x"]`, mustRun(t, cmd, "x"))
}

func TestRunPrefixMatch(t *testing.T) {
	command := func(name string, aliases ...string) *Command {
		return &Command{Name: name, Aliases: aliases, Flags: []Flag{&BoolFlag{Name: "force"}}, Action: printArgs}
	}
	hidden := func(name string) *Command {
		return &Command{Name: name, Hidden: true, Action: printArgs}
	}
	describeAndDelete := func(more ...*Command) []*Command {
		return append([]*Command{command("describe"), command("delete", "rm")}, more...)
	}
	const ambiguous = `Command "de" is ambiguous: it matches describe, delete`

	tests := []struct {
		name    string
		cmd     *Command
		args    string
		want    string
		wantErr string
	}{
		{
			name: "prefix of a name",
			cmd:  &Command{Commands: []*Command{command("status"), command("start")}},
			args: "star x", want: `app start ["x"]`,
		},
		{
			name: "prefix of an alias",
			cmd:  &Command{Commands: []*Command{command("deploy", "release")}},
			args: "rel x", want: `app deploy ["x"]`,
		},
		{
			name: "prefix of several names of one command",
			cmd:  &Command{Commands: []*Command{command("delete", "destroy"), command("start")}},
			args: "de --force x", want: `app delete ["x"]`,
		},

		// An exact name or alias always wins.
		{
			name: "exact name",
			cmd:  &Command{Commands: []*Command{command("describe"), command("de")}},
			args: "de x", want: `app de ["x"]`,
		},
		{
			name: "exact alias",
			cmd:  &Command{Commands: []*Command{command("delete"), command("describe", "de")}},
			args: "de x", want: `app describe ["x"]`,
		},
		{
			name: "exact name of a hidden command",
			cmd:  &Command{Commands: []*Command{command("delete"), hidden("de")}},
			args: "de x", want: `app de ["x"]`,
		},

		// A similar name is no prefix.
		{
			name: "typo",
			cmd:  &Command{Commands: describeAndDelete()},
			args: "dlete x", wantErr: "No help topic for 'dlete'",
		},
		{
			name: "same first letters",
			cmd:  &Command{Commands: describeAndDelete()},
			args: "deploy x", wantErr: "No help topic for 'deploy'",
		},
		{
			name: "longer than an alias",
			cmd:  &Command{Commands: describeAndDelete()},
			args: "rmdir x", wantErr: "No help topic for 'rmdir'",
		},
		{
			name: "typo with a default command",
			cmd:  &Command{DefaultCommand: "run", Commands: describeAndDelete(command("run"))},
			args: "delte x", want: `app run ["delte" "x"]`,
		},
		{
			name: "typo with Suggest",
			cmd:  &Command{Suggest: true, Commands: describeAndDelete()},
			args: "delte", wantErr: `No help topic for 'delte'. Did you mean "delete"?`,
		},
		{
			name: "empty argument",
			cmd:  &Command{Action: printArgs, Commands: []*Command{command("delete")}},
			args: "", want: `app [""]`,
		},

		// A prefix of several commands is an error, even if the root action or
		// the default command could take the argument.
		{
			name: "ambiguous",
			cmd:  &Command{Commands: describeAndDelete()},
			args: "de", wantErr: ambiguous,
		},
		{
			name: "ambiguous name and alias",
			cmd:  &Command{Commands: []*Command{command("remote"), command("delete", "remove")}},
			args: "rem", wantErr: `Command "rem" is ambiguous: it matches remote, remove`,
		},
		{
			name: "ambiguous in a subcommand",
			cmd:  &Command{Commands: []*Command{{Name: "sub", PrefixMatchCommands: true, Commands: describeAndDelete()}}},
			args: "sub de x", wantErr: ambiguous,
		},
		{
			name: "ambiguous before a flag",
			cmd:  &Command{Commands: describeAndDelete()},
			args: "de --force x", wantErr: ambiguous,
		},
		{
			name: "ambiguous before the help flag",
			cmd:  &Command{Commands: describeAndDelete()},
			args: "de --help", wantErr: ambiguous,
		},
		{
			name: "ambiguous after a double dash",
			cmd:  &Command{Commands: describeAndDelete()},
			args: "-- de x", wantErr: ambiguous,
		},
		{
			name: "ambiguous with Suggest",
			cmd:  &Command{Suggest: true, Commands: describeAndDelete()},
			args: "de", wantErr: ambiguous,
		},
		{
			name: "ambiguous with a root action",
			cmd:  &Command{Action: printArgs, Commands: describeAndDelete()},
			args: "de x", wantErr: ambiguous,
		},
		{
			name: "ambiguous with a default command",
			cmd:  &Command{DefaultCommand: "run", Commands: describeAndDelete(command("run"))},
			args: "de x", wantErr: ambiguous,
		},
		{
			name: "ambiguous with a default command, before a flag",
			cmd:  &Command{DefaultCommand: "run", Commands: describeAndDelete(command("run"))},
			args: "de --force x", wantErr: ambiguous,
		},
		{
			name: "ambiguous with a default command, after a double dash",
			cmd:  &Command{DefaultCommand: "run", Commands: describeAndDelete(command("run"))},
			args: "-- de x", wantErr: ambiguous,
		},

		// Hidden commands count only if no visible command matches.
		{
			name: "visible and hidden command",
			cmd:  &Command{Commands: []*Command{command("delete"), hidden("debug")}},
			args: "de x", want: `app delete ["x"]`,
		},
		{
			name: "one hidden command",
			cmd:  &Command{Commands: []*Command{command("delete"), hidden("debug")}},
			args: "deb x", want: `app debug ["x"]`,
		},
		{
			name: "several hidden commands",
			cmd:  &Command{Commands: []*Command{command("start"), hidden("debug"), hidden("debug-dump")}},
			args: "deb x", wantErr: `Command "deb" is ambiguous`,
		},

		// The built-in help command counts like the others.
		{
			name: "built-in help",
			cmd:  &Command{Commands: []*Command{command("hello")}},
			args: "he", wantErr: `Command "he" is ambiguous: it matches hello, help`,
		},
		{
			name: "no built-in help",
			cmd:  &Command{HideHelpCommand: true, Commands: []*Command{command("hello")}},
			args: "he x", want: `app hello ["x"]`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			codes := captureExit(t)
			tt.cmd.PrefixMatchCommands = true

			out, err := run(t, tt.cmd, strings.Split(tt.args, " ")...)
			assert.Equal(t, tt.want, out)
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
				assert.Equal(t, []int{3}, *codes)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// CommandNotFound can't report the matching commands, and the flags are not the
// problem, so only ExitErrHandler gets the error.
func TestRunPrefixMatchAmbiguousHandlers(t *testing.T) {
	var handled error
	_, err := run(t, &Command{
		PrefixMatchCommands: true,
		Commands:            []*Command{{Name: "describe"}, {Name: "delete"}},
		CommandNotFound:     func(context.Context, *Command, string) { t.Error("CommandNotFound was called") },
		OnUsageError: func(_ context.Context, _ *Command, err error, _ bool) error {
			t.Error("OnUsageError was called")
			return err
		},
		ExitErrHandler: func(_ context.Context, _ *Command, err error) { handled = err },
	}, "de", "--force")

	require.EqualError(t, err, `Command "de" is ambiguous: it matches describe, delete`)
	assert.Equal(t, err, handled)
}

func TestRunPrefixMatchParsesFlagsOfSubcommand(t *testing.T) {
	for _, name := range []string{"deploy", "depl", "rele"} {
		t.Run(name, func(t *testing.T) {
			var region, zone string
			cmd := &Command{
				PrefixMatchCommands: true,
				Flags:               []Flag{&StringFlag{Name: "region"}},
				Commands: []*Command{{
					Name:    "deploy",
					Aliases: []string{"release"},
					Flags: []Flag{
						&StringFlag{Name: "region", Destination: &region},
						&StringFlag{Name: "zone", Destination: &zone},
					},
					Action: noop,
				}},
			}
			mustRun(t, cmd, "--region", "root", name, "--region", "child", "--zone", "west")

			assert.Equal(t, "root", cmd.String("region"))
			assert.Equal(t, "child", region)
			assert.Equal(t, "west", zone)
		})
	}
}

func TestRunSuggestCommandFunc(t *testing.T) {
	tests := []struct {
		name       string
		arg        string
		suggestion string
		wantRoot   string // the --region that the root command gets
		wantSub    string // the --region that the subcommand gets
	}{
		{name: "prefix", arg: "depl", suggestion: "deploy", wantSub: "west"},
		{name: "not a prefix", arg: "dploy", suggestion: "deploy", wantRoot: "west"},
		{name: "no suggestion", arg: "depl", wantRoot: "west"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var asked []string
			deploy := &Command{
				Name:   "deploy",
				Flags:  []Flag{&StringFlag{Name: "region"}},
				Action: noop,
			}
			cmd := &Command{
				PrefixMatchCommands: true,
				SuggestCommandFunc: func(_ []*Command, name string) string {
					asked = append(asked, name)
					return tt.suggestion
				},
				Flags:    []Flag{&StringFlag{Name: "region"}},
				Commands: []*Command{deploy},
				Action:   noop,
			}
			mustRun(t, cmd, tt.arg, "--region", "west")

			assert.Equal(t, []string{tt.arg}, asked)
			assert.Equal(t, tt.wantRoot, cmd.String("region"))
			assert.Equal(t, tt.wantSub, deploy.String("region"))
		})
	}
}

// A custom matcher decides alone, also for an ambiguous prefix.
func TestRunSuggestCommandFuncIsSuggestCommand(t *testing.T) {
	for _, arg := range []string{"dlete", "de"} {
		t.Run(arg, func(t *testing.T) {
			assert.Equal(t, "app delete []", mustRun(t, &Command{
				PrefixMatchCommands: true,
				SuggestCommandFunc:  SuggestCommand,
				Commands:            []*Command{{Name: "describe"}, {Name: "delete", Action: printArgs}},
			}, arg))
		})
	}
}

func TestRunSuggestCommandFuncAfterTerminator(t *testing.T) {
	for _, defaultCommand := range []string{"", "build"} {
		var asked []string
		out := mustRun(t, &Command{
			DefaultCommand: defaultCommand,
			SuggestCommandFunc: func(_ []*Command, name string) string {
				asked = append(asked, name)
				return "deploy"
			},
			Commands: []*Command{
				{Name: "build", Action: printArgs},
				{Name: "deploy", Action: printArgs},
			},
		}, "--", "depl", "x")

		assert.Equal(t, []string{"depl"}, asked)
		assert.Equal(t, `app deploy ["x"]`, out)
	}
}

func TestRunSuggestCommandFuncSkipped(t *testing.T) {
	for _, args := range [][]string{
		{"--help", "depl", "x"},
		{"--version", "depl", "x"},
		{"--help", "--", "depl"},
		{"--version", "--", "depl"},
		{"--", "depl", completionFlag},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var asked []string
			mustRun(t, &Command{
				DefaultCommand:        "deploy",
				EnableShellCompletion: true,
				Version:               "1.0",
				PrefixMatchCommands:   true,
				SuggestCommandFunc: func(_ []*Command, name string) string {
					asked = append(asked, name)
					return name
				},
				Commands: []*Command{{Name: "deploy"}},
			}, args...)
			assert.Empty(t, asked)
		})
	}

	t.Run("double dash", func(t *testing.T) {
		out := mustRun(t, &Command{
			DefaultCommand: "build",
			SuggestCommandFunc: func(_ []*Command, name string) string {
				if name == "--" {
					return "test"
				}
				return name
			},
			Commands: []*Command{
				{Name: "build", Action: printArgs},
				{Name: "test", Action: printArgs},
			},
		}, "--", "--", "x")
		assert.Equal(t, `app build ["--" "x"]`, out)
	})
}

func TestRunReadArgsFromStdin(t *testing.T) {
	tests := []struct {
		name  string
		input string
		args  []string
		want  []string
	}{
		{name: "empty", want: []string{}},
		{name: "whitespace", input: " \t\r\n\u2003", want: []string{}},
		{name: "argument", input: "a", want: []string{"a"}},
		{name: "trailing newline", input: "a\n", want: []string{"a"}},
		{name: "trailing whitespace", input: "a \t\r\n\u2003", want: []string{"a"}},
		{name: "lines", input: "a\n\nb\n", want: []string{"a", "b"}},
		{name: "non-UTF-8 filename", input: "caf\xe9.txt\n", want: []string{"caf\xe9.txt"}},
		{name: "quoted non-UTF-8 filename", input: "\"caf\xe9 notes.txt\"", want: []string{"caf\xe9 notes.txt"}},
		{name: "incomplete rune at EOF", input: "a\xe2\x82", want: []string{"a\xe2\x82"}},
		{name: "valid Unicode", input: "café-\uFFFD.txt", want: []string{"café-\uFFFD.txt"}},
		{name: "after the command line", input: "a", args: []string{"", "b"}, want: []string{"", "b", "a"}},
		{name: "quotes", input: `"a b" c`, want: []string{"a b", "c"}},
		{name: "quoted newline", input: "\"a\n  b\"", want: []string{"a\n  b"}},
		{name: "quoted whitespace", input: `" "`, want: []string{" "}},
		{name: "empty quotes before another argument", input: `"" a`, want: []string{"", "a"}},
		{name: "empty quotes at EOF", input: `a ""`, want: []string{"a", ""}},
		{name: "quoted part", input: `a/"b c" d`, want: []string{"a/b c", "d"}},
		{name: "adjacent quotes", input: `"a ""b"`, want: []string{"a b"}},
		{name: "unclosed quote", input: `"a b`, want: []string{"a b"}},
		{name: "unclosed quote before whitespace", input: "\"\n\t", want: []string{}},
		{name: "double dash", input: "a --\nb\n", want: []string{"a"}},
		{name: "double dash at the end", input: "a --", want: []string{"a"}},
		{name: "double dash after quotes", input: "\"a b\" --\nc\n", want: []string{"a b"}},
		// A quoted "--" is an argument, which ends the flags but not the input.
		{name: "quoted double dash", input: `"--" a`, want: []string{"a"}},
		{name: "quoted double dash at the end", input: `"--"`, args: []string{"--"}, want: []string{"--"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			mustRun(t, &Command{
				ReadArgsFromStdin: true,
				Reader:            strings.NewReader(tt.input),
				Action: func(_ context.Context, cmd *Command) error {
					got = cmd.Args().Slice()
					return nil
				},
			}, tt.args...)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunReadArgsFromStdinWithoutProgramName(t *testing.T) {
	cmd := &Command{
		ReadArgsFromStdin: true,
		Reader:            strings.NewReader("--dry-run report.csv"),
		Flags:             []Flag{&BoolFlag{Name: "dry-run"}},
		Action:            noop,
	}
	require.NoError(t, cmd.Run(t.Context(), nil))
	assert.True(t, cmd.Bool("dry-run"))
	assert.Equal(t, []string{"report.csv"}, cmd.Args().Slice())
}

func TestRunReadArgsFromStdinKeepsArguments(t *testing.T) {
	args := append(make([]string, 0, 4), "app", "a")
	var out bytes.Buffer
	require.NoError(t, (&Command{
		ReadArgsFromStdin: true,
		Reader:            strings.NewReader("b c"),
		Writer:            &out,
		Action:            printArgs,
	}).Run(t.Context(), args))
	assert.Equal(t, `app ["a" "b" "c"]`, out.String())
	assert.Equal(t, []string{"app", "a", "", ""}, args[:4])
}

func TestRunReadArgsFromStdinPreservesInputAfterTerminator(t *testing.T) {
	tests := []struct {
		name    string
		sep     string
		payload string
	}{
		{"LF", "\n", "short"},
		{"large payload", "\n", strings.Repeat("x", 8192)},
		{"CRLF", "\r\n", "payload"},
		{"CRLF before blank line", "\r\n", "\npayload"},
		{"bare CR", "\r", "payload"},
		{"bare CR at EOF", "\r", ""},
		{"space", " ", " payload"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mustRun(t, &Command{
				ReadArgsFromStdin: true,
				Reader:            strings.NewReader("input.txt --" + tt.sep + tt.payload),
				Action: func(_ context.Context, cmd *Command) error {
					assert.Equal(t, []string{"input.txt"}, cmd.Args().Slice())
					_, err := io.Copy(cmd.Writer, cmd.Reader)
					return err
				},
			})
			require.Equal(t, len(tt.payload), len(got))
			assert.Equal(t, tt.payload, got)
		})
	}
}

func TestRunReadArgsFromStdinSplitCRLF(t *testing.T) {
	got := mustRun(t, &Command{
		ReadArgsFromStdin: true,
		Reader:            io.MultiReader(strings.NewReader("input.txt --\r"), strings.NewReader("\npayload")),
		Action: func(_ context.Context, cmd *Command) error {
			_, err := io.Copy(cmd.Writer, cmd.Reader)
			return err
		},
	})
	assert.Equal(t, "payload", got)
}

func TestRunReadFlagsFromStdin(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "one argument", input: "--int=100", want: `100 0 []`},
		{name: "two lines", input: "\n--int\n\n\t100", want: `100 0 []`},
		{
			name:  "several flags",
			input: "--int\n100\n--float   100.1\n\n--strings a\n--strings\n\"b\n  c\nd\"\n",
			want:  `100 100.1 ["a" "b\n  c\nd"]`,
		},
		{name: "quoted value", input: `--strings="a b" --strings=c`, want: `0 0 ["a b" "c"]`},
		{name: "non-UTF-8 flag value", input: "--strings=\"caf\xe9 notes.txt\"", want: `0 0 ["caf\xe9 notes.txt"]`},
		{name: "empty quoted value before a flag", input: `--strings "" --int=100`, want: `100 0 [""]`},
		{name: "double dash", input: "--int 100 --\n--float 100.1 --strings a", want: `100 0 []`},
		{name: "unclosed quote", input: "--strings\n\"\na\n", want: `0 0 ["a"]`},
	}

	newCmd := func(input string) *Command {
		return &Command{
			ReadArgsFromStdin: true,
			Reader:            strings.NewReader(input),
			Flags: []Flag{
				&IntFlag{Name: "int"},
				&FloatFlag{Name: "float"},
				&StringSliceFlag{Name: "strings", Config: StringConfig{TrimSpace: true}},
			},
			Action: func(_ context.Context, cmd *Command) error {
				_, err := fmt.Fprintf(cmd.Writer, "%d %v %q",
					cmd.Int("int"), cmd.Float("float"), cmd.StringSlice("strings"))
				return err
			},
		}
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, mustRun(t, newCmd(tt.input)))
		})
	}

	t.Run("flag without a value", func(t *testing.T) {
		_, err := run(t, newCmd("--int\n\"\n"))
		assert.EqualError(t, err, "flag needs an argument: --int")
	})
}

func TestRunReadArgsFromStdinError(t *testing.T) {
	errRead := errors.New("read failed")
	for _, input := range []string{"", "a", "a\n", "a\xe2\x82"} {
		t.Run(strconv.Quote(input), func(t *testing.T) {
			out, err := run(t, &Command{
				ReadArgsFromStdin: true,
				Reader:            io.MultiReader(strings.NewReader(input), iotest.ErrReader(errRead)),
				Action:            printArgs,
			})
			assert.Equal(t, errRead, err)
			assert.Empty(t, out)
		})
	}
}

func BenchmarkReadArgsFromStdin(b *testing.B) {
	for _, size := range []int{32, 256, 4096} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			value := strings.Repeat("x", size)
			input := `--query "` + value + `" file.txt` + "\n"
			var reader strings.Reader
			cmd := &Command{Reader: &reader}
			b.ReportAllocs()
			b.SetBytes(int64(len(input)))
			for b.Loop() {
				reader.Reset(input)
				args, err := cmd.parseArgsFromStdin()
				if err != nil || len(args) != 3 || args[1] != value {
					b.Fatalf("unexpected arguments %q, error %v", args, err)
				}
			}
		})
	}
}

func TestRunDeprecated(t *testing.T) {
	const (
		oldCommand = "Command \"old\" is deprecated, use new\n"
		oldFlag    = "Flag --old-flag has been deprecated, use --new-flag\n"
	)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "nothing deprecated", args: []string{"--new-flag=a", "new"}},
		{name: "command", args: []string{"old"}, want: oldCommand},
		{name: "parent command", args: []string{"old", "sub"}, want: oldCommand},
		{name: "help of the command", args: []string{"old", "--help"}},
		{name: "flag", args: []string{"--old-flag=a"}, want: oldFlag},
		{name: "alias of the flag", args: []string{"-o", "a"}, want: oldFlag},
		{name: "short flag", args: []string{"-x", "a"}, want: "Flag -x has been deprecated, it does nothing\n"},
		{name: "inverse flag", args: []string{"--no-color"}, want: "Flag --color has been deprecated, it is always on\n"},
		{name: "persistent flag on a subcommand", args: []string{"new", "--old-flag=a"}, want: oldFlag},
		{name: "persistent flag on both commands", args: []string{"--old-flag=a", "new", "--old-flag=b"}, want: oldFlag},
		{name: "command and flag", args: []string{"old", "--old-flag=a"}, want: oldCommand + oldFlag},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var errOut bytes.Buffer
			mustRun(t, &Command{
				ErrWriter: &errOut,
				Flags: []Flag{
					&StringFlag{Name: "old-flag", Aliases: []string{"o"}, Deprecated: "use --new-flag"},
					&StringFlag{Name: "new-flag"},
					&StringFlag{Name: "x", Deprecated: "it does nothing"},
					&BoolWithInverseFlag{Name: "color", Deprecated: "it is always on"},
				},
				Action: noop,
				Commands: []*Command{
					{Name: "old", Deprecated: "use new", Action: noop, Commands: []*Command{{Name: "sub", Action: noop}}},
					{Name: "new", Action: noop},
				},
			}, tt.args...)
			assert.Equal(t, tt.want, errOut.String())
		})
	}
}

func TestRunDeprecatedStillWorks(t *testing.T) {
	t.Setenv("APP_OLD_FLAG", "a")

	var errOut bytes.Buffer
	var got string
	mustRun(t, &Command{
		ErrWriter: &errOut,
		Commands: []*Command{{
			Name:       "old",
			Deprecated: "use new",
			Flags: []Flag{&StringFlag{
				Name:       "old-flag",
				Sources:    EnvVars("APP_OLD_FLAG"),
				Deprecated: "use --new-flag",
			}},
			Action: func(_ context.Context, cmd *Command) error {
				got = cmd.String("old-flag")
				return nil
			},
		}},
	}, "old")

	assert.Equal(t, "a", got)
	assert.Equal(t, "Command \"old\" is deprecated, use new\n"+
		"Flag --old-flag has been deprecated, use --new-flag\n", errOut.String())
}

func TestRunDeprecatedFlagWithoutNames(t *testing.T) {
	t.Setenv("APP_NAMELESS", "a")

	var errOut bytes.Buffer
	mustRun(t, &Command{
		ErrWriter: &errOut,
		Flags:     []Flag{&namelessFlag{StringFlag{Sources: EnvVars("APP_NAMELESS"), Deprecated: "use --new-flag"}}},
		Action:    noop,
	})
	assert.Contains(t, errOut.String(), "has been deprecated, use --new-flag\n")
}

func TestRunAgain(t *testing.T) {
	cmd := &Command{
		Flags: []Flag{
			&StringFlag{Name: "name", OnlyOnce: true},
			&BoolWithInverseFlag{Name: "env"},
			&BoolFlag{Name: "verbose", Aliases: []string{"v"}},
		},
		Action: func(_ context.Context, cmd *Command) error {
			_, err := fmt.Fprintf(cmd.Writer, "name=%s env=%t verbose=%d args=%q",
				cmd.String("name"), cmd.Bool("env"), cmd.Count("verbose"), cmd.Args().Slice())
			return err
		},
	}

	assert.Equal(t, `name=a env=true verbose=2 args=["x"]`, mustRun(t, cmd, "--name", "a", "--env", "-v", "-v", "x"))
	assert.Equal(t, `name=b env=false verbose=1 args=["y"]`, mustRun(t, cmd, "--name", "b", "--no-env", "-v", "y"))
}

func TestRunAgainRequiredFlag(t *testing.T) {
	cmd := &Command{
		Flags:  []Flag{&StringFlag{Name: "name", Required: true, Sources: EnvVars("APP_NAME")}},
		Action: noop,
	}

	mustRun(t, cmd, "--name", "a")
	assert.True(t, cmd.IsSet("name"))

	_, err := run(t, cmd)
	assert.EqualError(t, err, `Required flag "name" not set`)
	assert.False(t, cmd.IsSet("name"))

	t.Setenv("APP_NAME", "from-env")
	mustRun(t, cmd)
	assert.Equal(t, "from-env", cmd.String("name"))
}

// An action can run its own command, or an ancestor of it, with the context it
// was given. The parent chain must not become a loop then.
func TestRunFromAction(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "root from a subcommand", args: []string{"all"}, want: `app all []|app build ["x"]|`},
		{name: "root from its own action", want: `app []|app build ["x"]|`},
		{name: "subcommand from its own action", args: []string{"build", "--again"}, want: `app build []|app build ["x"]|`},
		{name: "command from outside the tree", args: []string{"plugin"}, want: `app plugin []|app plugin other ["x"]|`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got strings.Builder
			record := func(cmd *Command) { fmt.Fprintf(&got, "%s %q|", cmd.FullName(), cmd.Args().Slice()) }

			other := &Command{
				Name:   "other",
				Action: func(_ context.Context, cmd *Command) error { record(cmd); return nil },
			}
			cmd := &Command{
				Commands: []*Command{
					{
						Name:  "build",
						Flags: []Flag{&BoolFlag{Name: "again"}},
						Action: func(ctx context.Context, cmd *Command) error {
							record(cmd)
							if cmd.Bool("again") {
								return cmd.Run(ctx, []string{"build", "x"})
							}
							return nil
						},
					},
					{
						Name: "all",
						Action: func(ctx context.Context, cmd *Command) error {
							record(cmd)
							return cmd.Root().Run(ctx, []string{"app", "build", "x"})
						},
					},
					{
						Name: "plugin",
						Action: func(ctx context.Context, cmd *Command) error {
							record(cmd)
							return other.Run(ctx, []string{"other", "x"})
						},
					},
				},
				Action: func(ctx context.Context, cmd *Command) error {
					record(cmd)
					return cmd.Run(ctx, []string{"app", "build", "x"})
				},
			}

			done := make(chan error, 1)
			go func() {
				_, err := run(t, cmd, tt.args...)
				done <- err
			}()
			select {
			case err := <-done:
				require.NoError(t, err)
				assert.Equal(t, tt.want, got.String())
			case <-time.After(5 * time.Second):
				t.Fatal("Run did not return")
			}
		})
	}
}

// A command that an action ran is a root command again in a run of its own.
func TestRunAfterRunFromAction(t *testing.T) {
	inner := &Command{Name: "inner", Action: printArgs, Commands: []*Command{{Name: "sub", Action: printArgs}}}
	assert.Equal(t, "", mustRun(t, &Command{Action: func(ctx context.Context, _ *Command) error {
		inner.Writer = io.Discard
		return inner.Run(ctx, []string{"inner"})
	}}))
	assert.Equal(t, "app inner", inner.FullName())

	assert.Equal(t, "inner []", mustRun(t, inner))
	assert.Equal(t, "inner sub []", mustRun(t, inner, "sub"))

	// The parent that lists a command stays.
	assert.Equal(t, "inner sub []", mustRun(t, inner.Command("sub")))
}

func TestRunWithoutProgramName(t *testing.T) {
	for _, name := range []string{"", "app"} {
		for _, completion := range []bool{false, true} {
			t.Run(fmt.Sprintf("name %q, shell completion %t", name, completion), func(t *testing.T) {
				var out bytes.Buffer
				cmd := &Command{
					Name:                  name,
					EnableShellCompletion: completion,
					Writer:                &out,
					Action:                printArgs,
				}
				require.NoError(t, cmd.Run(t.Context(), []string{}))
				assert.Equal(t, name+" []", out.String())
			})
		}
	}
}

// Separate commands share no state, which the race detector checks here.
func TestRunConcurrently(t *testing.T) {
	var wg sync.WaitGroup
	errs := make([]error, 10)
	for i := range errs {
		wg.Go(func() {
			errs[i] = (&Command{Action: noop}).Run(t.Context(), nil)
		})
	}
	wg.Wait()
	assert.Equal(t, make([]error, 10), errs)
}
