package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wantTwo is a rule about a whole list.
func wantTwo(list []string) error {
	if len(list) != 2 {
		return fmt.Errorf("want 2 values, got %q", list)
	}
	return nil
}

func TestMultiValueFlagValidation(t *testing.T) {
	needAB := func(m map[string]string) error {
		if m["a"] == "" || m["b"] == "" {
			return fmt.Errorf("need keys a and b, got %v", m)
		}
		return nil
	}

	for _, tt := range []struct {
		name    string
		isMap   bool
		local   bool
		env     string
		args    []string
		want    any
		wantErr string
	}{
		{name: "one argument", args: []string{"-l", "a,b"}, want: []string{"a", "b"}},
		{name: "two arguments", args: []string{"-l", "a", "-l", "b"}, want: []string{"a", "b"}},
		{name: "too few values", args: []string{"-l", "a"}, wantErr: `invalid value "a" for flag -l: want 2 values, got ["a"]`},
		{name: "too many values, last name", args: []string{"-l", "a", "--list", "b,c"}, wantErr: `invalid value ["a" "b,c"] for flag -list: want 2 values, got ["a" "b" "c"]`},
		{name: "map", isMap: true, args: []string{"-l", "a=1", "-l", "b=2"}, want: map[string]string{"a": "1", "b": "2"}},
		{name: "map without a key", isMap: true, args: []string{"-l", "a=1"}, wantErr: `invalid value "a=1" for flag -l: need keys a and b, got map[a:1]`},
		{name: "before and after a subcommand", args: []string{"-l", "a", "sub", "-l", "b"}, want: []string{"a", "b"}},
		{name: "map before and after a subcommand", isMap: true, args: []string{"-l", "a=1", "sub", "-l", "b=2"}, want: map[string]string{"a": "1", "b": "2"}},
		{name: "too many values in a subcommand", args: []string{"-l", "a", "sub", "-l", "b,c"}, wantErr: `invalid value ["a" "b,c"] for flag -l: want 2 values, got ["a" "b" "c"]`},
		{name: "before a subcommand", args: []string{"-l", "a", "sub"}, wantErr: `invalid value "a" for flag -l: want 2 values, got ["a"]`},
		{name: "local flag before a subcommand", local: true, args: []string{"-l", "a", "sub"}, wantErr: `invalid value "a" for flag -l: want 2 values, got ["a"]`},
		{name: "after a subcommand", args: []string{"sub", "-l", "a", "-l", "b"}, want: []string{"a", "b"}},
		{name: "source", env: "a,b", want: []string{"a", "b"}},
		{name: "source with too few values", env: "a", wantErr: `could not parse "a" as []string value from environment variable "APP_LIST" for flag list: want 2 values, got ["a"]`},
		{name: "source replaced", env: "x", args: []string{"-l", "a", "sub", "-l", "b"}, want: []string{"a", "b"}},
		{name: "source replaced in a subcommand", env: "x,y", args: []string{"sub", "-l", "a", "-l", "b"}, want: []string{"a", "b"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.env != "" {
				t.Setenv("APP_LIST", tt.env)
			}
			var got any
			action := func(_ context.Context, cmd *Command) error {
				got = cmd.Value("list")
				return nil
			}
			var fl Flag = &StringSliceFlag{Name: "list", Aliases: []string{"l"}, Local: tt.local, Sources: EnvVars("APP_LIST"), Validator: wantTwo}
			if tt.isMap {
				fl = &StringMapFlag{Name: "list", Aliases: []string{"l"}, Validator: needAB}
			}
			cmd := &Command{Flags: []Flag{fl}, Action: action, Commands: []*Command{{Name: "sub", Action: action}}}

			_, err := run(t, cmd, tt.args...)
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMultiValueFlagValidatorRunsOnce(t *testing.T) {
	var calls [][]string
	inner := &Command{Name: "inner", Action: noop}
	cmd := &Command{
		Flags: []Flag{&StringSliceFlag{Name: "l", Validator: func(list []string) error {
			calls = append(calls, list)
			return nil
		}}},
		Commands: []*Command{{Name: "sub", Action: func(ctx context.Context, _ *Command) error {
			return inner.Run(ctx, []string{"inner"})
		}}},
	}
	mustRun(t, cmd, "-l", "a", "-l", "b", "sub", "-l", "c")
	assert.Equal(t, [][]string{{"a", "b", "c"}}, calls)
}

// The command that gave the flag its last value reports the error. The flag has
// lost all of its values by then.
func TestMultiValueFlagValidationUsageError(t *testing.T) {
	invalid := errors.New("invalid")
	for _, tt := range []struct {
		args      []string
		env       string
		wantCmd   string
		want      []string
		wantCount int
	}{
		{args: []string{"-l", "a"}, wantCmd: "app", want: []string{"default"}},
		{args: []string{"-l", "a", "sub"}, wantCmd: "app", want: []string{"default"}},
		{args: []string{"-l", "a", "sub", "-l", "b"}, wantCmd: "sub", want: []string{"default"}},
		{args: []string{"sub", "-l", "a", "-l", "b"}, env: "env", wantCmd: "sub", want: []string{"env"}, wantCount: 1},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			t.Setenv("APP_LIST", tt.env)
			var dest, got []string
			var gotCmd string
			var ranAfter []string
			after := func(_ context.Context, cmd *Command) error {
				ranAfter = append(ranAfter, cmd.Name)
				return nil
			}
			cmd := &Command{
				Name: "app",
				Flags: []Flag{&StringSliceFlag{
					Name: "l", Value: []string{"default"}, Destination: &dest, Sources: EnvVars("APP_LIST"),
					Validator: func(list []string) error {
						if list[0] != "env" {
							return invalid
						}
						return nil
					},
				}},
				OnUsageError: func(_ context.Context, cmd *Command, err error, isSubcommand bool) error {
					gotCmd, got = cmd.Name, cmd.StringSlice("l")
					assert.Equal(t, cmd.Name == "sub", isSubcommand)
					assert.Equal(t, tt.wantCount, cmd.Count("l"))
					assert.Equal(t, tt.wantCount > 0, cmd.IsSet("l"))
					return err
				},
				After:    after,
				Commands: []*Command{{Name: "sub", After: after}},
			}

			_, err := run(t, cmd, tt.args...)
			require.ErrorIs(t, err, invalid)
			assert.Equal(t, tt.wantCmd, gotCmd)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.want, dest)
			// As after any other usage error, only the commands before the
			// innermost one clean up.
			if len(tt.args) == 2 {
				assert.Empty(t, ranAfter)
			} else {
				assert.Equal(t, []string{"app"}, ranAfter)
			}
		})
	}
}

// Whatever ends the run, no callback gets a value that the Validator rejects,
// and Run leaves none behind.
func TestMultiValueFlagValidationBeforeCallbacks(t *testing.T) {
	t.Setenv("APP_NUMBER", "no number")
	for _, tt := range []struct {
		args    []string
		want    int // how many callbacks run
		wantErr string
	}{
		{args: []string{"-l", "a", "--undefined"}, want: 1, wantErr: "flag provided but not defined: -undefined"},
		{args: []string{"-l", "a", "sub", "--undefined"}, want: 2, wantErr: "flag provided but not defined: -undefined"},
		{args: []string{"-l", "a", "source"}, want: 1, wantErr: "could not parse"},
		{args: []string{"source", "-l", "a"}, want: 1, wantErr: "could not parse"},
		{args: []string{"-l", "a", "setup"}, want: 1, wantErr: "StopOnNthArg must be non-negative"},
		{args: []string{"-l", "a", "s"}, want: 2, wantErr: `Command "s" is ambiguous`},
		{args: []string{"-l", "a", "help", "sub"}, want: 2, wantErr: `invalid value "a" for flag -l`},
		{args: []string{"-l", "a", "--help"}},
		{args: []string{"-l", "a", "sub", "--help"}},
		{args: []string{"-l", "a", completionFlag}, want: 2},
		{args: []string{"-l", "a", "sub", completionFlag}, want: 2},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			calls := 0
			check := func(cmd *Command) {
				calls++
				assert.Empty(t, cmd.StringSlice("l"))
				assert.False(t, cmd.IsSet("l"))
			}
			shellComplete := func(_ context.Context, cmd *Command) { check(cmd) }
			cmd := &Command{
				EnableShellCompletion: true,
				PrefixMatchCommands:   true,
				Flags:                 []Flag{&StringSliceFlag{Name: "l", Validator: wantTwo}},
				ShellComplete:         shellComplete,
				Before: func(ctx context.Context, cmd *Command) (context.Context, error) {
					check(cmd)
					return ctx, nil
				},
				After:        func(_ context.Context, cmd *Command) error { check(cmd); return nil },
				OnUsageError: func(_ context.Context, cmd *Command, err error, _ bool) error { check(cmd); return err },
				ExitErrHandler: func(_ context.Context, cmd *Command, err error) {
					if _, ok := err.(ExitCoder); ok {
						check(cmd)
					}
				},
				Commands: []*Command{
					{Name: "sub", ShellComplete: shellComplete},
					{Name: "source", Flags: []Flag{&IntFlag{Name: "number", Sources: EnvVars("APP_NUMBER")}}},
					{Name: "setup", StopOnNthArg: new(-1)},
				},
			}

			_, err := run(t, cmd, tt.args...)
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.wantErr)
			}
			assert.Equal(t, tt.want, calls)
			check(cmd)
		})
	}
}

