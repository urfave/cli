package cli

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strings"
	"unicode/utf8"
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

func buildHelpCommand(withAction bool) *Command {
	cmd := &Command{
		Name:        helpName,
		Aliases:     []string{helpAlias},
		Usage:       UsageCommandHelp,
		ArgsUsage:   ArgsUsageCommandHelp,
		HideHelp:    true,
		builtInHelp: true,
	}

	if withAction {
		cmd.Action = helpCommandAction
	}

	return cmd
}

func helpCommandAction(ctx context.Context, cmd *Command) error {
	args := cmd.Args()
	firstArg := args.First()
	helpFromFlag := ctx.Value(helpFlagKey{}) != nil

	tracef("doing help for cmd %[1]q with args %[2]q", cmd.Name, args)

	// helpCommandAction is triggered in several ways:
	//
	//   * the command has no user-defined Action (default action fallback)
	//   * the --help / -h flag was parsed (via cmd.checkHelp())
	//   * the "help" subcommand (or "h" alias) was dispatched
	//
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

	// Case 4. when executing a help command set the context to parent
	// to allow resolution of subsequent args. This will transform
	// $ app help foo
	//     to
	// $ app foo
	// which will then be handled as case 3
	if cmd.parent != nil && cmd.builtInHelp {
		tracef("setting cmd to cmd.parent")
		cmd = cmd.parent
	}

	// Case 4. $ app help foo
	// foo is the command for which help needs to be shown
	if firstArg != "" {
		if !helpFromFlag || cmd.Command(firstArg) != nil {
			// follow the args down as long as they name subcommands
			parent, name := cmd, firstArg
			for _, arg := range args.Tail() {
				child := parent.Command(name)
				if child == nil || child.Command(arg) == nil {
					break
				}
				parent, name = child, arg
			}
			tracef("returning ShowCommandHelp with %[1]q", name)
			return ShowCommandHelp(ctx, parent, name)
		}

		tracef("ignoring positional help argument %[1]q that is not a child command", firstArg)
	}

	// Case 1 & 2
	// Special case when running help on main app itself as opposed to individual
	// commands/subcommands
	if cmd.parent == nil {
		tracef("returning ShowRootCommandHelp")
		_ = ShowRootCommandHelp(cmd)
		return nil
	}

	// Case 3, 5
	if len(cmd.VisibleCommands()) == 0 {
		tracef("running HelpPrinter with command %[1]q", cmd.Name)
		return ShowCommandHelp(ctx, cmd.parent, cmd.Name)
	}

	tracef("running ShowSubcommandHelp")
	return ShowSubcommandHelp(cmd)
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
	tmpl := cmd.CustomRootCommandHelpTemplate
	if tmpl == "" {
		tracef("using RootCommandHelpTemplate")
		tmpl = RootCommandHelpTemplate
	}

	if cmd.ExtraInfo == nil {
		HelpPrinter(cmd.rootWriter(), tmpl, cmd.Root())
		return nil
	}

	tracef("setting ExtraInfo in customAppData")
	customAppData := func() map[string]any {
		return map[string]any{
			"ExtraInfo": cmd.ExtraInfo,
		}
	}
	HelpPrinterCustom(cmd.rootWriter(), tmpl, cmd.Root(), customAppData())

	return nil
}

// DefaultRootCommandComplete prints the list of subcommands as the default completion method.
func DefaultRootCommandComplete(ctx context.Context, cmd *Command) {
	DefaultCompleteWithFlags(ctx, cmd)
}

// DefaultAppComplete is a backward-compatible name for DefaultRootCommandComplete.
var DefaultAppComplete = DefaultRootCommandComplete

func printCommandSuggestions(commands []*Command, writer io.Writer) {
	for _, command := range commands {
		if command.Hidden {
			continue
		}
		name := completionEscapeName(command.Name)
		if usage := completionUsage(command.Usage); len(usage) > 0 {
			_, _ = fmt.Fprintf(writer, "%s:%s\n", name, usage)
		} else {
			_, _ = fmt.Fprintf(writer, "%s\n", name)
		}
	}
}

