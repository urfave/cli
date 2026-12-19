package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newHelpTestCommand returns a root command with the command "leaf" and the
// command "group", which has the command "sub". All of them run action.
func newHelpTestCommand(action ActionFunc) *Command {
	return &Command{
		Name:   "app",
		Action: action,
		Commands: []*Command{
			{Name: "leaf", Aliases: []string{"l"}, Action: action},
			{
				Name:   "group",
				Action: action,
				Commands: []*Command{
					{Name: "sub", Aliases: []string{"s"}, Action: action},
				},
			},
		},
	}
}

// printHelpTopic is a HelpPrinter that prints which help was asked for.
func printHelpTopic(w io.Writer, templ string, data any) {
	kinds := map[string]string{
		RootCommandHelpTemplate: "root",
		CommandHelpTemplate:     "command",
		SubcommandHelpTemplate:  "subcommand",
	}
	fmt.Fprintf(w, "%s: %s", kinds[templ], data.(*Command).FullName())
}

func TestHelpTopic(t *testing.T) {
	swap(t, &HelpPrinter, printHelpTopic)

	tests := []struct{ args, want string }{
		{"--help", "root: app"},
		{"-h", "root: app"},
		{"help", "root: app"},
		{"h", "root: app"},
		{"leaf --help", "command: app leaf"},
		{"leaf -h", "command: app leaf"},
		{"leaf help", "command: app leaf"},
		{"group --help", "subcommand: app group"},
		{"group -h", "subcommand: app group"},
		{"group help", "subcommand: app group"},
		{"group sub --help", "command: app group sub"},
		{"group sub help", "command: app group sub"},

		// The arguments name a command.
		{"help leaf", "command: app leaf"},
		{"help l", "command: app leaf"},
		{"-h leaf", "command: app leaf"},
		{"help group", "subcommand: app group"},
		{"help group sub", "command: app group sub"},
		{"help group s", "command: app group sub"},
		{"-h group sub", "command: app group sub"},
		{"group help sub", "command: app group sub"},

		// The help command has help too.
		{"help help", "command: app help"},
		{"-h help", "command: app help"},
		{"group help help", "command: app group help"},
		{"group -h help", "command: app group help"},
		{"group sub help help", "command: app group sub help"},
		{"group sub -h help", "command: app group sub help"},
		{"-h help leaf", "command: app leaf"},
		{"-h help group sub", "command: app group sub"},
		{"-h group help sub", "command: app group sub"},
		{"-h help nope", "command: app help"},

		// Arguments that do not name a command are ignored.
		{"--help nope", "root: app"},
		{"nope -h", "root: app"},
		{"leaf --help nope", "command: app leaf"},
		{"leaf nope --help", "command: app leaf"},
		{"help group nope", "subcommand: app group"},
	}
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			cmd := newHelpTestCommand(func(context.Context, *Command) error {
				return errors.New("the action ran")
			})
			assert.Equal(t, tt.want, mustRun(t, cmd, strings.Fields(tt.args)...))
		})
	}
}

// An abbreviation that runs a command shows its help too.
func TestHelpTopicPrefixMatch(t *testing.T) {
	swap(t, &HelpPrinter, printHelpTopic)

	newCommand := func() *Command {
		return &Command{
			PrefixMatchCommands: true,
			Commands: []*Command{
				{Name: "delete", PrefixMatchCommands: true, Commands: []*Command{{Name: "branch"}, {Name: "bridge"}}},
				{Name: "describe", Aliases: []string{"show"}},
			},
		}
	}
	for args, want := range map[string]string{
		"help des":      "command: app describe",
		"help sh":       "command: app describe",
		"--help des":    "command: app describe",
		"help del":      "subcommand: app delete",
		"help del bra":  "command: app delete branch",
		"help del br":   "subcommand: app delete",
		"help del nope": "subcommand: app delete",
		"--help de":     "root: app",
		"--help nope":   "root: app",
		"help help":     "command: app help",
		"--help hel sh": "command: app describe",
		// The flags after the name are not for the root command.
		"--help del --force": "subcommand: app delete",
		"--help de --force":  "root: app",
	} {
		t.Run(args, func(t *testing.T) {
			assert.Equal(t, want, mustRun(t, newCommand(), strings.Fields(args)...))
		})
	}

	t.Run("version", func(t *testing.T) {
		cmd := newCommand()
		cmd.Version = "1.0"
		assert.Equal(t, "app version 1.0\n", mustRun(t, cmd, "--version", "del", "--force"))
	})

	t.Run("ambiguous", func(t *testing.T) {
		codes := captureExit(t)
		_, err := run(t, newCommand(), "help", "de")
		assert.EqualError(t, err, `Command "de" is ambiguous: it matches delete, describe`)
		assert.Equal(t, []int{3}, *codes)
	})

	t.Run("custom matcher", func(t *testing.T) {
		captureExit(t)
		cmd := newCommand()
		cmd.SuggestCommandFunc = func(_ []*Command, name string) string {
			assert.Equal(t, "help", name)
			return name
		}
		_, err := run(t, cmd, "help", "des")
		assert.EqualError(t, err, "No help topic for 'des'")
	})
}

