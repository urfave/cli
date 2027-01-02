package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPersistentFlag(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		want      string
		wantIsSet bool
	}{
		{name: "before the subcommand", args: []string{"--level", "a", "sub"}, want: "a", wantIsSet: true},
		{name: "after the subcommand", args: []string{"sub", "--level", "a"}, want: "a", wantIsSet: true},
		{name: "between two subcommands", args: []string{"sub", "--level", "a", "leaf"}, want: "a", wantIsSet: true},
		{name: "after a nested subcommand", args: []string{"sub", "leaf", "--level", "a"}, want: "a", wantIsSet: true},
		{
			name:      "last one wins",
			args:      []string{"--level", "a", "sub", "--level", "b", "leaf", "--level", "c"},
			want:      "c",
			wantIsSet: true,
		},
		{name: "not given", args: []string{"sub"}, want: "default"},
	}

	var got string
	var isSet bool
	action := func(_ context.Context, cmd *Command) error {
		got, isSet = cmd.String("level"), cmd.IsSet("level")
		return nil
	}
	// All cases run the same command: none may see the flag of an earlier run.
	cmd := &Command{
		Flags: []Flag{&StringFlag{Name: "level", Value: "default"}},
		Commands: []*Command{{
			Name:     "sub",
			Action:   action,
			Commands: []*Command{{Name: "leaf", Action: action}},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantIsSet, isSet)
		})
	}
}

func TestPersistentFlagAccumulatesValues(t *testing.T) {
	var ids []int64
	ratios := []float64{0.5}
	mustRun(t, &Command{
		Flags: []Flag{
			&Int64SliceFlag{Name: "id", Destination: &ids},
			&FloatSliceFlag{Name: "ratio", Value: ratios, Destination: &ratios},
		},
		Commands: []*Command{{
			Name:     "sub",
			Commands: []*Command{{Name: "leaf", Action: noop}},
		}},
	}, "--id", "1", "sub", "--id", "2", "--ratio", "1.5", "leaf", "--id", "3", "--ratio", "2.5")

	assert.Equal(t, []int64{1, 2, 3}, ids)
	assert.Equal(t, []float64{1.5, 2.5}, ratios)
}

func TestPersistentFlagRedefinedBySubcommand(t *testing.T) {
	var appLevel, subLevel int
	mustRun(t, &Command{
		Flags: []Flag{&IntFlag{Name: "level", Destination: &appLevel}},
		Commands: []*Command{{
			Name:   "sub",
			Flags:  []Flag{&IntFlag{Name: "depth", Aliases: []string{"level"}, Destination: &subLevel}},
			Action: noop,
		}},
	}, "--level", "1", "sub", "--level", "2")

	assert.Equal(t, 1, appLevel)
	assert.Equal(t, 2, subLevel)
}

