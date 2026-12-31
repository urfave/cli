package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoolWithInverseFlag(t *testing.T) {
	tests := []struct {
		name      string
		value     bool
		env       map[string]string
		args      []string
		want      bool
		wantCount int
		wantErr   string
	}{
		{name: "not set"},
		{name: "not set, default true", value: true, want: true},
		{name: "flag", args: []string{"--env"}, want: true, wantCount: 1},
		{name: "inverse", value: true, args: []string{"--no-env"}, wantCount: 1},
		{name: "short alias", args: []string{"-e"}, want: true, wantCount: 1},
		{name: "inverse of a short alias", value: true, args: []string{"--no-e"}, wantCount: 1},
		{name: "long alias", args: []string{"--do-env"}, want: true, wantCount: 1},
		{name: "repeated flag", args: []string{"--env", "-e"}, want: true, wantCount: 2},
		{name: "repeated inverse", value: true, args: []string{"--no-env", "--no-e"}, wantCount: 2},
		{name: "inverse of true", value: true, args: []string{"--no-env=true"}, wantCount: 1},
		{name: "inverse of false", args: []string{"--no-env=false"}, want: true, wantCount: 1},
		{
			name:    "inverse of an empty value",
			args:    []string{"--no-env="},
			wantErr: `invalid value "" for flag -no-env: parse error`,
		},
		{
			name:    "inverse of an invalid value",
			args:    []string{"--no-env=foo"},
			wantErr: `invalid value "foo" for flag -no-env: parse error`,
		},
		{name: "true from env", env: map[string]string{"APP_FLAG": "true"}, want: true, wantCount: 1},
		{name: "false from env", value: true, env: map[string]string{"APP_FLAG": "false"}, wantCount: 1},
		{name: "empty env is false", value: true, env: map[string]string{"APP_FLAG": ""}, wantCount: 1},
		{
			// The variable's name has no meaning: its value is not inverted.
			name: "second env", value: true, env: map[string]string{"NO_APP_FLAG": "false"}, wantCount: 1,
		},
		{name: "argument replaces env", env: map[string]string{"APP_FLAG": "true"}, args: []string{"--no-env"}, wantCount: 1},
		{
			name:    "invalid env",
			env:     map[string]string{"APP_FLAG": "true_env"},
			wantErr: `could not parse "true_env" as bool value from environment variable "APP_FLAG" for flag env: parse error`,
		},
		{
			name:    "invalid second env",
			env:     map[string]string{"NO_APP_FLAG": "false_env"},
			wantErr: `could not parse "false_env" as bool value from environment variable "NO_APP_FLAG" for flag env: parse error`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for key, value := range tt.env {
				t.Setenv(key, value)
			}

			destination, count := !tt.value, 7
			cmd := &Command{Flags: []Flag{&BoolWithInverseFlag{
				Name:        "env",
				Aliases:     []string{"e", "do-env"},
				Value:       tt.value,
				Sources:     EnvVars("APP_FLAG", "NO_APP_FLAG"),
				Destination: &destination,
				Config:      BoolConfig{Count: &count},
			}}}

			_, err := run(t, cmd, tt.args...)
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, cmd.Bool("env"))
			assert.Equal(t, tt.want, destination)
			assert.Equal(t, tt.wantCount > 0, cmd.IsSet("env"))
			assert.Equal(t, tt.wantCount, cmd.Count("env"))
			assert.Equal(t, 7+tt.wantCount, count)
		})
	}
}

func TestBoolWithInverseFlagInversePrefix(t *testing.T) {
	cmd := &Command{Flags: []Flag{&BoolWithInverseFlag{Name: "env", Value: true, InversePrefix: "without-"}}}
	mustRun(t, cmd, "--without-env")
	assert.False(t, cmd.Bool("env"))

	_, err := run(t, cmd, "--no-env")
	assert.EqualError(t, err, "flag provided but not defined: -no-env")
}

func TestBoolWithInverseFlagDefaultInversePrefix(t *testing.T) {
	fl := &BoolWithInverseFlag{Name: "env"}
	assert.Equal(t, []string{"env", "no-env"}, fl.Names())
	assert.Empty(t, fl.InversePrefix)

	swap(t, &DefaultInverseBoolPrefix, "without-")
	assert.Equal(t, []string{"env", "without-env"}, fl.Names())
}