// editedSliceFlag has its own Set.
type editedSliceFlag struct {
	StringSliceFlag
	edit func(string) (string, error)
}

func (f *editedSliceFlag) Set(name, val string) error {
	val, err := f.edit(val)
	if val == "" || err != nil {
		return err
	}
	return f.StringSliceFlag.Set(name, val)
}

func TestMultiValueFlagValidationOfEmbeddedFlag(t *testing.T) {
	upper := func(s string) (string, error) { return strings.ToUpper(s), nil }
	reject := func(string) (string, error) { return "", errors.New("rejected by Set") }
	drop := func(string) (string, error) { return "", nil }

	for _, tt := range []struct {
		name    string
		flag    func(StringSliceFlag) Flag
		want    []string
		wantErr string
	}{
		{name: "without a Set", flag: func(f StringSliceFlag) Flag { return &struct{ StringSliceFlag }{f} }, want: []string{"a", "b"}},
		{name: "Set edits", flag: func(f StringSliceFlag) Flag { return &editedSliceFlag{f, upper} }, want: []string{"A", "B"}},
		{name: "Set rejects", flag: func(f StringSliceFlag) Flag { return &editedSliceFlag{f, reject} }, wantErr: `invalid value "a" for flag -l: rejected by Set`},
		{name: "Set stores nothing", flag: func(f StringSliceFlag) Flag { return &editedSliceFlag{f, drop} }, want: []string{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fl := tt.flag(StringSliceFlag{Name: "l", Validator: wantTwo})
			_, err := run(t, &Command{Flags: []Flag{fl}, Action: noop}, "-l", "a", "-l", "b")
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, fl.Get())

			// After the run, each Set is validated again.
			if len(tt.want) == 2 {
				assert.ErrorContains(t, fl.Set("l", "c"), "want 2 values")
				assert.Equal(t, tt.want, fl.Get())
			}
		})
	}
}
