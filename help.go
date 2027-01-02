package cli

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"slices"
)

const (
	helpName  = "help"
	helpAlias = "h"
)

// HelpPrinterFunc prints help for the Command.
type HelpPrinterFunc func(w io.Writer, templ string, data any)

// Prints help for the Command with custom template function.
type HelpPrinterCustomFunc func(w io.Writer, templ string, data any, customFunc map[string]any)

// HelpPrinter is a function that writes the help output. If not set explicitly,
// this calls HelpPrinterCustom with the default template functions, and with
// ExtraInfo if the Command sets it.
//
// If custom logic for printing help is required, this function can be
// overridden. If the ExtraInfo field is defined on the root Command, this
// function should not be modified, as HelpPrinterCustom will be used directly
// in order to capture the extra information.
var HelpPrinter HelpPrinterFunc = DefaultPrintHelp

// HelpPrinterCustom is a function that writes the help output. It is used as
// the default implementation of HelpPrinter, and may be called directly if
// the ExtraInfo field is set on the root Command.
//
// In the default implementation, if the customFuncs argument contains a
// "wrapAt" key, which is a function which takes no arguments and returns
// an int, this int value will be used to produce a "wrap" function used
// by the default template to wrap long lines.
var HelpPrinterCustom HelpPrinterCustomFunc = DefaultPrintHelpCustom

// VersionPrinter prints the version for the root Command.
var VersionPrinter = DefaultPrintVersion

// ShowRootCommandHelp is an action that displays help for the root command.
var ShowRootCommandHelp = DefaultShowRootCommandHelp

// ShowAppHelp is a backward-compatible name for ShowRootCommandHelp.
var ShowAppHelp = ShowRootCommandHelp

// ShowCommandHelp prints help for the given command
var ShowCommandHelp = DefaultShowCommandHelp

// ShowSubcommandHelp prints help for the given subcommand
var ShowSubcommandHelp = DefaultShowSubcommandHelp

// UsageCommandHelp is the text to override the USAGE section of the help command
var UsageCommandHelp = "Shows a list of commands or help for one command"

// ArgsUsageCommandHelp is a short description of the arguments of the help command
var ArgsUsageCommandHelp = "[command]"

func buildHelpCommand() *Command {
	return &Command{
		Name:        helpName,
		Aliases:     []string{helpAlias},
		Usage:       UsageCommandHelp,
		ArgsUsage:   ArgsUsageCommandHelp,
		HideHelp:    true,
		Action:      helpCommandAction,
		builtInHelp: true,
	}
}

// showHelp prints the help of cmd, wherever it is in the graph.
func (cmd *Command) showHelp(ctx context.Context) error {
	switch {
	case cmd.parent == nil:
		_ = ShowRootCommandHelp(cmd)
	case slices.Contains(cmd.parent.Commands, cmd):
		return ShowCommandHelp(ctx, cmd.parent, cmd.Name)
	default:
		// An action ran cmd with its context, so the parent can't look it up.
		printCommandHelp(cmd)
	}
	return nil
}

// printCommandHelp prints the help of cmd, which is not the root command.
func printCommandHelp(cmd *Command) {
	tmpl := SubcommandHelpTemplate
	if len(cmd.VisibleCommands()) == 0 {
		tmpl = CommandHelpTemplate
	}
	cmd.printHelp(tmpl)
}

// printHelp prints the help of cmd, which is not the root command, with tmpl or
// its own template.
func (cmd *Command) printHelp(tmpl string) {
	inherited := cmd.useSeparatorsInHelp()
	cmd.helpFlags = &inherited
	HelpPrinter(cmd.rootWriter(), cmp.Or(cmd.CustomHelpTemplate, tmpl), cmd)
	cmd.helpFlags = nil
}