// A ShowCommandHelp function gets the name from the command line, or the full
// name of an abbreviated command.
func TestHelpTopicName(t *testing.T) {
	var got string
	swap(t, &ShowCommandHelp, func(_ context.Context, _ *Command, name string) error {
		got = name
		return nil
	})
	for arg, want := range map[string]string{"rm": "rm", "remove": "remove", "rem": "remove", "nope": "nope"} {
		mustRun(t, &Command{
			PrefixMatchCommands: true,
			Commands:            []*Command{{Name: "remove", Aliases: []string{"rm"}}},
		}, "help", arg)
		assert.Equal(t, want, got)
	}
}

func TestVersionOfCommandRunByAction(t *testing.T) {
	inner := &Command{Name: "inner", Version: "1.2", Action: failAction}
	outer := &Command{Version: "3.4", Action: func(ctx context.Context, _ *Command) error {
		return inner.Run(ctx, []string{"inner", "--version"})
	}}
	assert.Equal(t, "inner version 1.2\n", mustRun(t, outer))
}

// A ShowCommandHelp function can run a command, such as a pager, whose own
// arguments have nothing to do with the help flag.
func TestHelpFlagWithCommandRunByShowCommandHelp(t *testing.T) {
	captureExit(t)
	swap(t, &ShowCommandHelp, func(ctx context.Context, cmd *Command, name string) error {
		if cmd.Name != "app" {
			return DefaultShowCommandHelp(ctx, cmd, name)
		}
		pager := &Command{Name: "pager", Commands: []*Command{{Name: "sub"}}}
		return pager.Run(ctx, []string{"pager", "help", "nope"})
	})
	_, err := run(t, &Command{Name: "app", Commands: []*Command{{Name: "leaf"}}}, "--help", "leaf")
	assert.EqualError(t, err, "No help topic for 'nope'")
}

// The parent of a command that an action runs does not list it.
func TestHelpOfCommandRunByAction(t *testing.T) {
	swap(t, &HelpPrinter, printHelpTopic)

	for _, tt := range []struct {
		args    []string
		sub     []*Command
		want    string
		wantErr string
	}{
		{args: []string{"--help"}, want: "command: app inner"},
		{args: []string{"help"}, want: "command: app inner"},
		{args: []string{"--help"}, sub: []*Command{{Name: "sub"}}, want: "subcommand: app inner"},
		{args: []string{"sub", "--help"}, sub: []*Command{{Name: "sub"}}, want: "command: app inner sub"},
		{args: []string{"--bad"}, want: "command: app inner", wantErr: "flag provided but not defined: -bad"},
		{args: []string{"--bad"}, sub: []*Command{{Name: "sub"}}, want: "subcommand: app inner", wantErr: "flag provided but not defined: -bad"},
	} {
		t.Run(strings.Join(tt.args, " ")+" "+tt.want, func(t *testing.T) {
			inner := &Command{Name: "inner", Commands: tt.sub}
			out := mustRun(t, &Command{
				CommandNotFound: func(_ context.Context, _ *Command, name string) { t.Errorf("command %q not found", name) },
				Action: func(ctx context.Context, _ *Command) error {
					err := inner.Run(ctx, append([]string{"inner"}, tt.args...))
					if tt.wantErr == "" {
						return err
					}
					assert.EqualError(t, err, tt.wantErr)
					return nil
				},
			})
			assert.Equal(t, tt.want, out)
		})
	}
}

