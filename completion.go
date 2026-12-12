//go:build !urfave_cli_no_completion

package cli

import (
	"cmp"
	"context"
	_ "embed"
	"fmt"
	"strings"
)

// completionSupported tells the tests which build they run in.
const completionSupported = true

// completionCommandName is the default for ShellCompletionCommandName.
const completionCommandName = "completion"

// The completion scripts. %[1]s stands for the name of the program and %% for %.
var (
	//go:embed autocomplete/bash_autocomplete
	bashScript string
	//go:embed autocomplete/zsh_autocomplete
	zshScript string
	//go:embed autocomplete/fish_autocomplete
	fishScript string
	//go:embed autocomplete/powershell_autocomplete.ps1
	pwshScript string
)

const completionDescription = `Output shell completion script for bash, zsh, fish, or Powershell.
Source the output to enable completion.

# .bashrc
source <($COMMAND $COMPLETION bash)

# .zshrc
source <($COMMAND $COMPLETION zsh)

# fish
$COMMAND $COMPLETION fish > ~/.config/fish/completions/$COMMAND.fish

# Powershell
Output the script to path/to/autocomplete/$COMMAND.ps1 and run it.
`

// setupCompletion gives cmd the default ShellComplete and, if completion is
// on, the command that prints the completion scripts.
func (cmd *Command) setupCompletion() {
	if cmd.ShellComplete == nil {
		cmd.ShellComplete = DefaultCompleteWithFlags
	}

	configure := cmd.ConfigureShellCompletionCommand
	if configure == nil && (cmd.parent != nil || !cmd.EnableShellCompletion) {
		return
	}
	completionCommand := buildCompletionCommand(cmd.Name, cmp.Or(cmd.ShellCompletionCommandName, completionCommandName))
	tracef("appending completionCommand (cmd=%[1]q)", cmd.Name)
	cmd.appendCommand(completionCommand)
	if configure != nil {
		configure(completionCommand)
		if !completionCommand.Hidden {
			for _, subCmd := range completionCommand.Commands {
				if subCmd.isCompletionCommand {
					subCmd.Hidden = false
				}
			}
		}
	}
}

func buildCompletionCommand(appName, name string) *Command {
	cmd := &Command{
		Name:                name,
		Hidden:              true,
		Usage:               "Output shell completion script for bash, zsh, fish, or Powershell",
		Description:         strings.NewReplacer("$COMMAND", appName, "$COMPLETION", name).Replace(completionDescription),
		isCompletionCommand: true,
		Commands: []*Command{
			buildShellCompletionSubcommand("bash", bashScript, appName),
			buildShellCompletionSubcommand("zsh", zshScript, appName),
			buildShellCompletionSubcommand("fish", fishScript, appName),
			buildShellCompletionSubcommand("pwsh", pwshScript, appName),
		},
	}
	for _, subCmd := range cmd.Commands {
		subCmd.Hidden = true
		subCmd.parent = cmd
	}
	return cmd
}

func buildShellCompletionSubcommand(shell, script, appName string) *Command {
	return &Command{
		Name:                shell,
		Usage:               fmt.Sprintf("Output %s completion script", shell),
		isCompletionCommand: true,
		Action: func(_ context.Context, cmd *Command) error {
			script := strings.NewReplacer("%[1]s", appName, "%%", "%").Replace(script)
			if _, err := cmd.Root().Writer.Write([]byte(script)); err != nil {
				return Exit(err, 1)
			}
			return nil
		},
	}
}
