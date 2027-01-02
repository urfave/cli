package cli

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// undefinedFlagError reports a flag that the command does not have.
type undefinedFlagError string

func (name undefinedFlagError) Error() string {
	return "flag provided but not defined: -" + string(name)
}

// parser sets the flags of one command from its arguments, and finds out which
// arguments are left for the command or belong to a subcommand.
type parser struct {
	cmd *Command
	// the arguments that are not parsed yet
	rest []string
	// the arguments that are no flags of cmd
	args []string
	// flags CollectUnknownFlags kept, as given
	unknownFlags []string

	// whether the last argument is the value of the flag before it
	lastIsValue bool

	// what firstCommand returns, once it is known
	first    *Command
	firstErr error
	hasFirst bool
}

// firstCommand returns the subcommand that the first argument selects. Parsing
// and dispatch may both need it, and a custom matcher should see that argument
// only once.
func (p *parser) firstCommand(name string) (*Command, error) {
	if !p.hasFirst {
		p.first, p.firstErr = p.cmd.findCommand(name)
		p.hasFirst = true
	}
	return p.first, p.firstErr
}

// parse parses arguments until none are left, or until the rest is not for this
// parser. An error leaves the arguments before the wrong one in p.args.
func (p *parser) parse() error {
	tracef("parsing flags from arguments %[1]q (cmd=%[2]q)", p.rest, p.cmd.Name)

	for len(p.rest) > 0 {
		// The trimmed copy only classifies the argument. The action receives
		// the argument itself, byte for byte.
		token := strings.TrimSpace(p.rest[0])
		switch n := p.cmd.StopOnNthArg; {
		case n != nil && len(p.args) == *n:
			// This comes before anything else, so that an empty argument or
			// "--" after the Nth argument is passed through as is.
			p.keepRest()
		case token == "" || token == "-":
			p.keep()
		case token == "--":
			p.keepTerminated()
		case p.isFlag(token):
			if err := p.parseFlag(token); err != nil {
				return err
			}
		case p.isDefaultCommandFlag(token) || p.selectsCommand():
			p.keepRest()
		default:
			p.keep()
		}
	}

	tracef("parsed positional arguments %[1]q (cmd=%[2]q)", p.args, p.cmd.Name)
	return nil
}

// keep takes the next argument as a positional argument.
func (p *parser) keep() {
	p.args = append(p.args, p.rest[0])
	p.rest = p.rest[1:]
}

// keepRest ends the parsing. It leaves the next argument and all after it to
// somebody else: the subcommand, the default command, the action, or shell
// completion, which needs an incomplete flag as the last argument to suggest
// something for it.
func (p *parser) keepRest() {
	p.args = append(p.args, p.rest...)
	p.rest = nil
}

// keepTerminated takes the arguments after a "--", which are no flags.
func (p *parser) keepTerminated() {
	cmd := p.cmd
	// The default command parses these arguments again, so it needs the "--"
	// too, unless they start with the name of a subcommand to run instead.
	keepTerminator := cmd.DefaultCommand != "" && cmd.Command(cmd.DefaultCommand) != nil
	if len(p.args) == 0 && len(p.rest) > 1 {
		// Resolve the name the way the dispatch does, which also reports an
		// ambiguous prefix.
		if subCmd, err := cmd.findCommand(p.rest[1]); subCmd != nil || err != nil {
			keepTerminator = false
		}
	}
	// Completion has to tell "--" itself from an argument after it.
	if keepTerminator || cmd.completing() {
		p.args = append(p.args, "--")
	}
	p.rest = p.rest[1:]
	p.keepRest()
}

// isFlag reports whether the token is a flag, defined or not. A single dash
// before something other than a letter, as in a negative number, starts a flag
// only if cmd has one with that name.
func (p *parser) isFlag(token string) bool {
	if token[0] != '-' {
		return false
	}
	first, _ := utf8.DecodeRuneInString(token[1:])
	return first == '-' || unicode.IsLetter(first) ||
		startsWithFlag(p.cmd.appliedFlags, token[1:], p.cmd.useShortOptionHandling())
}

// isDefaultCommandFlag reports whether the token, which is no flag of cmd, is
// one of the default command.
func (p *parser) isDefaultCommandFlag(token string) bool {
	arg, isFlag := strings.CutPrefix(token, "-")
	if !isFlag || p.cmd.DefaultCommand == "" {
		return false
	}
	dc := p.cmd.Command(p.cmd.DefaultCommand)
	if dc == nil {
		return false
	}
	arg, isLong := strings.CutPrefix(arg, "-")
	return startsWithFlag(dc.allFlags(), arg, !isLong && dc.useShortOptionHandling())
}

