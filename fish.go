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

	script := &fishCommandCompletionTemplate{
		Command: cmd,
		// The conditions of the completions need this function, whatever
		// FishCompletionTemplate is.
		Completions: []string{fmt.Sprintf(fishSeenSubcommand, cmd.Name, fishValueOptions(cmd))},
	}
	for _, child := range cmd.Commands {
		script.AllCommands = append(script.AllCommands, child.Names()...)
	}
	rule := script.rule(cmd)
	script.addFlags(cmd, rule)
	script.addShellComplete(cmd, rule)
	script.addSubcommands(cmd, rule)
	return renderFishCompletion(script)
}

type fishCommandCompletionTemplate struct {
	Command     *Command
	Completions []string
	AllCommands []string
}

// fishSeenSubcommand is __fish_seen_subcommand_from of fish, but it does not take
// the value of a flag for a subcommand.
const fishSeenSubcommand = `function __fish_%[1]s_seen_subcommand_from --description 'Test if one of the subcommands has been given'
    set -l words (commandline -opc)
    set -l is_value
    for word in $words[2..-1]
        if set -q is_value[1]
            set is_value
        else if contains -- $word%[2]s
            set is_value true
        else if contains -- $word $argv
            return 0
        end
    end
    return 1
end
`

// fishValueOptions returns what flags that take a value look like. Fish doesn't
// know which command an option is for, so a name is left out if it is also one of
// a flag that takes no value.
func fishValueOptions(root *Command) string {
	var withValue, withoutValue []string
	_ = root.Walk(func(cmd *Command) error {
		for _, f := range cmd.allFlags() {
			if isBoolFlag(f) {
				withoutValue = append(withoutValue, f.Names()...)
			} else {
				withValue = append(withValue, f.Names()...)
			}
		}
		return nil
	})
	options := ""
	for i, name := range withValue {
		if !slices.Contains(withoutValue, name) && !slices.Contains(withValue[:i], name) {
			options += " -" + name + " --" + name
		}
	}
	return options
}

// fishSplitUsage turns the lines "name:usage" that ShellComplete prints into the
// "name<TAB>usage" that fish reads. A colon in the name is written "\:". \x5c is
// a backslash, which fish would need escaped once for each level of quotes.
const fishSplitUsage = `string replace -r "(?<!\x5c):" \t | string replace -ra "\G([^\t]*?)\x5c:" "\$1:"`

// rule returns the start of a completion that applies while command is the active
// one: its name is on the command line and no child's name is. Each child has its
// own completions, which cover the flags it inherits.
func (s *fishCommandCompletionTemplate) rule(command *Command) string {
	name := s.Command.Name
	rule := " -c " + name + " -n '"
	if command.parent == nil {
		return rule + "__fish_" + name + "_no_subcommand'"
	}

	seen := "__fish_" + name + "_seen_subcommand_from"
	chain := commandChain(command)[1:]
	for i, c := range chain {
		if i > 0 {
			rule += "; and "
		}
		rule += seen + " " + strings.Join(c.Names(), " ")
	}
	// fish can't tell which command a name selected, so leave out a child's
	// name that also selects command or one of its ancestors
	children := ""
	for _, child := range command.Commands {
		for _, name := range child.Names() {
			if !slices.ContainsFunc(chain, func(c *Command) bool { return c.HasName(name) }) {
				children += " " + name
			}
		}
	}
	if children != "" {
		rule += "; and not " + seen + children
	}
	return rule + "'"
}

func (s *fishCommandCompletionTemplate) add(completion string) {
	s.Completions = append(s.Completions, "complete"+completion)
}

func (s *fishCommandCompletionTemplate) addSubcommands(parent *Command, rule string) {
	for _, command := range parent.Commands {
		if !command.Hidden {
			s.add(" -x" + rule + " -a '" + command.Name + "'" + fishUsage(completionUsage(command.Usage)))
		}
		own := s.rule(command)
		s.addShellComplete(command, own)
		s.addFlags(command, own)
		s.addSubcommands(command, own)
	}
}

// addShellComplete adds the completion that asks the program what can follow
// command, if the program can answer that.
func (s *fishCommandCompletionTemplate) addShellComplete(command *Command, rule string) {
	// Without EnableShellCompletion, the program prints its help instead, so
	// leave out the default that setup added. Otherwise keep its rule, because
	// the program can still replace the default, for example in Before. Fish
	// lists a command only once, even if another rule offers it too.
	if command.ShellComplete == nil || command.defaultShellComplete && !command.Root().EnableShellCompletion {
		return
	}
	line := []string{s.Command.Name}
	if command != s.Command {
		line = append(line, command.Path()[1:]...)
	}
	s.add(rule + " -xa '(" + strings.Join(line, " ") + " " + completionFlag + " 2>/dev/null | " + fishSplitUsage + ")'")
}

func (s *fishCommandCompletionTemplate) addFlags(owner *Command, rule string) {
	flags := owner.VisibleFlags()
	known := owner.allFlags()
	// a subcommand also accepts the persistent flags of its ancestors, which
	// its help lists as global options, unless it skips flag parsing
	if !owner.SkipFlagParsing {
		flags = append(flags, owner.VisiblePersistentFlags()...)
		known = append(known, owner.inheritedFlags(known)...)
	}
	flags = append(flags, visibleFlags(owner.defaultCommandFlags())...)
	known = append(known, owner.defaultCommandFlags()...)
	for i, f := range flags {
		if hasFlag(flags[:i], f) {
			continue
		}
		names := ownNames(known, f, f)
		// Without an option, the rule would apply to the arguments.
		if len(names) == 0 {
			continue
		}

		completion := rule
		if ff, ok := f.(interface{ takesFile() bool }); !ok || !ff.takesFile() {
			// -f stops fish from completing file names for the flag's value
			completion += " -f"
		}
		for _, name := range names {
			name = strings.TrimSpace(name)
			// fish's -s takes a single character and a longer string is read as
			// a group of one-character options, so only a one-character name
			// is a short option. Any other name is a long option.
			option := " -l "
			if utf8.RuneCountInString(name) == 1 {
				option = " -s "
			}
			completion += option + name
		}
		if flag, ok := f.(DocGenerationFlag); ok {
			if flag.TakesValue() {
				completion += " -r"
			}
			completion += fishUsage(flagCompletionUsage(flag))
		}
		s.add(completion)
	}
}

// fishUsage returns the option that describes a completion. Within single quotes
// fish only recognizes the escape sequences \\ and \', so the backslash must be
// escaped as well as the single quote: a trailing one would even leave the string
// unterminated. See https://fishshell.com/docs/current/language.html
func fishUsage(usage string) string {
	if usage == "" {
		return ""
	}
	return " -d '" + fishSingleQuoteReplacer.Replace(usage) + "'"
}

var fishSingleQuoteReplacer = strings.NewReplacer(`\`, `\\`, `'`, `\'`)