func TestBoolWithInverseFlagBothSet(t *testing.T) {
	tests := []struct {
		name         string
		flag         BoolWithInverseFlag
		arg, inverse string
		wantFlags    string
	}{
		{"name", BoolWithInverseFlag{Name: "env"}, "--env", "--no-env", "`--env` and `--no-env`"},
		{
			"alias",
			BoolWithInverseFlag{Name: "env", Aliases: []string{"do-env"}},
			"--do-env", "--no-do-env", "`--env` and `--no-env`",
		},
		{
			"custom prefix",
			BoolWithInverseFlag{Name: "env", InversePrefix: "without-"},
			"--env", "--without-env", "`--env` and `--without-env`",
		},
		{"single character", BoolWithInverseFlag{Name: "e"}, "-e", "--no-e", "`-e` and `--no-e`"},
		{"single multibyte character", BoolWithInverseFlag{Name: "ü"}, "-ü", "--no-ü", "`-ü` and `--no-ü`"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, args := range [][]string{{tt.arg, tt.inverse}, {tt.inverse, tt.arg}} {
				_, err := run(t, &Command{Flags: []Flag{&tt.flag}}, args...)
				assert.EqualError(t, err, fmt.Sprintf(
					`invalid value "true" for flag -%s: cannot set both flags %s`, strings.TrimLeft(args[1], "-"), tt.wantFlags,
				))
			}
		})
	}
}

func TestBoolWithInverseFlagOnlyOnce(t *testing.T) {
	for _, name := range []string{"env", "no-env", "e", "no-e"} {
		t.Run(name, func(t *testing.T) {
			count := 7
			cmd := &Command{Flags: []Flag{&BoolWithInverseFlag{
				Name: "env", Aliases: []string{"e"}, OnlyOnce: true, Config: BoolConfig{Count: &count},
			}}}

			_, err := run(t, cmd, "--"+name, "--"+name)
			require.EqualError(t, err, fmt.Sprintf(`invalid value "true" for flag -%s: can't duplicate this flag`, name))
			assert.Equal(t, 1, cmd.Count("env"))
			assert.Equal(t, 8, count)
		})
	}
}

// The value from the source and its count are replaced, not added to.
func TestBoolWithInverseFlagReplacesSource(t *testing.T) {
	for _, arg := range []string{"--env=false", "--no-env"} {
		t.Run(arg, func(t *testing.T) {
			count := 7
			var actions []bool
			cmd := &Command{
				Flags: []Flag{&BoolWithInverseFlag{
					Name:     "env",
					Sources:  mapSourceValue("true"),
					OnlyOnce: true,
					Config:   BoolConfig{Count: &count},
					Action: func(_ context.Context, _ *Command, value bool) error {
						actions = append(actions, value)
						return nil
					},
				}},
				Commands: []*Command{{Name: "sub", Action: noop}},
			}

			mustRun(t, cmd, "sub", arg)
			assert.False(t, cmd.Bool("env"))
			assert.Equal(t, 1, cmd.Count("env"))
			assert.Equal(t, 8, count)
			assert.Equal(t, []bool{false}, actions)
		})
	}
}

func TestBoolWithInverseFlagRequired(t *testing.T) {
	for _, arg := range []string{"--env", "--no-env"} {
		mustRun(t, &Command{Flags: []Flag{&BoolWithInverseFlag{Name: "env", Required: true}}}, arg)
	}

	_, err := run(t, &Command{Flags: []Flag{&BoolWithInverseFlag{Name: "env", Required: true}}})
	assert.EqualError(t, err, `Required flag "env" not set`)
}

func TestBoolWithInverseFlagLocal(t *testing.T) {
	newCommand := func(local bool) *Command {
		return &Command{
			Flags:    []Flag{&BoolWithInverseFlag{Name: "env", Value: true, Local: local}},
			Commands: []*Command{{Name: "sub", Action: noop}},
		}
	}

	cmd := newCommand(false)
	mustRun(t, cmd, "sub", "--no-env")
	assert.False(t, cmd.Bool("env"))

	_, err := run(t, newCommand(true), "sub", "--no-env")
	assert.EqualError(t, err, "flag provided but not defined: -no-env")
}

func TestBoolWithInverseFlagAction(t *testing.T) {
	errAction := errors.New("action called")
	for arg, want := range map[string]bool{"--env": true, "--no-env": false} {
		t.Run(arg, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{&BoolWithInverseFlag{
				Name:  "env",
				Value: !want,
				Action: func(_ context.Context, _ *Command, got bool) error {
					assert.Equal(t, want, got)
					return errAction
				},
			}}}

			_, err := run(t, cmd, arg)
			require.ErrorIs(t, err, errAction)

			// The action is not called for a flag that is not set.
			mustRun(t, cmd)
		})
	}
}

