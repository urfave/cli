//go:build !urfave_cli_no_completion

package cli

import (
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompletionCommandSetup(t *testing.T) {
	tests := []struct {
		name string
		cmd  *Command
		want []string
	}{
		{
			name: "EnableShellCompletion",
			cmd:  &Command{EnableShellCompletion: true},
			want: []string{"sub", "help h", "completion", "--help -h"},
		},
		{
			name: "ShellCompletionCommandName",
			cmd:  &Command{EnableShellCompletion: true, ShellCompletionCommandName: "complete"},
			want: []string{"sub", "help h", "complete", "--help -h"},
		},
		{
			name: "ConfigureShellCompletionCommand",
			cmd:  &Command{ConfigureShellCompletionCommand: func(cmd *Command) { cmd.Aliases = []string{"comp"} }},
			want: []string{"sub", "help h", "completion comp", "--help -h"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Only the root command gets a completion command.
			sub := &Command{Name: "sub", EnableShellCompletion: true, Action: noop}
			tt.cmd.Commands = []*Command{sub}
			mustRun(t, tt.cmd, "sub")

			assert.Equal(t, tt.want, commandAndFlagNames(tt.cmd))
			assert.Equal(t, []string{"help h", "--help -h"}, commandAndFlagNames(sub))
		})
	}
}

func TestCompletionCommandHelp(t *testing.T) {
	const completionHelp = `NAME:
   app completion - Output shell completion script for bash, zsh, fish, or Powershell

USAGE:
   app completion [command [command options]]

DESCRIPTION:
   Output shell completion script for bash, zsh, fish, or Powershell.
   Source the output to enable completion.

   # .bashrc
   source <(app completion bash)

   # .zshrc
   source <(app completion zsh)

   # fish
   app completion fish > ~/.config/fish/completions/app.fish

   # Powershell
   Output the script to path/to/autocomplete/app.ps1 and run it.


COMMANDS:
   bash  Output bash completion script
   zsh   Output zsh completion script
   fish  Output fish completion script
   pwsh  Output pwsh completion script

OPTIONS:
   --help, -h  show help
`
	const bashHelp = `NAME:
   app completion bash - Output bash completion script

USAGE:
   app completion bash [options]

OPTIONS:
   --help, -h  show help
`

	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "no shell", args: []string{"completion"}, want: completionHelp},
		{name: "short help flag", args: []string{"completion", "-h"}, want: completionHelp},
		{name: "long help flag", args: []string{"completion", "--help"}, want: completionHelp},
		{name: "short help flag after a shell", args: []string{"completion", "bash", "-h"}, want: bashHelp},
		{name: "long help flag after a shell", args: []string{"completion", "bash", "--help"}, want: bashHelp},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{
				EnableShellCompletion: true,
				// The completion command does not ask for it.
				Flags: []Flag{&StringFlag{Name: "token", Required: true}},
			}
			assert.Equal(t, tt.want, mustRun(t, cmd, tt.args...))
		})
	}
}

func TestCompletionCommandRenamed(t *testing.T) {
	cmd := &Command{EnableShellCompletion: true, ShellCompletionCommandName: "shell-setup"}
	out := mustRun(t, cmd, "shell-setup")

	// The setup instructions use the new name too.
	assert.Contains(t, out, "source <(app shell-setup bash)")
	assert.Contains(t, out, "app shell-setup fish > ~/.config/fish/completions/app.fish")
	assert.NotContains(t, out, "app completion")
}

func TestCompletionCommandUnknown(t *testing.T) {
	t.Run("completion is disabled", func(t *testing.T) {
		codes := captureExit(t)
		_, err := run(t, &Command{}, "completion")
		assert.EqualError(t, err, "No help topic for 'completion'")
		assert.Equal(t, []int{3}, *codes)
	})

	t.Run("unknown shell", func(t *testing.T) {
		codes := captureExit(t)
		_, err := run(t, &Command{EnableShellCompletion: true}, "completion", "tcsh")
		assert.EqualError(t, err, "No help topic for 'tcsh'")
		assert.Equal(t, []int{3}, *codes)
	})
}