func TestHelpWithoutAction(t *testing.T) {
	swap(t, &HelpPrinter, printHelpTopic)

	assert.Equal(t, "root: app", mustRun(t, newHelpTestCommand(nil)))
	assert.Equal(t, "command: app leaf", mustRun(t, newHelpTestCommand(nil), "leaf"))
	assert.Equal(t, "subcommand: app group", mustRun(t, newHelpTestCommand(nil), "group"))
}

func TestHelpUnknownTopic(t *testing.T) {
	for _, args := range []string{"nope", "nope sub", "help nope", "help nope sub", "group nope", "group help nope"} {
		t.Run(args, func(t *testing.T) {
			codes := captureExit(t)

			out, err := run(t, newHelpTestCommand(nil), strings.Fields(args)...)
			assert.EqualError(t, err, "No help topic for 'nope'")
			assert.Equal(t, []int{3}, *codes)
			assert.Empty(t, out)
		})
	}
}

func TestHelpUnknownTopicSuggestion(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "default action",
			args:    []string{"instal"},
			wantErr: `No help topic for 'instal'. Did you mean "install"?`,
		},
		{
			name:    "help command",
			args:    []string{"help", "instal"},
			wantErr: `No help topic for 'instal'. Did you mean "install"?`,
		},
		{
			name:    "hidden command is not suggested",
			args:    []string{"help", "put"},
			wantErr: `No help topic for 'put'. Did you mean "pull"?`,
		},
		{
			name:    "nothing similar",
			args:    []string{"help", "zzz"},
			wantErr: "No help topic for 'zzz'",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			codes := captureExit(t)
			cmd := &Command{
				Suggest: true,
				Commands: []*Command{
					{Name: "install", Action: noop},
					{Name: "putz", Hidden: true},
					{Name: "pull"},
				},
			}

			_, err := run(t, cmd, tt.args...)
			assert.EqualError(t, err, tt.wantErr)
			assert.Equal(t, []int{3}, *codes)
		})
	}
}

func TestHelpUnknownTopicCommandNotFound(t *testing.T) {
	var got []string
	cmd := newHelpTestCommand(nil)
	cmd.CommandNotFound = func(_ context.Context, cmd *Command, name string) {
		got = append(got, cmd.Name, name)
	}

	assert.Empty(t, mustRun(t, cmd, "help", "nope"))
	assert.Equal(t, []string{"app", "nope"}, got)
}

// Both fields apply to the subcommands too, which cannot opt back in.
func TestHideHelp(t *testing.T) {
	const (
		noCommand = "No help topic for 'help'"
		noFlag    = "flag provided but not defined: -help"
	)
	tests := []struct {
		name            string
		hideHelp        bool
		hideHelpCommand bool
		wantCommandErr  string
		wantFlagErr     string
	}{
		{name: "nothing hidden"},
		{name: "HideHelpCommand", hideHelpCommand: true, wantCommandErr: noCommand},
		{name: "HideHelp", hideHelp: true, wantCommandErr: noCommand, wantFlagErr: noFlag},
		{name: "both", hideHelp: true, hideHelpCommand: true, wantCommandErr: noCommand, wantFlagErr: noFlag},
	}
	for _, tt := range tests {
		for _, path := range []string{"", "leaf", "group", "group sub"} {
			t.Run(tt.name+" "+path, func(t *testing.T) {
				captureExit(t)
				runErr := func(arg string) string {
					cmd := newHelpTestCommand(nil)
					cmd.HideHelp = tt.hideHelp
					cmd.HideHelpCommand = tt.hideHelpCommand
					if _, err := run(t, cmd, append(strings.Fields(path), arg)...); err != nil {
						return err.Error()
					}
					return ""
				}

				assert.Equal(t, tt.wantCommandErr, runErr("help"))
				assert.Equal(t, tt.wantFlagErr, runErr("--help"))
			})
		}
	}
}