func TestPersistentFlagOnlyOnce(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "each once", args: []string{"--name", "a", "--ratio", "1", "sub"}},
		{name: "flag without OnlyOnce", args: []string{"--level", "1", "--level", "2", "sub", "--level", "3"}},
		{
			name:    "string",
			args:    []string{"--name", "a", "--name", "b"},
			wantErr: `invalid value "b" for flag -name: can't duplicate this flag`,
		},
		{
			name:    "slice",
			args:    []string{"--ratio", "1", "--ratio", "2"},
			wantErr: `invalid value "2" for flag -ratio: can't duplicate this flag`,
		},
		{
			name:    "again after the subcommand",
			args:    []string{"--name", "a", "sub", "--name", "b"},
			wantErr: `invalid value "b" for flag -name: can't duplicate this flag`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := run(t, &Command{
				Flags: []Flag{
					&StringFlag{Name: "name", OnlyOnce: true},
					&FloatSliceFlag{Name: "ratio", OnlyOnce: true},
					&IntFlag{Name: "level"},
				},
				Commands: []*Command{{Name: "sub", Action: noop}},
			}, tt.args...)

			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// The value on the command line replaces the one from Sources, also when a
// subcommand parses it after the root command has read the source.
func TestPersistentFlagReplacesSource(t *testing.T) {
	tests := []struct {
		name string
		env  string
		flag Flag
		args []string
		want any
	}{
		{
			name: "slice",
			env:  "a,b",
			flag: &StringSliceFlag{Name: "flag", Sources: EnvVars("APP_FLAG")},
			args: []string{"--flag", "c"},
			want: []string{"c"},
		},
		{
			name: "map",
			env:  "a=1",
			flag: &StringMapFlag{Name: "flag", Sources: EnvVars("APP_FLAG")},
			args: []string{"--flag", "b=2"},
			want: map[string]string{"b": "2"},
		},
		{
			name: "only once",
			env:  "a",
			flag: &StringFlag{Name: "flag", Sources: EnvVars("APP_FLAG"), OnlyOnce: true},
			args: []string{"--flag", "b"},
			want: "b",
		},
		{
			name: "bool with inverse",
			env:  "true",
			flag: &BoolWithInverseFlag{Name: "flag", Sources: EnvVars("APP_FLAG")},
			args: []string{"--no-flag"},
			want: false,
		},
	}

	for _, tt := range tests {
		for _, args := range [][]string{append(tt.args, "sub"), append([]string{"sub"}, tt.args...)} {
			t.Run(tt.name+"/"+strings.Join(args, " "), func(t *testing.T) {
				t.Setenv("APP_FLAG", tt.env)

				var got any
				mustRun(t, &Command{
					Flags: []Flag{tt.flag},
					Commands: []*Command{{
						Name: "sub",
						Action: func(_ context.Context, cmd *Command) error {
							got = cmd.Value("flag")
							return nil
						},
					}},
				}, args...)

				assert.Equal(t, tt.want, got)
			})
		}
	}

	t.Run("with the separator of the subcommand", func(t *testing.T) {
		t.Setenv("APP_TAGS", "a;b")

		var tags []string
		mustRun(t, &Command{
			Flags:    []Flag{&StringSliceFlag{Name: "tag", Sources: EnvVars("APP_TAGS"), Destination: &tags}},
			Commands: []*Command{{Name: "sub", SliceFlagSeparator: ";", Action: noop}},
		}, "sub", "--tag", "c;d")

		assert.Equal(t, []string{"c", "d"}, tags)
	})
}

// configSource finds its value in the config that a flag names, like the sources
// of cli-altsrc that take a pointer to the name of the file.
type configSource struct {
	name    *string
	configs map[string]string
}

func (s configSource) Lookup() (string, bool) {
	v, ok := s.configs[*s.name]
	return v, ok
}

func (s configSource) String() string   { return "config " + *s.name }
func (s configSource) GoString() string { return s.String() }

// A flag given to a subcommand can name the config that the flags of its
// ancestors read, although they are read before the subcommand parses it.
func TestPersistentFlagChangesSource(t *testing.T) {
	type result struct {
		value any
		isSet bool
	}
	tests := []struct {
		name string
		// the value in the config "dev", which is the default, and in "prod"
		configs map[string]string
		flag    func(ValueSourceChain) Flag
		args    []string
		want    result
		// the values that the action of the flag got
		wantActions []any
		wantErr     string
	}{
		{name: "before the subcommand", configs: map[string]string{"dev": "1", "prod": "2"}, args: []string{"--config", "prod", "sub", "leaf"}, want: result{2, true}, wantActions: []any{2}},
		{name: "after the subcommand", configs: map[string]string{"dev": "1", "prod": "2"}, args: []string{"sub", "--config", "prod", "leaf"}, want: result{2, true}, wantActions: []any{2}},
		{name: "after a nested subcommand", configs: map[string]string{"dev": "1", "prod": "2"}, args: []string{"sub", "leaf", "--config", "prod"}, want: result{2, true}, wantActions: []any{2}},
		{name: "not given", configs: map[string]string{"dev": "1", "prod": "2"}, args: []string{"sub", "leaf"}, want: result{1, true}, wantActions: []any{1}},
		{name: "only in the new config", configs: map[string]string{"prod": "2"}, args: []string{"sub", "leaf", "--config", "prod"}, want: result{2, true}, wantActions: []any{2}},
		{name: "only in the old config", configs: map[string]string{"dev": "1"}, args: []string{"sub", "leaf", "--config", "prod"}, want: result{9, false}},
		{name: "set on the root", configs: map[string]string{"dev": "1", "prod": "2"}, args: []string{"--value", "3", "sub", "leaf", "--config", "prod"}, want: result{3, true}, wantActions: []any{3}},
		{name: "set after the config", configs: map[string]string{"dev": "1", "prod": "2"}, args: []string{"sub", "--config", "prod", "leaf", "--value", "3"}, want: result{3, true}, wantActions: []any{3}},
		{name: "bad value", configs: map[string]string{"prod": "x"}, args: []string{"sub", "leaf", "--config", "prod"}, wantErr: `could not parse "x" as int value from config prod for flag value`},
		{
			name:    "slice",
			configs: map[string]string{"dev": "a;b", "prod": "c;d"},
			flag:    func(src ValueSourceChain) Flag { return &StringSliceFlag{Name: "value", Sources: src} },
			args:    []string{"sub", "leaf", "--config", "prod"},
			want:    result{[]string{"c", "d"}, true},
		},
		{
			name:    "local flag",
			configs: map[string]string{"dev": "a", "prod": "b"},
			flag:    func(src ValueSourceChain) Flag { return &StringFlag{Name: "value", Sources: src, Local: true} },
			args:    []string{"sub", "leaf", "--config", "prod"},
			want:    result{"b", true},
		},
		{
			name:    "bool with inverse",
			configs: map[string]string{"dev": "true", "prod": "false"},
			flag:    func(src ValueSourceChain) Flag { return &BoolWithInverseFlag{Name: "value", Sources: src} },
			args:    []string{"sub", "leaf", "--config", "prod"},
			want:    result{false, true},
		},
		{
			name:    "bool with inverse only in the new config",
			configs: map[string]string{"prod": "true"},
			flag:    func(src ValueSourceChain) Flag { return &BoolWithInverseFlag{Name: "value", Sources: src} },
			args:    []string{"sub", "leaf", "--config", "prod"},
			want:    result{true, true},
		},
		{
			name:    "bool with inverse set on the root",
			configs: map[string]string{"dev": "true", "prod": "true"},
			flag:    func(src ValueSourceChain) Flag { return &BoolWithInverseFlag{Name: "value", Sources: src} },
			args:    []string{"--no-value", "sub", "leaf", "--config", "prod"},
			want:    result{false, true},
		},
		{
			name:    "text only in the old config",
			configs: map[string]string{"dev": "DEBUG"},
			flag: func(src ValueSourceChain) Flag {
				return &TextFlag{Name: "value", Value: new(slog.LevelVar), Sources: src}
			},
			args: []string{"sub", "leaf", "--config", "prod"},
			want: result{new(slog.LevelVar), false},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var config string
			var actions []any
			if tt.flag == nil {
				tt.flag = func(src ValueSourceChain) Flag {
					return &IntFlag{Name: "value", Value: 9, Sources: src, Action: func(_ context.Context, _ *Command, v int) error {
						actions = append(actions, v)
						return nil
					}}
				}
			}

			var got result
			_, err := run(t, &Command{
				SliceFlagSeparator: ";",
				Flags: []Flag{
					&StringFlag{Name: "config", Value: "dev", Destination: &config},
					tt.flag(NewValueSourceChain(configSource{&config, tt.configs})),
				},
				Commands: []*Command{{
					Name: "sub",
					Commands: []*Command{{
						Name: "leaf",
						Action: func(_ context.Context, cmd *Command) error {
							got = result{cmd.Value("value"), cmd.IsSet("value")}
							return nil
						},
					}},
				}},
			}, tt.args...)

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantActions, actions)
		})
	}
}

