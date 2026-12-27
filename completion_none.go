//go:build urfave_cli_no_completion

package cli

// completionSupported is true unless built with the urfave_cli_no_completion tag.
const completionSupported = false

// buildCompletionCommand is not used with the urfave_cli_no_completion tag.
func buildCompletionCommand(_, _ string) *Command {
	return nil
}