// useSeparatorsInHelp makes the help of the flags that cmd accepts show its
// separators. An ancestor that defines a map flag can have another one. It
// returns the flags that cmd inherits.
func (cmd *Command) useSeparatorsInHelp() []Flag {
	own := cmd.allFlags()
	inherited := cmd.inheritedFlags(own)
	cmd.useSeparators(own...)
	cmd.useSeparators(inherited...)
	return inherited
}

// helpCommandAction is the Action of the help command, and of a command that has
// none of its own.
func helpCommandAction(ctx context.Context, cmd *Command) error {
	return cmd.showRequestedHelp(ctx, false)
}

// showRequestedHelp shows the help that the arguments of cmd ask for. fromFlag
// says whether that is because of the help flag.
func (cmd *Command) showRequestedHelp(ctx context.Context, fromFlag bool) error {
	args := cmd.Args().Slice()
	tracef("doing help for cmd %[1]q with args %[2]q", cmd.Name, args)

	// Possible invocations:
	//
	//   $ app                  # default action; show root help
	//   $ app --help / -h      # flag; show root help (ignores subsequent args)
	//   $ app help / h         # subcommand; show root help
	//   $ app help / h foo     # subcommand; show help for subcommand "foo"
	//   $ app help / h foo bar # subcommand; show help for foo's subcommand "bar"
	//   $ app --help / -h foo  # flag; show help for subcommand "foo" if it
	//                          # matches a child command; otherwise ignore it
	//   $ app foo --help / -h  # flag on subcommand; show help for "foo"
	//   $ app foo help / h     # subcommand on subcommand; show help for "foo"
	//   $ app foo (no action)  # default action on subcommand; show help for "foo"

	// The help command shows the help of the command it belongs to, and its
	// arguments name subcommands of that one.
	if cmd.parent != nil && cmd.builtInHelp {
		cmd = cmd.parent
	}

	// "app help foo" and "app --help foo"
	if len(args) > 0 && args[0] != "" {
		child, err := cmd.matchCommand(args[0])
		switch {
		case child != nil:
			return showTopicHelp(ctx, cmd, child, args, fromFlag)
		case fromFlag:
			// not a command, so ignore it
		case err != nil:
			return err
		default:
			return ShowCommandHelp(ctx, cmd, args[0])
		}
	}

	if cmd.parent != nil && len(cmd.VisibleCommands()) > 0 {
		return ShowSubcommandHelp(cmd)
	}

	return cmd.showHelp(ctx)
}

// showTopicHelp shows the help of topic, the subcommand of cmd that args[0]
// names, or of the deepest subcommand that the arguments after it name.
func showTopicHelp(ctx context.Context, cmd, topic *Command, args []string, fromFlag bool) error {
	name := args[0]
	for _, arg := range args[1:] {
		parent := topic
		if fromFlag && topic.builtInHelp {
			parent = cmd // "app --help help foo" is the same as "app help foo"
		}
		next, _ := parent.matchCommand(arg)
		if next == nil {
			break
		}
		cmd, topic, name = parent, next, arg
	}
	if !topic.HasName(name) { // an abbreviation
		name = topic.Name
	}
	return ShowCommandHelp(ctx, cmd, name)
}

// ShowRootCommandHelpAndExit prints the list of subcommands and exits with exit code.
func ShowRootCommandHelpAndExit(cmd *Command, exitCode int) {
	_ = ShowRootCommandHelp(cmd)
	OsExiter(exitCode)
}

// ShowAppHelpAndExit is a backward-compatible name for ShowRootCommandHelp.
var ShowAppHelpAndExit = ShowRootCommandHelpAndExit

// DefaultShowRootCommandHelp is the default implementation of ShowRootCommandHelp.
func DefaultShowRootCommandHelp(cmd *Command) error {
	tmpl := cmp.Or(cmd.CustomRootCommandHelpTemplate, RootCommandHelpTemplate)
	cmd.Root().useSeparatorsInHelp()
	if cmd.ExtraInfo == nil {
		HelpPrinter(cmd.rootWriter(), tmpl, cmd.Root())
		return nil
	}

	HelpPrinterCustom(cmd.rootWriter(), tmpl, cmd.Root(), map[string]any{"ExtraInfo": cmd.ExtraInfo})
	return nil
}

