package cli

import (
	"context"
	"io"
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
		{"sta", "start"},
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

func TestPrefixMatchCommandsExplicitFuzzyMatcher(t *testing.T) {
	var called bool
	cmd := &Command{
		Name: "app", PrefixMatchCommands: true,
		SuggestCommandFunc: SuggestCommand,
		Commands: []*Command{{Name: "delete", Action: func(context.Context, *Command) error {
			called = true
			return nil
		}}},
	}
	require.NoError(t, cmd.Run(buildTestContext(t), []string{"app", "dlete"}))
	assert.True(t, called)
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