func TestBoolWithInverseFlagValidator(t *testing.T) {
	errTrue := errors.New("must be false")
	newCommand := func(value, validateDefaults bool) *Command {
		return &Command{Flags: []Flag{&BoolWithInverseFlag{
			Name:             "env",
			Value:            value,
			ValidateDefaults: validateDefaults,
			Validator: func(got bool) error {
				if got {
					return errTrue
				}
				return nil
			},
		}}}
	}

	mustRun(t, newCommand(true, false), "--no-env")
	mustRun(t, newCommand(false, true))

	_, err := run(t, newCommand(false, false), "--env")
	require.EqualError(t, err, `invalid value "true" for flag -env: must be false`)
	_, err = run(t, newCommand(true, true))
	require.ErrorIs(t, err, errTrue)

	cmd := newCommand(true, true)
	require.ErrorIs(t, cmd.Set("env", "false"), errTrue)
	assert.False(t, cmd.IsSet("env"))
	assert.Zero(t, cmd.Count("env"))
}

// A value the Validator rejects is not stored, whichever name set it, and
// does not stop the other name from being used afterwards.
func TestBoolWithInverseFlagValidatorRejectedValueNotStored(t *testing.T) {
	var dest bool
	cmd := &Command{Flags: []Flag{&BoolWithInverseFlag{
		Name:        "env",
		Destination: &dest,
		Validator: func(got bool) error {
			if got {
				return errors.New("must be false")
			}
			return nil
		},
	}}, Action: noop}

	assert.EqualError(t, cmd.Set("env", "true"), "must be false")
	assert.False(t, dest)
	assert.False(t, cmd.IsSet("env"))
	assert.Zero(t, cmd.Count("env"))

	require.NoError(t, cmd.Set("no-env", "true"))
	assert.False(t, dest)
	assert.True(t, cmd.IsSet("env"))
	assert.Equal(t, 1, cmd.Count("env"))
}

func TestBoolWithInverseFlagGetBeforeRun(t *testing.T) {
	for _, value := range []bool{false, true} {
		destination := !value
		cmd := &Command{Flags: []Flag{&BoolWithInverseFlag{Name: "env", Value: value, Destination: &destination}}}

		assert.Equal(t, value, cmd.Bool("env"))
		assert.Equal(t, !value, destination)
		assert.False(t, cmd.IsSet("env"))
		assert.Zero(t, cmd.Count("env"))
	}
}

func TestBoolWithInverseFlagSetBeforeRun(t *testing.T) {
	tests := []struct {
		name, value string
		want        bool
	}{
		{"env", "true", true},
		{"env", "false", false},
		{"e", "true", true},
		{"no-env", "true", false},
		{"no-env", "false", true},
	}
	for _, tt := range tests {
		t.Run(tt.name+" to "+tt.value, func(t *testing.T) {
			destination := !tt.want
			cmd := &Command{Flags: []Flag{&BoolWithInverseFlag{
				Name: "env", Aliases: []string{"e"}, Value: !tt.want, Destination: &destination, OnlyOnce: true,
			}}}

			// A value that doesn't parse doesn't count.
			require.EqualError(t, cmd.Set(tt.name, "maybe"), "parse error")
			assert.False(t, cmd.IsSet("env"))
			assert.Zero(t, cmd.Count("env"))

			require.NoError(t, cmd.Set(tt.name, tt.value))
			assert.Equal(t, tt.want, cmd.Bool("env"))
			assert.Equal(t, tt.want, destination)
			assert.True(t, cmd.IsSet("env"))
			assert.Equal(t, 1, cmd.Count("env"))
		})
	}
}

func TestBoolWithInverseFlagMapSourceList(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  bool
	}{
		{"bool", []bool{true}, true},
		{"string with spaces", []string{" false "}, false},
		{"empty", []any{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{&BoolWithInverseFlag{Name: "env", Value: !tt.want, Sources: mapSourceValue(tt.value)}}}
			mustRun(t, cmd)
			assert.Equal(t, tt.want, cmd.Bool("env"))
		})
	}

	_, err := run(t, &Command{Flags: []Flag{&BoolWithInverseFlag{Name: "env", Sources: mapSourceValue([]bool{true, false})}}})
	assert.EqualError(t, err, `could not parse "true,false" as bool value from key "key" from map source "config" for flag env: parse error`)
}