// completionEscapeName escapes colons in completion token names as "\:" so
// shell completion scripts can distinguish colons inside a name from the
// "token:description" separator (matching zsh's _describe format).
func completionEscapeName(name string) string {
	return strings.ReplaceAll(name, ":", `\:`)
}

// completionUsage returns the first line of usage. The shell completion
// scripts read one suggestion per line, so any further lines of a multiline
// usage would be offered as suggestions of their own.
func completionUsage(usage string) string {
	if i := strings.IndexAny(usage, "\r\n"); i >= 0 {
		return usage[:i]
	}
	return usage
}

// flagCompletionUsage returns the usage of flag for shell completion. As in
// the help output, the backquotes around a placeholder are left out.
func flagCompletionUsage(flag DocGenerationFlag) string {
	_, usage := unquoteUsage(flag.GetUsage())
	return completionUsage(usage)
}

func cliArgContains(flagName string, args []string) bool {
	for name := range strings.SplitSeq(flagName, ",") {
		name = strings.TrimSpace(name)
		count := min(utf8.RuneCountInString(name), 2)
		flag := fmt.Sprintf("%s%s", strings.Repeat("-", count), name)
		if slices.Contains(args, flag) {
			return true
		}
	}
	return false
}

// printFlagSuggestions prints the flags that lastArg can be the start of. known
// holds every flag that the parser accepts, including those not in flags.
func printFlagSuggestions(lastArg string, flags, known []Flag, writer io.Writer) {
	// Trim to handle both "-short" and "--long" flags.
	cur := strings.TrimLeft(lastArg, "-")
	// A short flag written out in full, such as "-c", is that flag and not
	// the start of a long one, so there is nothing to suggest. The scripts send
	// the same request for "-c<TAB>" and "-c <TAB>", so "--config" would also be
	// offered as the value of "-c". A hidden flag that takes no value can't have
	// that problem, so ignore it like the other hidden flags.
	if lastArg == "-"+cur && utf8.RuneCountInString(cur) == 1 {
		for _, flag := range known {
			if vf, ok := flag.(VisibleFlag); ok && !vf.IsVisible() && isCompleteFlag(lastArg, []Flag{flag}, false) {
				continue
			}
			if slices.Contains(flag.Names(), cur) {
				return
			}
		}
	}
	for _, flag := range flags {
		if vf, ok := flag.(VisibleFlag); ok && !vf.IsVisible() {
			continue
		}

		usage := ""
		if docFlag, ok := flag.(DocGenerationFlag); ok {
			usage = flagCompletionUsage(docFlag)
		}

		for _, name := range completionNames(flag, lastArg) {
			// this will get total count utf8 letters in flag name
			// reuse this count to generate single - or -- in flag completion
			count := min(utf8.RuneCountInString(name), 2)
			// match if last argument matches this flag and it is not repeated
			if strings.HasPrefix(name, cur) && cur != name /* && !cliArgContains(name, os.Args)*/ {
				flagCompletion := completionEscapeName(fmt.Sprintf("%s%s", strings.Repeat("-", count), name))
				if usage != "" {
					flagCompletion = fmt.Sprintf("%s:%s", flagCompletion, usage)
				}
				fmt.Fprintln(writer, flagCompletion)
			}
		}
	}
}

// completionNames returns the names to suggest for flag: its first name, or
// after "--" its first long name, since a short name is written "-v". For a
// BoolWithInverseFlag it also returns the inverse of that name, or after "--"
// only the inverse of its first name if it has no long name. The fish
// completion offers these long names too.
func completionNames(flag Flag, lastArg string) []string {
	names := flag.Names()
	bif, isInverse := flag.(*BoolWithInverseFlag)
	if isInverse {
		names = append([]string{bif.Name}, bif.Aliases...)
	}

	if len(names) == 0 {
		return nil
	}
	name := strings.TrimSpace(names[0])
	if strings.HasPrefix(lastArg, "--") && utf8.RuneCountInString(name) == 1 {
		name = ""
		for _, alias := range names[1:] {
			if alias = strings.TrimSpace(alias); utf8.RuneCountInString(alias) > 1 {
				name = alias
				break
			}
		}
		if name == "" {
			// A short flag like -v can still have a long inverse, --no-v.
			if isInverse {
				return []string{bif.inversePrefix() + bif.Name}
			}
			return nil
		}
	}

	if isInverse {
		return []string{name, bif.inversePrefix() + name}
	}
	return []string{name}
}