// ShowCommandHelpAndExit exits with code after showing help via ShowCommandHelp.
func ShowCommandHelpAndExit(ctx context.Context, cmd *Command, command string, code int) {
	_ = ShowCommandHelp(ctx, cmd, command)
	OsExiter(code)
}

// DefaultShowCommandHelp is the default implementation of ShowCommandHelp.
func DefaultShowCommandHelp(ctx context.Context, cmd *Command, commandName string) error {
	if subCmd := cmd.Command(commandName); subCmd != nil {
		printCommandHelp(subCmd)
		return nil
	}

	if commandNotFound := cmd.commandNotFound(); commandNotFound != nil {
		commandNotFound(ctx, cmd, commandName)
		return nil
	}

	errMsg := fmt.Sprintf("No help topic for '%v'", commandName)
	if cmd.suggestEnabled() {
		// Hidden commands must not be suggested, as in shell completion.
		// SuggestCommand returns a bare command name, so word the hint
		// the same way flagSuggestion does for flags.
		if suggestion := SuggestCommand(visibleCommands(cmd.Commands), commandName); suggestion != "" {
			errMsg += ". " + fmt.Sprintf(SuggestDidYouMeanTemplate, suggestion)
		}
	}
	return Exit(errMsg, 3)
}

// ShowSubcommandHelpAndExit prints help for the given subcommand via ShowSubcommandHelp and exits with exit code.
func ShowSubcommandHelpAndExit(cmd *Command, exitCode int) {
	_ = ShowSubcommandHelp(cmd)
	OsExiter(exitCode)
}

// DefaultShowSubcommandHelp is the default implementation of ShowSubcommandHelp.
func DefaultShowSubcommandHelp(cmd *Command) error {
	cmd.printHelp(SubcommandHelpTemplate)
	return nil
}

// ShowVersion prints the version number of the root Command.
func ShowVersion(cmd *Command) {
	VersionPrinter(cmd)
}

// DefaultPrintVersion is the default implementation of VersionPrinter.
func DefaultPrintVersion(cmd *Command) {
	// The action of a subcommand can call this. A command that an action runs
	// has a parent too, but can have its own version.
	if cmd.Version == "" {
		cmd = cmd.Root()
	}
	_, _ = fmt.Fprintf(cmd.rootWriter(), "%v version %v\n", cmd.Name, cmd.Version)
}

func handleTemplateError(err error) {
	// If the writer is closed, t.Execute will fail, and there's nothing
	// we can do to recover.
	if err != nil && os.Getenv("CLI_TEMPLATE_ERROR_DEBUG") != "" {
		_, _ = fmt.Fprintf(ErrWriter, "CLI TEMPLATE ERROR: %#v\n", err)
	}
}

// DefaultPrintHelp is the default implementation of HelpPrinter.
func DefaultPrintHelp(out io.Writer, templ string, data any) {
	var customFuncs map[string]any
	if cmd, ok := data.(*Command); ok && cmd.ExtraInfo != nil {
		customFuncs = map[string]any{"ExtraInfo": cmd.ExtraInfo}
	}
	HelpPrinterCustom(out, templ, data, customFuncs)
}

// checkVersion reports whether the version flag asks for the version. Only a
// command that is set up as a root has that flag, until the caller replaces
// cmd.Flags.
func (cmd *Command) checkVersion() bool {
	if cmd.HideVersion || !hasFlag(cmd.appliedFlags, cmd.versionFlag) || !cmd.versionFlag.IsSet() {
		return false
	}
	// --version=false does not ask for the version, as --help=false does
	// not ask for help. A custom VersionFlag need not be a bool flag.
	v, isBool := cmd.versionFlag.Get().(bool)
	return !isBool || v
}