// "help" is an ordinary argument then.
func TestHideHelpWithAction(t *testing.T) {
	cmd := &Command{HideHelp: true, Action: printArgs}

	assert.Equal(t, `app ["help"]`, mustRun(t, cmd, "help"))

	_, err := run(t, cmd, "-h")
	assert.EqualError(t, err, "flag provided but not defined: -h")
	_, err = run(t, cmd, "help", "-h")
	assert.EqualError(t, err, "flag provided but not defined: -h")
}

// https://github.com/urfave/cli/issues/2271
func TestHelpCommandUserDefined(t *testing.T) {
	var topic string
	cmd := &Command{
		Commands: []*Command{
			{
				Name:  "help",
				Flags: []Flag{&StringFlag{Name: "topic"}},
				Action: func(_ context.Context, cmd *Command) error {
					topic = cmd.String("topic")
					return nil
				},
			},
		},
	}

	assert.Empty(t, mustRun(t, cmd, "help", "--topic", "foo"))
	assert.Equal(t, "foo", topic)
}

func TestHelpCommandUsage(t *testing.T) {
	swap(t, &UsageCommandHelp, "explain a command")
	swap(t, &ArgsUsageCommandHelp, "<name>")

	assert.Equal(t, `NAME:
   app help - explain a command

USAGE:
   app help <name>
`, mustRun(t, &Command{}, "help", "help"))
}

func TestHelpFlagNil(t *testing.T) {
	swap(t, &HelpFlag, nil)
	cmd := &Command{Action: noop}

	assert.Empty(t, mustRun(t, cmd))
	_, err := run(t, cmd, "-h")
	assert.EqualError(t, err, "flag provided but not defined: -h")
}

func TestHelpFlagWithoutNames(t *testing.T) {
	swap(t, &HelpFlag, Flag(&namelessFlag{}))
	assert.Empty(t, mustRun(t, &Command{HideHelp: true, Action: noop}))
}

func TestHelpFlagCustomAlias(t *testing.T) {
	swap(t, &HelpFlag, Flag(&BoolFlag{Name: "help", Aliases: []string{"x"}}))
	var human bool
	cmd := &Command{
		Flags:  []Flag{&BoolFlag{Name: "human", Aliases: []string{"h"}, Destination: &human}},
		Action: noop,
	}

	assert.Empty(t, mustRun(t, cmd, "-h"))
	assert.True(t, human)
	assert.Contains(t, mustRun(t, cmd, "-x"), "--help, -x")
}

func TestHelpFlagCustomType(t *testing.T) {
	swap(t, &HelpPrinter, printHelpTopic)
	swap(t, &HelpFlag, Flag(&BoolWithInverseFlag{Name: "assist"}))

	assert.Equal(t, "command: app leaf", mustRun(t, newHelpTestCommand(noop), "leaf", "--assist"))
	assert.Empty(t, mustRun(t, newHelpTestCommand(noop), "leaf", "--no-assist"))
}

func TestHelpFlagWinsOverParseErrors(t *testing.T) {
	for _, args := range []string{"--help", "-h", "leaf --help"} {
		t.Run(args, func(t *testing.T) {
			var errOut bytes.Buffer
			cmd := newHelpTestCommand(noop)
			cmd.ErrWriter = &errOut

			want := mustRun(t, newHelpTestCommand(noop), strings.Fields(args)...)
			assert.Equal(t, want, mustRun(t, cmd, strings.Fields(args+" --undefined")...))
			assert.Empty(t, errOut.String())
		})
	}
}

