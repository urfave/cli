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

type failingPostParseFlag struct{ *StringFlag }

func (failingPostParseFlag) PostParse() error { return errors.New("post parse failed") }

type ignoreBadSourceFlag struct{ *IntFlag }

func (f ignoreBadSourceFlag) PostParse() error {
	_ = f.IntFlag.PostParse()
	return nil
}

// A bad value from Sources fails the run only if no command line replaced it.
func TestPersistentFlagInvalidSourceValueInSubcommand(t *testing.T) {
	const envErr = `from environment variable "APP_VALUE" for flag`

	port := func() Flag { return &IntFlag{Name: "port", Sources: EnvVars("APP_VALUE")} }
	portValue := func(cmd *Command) any { return cmd.Int("port") }
	actionRan := []string{"root before", "action", "sub after", "root after"}

	tests := []struct {
		name    string
		env     string
		flag    func() Flag
		args    []string
		value   func(*Command) any
		want    any
		wantRan []string
		wantErr string
		// needs the built-in completion command
		needsCompletion bool
	}{
		{name: "replaced after subcommand", env: "oops", flag: port, args: []string{"sub", "--port", "80"}, value: portValue, want: 80, wantRan: actionRan},
		{name: "replaced after nested subcommand", env: "oops", flag: port, args: []string{"sub", "leaf", "--port", "80"}, value: portValue, want: 80, wantRan: actionRan},
		{
			name:    "partly parsed slice is discarded",
			env:     "1,oops",
			flag:    func() Flag { return &IntSliceFlag{Name: "ports", Sources: EnvVars("APP_VALUE")} },
			args:    []string{"sub", "--ports", "80"},
			value:   func(cmd *Command) any { return cmd.IntSlice("ports") },
			want:    []int{80},
			wantRan: actionRan,
		},
		{
			name: "value rejected by validator",
			env:  "-1",
			flag: func() Flag {
				return &IntFlag{Name: "port", Sources: EnvVars("APP_VALUE"), OnlyOnce: true, Validator: func(v int) error {
					if v < 0 {
						return errors.New("negative port")
					}
					return nil
				}}
			},
			args:    []string{"sub", "--port", "80"},
			value:   portValue,
			want:    80,
			wantRan: actionRan,
		},
		{
			name:    "bool with inverse",
			env:     "oops",
			flag:    func() Flag { return &BoolWithInverseFlag{Name: "color", Sources: EnvVars("APP_VALUE")} },
			args:    []string{"sub", "--no-color"},
			value:   func(cmd *Command) any { return cmd.Bool("color") },
			want:    false,
			wantRan: actionRan,
		},
		{name: "subcommand help", env: "oops", flag: port, args: []string{"sub", "--help"}},
		{name: "help command", env: "oops", flag: port, args: []string{"help", "sub"}, wantRan: []string{"root before", "root after"}},
		{name: "completion command", env: "oops", flag: port, args: []string{"completion", "bash"}, wantRan: []string{"root before", "root after"}, needsCompletion: true},
		{name: "shell completion", env: "oops", flag: port, args: []string{"sub", completionFlag}, wantRan: []string{"root before"}},
		{
			name:    "error ignored by custom flag",
			env:     "oops",
			flag:    func() Flag { return ignoreBadSourceFlag{port().(*IntFlag)} },
			args:    []string{"sub"},
			value:   portValue,
			want:    0,
			wantRan: actionRan,
		},
		{name: "no subcommand", env: "oops", flag: port, wantErr: envErr},
		{name: "not replaced", env: "oops", flag: port, args: []string{"sub"}, wantErr: envErr},
		{name: "not replaced in nested subcommand", env: "oops", flag: port, args: []string{"sub", "leaf"}, wantErr: envErr},
		{
			name:    "subcommand parse error",
			env:     "oops",
			flag:    port,
			args:    []string{"sub", "--unknown"},
			wantRan: []string{"root after"},
			wantErr: "flag provided but not defined: -unknown",
		},
		{
			name:    "local flag",
			env:     "oops",
			flag:    func() Flag { return &IntFlag{Name: "port", Sources: EnvVars("APP_VALUE"), Local: true} },
			args:    []string{"sub"},
			wantErr: envErr,
		},
		{
			name:    "other PostParse error is not deferred",
			flag:    func() Flag { return failingPostParseFlag{&StringFlag{Name: "name"}} },
			args:    []string{"sub"},
			wantErr: "post parse failed",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.needsCompletion && !completionSupported {
				t.Skip("built with urfave_cli_no_completion")
			}
			t.Setenv("APP_VALUE", test.env)

			var got any
			var ran []string
			action := func(_ context.Context, cmd *Command) error {
				ran = append(ran, "action")
				if test.value != nil {
					got = test.value(cmd)
				}
				return nil
			}
			after := func(_ context.Context, cmd *Command) error {
				ran = append(ran, cmd.Name+" after")
				return nil
			}
			cmd := &Command{
				Name:                  "root",
				EnableShellCompletion: true,
				Flags:                 []Flag{test.flag()},
				After:                 after,
				Before: func(ctx context.Context, _ *Command) (context.Context, error) {
					ran = append(ran, "root before")
					return ctx, nil
				},
				Commands: []*Command{
					{
						Name:     "sub",
						Action:   action,
						After:    after,
						Commands: []*Command{{Name: "leaf", Action: action}},
					},
				},
			}

			_, err := run(t, cmd, test.args...)

			assert.Equal(t, test.wantRan, ran)
			if test.wantErr != "" {
				require.ErrorContains(t, err, test.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestCommandReuseAfterInvalidSourceValue(t *testing.T) {
	var got int
	cmd := &Command{
		Name:  "app",
		Flags: []Flag{&IntFlag{Name: "value", Sources: EnvVars("APP_V")}},
		Action: func(_ context.Context, cmd *Command) error {
			got = cmd.Int("value")
			return nil
		},
	}

	t.Setenv("APP_V", "oops")
	_, err := run(t, cmd)
	require.ErrorContains(t, err, `could not parse "oops" as int value from environment variable "APP_V" for flag value`)

	t.Setenv("APP_V", "7")
	mustRun(t, cmd)
	assert.Equal(t, 7, got)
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

func TestPersistentFlagsNearestFirst(t *testing.T) {
	level, name := &StringFlag{Name: "level"}, &StringFlag{Name: "name"}
	root := &Command{Name: "app", Flags: []Flag{level}}
	sub := &Command{Name: "sub", Flags: []Flag{name}, parent: root}
	leaf := &Command{Name: "leaf", parent: sub}

	for owner, f := range leaf.persistentFlags() {
		assert.Equal(t, sub, owner)
		assert.Equal(t, name, f)
		break
	}
}
