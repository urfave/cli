package cli

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// ToFishCompletion creates a fish completion string for the `*Command`
// The function errors if either parsing or writing of the string fails.
func (cmd *Command) ToFishCompletion() (string, error) {
	// The completions of a subcommand are scoped by its lineage, which needs
	// the parent links that are otherwise only set up by Run
	cmd.setupCommandGraph()

	// Add global flags
	completions := prepareFishFlags(cmd.Name, cmd)

	completions = append(completions, prepareFishShellComplete(cmd.Name, cmd)...)

	// Add commands and their flags
	completions = append(
		completions,
		prepareFishCommands(cmd.Name, cmd)...,
	)

	toplevelCommandNames := []string{}
	for _, child := range cmd.Commands {
		toplevelCommandNames = append(toplevelCommandNames, child.Names()...)
	}

	return renderFishCompletion(&fishCommandCompletionTemplate{
		Command:     cmd,
		Completions: completions,
		AllCommands: toplevelCommandNames,
	})
}

type fishCommandCompletionTemplate struct {
	Command     *Command
	Completions []string
	AllCommands []string
}

func prepareFishCommands(binary string, parent *Command) []string {
	commands := parent.Commands
	completions := []string{}
	for _, command := range commands {
		if !command.isHidden() {
			var completion strings.Builder
			fmt.Fprintf(&completion,
				"complete -x -c %s -n '%s' -a '%s'",
				binary,
				fishCommandHelper(binary, parent),
				command.Name,
			)

			if usage := completionUsage(command.Usage); usage != "" {
				fmt.Fprintf(&completion,
					" -d '%s'",
					escapeSingleQuotes(usage))
			}
			completions = append(completions, completion.String())
		}

		completions = append(
			completions,
			prepareFishShellComplete(binary, command, command.Path()[1:]...)...,
		)

		completions = append(
			completions,
			prepareFishFlags(binary, command)...,
		)

		// recursively iterate subcommands
		completions = append(
			completions,
			prepareFishCommands(binary, command)...,
		)
	}

	return completions
}

// fishSplitUsage turns the lines "name:usage" that ShellComplete prints into the
// "name<TAB>usage" that fish reads. A colon in the name is written "\:". \x5c is
// a backslash, which fish would need escaped once for each level of quotes.
const fishSplitUsage = `string replace -r "(?<!\x5c):" \t | string replace -ra "\G([^\t]*?)\x5c:" "\$1:"`

// prepareFishShellComplete returns the rule that asks the program what can
// follow command, which path selects, if the program can answer that.
func prepareFishShellComplete(binary string, command *Command, path ...string) []string {
	// Without EnableShellCompletion, the program prints its help instead, so
	// leave out the default that setup added. Otherwise keep its rule, because
	// the program can still replace the default, for example in Before. Fish
	// lists a command only once, even if another rule offers it too.
	if command.ShellComplete == nil || command.defaultShellComplete && !command.Root().EnableShellCompletion {
		return nil
	}
	return []string{fmt.Sprintf(
		"complete -c %s -n '%s' -xa '(%s %s 2>/dev/null | %s)'",
		binary,
		fishCommandHelper(binary, command),
		strings.Join(append([]string{binary}, path...), " "),
		completionFlag,
		fishSplitUsage,
	)}
}

func prepareFishFlags(binary string, owner *Command) []string {
	flags := owner.VisibleFlags()
	// a subcommand also accepts the persistent flags of its ancestors, which
	// its help lists as global options, unless it skips flag parsing
	if !owner.SkipFlagParsing {
		flags = append(flags, owner.VisiblePersistentFlags()...)
	}
	completions := []string{}
	condition := fishCommandHelper(binary, owner)
	for _, f := range flags {
		// Without an option, the rule would apply to the arguments.
		if len(f.Names()) == 0 {
			continue
		}

		completion := &strings.Builder{}
		fmt.Fprintf(completion,
			"complete -c %s -n '%s'",
			binary,
			condition,
		)

		fishAddFileFlag(f, completion)

		for _, opt := range f.Names() {
			opt = strings.TrimSpace(opt)
			// fish's -s takes a single character and a longer string is read as
			// a group of one-character options, so only a one-character name
			// is a short option. Any other name is a long option.
			if utf8.RuneCountInString(opt) == 1 {
				fmt.Fprintf(completion, " -s %s", opt)
			} else {
				fmt.Fprintf(completion, " -l %s", opt)
			}
		}

		if flag, ok := f.(DocGenerationFlag); ok {
			if flag.TakesValue() {
				completion.WriteString(" -r")
			}

			if usage := flagCompletionUsage(flag); usage != "" {
				fmt.Fprintf(completion,
					" -d '%s'",
					escapeSingleQuotes(usage))
			}
		}

		completions = append(completions, completion.String())
	}

	return completions
}

func fishAddFileFlag(flag Flag, completion *strings.Builder) {
	if f, ok := flag.(interface{ takesFile() bool }); ok && f.takesFile() {
		return
	}
	// -f stops fish from completing file names for the flag's value
	completion.WriteString(" -f")
}

// fishCommandHelper returns the fish condition under which command is the
// active command: its name is on the command line and no child's name is.
// Each child has its own rules, which cover the flags it inherits.
func fishCommandHelper(binary string, command *Command) string {
	lineage := command.Lineage()
	if len(lineage) == 1 {
		return fmt.Sprintf("__fish_%s_no_subcommand", binary)
	}

	// fish can't tell which command a name selected, so leave out a child's
	// name that also selects command or one of its ancestors
	var childNames []string
	for _, child := range command.Commands {
		for _, name := range child.Names() {
			if !slices.ContainsFunc(lineage[:len(lineage)-1], func(c *Command) bool { return c.HasName(name) }) {
				childNames = append(childNames, name)
			}
		}
	}

	condition := commandAncestry(command)
	if len(childNames) > 0 {
		condition += "; and not __fish_seen_subcommand_from " + strings.Join(childNames, " ")
	}
	return condition
}

func commandAncestry(command *Command) string {
	var ancestry []string
	for _, c := range commandChain(command)[1:] {
		ancestry = append(ancestry, "__fish_seen_subcommand_from "+strings.Join(c.Names(), " "))
	}
	return strings.Join(ancestry, "; and ")
}

// escapeSingleQuotes escapes a string for use inside a fish single-quoted
// string, such as a `-d '...'` description. Within single quotes fish only
// recognizes the escape sequences \\ and \', so the backslash must be escaped
// as well as the single quote. Escaping the quote without escaping the
// backslash corrupts any description that contains a backslash, and a trailing
// backslash even leaves the single-quoted string unterminated.
// See https://fishshell.com/docs/current/language.html
func escapeSingleQuotes(input string) string {
	return fishSingleQuoteReplacer.Replace(input)
}

var fishSingleQuoteReplacer = strings.NewReplacer(`\`, `\\`, `'`, `\'`)