// After a usage error, help falls back to ShowSubcommandHelp.
func TestHelpWhenShowCommandHelpFails(t *testing.T) {
	swap(t, &HelpPrinter, printHelpTopic)
	swap(t, &ShowCommandHelp, func(context.Context, *Command, string) error {
		return errors.New("no help")
	})

	tests := []struct {
		name    string
		sub     *Command
		args    []string
		wantErr string
	}{
		{
			name:    "undefined flag",
			sub:     &Command{Name: "sub"},
			args:    []string{"sub", "--undefined"},
			wantErr: "flag provided but not defined: -undefined",
		},
		{
			name:    "missing required flag",
			sub:     &Command{Name: "sub", Flags: []Flag{&StringFlag{Name: "a", Required: true}}, Action: noop},
			args:    []string{"sub"},
			wantErr: `Required flag "a" not set`,
		},
		{
			name: "mutually exclusive flags",
			sub: &Command{Name: "sub", MutuallyExclusiveFlags: []MutuallyExclusiveFlags{
				{Flags: [][]Flag{{&BoolFlag{Name: "a"}}, {&BoolFlag{Name: "b"}}}},
			}},
			args:    []string{"sub", "--a", "--b"},
			wantErr: "option a cannot be set along with option b",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := run(t, &Command{Commands: []*Command{tt.sub}}, tt.args...)
			assert.EqualError(t, err, tt.wantErr)
			assert.Equal(t, "subcommand: app sub", out)
		})
	}

	t.Run("help flag with a parse error", func(t *testing.T) {
		cmd := &Command{Commands: []*Command{{Name: "sub"}}}
		assert.Equal(t, "subcommand: app sub", mustRun(t, cmd, "sub", "--help", "--undefined"))
	})
}

// Help shows a map flag with the separator it is parsed with, including the
// help printed after a usage error.
func TestHelpMapFlagKeyValueSeparator(t *testing.T) {
	for _, args := range []string{"--help", "sub --help", "help sub", "help sub deep", "--labels env=prod"} {
		t.Run(args, func(t *testing.T) {
			labels := func() []Flag {
				return []Flag{&StringMapFlag{Name: "labels", Value: map[string]string{"env": "prod"}}}
			}
			cmd := &Command{
				MapFlagKeyValueSeparator: ":",
				Flags:                    labels(),
				Commands:                 []*Command{{Name: "sub", Flags: labels(), Commands: []*Command{{Name: "deep"}}}},
			}

			out, _ := run(t, cmd, strings.Fields(args)...)
			assert.Contains(t, out, `   --labels string:string [ --labels string:string ]  (default: env:"prod")`)
		})
	}
}

func TestHelpPrinterCustomArguments(t *testing.T) {
	type call struct {
		templ string
		data  any
		funcs map[string]any
	}
	var got []call
	swap(t, &HelpPrinterCustom, func(_ io.Writer, templ string, data any, funcs map[string]any) {
		got = append(got, call{templ, data, funcs})
	})
	cmd := newHelpTestCommand(nil)

	mustRun(t, cmd, "help")
	mustRun(t, cmd, "help", "leaf")
	assert.Equal(t, []call{
		{RootCommandHelpTemplate, cmd, nil},
		{CommandHelpTemplate, cmd.Command("leaf"), nil},
	}, got)
}

func TestHelpExtraInfo(t *testing.T) {
	extraInfo := func() map[string]string { return map[string]string{"os": "plan9"} }

	// HelpPrinter has no parameter for the template functions, so the help of
	// the root command skips it.
	t.Run("root command", func(t *testing.T) {
		swap(t, &HelpPrinter, func(io.Writer, string, any) { t.Error("HelpPrinter was called") })
		swap(t, &HelpPrinterCustom, func(w io.Writer, templ string, data any, funcs map[string]any) {
			printHelpTopic(w, templ, data)
			fmt.Fprint(w, " ", funcs["ExtraInfo"].(func() map[string]string)())
		})
		cmd := newHelpTestCommand(nil)
		cmd.ExtraInfo = extraInfo
		assert.Equal(t, "root: app map[os:plan9]", mustRun(t, cmd, "--help"))
	})

	t.Run("subcommand", func(t *testing.T) {
		swap(t, &HelpPrinter, func(w io.Writer, templ string, data any) {
			printHelpTopic(w, templ, data)
			fmt.Fprint(w, " ", data.(*Command).ExtraInfo())
		})
		cmd := newHelpTestCommand(nil)
		cmd.Command("leaf").ExtraInfo = extraInfo
		cmd.Command("group").ExtraInfo = extraInfo
		assert.Equal(t, "command: app leaf map[os:plan9]", mustRun(t, cmd, "leaf", "--help"))
		assert.Equal(t, "subcommand: app group map[os:plan9]", mustRun(t, cmd, "group", "--help"))
	})
}