// BoolConfig.Count doesn't keep the values of the config that was replaced.
func TestPersistentFlagChangesSourceCount(t *testing.T) {
	var config string
	var count, inverseCount int
	src := NewValueSourceChain(configSource{&config, map[string]string{"dev": "true", "prod": "true"}})

	mustRun(t, &Command{
		Flags: []Flag{
			&StringFlag{Name: "config", Value: "dev", Destination: &config},
			&BoolFlag{Name: "verbose", Sources: src, Config: BoolConfig{Count: &count}},
			&BoolWithInverseFlag{Name: "color", Sources: src, Config: BoolConfig{Count: &inverseCount}},
		},
		Commands: []*Command{{Name: "sub", Action: noop}},
	}, "sub", "--config", "prod")

	assert.Equal(t, 1, count)
	assert.Equal(t, 1, inverseCount)
}

// Another flag can count in the same BoolConfig.Count before the config is replaced.
func TestPersistentFlagChangesSourceSharedCount(t *testing.T) {
	var config string
	var count int
	src := NewValueSourceChain(configSource{&config, map[string]string{"dev": "true"}})

	mustRun(t, &Command{
		Flags: []Flag{
			&StringFlag{Name: "config", Value: "dev", Destination: &config},
			&BoolFlag{Name: "verbose", Sources: src, Config: BoolConfig{Count: &count}},
		},
		Commands: []*Command{{
			Name:   "sub",
			Flags:  []Flag{&BoolFlag{Name: "debug", Config: BoolConfig{Count: &count}}},
			Action: noop,
		}},
	}, "sub", "--debug", "--config", "prod")

	assert.Equal(t, 1, count)
}

