package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode/utf8"
)

// The completion scripts run the program with completionFlag as its last
// argument to ask what can come next. The code here answers that. It is in every
// build, because a program can have its own script and ShellComplete function.

// completing reports whether this run is a completion request.
func (cmd *Command) completing() bool {
	return cmd.Root().shellCompletion
}

// takeCompletionFlag removes the flag that the completion scripts add as the
// last argument, and records whether this run of the root command is a
// completion request. A script always adds it at the end, maybe after a flag
// that still needs its value, so the parser can't be the one to find it.
func (cmd *Command) takeCompletionFlag(osArgs []string) []string {
	cmd.shellCompletion = false
	cmd.shellCompletionPastDoubleDash = false

	last := len(osArgs) - 1
	if !cmd.EnableShellCompletion || last < 0 || osArgs[last] != completionFlag {
		return osArgs
	}
	cmd.shellCompletion = true

	// If the token being completed, which is the one before the flag, is
	// preceded by a "--", only positional arguments are accepted after it, so
	// nothing will be suggested.
	// https://unix.stackexchange.com/a/11382
	// A "--" that is itself the token being completed is no separator, so
	// completing "--" still suggests flags.
	// The request is still recognized as a completion so that the command
	// action is never executed (https://github.com/urfave/cli/issues/1993).
	if last >= 1 && slices.Contains(osArgs[:last-1], "--") {
		cmd.shellCompletionPastDoubleDash = true
	}
	return osArgs[:last]
}

func shouldRunCompletion(cmd *Command) bool {
	if !cmd.completing() {
		return false
	}

	if argsArguments := cmd.Args(); argsArguments.Present() {
		name := argsArguments.First()
		if cmd := cmd.Command(name); cmd != nil {
			// let the command handle the completion
			return false
		}
	}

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
		return ctx, nil
	}
	if cmd.ShellComplete != nil {
		tracef("running shell completion func for command %[1]q", cmd.Name)
		cmd.ShellComplete(ctx, cmd)
	}
	return ctx, nil
}

// DefaultRootCommandComplete prints the list of subcommands as the default completion method.
func DefaultRootCommandComplete(ctx context.Context, cmd *Command) {
	DefaultCompleteWithFlags(ctx, cmd)
}

// DefaultAppComplete is a backward-compatible name for DefaultRootCommandComplete.
var DefaultAppComplete = DefaultRootCommandComplete

func DefaultCompleteWithFlags(ctx context.Context, cmd *Command) {
	if cmd == nil {
		return
	}

	args := os.Args
	if runArgs, ok := ctx.Value(runArgsKey{}).([]string); ok {
		args = runArgs
	} else if cmd.parent != nil {
		args = cmd.Args().Slice()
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