// The default help does not use ExtraInfo, on any command.
func TestHelpExtraInfoDefaultTemplates(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"help", "leaf"}, {"help", "group"}} {
		cmd := newHelpTestCommand(noop)
		cmd.ExtraInfo = func() map[string]string { return map[string]string{"a": "b"} }
		cmd.Command("leaf").ExtraInfo = cmd.ExtraInfo
		cmd.Command("group").ExtraInfo = cmd.ExtraInfo

		assert.Equal(t, mustRun(t, newHelpTestCommand(noop), args...), mustRun(t, cmd, args...))
	}
}

// Run returns the usage error, not the error of a custom ShowRootCommandHelp.
func TestHelpWhenShowRootCommandHelpFails(t *testing.T) {
	calls := 0
	swap(t, &ShowRootCommandHelp, func(*Command) error {
		calls++
		return errors.New("no help")
	})

	_, err := run(t, &Command{}, "--undefined")
	assert.EqualError(t, err, "flag provided but not defined: -undefined")
	assert.Equal(t, 1, calls)
}

func TestHelpAndVersionFromSources(t *testing.T) {
	const version = "app version 1.2.3\n"
	invalid := func(env, flag string) string {
		return `could not parse "maybe" as bool value from environment variable "` + env + `" for flag ` + flag + ": parse error"
	}

	tests := []struct {
		name       string
		helpEnv    string
		versionEnv string
		args       []string
		want       string
		wantErr    string
	}{
		{name: "help", helpEnv: "true", want: "root: app"},
		{name: "help set to false", helpEnv: "false", want: "app []"},
		{name: "help of a subcommand", helpEnv: "true", args: []string{"leaf"}, want: "command: app leaf"},
		{name: "version", versionEnv: "true", want: version},
		{name: "version set to false", versionEnv: "false", want: "app []"},

		// The command line wins, even over a source that doesn't parse.
		{name: "help flag and version", versionEnv: "true", args: []string{"--help"}, want: "root: app"},
		{name: "version flag and help", helpEnv: "true", args: []string{"--version"}, want: version},
		{name: "help flag and invalid version", versionEnv: "maybe", args: []string{"--help"}, want: "root: app"},
		{name: "version flag and invalid help", helpEnv: "maybe", args: []string{"--version"}, want: version},
		{name: "invalid help", helpEnv: "maybe", wantErr: invalid("APP_HELP", "help")},
		{name: "invalid version", versionEnv: "maybe", wantErr: invalid("APP_VERSION", "version")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// An empty variable is skipped.
			t.Setenv("APP_HELP", tt.helpEnv)
			t.Setenv("APP_VERSION", tt.versionEnv)
			swap(t, &HelpPrinter, printHelpTopic)
			swap(t, &HelpFlag, Flag(&BoolFlag{Name: "help", Aliases: []string{"h"}, Sources: EnvVars("APP_HELP")}))
			swap(t, &VersionFlag, Flag(&BoolFlag{Name: "version", Aliases: []string{"v"}, Local: true, Sources: EnvVars("APP_VERSION")}))

			cmd := newHelpTestCommand(printArgs)
			cmd.Version = "1.2.3"
			out, err := run(t, cmd, tt.args...)
			assert.Equal(t, tt.want, out)
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestHelpFromSourceRejectedByValidator(t *testing.T) {
	t.Setenv("APP_HELP", "false")
	swap(t, &HelpFlag, Flag(&BoolFlag{
		Name:      "help",
		Sources:   EnvVars("APP_HELP"),
		Validator: func(bool) error { return errors.New("rejected") },
	}))

	out, err := run(t, &Command{Action: printArgs})
	assert.ErrorContains(t, err, "rejected")
	assert.Empty(t, out)
}

// The source of a flag that took the name of the help flag is read early too.
// The flag still uses the separator of the command, and its action runs once.
func TestHelpFlagNameTakenFromSource(t *testing.T) {
	t.Setenv("APP_HELP", "a;b")
	var calls [][]string
	mustRun(t, &Command{
		SliceFlagSeparator: ";",
		Flags: []Flag{&StringSliceFlag{
			Name:    "help",
			Sources: EnvVars("APP_HELP"),
			Action: func(_ context.Context, _ *Command, topics []string) error {
				calls = append(calls, topics)
				return nil
			},
		}},
		Action: noop,
	})
	assert.Equal(t, [][]string{{"a", "b"}}, calls)
}

func TestShowHelpAndExit(t *testing.T) {
	tests := []struct {
		name   string
		action ActionFunc
		want   string
	}{
		{
			name: "root command",
			action: func(_ context.Context, cmd *Command) error {
				ShowRootCommandHelpAndExit(cmd, 42)
				return nil
			},
			want: "root: app",
		},
		{
			name: "command",
			action: func(ctx context.Context, cmd *Command) error {
				ShowCommandHelpAndExit(ctx, cmd, "leaf", 42)
				return nil
			},
			want: "command: app leaf",
		},
		{
			name: "subcommand",
			action: func(_ context.Context, cmd *Command) error {
				ShowSubcommandHelpAndExit(cmd.Command("group"), 42)
				return nil
			},
			want: "subcommand: app group",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			swap(t, &HelpPrinter, printHelpTopic)
			codes := captureExit(t)

			assert.Equal(t, tt.want, mustRun(t, newHelpTestCommand(tt.action)))
			assert.Equal(t, []int{42}, *codes)
		})
	}
}

func TestVersionFlag(t *testing.T) {
	verbose := &BoolFlag{Name: "verbose", Aliases: []string{"v"}}
	tests := []struct {
		name  string
		flags []Flag
		arg   string
		want  string
	}{
		{name: "name", arg: "--version", want: "app version 1.2.3\n"},
		{name: "alias", arg: "-v", want: "app version 1.2.3\n"},
		{name: "name set to false", arg: "--version=false", want: "verbose=false"},
		{name: "alias set to false", arg: "-v=false", want: "verbose=false"},
		// https://github.com/urfave/cli/issues/2229
		{name: "alias taken by a flag", flags: []Flag{verbose}, arg: "-v", want: "verbose=true"},
		{name: "name still works", flags: []Flag{verbose}, arg: "--version", want: "app version 1.2.3\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{
				Version: "1.2.3",
				Flags:   tt.flags,
				Action: func(_ context.Context, cmd *Command) error {
					_, err := fmt.Fprintf(cmd.Writer, "verbose=%t", cmd.Bool("verbose"))
					return err
				},
			}
			assert.Equal(t, tt.want, mustRun(t, cmd, tt.arg))
		})
	}
}