// An environment variable or File doesn't depend on a flag, and a file such as
// /dev/stdin can be read only once.
func TestPersistentFlagKeepsFixedSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(path, []byte("secret"), 0o600))

	var got string
	mustRun(t, &Command{
		Flags: []Flag{
			&StringFlag{Name: "config"},
			&StringFlag{Name: "token", Sources: NewValueSourceChain(EnvVar("APP_UNSET_TOKEN"), File(path))},
		},
		Commands: []*Command{{
			Name: "sub",
			Flags: []Flag{&StringFlag{Name: "remove", Validator: func(string) error {
				return os.Remove(path)
			}}},
			Action: func(_ context.Context, cmd *Command) error {
				got = cmd.String("token")
				return nil
			},
		}},
	}, "sub", "--remove", "x", "--config", "prod")

	assert.Equal(t, "secret", got)
}

func TestPersistentFlagChangesSourceInCompletion(t *testing.T) {
	if !completionSupported {
		t.Skip("built with urfave_cli_no_completion")
	}
	var config, got string
	mustRun(t, &Command{
		EnableShellCompletion: true,
		Flags: []Flag{
			&StringFlag{Name: "config", Value: "dev", Destination: &config},
			&StringFlag{Name: "host", Sources: NewValueSourceChain(configSource{&config, map[string]string{"dev": "a", "prod": "b"}})},
		},
		Commands: []*Command{{
			Name:          "sub",
			ShellComplete: func(_ context.Context, cmd *Command) { got = cmd.String("host") },
		}},
	}, "sub", "--config", "prod", completionFlag)

	assert.Equal(t, "b", got)
}