// isCompleteFlag reports whether arg is a flag that needs nothing more: one
// that takes no value, or one given its value after "=".
func isCompleteFlag(arg string, flags []Flag, allowGroup bool) bool {
	name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
	// Bash sends "--flag=" while the value is still being typed.
	if hasValue && value == "" {
		return false
	}
	for _, flag := range flags {
		if !slices.Contains(flag.Names(), name) {
			continue
		}
		if hasValue {
			return true
		}
		docFlag, ok := flag.(DocGenerationFlag)
		return ok && !docFlag.TakesValue()
	}
	// As in parseFlags, an exact name takes precedence over a group.
	if !allowGroup || utf8.RuneCountInString(name) < 2 {
		return false
	}
	for i, r := range name {
		part := string(r)
		if hasValue && i+len(part) == len(name) {
			part += "=" + value
		}
		if !isCompleteFlag(part, flags, false) {
			return false
		}
	}
	return true
}

func DefaultCompleteWithFlags(ctx context.Context, cmd *Command) {
	if cmd == nil {
		return
	}

	args := os.Args
	if runArgs, ok := ctx.Value(runArgsKey{}).([]string); ok {
		args = runArgs
		tracef("running default complete with Run arguments[%v]", args)
	} else if cmd.parent != nil {
		args = cmd.Args().Slice()
		tracef("running default complete with flags[%v] on command %[2]q", args, cmd.Name)
	} else {
		tracef("running default complete with os.Args flags[%v]", args)
	}
	argsLen := len(args)
	lastArg := ""
	// os.Args and the arguments passed to Run retain the completion marker,
	// but a child's parsed arguments have already had it removed.
	if argsLen > 0 {
		lastArg = args[argsLen-1]
		if lastArg == completionFlag && argsLen > 1 {
			lastArg = args[argsLen-2]
		}
	}

	if lastArg == completionFlag {
		lastArg = ""
	}

	if strings.HasPrefix(lastArg, "-") {
		tracef("printing flag suggestion for flag[%v] on command %[2]q", lastArg, cmd.Name)
		flags := cmd.allFlags()
		known := flags
		if !cmd.SkipFlagParsing {
			for _, fl := range cmd.VisiblePersistentFlags() {
				if !hasFlag(flags, fl) {
					flags = append(flags, fl)
				}
			}
			// The parser also accepts persistent flags that are not suggested:
			// hidden ones, and those with a name taken by a nearer flag.
			known = slices.Concat(flags, cmd.appliedFlags)
		}
		printFlagSuggestions(lastArg, flags, known, cmd.Root().Writer)
		// The last argument may be the flag being typed, as in "app --debug<TAB>",
		// or one before the cursor, as in "app --debug <TAB>". The bash, zsh and
		// fish scripts keep only the suggestions that match the word being typed,
		// so after a complete flag, suggest the subcommands too.
		// As in parseFlags, only a single dash starts a group.
		allowGroup := cmd.useShortOptionHandling() && !strings.HasPrefix(lastArg, "--")
		if !isCompleteFlag(lastArg, known, allowGroup) {
			return
		}
	}

	tracef("printing command suggestions on command %[1]q", cmd.Name)
	printCommandSuggestions(cmd.Commands, cmd.Root().Writer)
}

// ShowCommandHelpAndExit exits with code after showing help via ShowCommandHelp.
func ShowCommandHelpAndExit(ctx context.Context, cmd *Command, command string, code int) {
	_ = ShowCommandHelp(ctx, cmd, command)
	OsExiter(code)
}