func TestVersionFlagHidden(t *testing.T) {
	for _, cmd := range []*Command{{}, {Version: "1.2.3", HideVersion: true}} {
		_, err := run(t, cmd, "--version")
		assert.EqualError(t, err, "flag provided but not defined: -version")
	}
}

func TestVersionFlagNil(t *testing.T) {
	swap(t, &VersionFlag, nil)

	assert.Equal(t, "app []", mustRun(t, &Command{Version: "1.2.3", Action: printArgs}))
	_, err := run(t, &Command{Version: "1.2.3"}, "--version")
	assert.EqualError(t, err, "flag provided but not defined: -version")
}

func TestVersionFlagCustomAlias(t *testing.T) {
	swap(t, &VersionFlag, Flag(&BoolFlag{Name: "version", Aliases: []string{"V"}}))
	var verbose bool
	cmd := &Command{
		Version: "1.2.3",
		Flags:   []Flag{&BoolFlag{Name: "verbose", Aliases: []string{"v"}, Destination: &verbose}},
		Action:  noop,
	}

	assert.Empty(t, mustRun(t, cmd, "-v"))
	assert.True(t, verbose)
	assert.Equal(t, "app version 1.2.3\n", mustRun(t, cmd, "-V"))
}

func TestVersionFlagCustomType(t *testing.T) {
	swap(t, &VersionFlag, Flag(&StringFlag{Name: "about"}))

	assert.Equal(t, "app version 1.2.3\n", mustRun(t, &Command{Version: "1.2.3"}, "--about=me"))
}

func TestVersionPrinter(t *testing.T) {
	swap(t, &VersionPrinter, func(cmd *Command) { fmt.Fprint(cmd.Writer, "v", cmd.Version) })

	assert.Equal(t, "v1.2.3", mustRun(t, &Command{Version: "1.2.3"}, "--version"))
}

