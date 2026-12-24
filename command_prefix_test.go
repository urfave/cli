package cli

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrefixMatchCommandsRequiresLiteralPrefix(t *testing.T) {
	for _, test := range []struct {
		name, want string
	}{
		{"deploy", ""},
		{"remove", ""},
		{"dlete", ""},
		{"delete", "delete"},
		{"del", "delete"},
		{"star", "start"},
		{"rm", "delete"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var called string
			var args []string
			action := func(_ context.Context, c *Command) error {
				called, args = c.Name, c.Args().Slice()
				return nil
			}
			cmd := &Command{
				Name: "app", PrefixMatchCommands: true,
				Writer: io.Discard, ErrWriter: io.Discard,
				ExitErrHandler: func(context.Context, *Command, error) {},
				Commands: []*Command{
					{Name: "delete", Aliases: []string{"rm"}, Action: action},
					{Name: "status", Action: action},
					{Name: "start", Action: action},
				},
			}
			err := cmd.Run(buildTestContext(t), []string{"app", test.name, "invoices"})
			if test.want == "" {
				require.Error(t, err)
				assert.Empty(t, called, "an unrelated word must not invoke an action")
			} else {
				require.NoError(t, err)
				assert.Equal(t, test.want, called)
				assert.Equal(t, []string{"invoices"}, args)
			}
		})
	}
}

func TestPrefixMatchCommandsSelectsCommand(t *testing.T) {
	var ran string
	action := func(_ context.Context, c *Command) error {
		ran = strings.Join(append([]string{c.Name}, c.Args().Slice()...), " ")
		return nil
	}
	command := func(name string, aliases ...string) *Command {
		return &Command{
			Name: name, Aliases: aliases, Action: action,
			Flags: []Flag{&BoolFlag{Name: "force"}},
		}
	}
	hidden := func(name string) *Command {
		c := command(name)
		c.Hidden = true
		return c
	}
	describeAndDelete := func(more ...*Command) []*Command {
		return append([]*Command{command("describe"), command("delete")}, more...)
	}
	const ambiguous = `Command "de" is ambiguous: it matches describe, delete`

	for _, test := range []struct {
		name    string
		cmd     *Command
		args    string
		want    string // the command that runs and its arguments
		wantErr string
	}{
		// An exact name or alias always wins.
		{
			name: "exact name",
			cmd:  &Command{Commands: []*Command{command("describe"), command("de")}},
			args: "de x", want: "de x",
		},
		{
			name: "exact alias",
			cmd:  &Command{Commands: []*Command{command("delete"), command("describe", "de")}},
			args: "de x", want: "describe x",
		},
		{
			name: "exact name of a hidden command",
			cmd:  &Command{Commands: []*Command{command("delete"), hidden("de")}},
			args: "de x", want: "de x",
		},

		// A prefix of one command runs it.
		{
			name: "several names of one command",
			cmd:  &Command{Commands: []*Command{command("delete", "destroy"), command("start")}},
			args: "de --force x", want: "delete x",
		},

		// A prefix of several commands is an error.
		{
			name: "several commands",
			cmd:  &Command{Commands: describeAndDelete()},
			args: "de", wantErr: ambiguous,
		},
		{
			name: "name and alias of different commands",
			cmd:  &Command{Commands: []*Command{command("remote"), command("delete", "remove")}},
			args: "rem", wantErr: `Command "rem" is ambiguous: it matches remote, remove`,
		},
		{
			name: "in a subcommand",
			cmd:  &Command{Commands: []*Command{{Name: "sub", PrefixMatchCommands: true, Commands: describeAndDelete()}}},
			args: "sub de x", wantErr: ambiguous,
		},
		{
			name: "before a flag of the commands",
			cmd:  &Command{Commands: describeAndDelete()},
			args: "de --force x", wantErr: ambiguous,
		},
		{
			name: "before the help flag",
			cmd:  &Command{Commands: describeAndDelete()},
			args: "de --help", wantErr: ambiguous,
		},
		{
			name: "after a double dash",
			cmd:  &Command{Commands: describeAndDelete()},
			args: "-- de x", wantErr: ambiguous,
		},
		{
			name: "with Suggest",
			cmd:  &Command{Suggest: true, Commands: describeAndDelete()},
			args: "de", wantErr: ambiguous,
		},

		// ... also if the root action or the default command could take it.
		{
			name: "root action",
			cmd:  &Command{Action: action, Commands: describeAndDelete()},
			args: "de x", wantErr: ambiguous,
		},
		{
			name: "default command",
			cmd:  &Command{DefaultCommand: "run", Commands: describeAndDelete(command("run"))},
			args: "de x", wantErr: ambiguous,
		},
		{
			name: "default command before a flag",
			cmd:  &Command{DefaultCommand: "run", Commands: describeAndDelete(command("run"))},
			args: "de --force x", wantErr: ambiguous,
		},
		{
			name: "default command after a double dash",
			cmd:  &Command{DefaultCommand: "run", Commands: describeAndDelete(command("run"))},
			args: "-- de x", wantErr: ambiguous,
		},

		// Hidden commands count only if no visible command matches.
		{
			name: "visible and hidden command",
			cmd:  &Command{Commands: []*Command{command("delete"), hidden("debug")}},
			args: "de x", want: "delete x",
		},
		{
			name: "one hidden command",
			cmd:  &Command{Commands: []*Command{command("delete"), hidden("debug")}},
			args: "deb x", want: "debug x",
		},
		{
			name: "several hidden commands",
			cmd:  &Command{Commands: []*Command{command("start"), hidden("debug"), hidden("debug-dump")}},
			args: "deb x", wantErr: `Command "deb" is ambiguous`,
		},

		// The built-in help command is visible, and completion is hidden
		// unless the app shows it.
		{
			name: "built-in help",
			cmd:  &Command{Commands: []*Command{command("hello")}},
			args: "he", wantErr: `Command "he" is ambiguous: it matches hello, help`,
		},
		{
			name: "built-in completion",
			cmd:  &Command{EnableShellCompletion: true, Commands: []*Command{command("commit")}},
			args: "com x", want: "commit x",
		},
		{
			name: "visible built-in completion",
			cmd: &Command{
				ConfigureShellCompletionCommand: func(c *Command) { c.Hidden = false },
				Commands:                        []*Command{command("commit")},
			},
			args: "com x", wantErr: `Command "com" is ambiguous: it matches commit, completion`,
		},

		// An argument that is no prefix is handled as without PrefixMatchCommands.
		{
			name: "no match with a default command",
			cmd:  &Command{DefaultCommand: "run", Commands: describeAndDelete(command("run"))},
			args: "delte x", want: "run delte x",
		},
		{
			name: "no match with Suggest",
			cmd:  &Command{Suggest: true, Commands: describeAndDelete()},
			args: "delte", wantErr: `No help topic for 'delte'. Did you mean "delete"?`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !completionSupported && test.cmd.ConfigureShellCompletionCommand != nil {
				t.Skip("needs the completion command")
			}
			ran = ""
			cmd := test.cmd
			cmd.Name, cmd.PrefixMatchCommands = "app", true
			cmd.Writer, cmd.ErrWriter = io.Discard, io.Discard
			cmd.ExitErrHandler = func(context.Context, *Command, error) {}

			err := cmd.Run(buildTestContext(t), append([]string{"app"}, strings.Fields(test.args)...))
			assert.Equal(t, test.want, ran)
			if test.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, test.wantErr)
			var exitErr ExitCoder
			require.ErrorAs(t, err, &exitErr)
			assert.Equal(t, 3, exitErr.ExitCode())
		})
	}
}