// startsWithFlag reports whether an argument, given without its dashes, names
// one of the flags. With short option handling, a group such as "-46" names a
// flag when its first flag does.
func startsWithFlag(flags []Flag, arg string, shortOptionHandling bool) bool {
	name, _, _ := strings.Cut(arg, "=")
	first, _ := utf8.DecodeRuneInString(arg)
	return findFlag(flags, name) != nil ||
		shortOptionHandling && findFlag(flags, string(first)) != nil
}

// parseFlag sets the flag that the token names, or each flag of a group.
func (p *parser) parseFlag(token string) error {
	cmd := p.cmd
	name, isLong := strings.CutPrefix(token[1:], "-")
	name, _, hasValue := strings.Cut(name, "=")
	// Whether to trim the value is up to the flag.
	_, value, _ := strings.Cut(p.rest[0], "=")
	shortOptionHandling := !isLong && cmd.useShortOptionHandling()
	tracef("parsing flag %[1]q (shortOptionHandling=%[2]v)", name, shortOptionHandling)

	// An exact name wins over a group.
	names := []string{name}
	isGroup := shortOptionHandling && findFlag(cmd.appliedFlags, name) == nil
	if isGroup {
		names = nil
		for _, r := range name {
			names = append(names, string(r))
		}
	}

	// Every flag of a group has to exist before any of them is set. Otherwise
	// the error for a group with an undefined flag would depend on the others.
	flags := make([]Flag, len(names))
	for i, n := range names {
		if flags[i] = findFlag(cmd.appliedFlags, n); flags[i] != nil {
			continue
		}
		if cmd.completing() || i == 0 && cmd.DefaultCommand != "" {
			p.keepRest()
			return nil
		}
		if cmd.CollectUnknownFlags {
			// The token is kept whole, including a short group. Nothing in the
			// group is set, and the next argument stays an argument: an unknown
			// flag has no type, so it cannot take a separate value.
			p.unknownFlags = append(p.unknownFlags, p.rest[0])
			p.rest = p.rest[1:]
			return nil
		}
		return undefinedFlagError(name)
	}

	for i, n := range names {
		f := flags[i]
		isLast := i == len(names)-1
		v := "true"
		switch {
		case isLast && hasValue:
			// An explicit "=" with nothing after it is an empty value.
			v = value
		case isBoolFlag(f):
		case isLast && len(p.rest) > 1:
			v = p.rest[1]
			p.rest = p.rest[1:]
			p.lastIsValue = len(p.rest) == 1
		case cmd.completing():
			p.keepRest()
			return nil
		case isGroup:
			// Only the last flag of a group can take an argument.
			return errors.New("flag needs an argument: -" + n)
		default:
			return errors.New("flag needs an argument: " + token)
		}
		// Completion ignores a value that does not parse, but not the
		// arguments after it.
		if err := cmd.set(n, f, v); err != nil && !cmd.completing() {
			return err
		}
	}
	p.rest = p.rest[1:]
	return nil
}

// isBoolFlag reports whether v, a flag or the value of one, needs no argument.
func isBoolFlag(v any) bool {
	bf, ok := v.(boolFlag)
	return ok && bf.IsBoolFlag()
}

// selectsCommand reports whether the next argument is the first one and the
// name or abbreviation of a subcommand, which then parses the flags after it. A
// later argument that happens to be the name of a command does not stop flag
// parsing.
func (p *parser) selectsCommand() bool {
	return len(p.args) == 0 &&
		(p.cmd.Command(p.rest[0]) != nil || len(p.rest) > 1 && p.matchesCommandPrefix(p.rest[0]))
}

func (p *parser) matchesCommandPrefix(arg string) bool {
	cmd := p.cmd
	if !cmd.PrefixMatchCommands {
		return false
	}
	hasPrefix := func(child *Command) bool { return child.nameWithPrefix(arg) != "" }
	// The suggestion may be a fuzzy match. Only a literal name or alias prefix
	// hands the remaining flags to a child.
	if !slices.ContainsFunc(cmd.Commands, hasPrefix) {
		return false
	}
	// After the help or version flag, no command will run, so don't ask a
	// custom matcher for one.
	if cmd.checkHelp() || cmd.checkVersion() {
		child, err := cmd.matchCommand(arg)
		return child != nil || err != nil
	}
	// The flags after an ambiguous prefix are not for this command either.
	// Leave them alone, so that the dispatch in run reports the prefix.
	child, err := p.firstCommand(arg)
	return err != nil || (child != nil && hasPrefix(child))
}