// DefaultShowCommandHelp is the default implementation of ShowCommandHelp.
func DefaultShowCommandHelp(ctx context.Context, cmd *Command, commandName string) error {
	for _, subCmd := range cmd.Commands {
		if !subCmd.HasName(commandName) {
			continue
		}

		tmpl := subCmd.CustomHelpTemplate
		if tmpl == "" {
			if len(subCmd.VisibleCommands()) == 0 {
				tracef("using CommandHelpTemplate")
				tmpl = CommandHelpTemplate
			} else {
				tracef("using SubcommandHelpTemplate")
				tmpl = SubcommandHelpTemplate
			}
		}

		tracef("running HelpPrinter")
		HelpPrinter(cmd.rootWriter(), tmpl, subCmd)

		tracef("returning nil after printing help")
		return nil
	}

	tracef("no matching command found")

	commandNotFound := findCommandNotFound(cmd)
	if commandNotFound == nil {
		errMsg := fmt.Sprintf("No help topic for '%v'", commandName)

		if cmd.suggestEnabled() {
			// Hidden commands must not be suggested, as in shell completion.
			var commands []*Command
			for _, subCmd := range cmd.Commands {
				if !subCmd.Hidden {
					commands = append(commands, subCmd)
				}
			}
			// SuggestCommand returns a bare command name, so word the hint
			// the same way suggestFlagFromError does for flags.
			if suggestion := SuggestCommand(commands, commandName); suggestion != "" {
				errMsg += ". " + fmt.Sprintf(SuggestDidYouMeanTemplate, suggestion)
			}
		}

		tracef("exiting 3 with errMsg %[1]q", errMsg)
		return Exit(errMsg, 3)
	}

	tracef("running CommandNotFound func for %[1]q", commandName)
	commandNotFound(ctx, cmd, commandName)

	return nil
}

// ShowSubcommandHelpAndExit prints help for the given subcommand via ShowSubcommandHelp and exits with exit code.
func ShowSubcommandHelpAndExit(cmd *Command, exitCode int) {
	_ = ShowSubcommandHelp(cmd)
	OsExiter(exitCode)
}

// DefaultShowSubcommandHelp is the default implementation of ShowSubcommandHelp.
func DefaultShowSubcommandHelp(cmd *Command) error {
	tmpl := cmd.CustomHelpTemplate
	if tmpl == "" {
		tmpl = SubcommandHelpTemplate
	}

	HelpPrinter(cmd.rootWriter(), tmpl, cmd)
	return nil
}

// ShowVersion prints the version number of the root Command.
func ShowVersion(cmd *Command) {
	tracef("showing version via VersionPrinter (cmd=%[1]q)", cmd.Name)
	VersionPrinter(cmd)
}

// DefaultPrintVersion is the default implementation of VersionPrinter.
func DefaultPrintVersion(cmd *Command) {
	_, _ = fmt.Fprintf(cmd.rootWriter(), "%v version %v\n", cmd.Name, cmd.Version)
}