func TestPrefixMatchCommandsAmbiguousPrefixHandlers(t *testing.T) {
	// CommandNotFound can't report the error or the matching commands, and
	// the flags are fine, so only ExitErrHandler is called.
	var handled error
	cmd := &Command{
		Name: "app", PrefixMatchCommands: true,
		Commands: []*Command{{Name: "describe"}, {Name: "delete"}},
		CommandNotFound: func(context.Context, *Command, string) {
			t.Error("unexpected call of CommandNotFound")
		},
		OnUsageError: func(_ context.Context, _ *Command, err error, _ bool) error {
			t.Error("unexpected call of OnUsageError")
			return err
		},
		ExitErrHandler: func(_ context.Context, _ *Command, err error) {
			handled = err
		},
	}
	err := cmd.Run(buildTestContext(t), []string{"app", "de", "--force"})
	require.EqualError(t, err, `Command "de" is ambiguous: it matches describe, delete`)
	assert.Equal(t, err, handled)
}

func TestPrefixMatchCommandsExplicitFuzzyMatcher(t *testing.T) {
	// A custom matcher decides alone, also for an ambiguous prefix.
	for _, arg := range []string{"dlete", "de"} {
		t.Run(arg, func(t *testing.T) {
			var called bool
			cmd := &Command{
				Name: "app", PrefixMatchCommands: true,
				SuggestCommandFunc: SuggestCommand,
				Commands: []*Command{{Name: "describe"}, {Name: "delete", Action: func(context.Context, *Command) error {
					called = true
					return nil
				}}},
			}
			require.NoError(t, cmd.Run(buildTestContext(t), []string{"app", arg}))
			assert.True(t, called)
		})
	}
}

func TestPrefixMatchCommandsEmptyArgument(t *testing.T) {
	// Every name starts with "", but an empty argument selects no command.
	var args []string
	cmd := &Command{
		Name: "app", PrefixMatchCommands: true,
		Writer: io.Discard,
		Action: func(_ context.Context, c *Command) error {
			args = c.Args().Slice()
			return nil
		},
		Commands: []*Command{{Name: "delete"}},
	}
	require.NoError(t, cmd.Run(buildTestContext(t), []string{"app", ""}))
	assert.Equal(t, []string{""}, args)
}
