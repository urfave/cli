//go:build urfave_cli_no_completion

package cli

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNoCompletionTag(t *testing.T) {
	newCmd := func(out *bytes.Buffer) *Command {
		return &Command{
			Name:                  "app",
			EnableShellCompletion: true,
			Writer:                out,
			Commands:              []*Command{{Name: "sub"}},
			Action: func(context.Context, *Command) error {
				t.Error("action must not run for a completion request")
				return nil
			},
		}
	}

	t.Run("no default completion", func(t *testing.T) {
		var out bytes.Buffer
		cmd := newCmd(&out)
		require.NoError(t, cmd.Run(buildTestContext(t), []string{"app", completionFlag}))
		assert.Empty(t, out.String())
		assert.Nil(t, cmd.ShellComplete)
	})

	t.Run("no completion command", func(t *testing.T) {
		var out bytes.Buffer
		cmd := newCmd(&out)
		cmd.Action = nil
		cmd.ConfigureShellCompletionCommand = func(*Command) {
			t.Error("there is no completion command to configure")
		}
		require.NoError(t, cmd.Run(buildTestContext(t), []string{"app", "help"}))
		assert.Nil(t, cmd.Command(completionCommandName))
	})

	t.Run("custom ShellComplete", func(t *testing.T) {
		var out bytes.Buffer
		cmd := newCmd(&out)
		cmd.ShellComplete = func(_ context.Context, cmd *Command) {
			_, _ = cmd.Root().Writer.Write([]byte("custom\n"))
		}
		require.NoError(t, cmd.Run(buildTestContext(t), []string{"app", completionFlag}))
		assert.Equal(t, "custom\n", out.String())
	})

	t.Run("explicit DefaultCompleteWithFlags", func(t *testing.T) {
		var out bytes.Buffer
		cmd := newCmd(&out)
		cmd.ShellComplete = DefaultCompleteWithFlags
		require.NoError(t, cmd.Run(buildTestContext(t), []string{"app", completionFlag}))
		assert.Contains(t, out.String(), "sub\n")
	})
}
