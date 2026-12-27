package cli

import (
	"bytes"
	"fmt"
	"io"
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

	var w bytes.Buffer
	if err := cmd.writeFishCompletionTemplate(&w); err != nil {
		return "", err
	}
	return w.String(), nil
}

type fishCommandCompletionTemplate struct {
	Command     *Command
	Completions []string
	AllCommands []string
}

func (cmd *Command) writeFishCompletionTemplate(w io.Writer) error {
	// Add global flags
	completions := prepareFishFlags(cmd.Name, cmd)

	if cmd.ShellComplete != nil {
		var completion strings.Builder
		fmt.Fprintf(&completion,
			"complete -c %s -n '%s' -xa '(%s %s 2>/dev/null)'",
			cmd.Name,
			fishCommandHelper(cmd.Name, cmd),
			cmd.Name,
			completionFlag,
		)
		completions = append(completions, completion.String())
	}

	// Add commands and their flags
	completions = append(
		completions,
		prepareFishCommands(cmd.Name, cmd)...,
	)

	toplevelCommandNames := []string{}
	for _, child := range cmd.Commands {
		toplevelCommandNames = append(toplevelCommandNames, child.Names()...)
	}

	return renderFishCompletion(w, &fishCommandCompletionTemplate{
		Command:     cmd,
		Completions: completions,
		AllCommands: toplevelCommandNames,
	})
}

func prepareFishCommands(binary string, parent *Command) []string {
	commands := parent.Commands
	completions := []string{}
	for _, command := range commands {
		if !command.Hidden {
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

		if command.ShellComplete != nil {
			var completion strings.Builder
			var path []string
			lineage := command.Lineage()
			for i := len(lineage) - 2; i >= 0; i-- {
				path = append(path, lineage[i].Name)
			}

			fmt.Fprintf(&completion,
				"complete -c %s -n '%s' -xa '(%s %s %s 2>/dev/null)'",
				binary,
				fishCommandHelper(binary, command),
				binary,
				strings.Join(path, " "),
				completionFlag,
			)
			completions = append(completions, completion.String())
		}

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

func prepareFishFlags(binary string, owner *Command) []string {
	flags := owner.VisibleFlags()
	// a subcommand also accepts the persistent flags of its ancestors, which
	// its help lists as global options, unless it skips flag parsing
	if !owner.SkipFlagParsing {
		for _, fl := range owner.VisiblePersistentFlags() {
			if !hasFlag(flags, fl) {
				flags = append(flags, fl)
			}
		}
	}
	completions := []string{}
	for _, f := range flags {
		// Without an option, the rule would apply to the arguments.
		if len(f.Names()) == 0 {
			continue
		}

		completion := &strings.Builder{}
		fmt.Fprintf(completion,
			"complete -c %s -n '%s'",
			binary,
			fishCommandHelper(binary, owner),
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
	ancestors := command.Lineage()
	for i := len(ancestors) - 2; i >= 0; i-- {
		ancestry = append(
			ancestry,
			fmt.Sprintf(
				"__fish_seen_subcommand_from %s",
				strings.Join(ancestors[i].Names(), " "),
			),
		)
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
