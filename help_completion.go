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
	last := len(osArgs) - 1
	cmd.shellCompletion = cmd.EnableShellCompletion && last >= 0 && osArgs[last] == completionFlag
	if !cmd.shellCompletion {
		return osArgs
	}
	return osArgs[:last]
}

// completesSubcommand reports whether a subcommand has to answer a completion
// request, because the arguments start with its name or have a flag of the
// default command.
func (p *parser) completesSubcommand() bool {
	if len(p.args) == 0 {
		return false
	}
	if p.cmd.Command(p.args[0]) != nil {
		return true
	}
	// The last argument is the word being completed, so an abbreviation or a
	// flag of the default command needs another one after it.
	if slices.ContainsFunc(p.args[:len(p.args)-1], p.isDefaultCommandFlag) {
		return true
	}
	// The default command parses what StopOnNthArg leaves.
	if p.cmd.pastNthArg() && p.cmd.Command(p.cmd.DefaultCommand) != nil {
		return true
	}
	if !p.cmd.PrefixMatchCommands || len(p.args) < 2 {
		return false
	}
	// An ambiguous abbreviation is no error here.
	subCmd, _ := p.firstCommand(p.args[0])
	return subCmd != nil
}

// pastNthArg reports whether StopOnNthArg ended the parsing before the last
// argument, which then is no flag of cmd. A command that did not run has no
// arguments.
func (cmd *Command) pastNthArg() bool {
	return cmd.StopOnNthArg != nil && cmd.parsedArgs != nil && cmd.parsedArgs.Len() > *cmd.StopOnNthArg
}

// complete answers a completion request in place of a normal run. What does not
// parse, the help and version flags and After have no effect on it. If the
// arguments are for a subcommand, that one answers.
func (cmd *Command) complete(ctx context.Context, p *parser) (context.Context, error) {
	// Before and ShellComplete can read the flags, so apply their Sources
	// first, as a normal run does.
	_ = cmd.rereadParentSources()
	_ = cmd.readSources(cmd.allFlags()...)

	if p.completesSubcommand() {
		// A custom matcher can still reject the name.
		if subCmd, _ := cmd.selectSubcommand(p); subCmd != nil {
			return subCmd.run(ctx, cmd.Args().Slice())
		}
	}

	_, _ = cmd.current.validateGiven()
	ctx, err := runBefore(ctx, commandChain(cmd))
	if err != nil {
		return ctx, err
	}

	// Only positional arguments are accepted after a "--", so suggest nothing.
	// The parser leaves that "--" in the arguments, but not one that is the
	// value of a flag. A "--" that is itself the word being completed can still
	// become a flag.
	if n := len(p.args); n > 1 && slices.Contains(p.args[:n-1], "--") {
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
	if r, ok := ctx.Value(runStateKey{}).(*runState); ok {
		args = r.args
	} else if cmd.parent != nil {
		args = cmd.Args().Slice()
	}
	words := &stringSliceArgs{args}
	lastArg := words.Get(words.Len() - 1)
	// os.Args and the arguments passed to Run retain the completion marker,
	// but a child's parsed arguments have already had it removed.
	if lastArg == completionFlag {
		lastArg = words.Get(words.Len() - 2)
	}

	if strings.HasPrefix(lastArg, "-") && lastArg != completionFlag && !cmd.lastArgIsValue {
		if cmd.pastNthArg() {
			return
		}
		tracef("printing flag suggestion for flag[%v] on command %[2]q", lastArg, cmd.Name)
		flags := cmd.allFlags()
		known := flags
		if !cmd.SkipFlagParsing {
			flags = append(flags, cmd.VisiblePersistentFlags()...)
			// Also those that are not suggested: hidden ones, and those that the
			// parser accepted before a Before replaced cmd.Flags.
			known = slices.Concat(known, cmd.inheritedFlags(known), cmd.appliedFlags)
		}
		dcFlags := cmd.defaultCommandFlags()
		printFlagSuggestions(lastArg, append(flags, dcFlags...), append(known, dcFlags...), cmd.Root().Writer)
		// The last argument may be the flag being typed, as in "app --debug<TAB>",
		// or one before the cursor, as in "app --debug <TAB>". The bash, zsh and
		// fish scripts keep only the suggestions that match the word being typed,
		// so after a complete flag, suggest the subcommands too.
		// As in parser.parseFlag, only a single dash starts a group.
		allowGroup := cmd.useShortOptionHandling() && !strings.HasPrefix(lastArg, "--")
		if !isCompleteFlag(lastArg, known, allowGroup) {
			return
		}
	}

	tracef("printing command suggestions on command %[1]q", cmd.Name)
	printCommandSuggestions(cmd.Commands, cmd.Root().Writer)
}

// printFlagSuggestions prints the flags that lastArg can be the start of. known
// holds every flag that the parser accepts, including those not in flags. A name
// means the first of them that has it.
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
			if isHidden(flag) && isCompleteFlag(lastArg, []Flag{flag}, false) {
				continue
			}
			if slices.Contains(flag.Names(), cur) {
				return
			}
		}
	}
	for i, flag := range flags {
		names := ownNames(known, flag, flag)
		// In the same way, a long alias written out is its flag. "--c" can still
		// be the start of "--config", even if "c" is an alias.
		isWrittenOut := utf8.RuneCountInString(cur) > 1 && slices.Contains(names, cur)
		if isHidden(flag) || isWrittenOut || hasFlag(flags[:i], flag) {
			continue
		}

		usage := ""
		if docFlag, ok := flag.(DocGenerationFlag); ok {
			usage = flagCompletionUsage(docFlag)
		}

		for _, name := range completionNames(flag, names, lastArg) {
			if strings.HasPrefix(name, cur) && slices.Contains(names, name) {
				flagCompletion := completionEscapeName(prefixFor(name) + name)
				if usage != "" {
					flagCompletion = fmt.Sprintf("%s:%s", flagCompletion, usage)
				}
				fmt.Fprintln(writer, flagCompletion)
			}
		}
	}
}

// completionNames returns those of names to suggest for flag: the first one, or
// after "--" its first long name, since a short name is written "-v". For a
// BoolWithInverseFlag it also returns the inverse of that name, or after "--"
// only the inverse of its first name if it has no long name. The fish
// completion offers these long names too.
func completionNames(flag Flag, names []string, lastArg string) []string {
	bif, isInverse := flag.(*BoolWithInverseFlag)
	if isInverse {
		// Leave out the inverse names, which are added below.
		n := 0
		for n < len(names) && (names[n] == bif.Name || slices.Contains(bif.Aliases, names[n])) {
			n++
		}
		names = names[:n]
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
	if flag := findFlag(flags, name); flag != nil {
		if hasValue {
			return true
		}
		docFlag, ok := flag.(DocGenerationFlag)
		return ok && !docFlag.TakesValue()
	}
	// As in parser.parseFlag, an exact name takes precedence over a group.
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
	for _, command := range visibleCommands(commands) {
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