func TestShowRootCommandHelp_UsageWithoutVisibleFlags(t *testing.T) {
	cmd := &Command{
		Name:      "app",
		HideHelp:  true,
		ArgsUsage: "<file>",
		Commands:  []*Command{{Name: "sub"}},
		Action: func(_ context.Context, cmd *Command) error {
			return ShowRootCommandHelp(cmd)
		},
	}

	assert.Contains(t, mustRun(t, cmd), "USAGE:\n   app [command [command options]] <file>\n")
}

func TestShowCommandHelp_HiddenCommand_SubcommandsHidden(t *testing.T) {
	newCmd := func() *Command {
		return &Command{
			Name: "app",
			Commands: []*Command{
				{
					Name:   "visible",
					Action: noop,
				},
				{
					Name:   "secret",
					Hidden: true,
					Commands: []*Command{
						{
							Name:   "subsecret",
							Usage:  "classified operation",
							Action: noop,
							Commands: []*Command{
								{
									Name:   "deepsecret",
									Usage:  "deep classified operation",
									Action: noop,
								},
							},
						},
					},
				},
			},
		}
	}

	t.Run("root help omits hidden command and its subcommands", func(t *testing.T) {
		out := mustRun(t, newCmd(), "--help")

		assert.Contains(t, out, "visible")
		assert.NotContains(t, out, "secret")
		assert.NotContains(t, out, "subsecret")
		assert.NotContains(t, out, "deepsecret")
	})

	t.Run("subcommand help on hidden command omits its subcommands", func(t *testing.T) {
		out := mustRun(t, newCmd(), "secret", "--help")

		assert.NotContains(t, out, "COMMANDS:")
		assert.NotContains(t, out, "subsecret")
		assert.NotContains(t, out, "deepsecret")
	})
}

func TestCommandHelpSuggestHiddenParentSubcommand(t *testing.T) {
	newApp := func() *Command {
		return &Command{
			Name: "app",
			Commands: []*Command{
				{
					Name:    "secret",
					Hidden:  true,
					Suggest: true,
					Commands: []*Command{
						{
							Name:    "subsecret",
							Suggest: true,
							Commands: []*Command{
								{
									Name: "deepsecret",
								},
							},
						},
					},
				},
			},
		}
	}

	t.Run("hidden command help does not suggest hidden child", func(t *testing.T) {
		codes := captureExit(t)
		_, err := run(t, newApp(), "secret", "help", "subsecrt")
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "subsecret")
		assert.EqualError(t, err, `No help topic for 'subsecrt'. Did you mean "help"?`)
		var exitErr ExitCoder
		require.ErrorAs(t, err, &exitErr)
		assert.Equal(t, 3, exitErr.ExitCode())
		assert.Equal(t, []int{3}, *codes)
	})

	t.Run("hidden command help with HideHelpCommand returns no suggestion", func(t *testing.T) {
		cmd := newApp()
		secret := cmd.Commands[0]
		secret.HideHelpCommand = true

		cmd.setupDefaults([]string{"app"})
		cmd.setupCommandGraph()

		err := ShowCommandHelp(t.Context(), secret, "subsecrt")
		assert.EqualError(t, err, "No help topic for 'subsecrt'")
		var exitErr ExitCoder
		require.ErrorAs(t, err, &exitErr)
		assert.Equal(t, 3, exitErr.ExitCode())
	})

	t.Run("grandchild of hidden command is not suggested", func(t *testing.T) {
		codes := captureExit(t)
		_, err := run(t, newApp(), "secret", "subsecret", "help", "deepsecrt")
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "deepsecret")
		assert.EqualError(t, err, `No help topic for 'deepsecrt'. Did you mean "help"?`)
		var exitErr ExitCoder
		require.ErrorAs(t, err, &exitErr)
		assert.Equal(t, 3, exitErr.ExitCode())
		assert.Equal(t, []int{3}, *codes)
	})

	t.Run("hidden command help still suggests built-in help", func(t *testing.T) {
		codes := captureExit(t)
		_, err := run(t, newApp(), "secret", "help", "hlep")
		assert.EqualError(t, err, `No help topic for 'hlep'. Did you mean "help"?`)
		var exitErr ExitCoder
		require.ErrorAs(t, err, &exitErr)
		assert.Equal(t, 3, exitErr.ExitCode())
		assert.Equal(t, []int{3}, *codes)
	})
}