func TestBoolWithInverseFlagString(t *testing.T) {
	tests := []struct {
		name string
		flag BoolWithInverseFlag
		want string
	}{
		{"no name", BoolWithInverseFlag{}, "--[no-]\t(default: false)"},
		{"name", BoolWithInverseFlag{Name: "env"}, "--[no-]env\t(default: false)"},
		{"single character", BoolWithInverseFlag{Name: "e"}, "-[no-]e\t(default: false)"},
		{"single multibyte character", BoolWithInverseFlag{Name: "ü"}, "-[no-]ü\t(default: false)"},
		{"prefix", BoolWithInverseFlag{Name: "env", InversePrefix: "nope-"}, "--[nope-]env\t(default: false)"},
		{
			"aliases",
			BoolWithInverseFlag{Name: "color", Aliases: []string{"c", "ü", "colour"}},
			"--[no-]color, -c, -ü, --colour\t(default: false)",
		},
		{"single alias", BoolWithInverseFlag{Name: "color", Aliases: []string{"c"}}, "--[no-]color, -c\t(default: false)"},
		{"usage", BoolWithInverseFlag{Name: "env", Usage: "env usage"}, "--[no-]env\tenv usage (default: false)"},
		{
			"env",
			BoolWithInverseFlag{Name: "env", Sources: EnvVars("APP_FLAG")},
			withEnvHint([]string{"APP_FLAG"}, "--[no-]env\t(default: false)"),
		},
		{"required", BoolWithInverseFlag{Name: "env", Required: true}, "--[no-]env\t"},
		{"required with usage", BoolWithInverseFlag{Name: "env", Usage: "env usage", Required: true}, "--[no-]env\tenv usage"},
		{"default true", BoolWithInverseFlag{Name: "env", Value: true}, "--[no-]env\t(default: true)"},
		{"default text", BoolWithInverseFlag{Name: "env", DefaultText: "auto"}, "--[no-]env\t(default: auto)"},
		{"hidden default", BoolWithInverseFlag{Name: "env", HideDefault: true}, "--[no-]env\t"},
		{"hidden default with usage", BoolWithInverseFlag{Name: "env", Usage: "env usage", HideDefault: true}, "--[no-]env\tenv usage"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.flag.String())
		})
	}
}

func TestBoolWithInverseFlagStringer(t *testing.T) {
	fl := &BoolWithInverseFlag{Name: "env"}

	// Text without a tab used to panic: https://github.com/urfave/cli/issues/2303
	swap(t, &FlagStringer, func(Flag) string { return "no tab here" })
	assert.Equal(t, "--[no-]envno tab here", fl.String())

	// The flag's own stringer wins, but can't change the names.
	fl.SetStringer(func(Flag) string { return "names\tusage" })
	assert.Equal(t, "--[no-]env\tusage", fl.String())
}

func TestBoolWithInverseFlagHidden(t *testing.T) {
	visible := &BoolWithInverseFlag{Name: "env"}
	cmd := &Command{Flags: []Flag{visible, &BoolWithInverseFlag{Name: "secret", Hidden: true}}}
	assert.Equal(t, []Flag{visible}, cmd.VisibleFlags())
}

func TestBoolWithInverseFlagDeprecated(t *testing.T) {
	var stderr bytes.Buffer
	cmd := &Command{
		ErrWriter: &stderr,
		Flags:     []Flag{&BoolWithInverseFlag{Name: "env", Deprecated: "use --environment"}},
	}
	mustRun(t, cmd, "--no-env")
	assert.Equal(t, "Flag --env has been deprecated, use --environment\n", stderr.String())
}

func TestBoolWithInverseFlagDocumentation(t *testing.T) {
	fl := &BoolWithInverseFlag{Name: "env", Aliases: []string{"e"}}
	assert.Equal(t, []string{"env", "e", "no-env", "no-e"}, fl.Names())
	assert.Equal(t, "bool", fl.TypeName())
	assert.Equal(t, "boolean", fl.SchemaType())
	assert.Empty(t, fl.SchemaItemsType())
	assert.False(t, fl.TakesValue())
	assert.Empty(t, fl.GetValue())
	assert.False(t, fl.IsLocal())
	assert.True(t, (&BoolWithInverseFlag{Local: true}).IsLocal())
	assert.True(t, fl.IsDefaultVisible())
	assert.False(t, (&BoolWithInverseFlag{HideDefault: true}).IsDefaultVisible())
}

// An action can read a flag from several goroutines. The race detector checks
// that this writes nothing.
func TestBoolWithInverseFlagGetConcurrently(t *testing.T) {
	mustRun(t, &Command{
		Flags: []Flag{&BoolWithInverseFlag{Name: "env"}},
		Action: func(_ context.Context, cmd *Command) error {
			var wg sync.WaitGroup
			for range 4 {
				wg.Go(func() { assert.True(t, cmd.Bool("env")) })
			}
			wg.Wait()
			return nil
		},
	}, "--env")
}