// A bad value in the new config doesn't keep a nested subcommand from completing.
func TestPersistentFlagChangesSourceInCompletionInvalid(t *testing.T) {
	if !completionSupported {
		t.Skip("built with urfave_cli_no_completion")
	}
	var config string
	completed := false
	mustRun(t, &Command{
		EnableShellCompletion: true,
		Flags: []Flag{
			&StringFlag{Name: "config", Value: "dev", Destination: &config},
			&IntFlag{Name: "port", Sources: NewValueSourceChain(configSource{&config, map[string]string{"prod": "x"}})},
		},
		Commands: []*Command{{
			Name: "sub",
			Commands: []*Command{{
				Name:          "leaf",
				ShellComplete: func(context.Context, *Command) { completed = true },
			}},
		}},
	}, "sub", "--config", "prod", "leaf", completionFlag)

	assert.True(t, completed)
}

func TestPersistentFlagAction(t *testing.T) {
	env := map[string]string{"APP_LEVEL": "env", "APP_COLOR": "true"}
	tests := []struct {
		name string
		env  map[string]string
		args []string
		want []string // "command flag=value" of each call
	}{
		{
			name: "runs for each command that sets the flag",
			args: []string{"--level", "a", "--color", "sub", "--level", "b"},
			want: []string{"app level=b", "app color=true", "sub level=b"},
		},
		{
			name: "runs for the source",
			env:  env,
			args: []string{"sub"},
			want: []string{"app level=env", "app color=true"},
		},
		{
			name: "does not run for a replaced source",
			env:  env,
			args: []string{"sub", "--level", "a", "--no-color"},
			want: []string{"sub level=a", "sub color=false"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			var got []string
			mustRun(t, &Command{
				Flags: []Flag{
					&StringFlag{
						Name:    "level",
						Sources: EnvVars("APP_LEVEL"),
						Action: func(_ context.Context, cmd *Command, v string) error {
							got = append(got, cmd.Name+" level="+v)
							return nil
						},
					},
					&BoolWithInverseFlag{
						Name:    "color",
						Sources: EnvVars("APP_COLOR"),
						Action: func(_ context.Context, cmd *Command, v bool) error {
							got = append(got, fmt.Sprintf("%s color=%t", cmd.Name, v))
							return nil
						},
					},
				},
				Commands: []*Command{{Name: "sub", Action: noop}},
			}, tt.args...)

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPersistentFlagSharedWithSubcommand(t *testing.T) {
	t.Setenv("APP_LEVEL", "env")

	level := &StringFlag{Name: "level", Sources: EnvVars("APP_LEVEL"), Required: true}
	var inBefore, inAction string
	sub := &Command{
		Name:  "sub",
		Flags: []Flag{level},
		Action: func(_ context.Context, cmd *Command) error {
			inAction = cmd.String("level")
			return nil
		},
	}
	root := &Command{
		Flags: []Flag{level},
		Before: func(ctx context.Context, cmd *Command) (context.Context, error) {
			inBefore = cmd.String("level")
			return ctx, nil
		},
		Commands: []*Command{sub},
	}
	mustRun(t, root, "sub")

	assert.Equal(t, "env", inBefore)
	assert.Equal(t, "env", inAction)
	assert.True(t, root.IsSet("level"))
	assert.True(t, sub.IsSet("level"))
}

func TestPersistentFlagSharedByAncestors(t *testing.T) {
	var calls []string
	level := &StringFlag{
		Name: "level",
		Action: func(_ context.Context, cmd *Command, value string) error {
			calls = append(calls, cmd.Name+"="+value)
			return nil
		},
	}
	leaf := &Command{Name: "leaf", Action: noop}
	sub := &Command{Name: "sub", Flags: []Flag{level}, Commands: []*Command{leaf}}
	root := &Command{Flags: []Flag{level}, Commands: []*Command{sub}}

	mustRun(t, root, "sub", "leaf", "--level", "debug")

	assert.Equal(t, []string{"leaf=debug"}, calls)
	assert.Equal(t, 1, leaf.NumFlags())
	assert.Equal(t, []Flag{level}, leaf.VisiblePersistentFlags())
	assert.Empty(t, sub.VisiblePersistentFlags(), "sub already lists level in its own flags")
}

func TestPersistentFlagSharedWithoutNames(t *testing.T) {
	t.Setenv("APP_LEVEL", "debug")
	level := &namelessFlag{StringFlag{Sources: EnvVars("APP_LEVEL")}}
	sub := &Command{Name: "sub", Flags: []Flag{level}, Action: noop}
	mustRun(t, &Command{Flags: []Flag{level}, Commands: []*Command{sub}}, "sub")

	assert.Equal(t, 1, sub.NumFlags())
	assert.Empty(t, sub.VisiblePersistentFlags())
}

// The commands of a flag count once each, but not the times that one has it.
func TestPersistentFlagTwiceInAncestor(t *testing.T) {
	t.Setenv("APP_LEVEL", "debug")
	level := &namelessFlag{StringFlag{Sources: EnvVars("APP_LEVEL")}}
	leaf := &Command{Name: "leaf", Action: noop}
	sub := &Command{Name: "sub", Flags: []Flag{level, level}, Commands: []*Command{leaf}}
	mustRun(t, &Command{Flags: []Flag{level, level, level}, Commands: []*Command{sub}}, "sub", "leaf")

	assert.Equal(t, 2, sub.NumFlags())
	assert.Equal(t, 2, leaf.NumFlags())
}

func TestPersistentFlagReadPastLocalFlagOfSameName(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		want      string
		wantIsSet bool
	}{
		{name: "not given", args: []string{"remote", "add"}, want: "text"},
		{name: "after the subcommand", args: []string{"remote", "add", "--output", "json"}, want: "json", wantIsSet: true},
		{name: "before the subcommands", args: []string{"--output", "json", "remote", "add"}, want: "json", wantIsSet: true},
		{name: "local flag given", args: []string{"remote", "--output", "foo", "add"}, want: "text"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := &StringFlag{Name: "output", Value: "text"}
			add := &Command{Name: "add", Action: noop}
			mustRun(t, &Command{
				Flags: []Flag{output},
				Commands: []*Command{{
					Name:     "remote",
					Flags:    []Flag{&StringFlag{Name: "output", Value: "remote", Local: true}},
					Commands: []*Command{add},
				}},
			}, tt.args...)

			assert.Equal(t, tt.want, add.String("output"))
			assert.Equal(t, tt.wantIsSet, add.IsSet("output"))
			assert.Equal(t, []Flag{output}, add.VisiblePersistentFlags())
		})
	}

	// add has its own -o, so it does not accept the --output of the root.
	t.Run("not inherited", func(t *testing.T) {
		add := &Command{Name: "add", Flags: []Flag{&StringFlag{Name: "o"}}, Action: noop}
		mustRun(t, &Command{
			Flags: []Flag{&StringFlag{Name: "output", Aliases: []string{"o"}, Value: "text"}},
			Commands: []*Command{{
				Name:     "remote",
				Flags:    []Flag{&StringFlag{Name: "output", Value: "remote", Local: true}},
				Commands: []*Command{add},
			}},
		}, "remote", "add")

		assert.Equal(t, "remote", add.String("output"))
	})
}

func TestLocalFlag(t *testing.T) {
	t.Run("not accepted after a subcommand", func(t *testing.T) {
		_, err := run(t, &Command{
			Flags:    []Flag{&IntFlag{Name: "level", Local: true}},
			Commands: []*Command{{Name: "sub", Action: noop}},
		}, "sub", "--level", "1")
		require.EqualError(t, err, "flag provided but not defined: -level")
	})

	t.Run("same name on a command and its subcommand", func(t *testing.T) {
		var appLevel, subLevel int
		mustRun(t, &Command{
			Flags: []Flag{&IntFlag{Name: "level", Local: true, Destination: &appLevel}},
			Commands: []*Command{{
				Name:   "sub",
				Flags:  []Flag{&IntFlag{Name: "level", Local: true, Destination: &subLevel}},
				Action: noop,
			}},
		}, "--level", "1", "sub", "--level", "2")

		assert.Equal(t, 1, appLevel)
		assert.Equal(t, 2, subLevel)
	})

	// https://github.com/urfave/cli/issues/2281
	t.Run("slice accumulates values", func(t *testing.T) {
		var paths []string
		mustRun(t, &Command{
			Commands: []*Command{{
				Name:   "sub",
				Flags:  []Flag{&StringSliceFlag{Name: "path", Aliases: []string{"p"}, Local: true, Destination: &paths}},
				Action: noop,
			}},
		}, "sub", "-p", "/a", "-p", "/b", "-p", "/c")

		assert.Equal(t, []string{"/a", "/b", "/c"}, paths)
	})
}

func TestShadowedGrandparentPersistentFlagNotInherited(t *testing.T) {
	newApp := func(leaf *Command) *Command {
		return &Command{
			Name:  "app",
			Flags: []Flag{&StringFlag{Name: "env", Aliases: []string{"e"}}},
			Commands: []*Command{{
				Name:  "sub",
				Flags: []Flag{&StringFlag{Name: "env"}},
				Commands: []*Command{
					leaf,
				},
			}},
		}
	}

	t.Run("shadowed alias is rejected", func(t *testing.T) {
		leaf := &Command{Name: "leaf", Action: noop}
		_, err := run(t, newApp(leaf), "sub", "leaf", "-e", "prod")
		require.EqualError(t, err, "flag provided but not defined: -e")
	})

	t.Run("shadowed flag is not applied twice", func(t *testing.T) {
		leaf := &Command{Name: "leaf", Action: func(_ context.Context, cmd *Command) error {
			assert.Equal(t, "b", cmd.String("env"))
			// The -e of the root can't be given here, but its value can be read.
			assert.Equal(t, "a", cmd.String("e"))
			assert.Equal(t, []string{"e", "env"}, cmd.FlagNames())
			assert.Equal(t, 1, cmd.NumFlags())
			return nil
		}}
		mustRun(t, newApp(leaf), "--env", "a", "sub", "leaf", "--env", "b")
	})

	// leaf has its own -e, so it does not inherit the --env of sub. That flag
	// then does not shadow the --env of the root.
	t.Run("nearer flag is not inherited either", func(t *testing.T) {
		leaf := &Command{Name: "leaf", Flags: []Flag{&StringFlag{Name: "extra", Aliases: []string{"e"}}}, Action: noop}
		mustRun(t, &Command{
			Flags: []Flag{&StringFlag{Name: "env"}},
			Commands: []*Command{{
				Name:     "sub",
				Flags:    []Flag{&StringFlag{Name: "env", Aliases: []string{"e"}}},
				Commands: []*Command{leaf},
			}},
		}, "sub", "leaf", "--env", "prod")
		assert.Equal(t, "prod", leaf.String("env"))
	})

	// The --num of l2 shadows the one of l1, so -n means the --file of the root.
	t.Run("alias of a shadowed flag is free", func(t *testing.T) {
		file := &StringFlag{Name: "file", Aliases: []string{"n"}}
		num := &StringFlag{Name: "num"}
		leaf := &Command{Name: "leaf", Action: noop}
		mustRun(t, &Command{
			Flags: []Flag{file},
			Commands: []*Command{{
				Name:  "l1",
				Flags: []Flag{&StringFlag{Name: "num", Aliases: []string{"n"}}},
				Commands: []*Command{{
					Name:     "l2",
					Flags:    []Flag{num},
					Commands: []*Command{leaf},
				}},
			}},
		}, "l1", "l2", "leaf", "-n", "x")
		assert.Equal(t, "x", leaf.String("file"))
		assert.Equal(t, "x", leaf.String("n"))
		assert.Equal(t, []Flag{file, num}, leaf.VisiblePersistentFlags())
	})
}

// embeddedStringFlag is a flag type of a user.
type embeddedStringFlag struct{ StringFlag }

// A nearer flag can take an alias of a flag, which is then known by its other
// names only.
func TestPersistentFlagWithoutShadowedAlias(t *testing.T) {
	output := &StringFlag{Name: "output", Aliases: []string{"o", "out"}}
	embedded := &embeddedStringFlag{StringFlag{Name: "format", Aliases: []string{"f"}}}
	color := &BoolWithInverseFlag{Name: "color", Aliases: []string{"c", "paint"}}
	trace := &BoolWithInverseFlag{Name: "trace"}
	newCommand := func() (root, leaf *Command) {
		leaf = &Command{Name: "add", HideHelp: true, ShellComplete: DefaultCompleteWithFlags, Action: noop}
		return &Command{
			Name:                  "app",
			HideHelp:              true,
			EnableShellCompletion: true,
			Flags:                 []Flag{output, embedded, color, trace},
			Commands: []*Command{{
				Name:     "remote",
				HideHelp: true,
				Flags: []Flag{
					&StringFlag{Name: "owner", Aliases: []string{"o"}},
					&BoolFlag{Name: "force", Aliases: []string{"f"}},
					&BoolFlag{Name: "count", Aliases: []string{"c"}},
					&BoolFlag{Name: "no-trace"},
				},
				Commands: []*Command{leaf},
			}},
		}, leaf
	}

	t.Run("parser", func(t *testing.T) {
		root, leaf := newCommand()
		mustRun(t, root, "remote", "add", "--out", "json", "-o", "me")
		assert.Equal(t, "json", leaf.String("output"))
		assert.Equal(t, "me", leaf.String("owner"))
	})

	t.Run("help", func(t *testing.T) {
		root, leaf := newCommand()
		leaf.Action = func(_ context.Context, cmd *Command) error { return ShowSubcommandHelp(cmd) }
		assert.Contains(t, mustRun(t, root, "remote", "add"), `GLOBAL OPTIONS:
   --output string, --out string  
   --format string                
   --[no-]color, --paint          (default: false)
   --trace                        (default: false)
   --owner string, -o string      
   --force, -f                    
   --count, -c                    
   --no-trace                     
`)
		// Outside of that help, all names count.
		assert.Equal(t, "--output string, -o string, --out string\t", output.String())
		assert.Equal(t, "--[no-]color, -c, --paint\t(default: false)", color.String())
	})

	t.Run("completion", func(t *testing.T) {
		root, _ := newCommand()
		assert.Equal(t, "--output\n--owner\n", mustRun(t, root, "remote", "add", "--o", completionFlag))
		assert.Equal(t, "--trace\n", mustRun(t, root, "remote", "add", "--t", completionFlag))
		assert.Equal(t, "--no-color\n--no-trace\n", mustRun(t, root, "remote", "add", "--no", completionFlag))
	})

	t.Run("fish", func(t *testing.T) {
		root, _ := newCommand()
		script, err := root.ToFishCompletion()
		require.NoError(t, err)
		assert.Contains(t, script, "__fish_app_seen_subcommand_from add' -f -l output -l out -r\n")
		assert.Contains(t, script, "__fish_app_seen_subcommand_from add' -f -l owner -s o -r\n")
	})
}

func TestPersistentFlagsNearestFirst(t *testing.T) {
	level, name := &StringFlag{Name: "level"}, &StringFlag{Name: "name"}
	root := &Command{Name: "app", Flags: []Flag{level}}
	sub := &Command{Name: "sub", Flags: []Flag{name}, parent: root}
	leaf := &Command{Name: "leaf", parent: sub}

	var got []Flag
	leaf.eachPersistentFlag(func(owner *Command, f Flag) {
		assert.Contains(t, owner.Flags, f)
		got = append(got, f)
	})
	assert.Equal(t, []Flag{name, level}, got)
}