func handleTemplateError(err error) {
	if err != nil {
		tracef("error encountered during template parse: %[1]v", err)
		// If the writer is closed, t.Execute will fail, and there's nothing
		// we can do to recover.
		if os.Getenv("CLI_TEMPLATE_ERROR_DEBUG") != "" {
			_, _ = fmt.Fprintf(ErrWriter, "CLI TEMPLATE ERROR: %#v\n", err)
		}
		return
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

func checkVersion(cmd *Command) bool {
	if cmd.versionFlag == nil || !cmd.versionFlag.IsSet() {
		return false
	}
	// --version=false does not ask for the version, as --help=false does
	// not ask for help. A custom VersionFlag need not be a bool flag.
	v, isBool := cmd.versionFlag.Get().(bool)
	return !isBool || v
}

func checkShellCompleteFlag(c *Command, arguments []string) (bool, []string) {
	if (c.parent == nil && !c.EnableShellCompletion) || (c.parent != nil && !c.Root().shellCompletion) {
		return false, arguments
	}

	if len(arguments) == 0 {
		return false, arguments
	}

	pos := len(arguments) - 1
	lastArg := arguments[pos]

	if lastArg != completionFlag {
		return false, arguments
	}

	// If the token being completed is preceded by a "--", only positional
	// arguments are accepted after it, so nothing will be suggested.
	// https://unix.stackexchange.com/a/11382
	// Note: The token being completed is at position pos-1 (immediately before completionFlag).
	// A "--" at exactly that position is the token being completed, not a
	// separator, so completing "--" itself still suggests flags.
	// The request is still recognized as a completion so that the command
	// action is never executed (https://github.com/urfave/cli/issues/1993).
	if pos >= 1 && slices.Contains(arguments[:pos-1], "--") {
		c.shellCompletionPastDoubleDash = true
	}

	return true, arguments[:pos]
}

func shouldRunCompletion(cmd *Command) bool {
	tracef("checking completions on command %[1]q", cmd.Name)

	if !cmd.Root().shellCompletion {
		tracef("completion not enabled skipping %[1]q", cmd.Name)
		return false
	}

	if argsArguments := cmd.Args(); argsArguments.Present() {
		name := argsArguments.First()
		if cmd := cmd.Command(name); cmd != nil {
			// let the command handle the completion
			return false
		}
	}

	tracef("no subcommand found for completion %[1]q", cmd.Name)
	return true
}

func runCompletion(ctx context.Context, cmd *Command) (context.Context, error) {
	ctx, err := runBefore(ctx, commandChain(cmd))
	if err != nil {
		return ctx, err
	}

	// Nothing is suggested past a "--": after it, only positional arguments
	// are accepted. The request is still treated as a completion so that the
	// command action is never executed (https://github.com/urfave/cli/issues/1993).
	if cmd.Root().shellCompletionPastDoubleDash {
		tracef("completion requested past double dash; suggesting nothing (cmd=%[1]q)", cmd.Name)
		return ctx, nil
	}
	if cmd.ShellComplete != nil {
		tracef("running shell completion func for command %[1]q", cmd.Name)
		cmd.ShellComplete(ctx, cmd)
	}
	return ctx, nil
}

func subtract(a, b int) int {
	return a - b
}

func indent(spaces int, v string) string {
	pad := strings.Repeat(" ", spaces)
	return pad + strings.ReplaceAll(v, "\n", "\n"+pad)
}

func nindent(spaces int, v string) string {
	return "\n" + indent(spaces, v)
}

func wrap(input string, offset int, wrapAt int) string {
	var ss []string

	lines := strings.Split(input, "\n")

	padding := strings.Repeat(" ", offset)

	for i, line := range lines {
		if line == "" {
			ss = append(ss, line)
		} else {
			wrapped := wrapLine(line, offset, wrapAt, padding)
			if i == 0 {
				ss = append(ss, wrapped)
			} else {
				ss = append(ss, padding+wrapped)
			}

		}
	}

	return strings.Join(ss, "\n")
}

// hangingIndent indents every line of input after the first one, without
// wrapping long lines.
func hangingIndent(input string, offset int) string {
	return wrap(input, offset, math.MaxInt)
}

func wrapLine(input string, offset int, wrapAt int, padding string) string {
	lineWidth := wrapAt - offset

	// Like offset, count runes rather than bytes.
	if lineWidth <= 0 || utf8.RuneCountInString(input) <= lineWidth {
		return input
	}

	words := strings.Fields(input)
	if len(words) == 0 {
		return input
	}

	var wrapped strings.Builder
	wrapped.WriteString(words[0])
	spaceLeft := lineWidth - utf8.RuneCountInString(words[0])
	for _, word := range words[1:] {
		width := utf8.RuneCountInString(word)
		if width+1 > spaceLeft {
			wrapped.WriteString("\n" + padding + word)
			spaceLeft = lineWidth - width
		} else {
			wrapped.WriteString(" " + word)
			spaceLeft -= 1 + width
		}
	}

	return wrapped.String()
}

// offset counts runes, not bytes, the same way the tabwriter that aligns
// the help output does.
func offset(input string, fixed int) int {
	return utf8.RuneCountInString(input) + fixed
}

// this function tries to find the max width of the names column
// so say we have the following rows for help
//
//	foo1, foo2, foo3  some string here
//	bar1, b2 some other string here
//
// We want to offset the 2nd row usage by some amount so that everything
// is aligned
//
//	foo1, foo2, foo3  some string here
//	bar1, b2          some other string here
//
// to find that offset we find the length of all the rows and use the max
// to calculate the offset
func offsetCommands(cmds []*Command, fixed int) int {
	max := 0
	for _, cmd := range cmds {
		if n := utf8.RuneCountInString(strings.Join(cmd.Names(), ", ")); n > max {
			max = n
		}
	}
	return max + fixed
}
