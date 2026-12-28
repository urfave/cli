//go:build urfave_cli_no_completion

package cli

// completionSupported tells the tests which build they run in.
const completionSupported = false

func (cmd *Command) setupCompletion() {}
