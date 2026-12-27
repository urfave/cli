//go:build urfave_cli_no_completion

package cli

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNoCompletionCommand(t *testing.T) {
	codes := captureExit(t)
	cmd := &Command{
		EnableShellCompletion:           true,
		ConfigureShellCompletionCommand: func(*Command) { t.Error("there is no command to configure") },
	}

	_, err := run(t, cmd, "completion")
	assert.EqualError(t, err, "No help topic for 'completion'")
	assert.Equal(t, []int{3}, *codes)
	assert.Nil(t, cmd.Command("completion"))
}

// A request for completions never runs the action. Only a ShellComplete that
// the program sets answers it.
func TestNoCompletionRequest(t *testing.T) {
	tests := []struct {
		name     string
		complete ShellCompleteFunc
		want     string
	}{
		{name: "default"},
		{
			name:     "custom function",
			complete: func(_ context.Context, cmd *Command) { fmt.Fprintln(cmd.Root().Writer, "custom") },
			want:     "custom\n",
		},
		{name: "DefaultCompleteWithFlags", complete: DefaultCompleteWithFlags, want: "sub\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{
				EnableShellCompletion: true,
				HideHelp:              true,
				ShellComplete:         tt.complete,
				Commands:              []*Command{{Name: "sub"}},
				Action:                func(context.Context, *Command) error { return errors.New("the action ran") },
			}
			assert.Equal(t, tt.want, mustRun(t, cmd, completionFlag))
		})
	}
}