func TestCompletionCommandShellOrder(t *testing.T) {
	// Building the subcommands from the shellCompletions map would list them
	// in a random order.
	for range 10 {
		var shells []string
		for _, sub := range buildCompletionCommand("app", "completion").Commands {
			shells = append(shells, sub.Name)
		}
		assert.Equal(t, []string{"bash", "zsh", "fish", "pwsh"}, shells)
	}

	// Each of them has a script.
	assert.ElementsMatch(t, completionShells, slices.Collect(maps.Keys(shellCompletions)))
}

func TestCompletionCommandErrors(t *testing.T) {
	t.Run("the script cannot be rendered", func(t *testing.T) {
		codes := captureExit(t)
		swap(t, &completionShells, []string{"broken"})
		swap(t, &shellCompletions, map[string]renderCompletion{
			"broken": func(*Command, string) (string, error) { return "", errors.New("no script") },
		})

		_, err := run(t, &Command{EnableShellCompletion: true}, "completion", "broken")
		assert.EqualError(t, err, "no script")
		assert.Equal(t, []int{1}, *codes)
	})

	t.Run("the script cannot be written", func(t *testing.T) {
		codes := captureExit(t)
		r, w := io.Pipe()
		require.NoError(t, r.CloseWithError(errors.New("disk full")))

		cmd := &Command{EnableShellCompletion: true, Writer: w}
		err := cmd.Run(t.Context(), []string{"app", "completion", "bash"})
		assert.EqualError(t, err, "disk full")
		assert.Equal(t, []int{1}, *codes)
	})
}

func TestCompletionConfiguredCommand(t *testing.T) {
	cmd := &Command{
		// The configured command prints a script that asks for completions, so
		// they work without EnableShellCompletion.
		ConfigureShellCompletionCommand: func(cmd *Command) { cmd.Hidden = false },
		HideHelpCommand:                 true,
		Commands:                        []*Command{{Name: "hello", Usage: "say hello", Action: failAction}},
	}

	assert.Equal(t,
		"hello:say hello\ncompletion:Output shell completion script for bash, zsh, fish, or Powershell\n",
		mustRun(t, cmd, completionFlag))
	assert.Empty(t, mustRun(t, cmd, "hello", completionFlag))
}

// PrefixMatchCommands counts a hidden command only if no visible one matches.
func TestCompletionCommandPrefixMatch(t *testing.T) {
	newCommand := func() *Command {
		return &Command{
			PrefixMatchCommands:   true,
			EnableShellCompletion: true,
			Commands:              []*Command{{Name: "commit", Action: printArgs}},
		}
	}
	assert.Equal(t, `app commit ["x"]`, mustRun(t, newCommand(), "com", "x"))

	captureExit(t)
	cmd := newCommand()
	cmd.ConfigureShellCompletionCommand = func(cmd *Command) { cmd.Hidden = false }
	_, err := run(t, cmd, "com", "x")
	assert.EqualError(t, err, `Command "com" is ambiguous: it matches commit, completion`)
}

// A shell runs the completion command when it starts, with stdin connected to
// the terminal, so reading arguments from it would block the shell.
func TestCompletionCommandReadArgsFromStdin(t *testing.T) {
	stdin := strings.NewReader("typed later\n")
	out := mustRun(t, &Command{
		EnableShellCompletion: true,
		ReadArgsFromStdin:     true,
		Reader:                stdin,
		Action:                failAction,
	}, "completion", "bash")
	assert.Contains(t, out, "complete -o bashdefault")
	assert.Equal(t, int(stdin.Size()), stdin.Len(), "stdin was read")
}

// A validator for the arguments of the app must not reject the name of the
// shell, or "source <(app completion bash)" loads nothing.
func TestCompletionCommandSkipsArgValidator(t *testing.T) {
	out := mustRun(t, &Command{
		EnableShellCompletion: true,
		ArgValidator:          func(context.Context, *Command) error { return errors.New("expected one file") },
		Action:                failAction,
	}, "completion", "bash")
	assert.Contains(t, out, "complete -o bashdefault")
}
