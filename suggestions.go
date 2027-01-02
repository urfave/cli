package cli

import (
	"fmt"
	"strings"
)

const suggestDidYouMeanTemplate = "Did you mean %q?"

var (
	SuggestFlag               SuggestFlagFunc    = suggestFlag
	SuggestCommand            SuggestCommandFunc = suggestCommand
	SuggestDidYouMeanTemplate string             = suggestDidYouMeanTemplate
)

type SuggestFlagFunc func(flags []Flag, provided string, hideHelp bool) string

type SuggestCommandFunc func(commands []*Command, provided string) string

// jaroDistance is the measure of similarity between two strings. It returns a
// value between 0 and 1, where 1 indicates identical strings and 0 indicates
// completely different strings.
//
// Adapted from https://github.com/xrash/smetrics/blob/5f08fbb34913bc8ab95bb4f2a89a0637ca922666/jaro.go.
func jaroDistance(a, b []rune) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	if len(a) == 0 || len(b) == 0 {
		return 0
	}

	lenA := float64(len(a))
	lenB := float64(len(b))
	hashA := make([]bool, len(a))
	hashB := make([]bool, len(b))
	maxDistance := max(0, max(len(a), len(b))/2-1)

	var matches float64
	for i := range len(a) {
		start := max(0, i-maxDistance)
		end := min(len(b)-1, i+maxDistance)

		for j := start; j <= end; j++ {
			if hashB[j] {
				continue
			}
			if a[i] == b[j] {
				hashA[i] = true
				hashB[j] = true
				matches++
				break
			}
		}
	}
	if matches == 0 {
		return 0
	}

	var transpositions float64
	var j int
	for i := range len(a) {
		if !hashA[i] {
			continue
		}
		for !hashB[j] {
			j++
		}
		if a[i] != b[j] {
			transpositions++
		}
		j++
	}

	transpositions /= 2
	return ((matches / lenA) + (matches / lenB) + ((matches - transpositions) / matches)) / 3.0
}

// jaroWinkler is more accurate when strings have a common prefix up to a
// defined maximum length.
//
// Adapted from https://github.com/xrash/smetrics/blob/5f08fbb34913bc8ab95bb4f2a89a0637ca922666/jaro-winkler.go.
func jaroWinkler(left, right string) float64 {
	a, b := []rune(left), []rune(right)
	const (
		boostThreshold = 0.7
		prefixSize     = 4
	)
	jaroDist := jaroDistance(a, b)
	if jaroDist <= boostThreshold {
		return jaroDist
	}

	prefix := min(len(a), prefixSize, len(b))

	var prefixMatch float64
	for i := range prefix {
		if a[i] == b[i] {
			prefixMatch++
		} else {
			break
		}
	}
	return jaroDist + 0.1*prefixMatch*(1.0-jaroDist)
}

// flagSuggestion returns the text that suggests another flag if err reports an
// undefined one, or "" if there is nothing to suggest.
func (cmd *Command) flagSuggestion(err error) string {
	name, ok := err.(undefinedFlagError)
	if !ok || !cmd.suggestEnabled() {
		return ""
	}
	// Suggest from the flags the parser accepts, which include flags in
	// mutually exclusive groups and persistent flags of ancestors.
	suggestion := SuggestFlag(cmd.appliedFlags, string(name), cmd.hideHelp())
	if suggestion == "" {
		return ""
	}
	return fmt.Sprintf(SuggestDidYouMeanTemplate, suggestion) + "\n\n"
}

// closest is the name that is most similar to another one. If several are, it is
// the first of them.
type closest struct {
	name       string
	similarity float64
}

func (c *closest) consider(names []string, provided string) {
	for _, name := range names {
		if s := jaroWinkler(name, provided); s > c.similarity {
			*c = closest{name, s}
		}
	}
}

func suggestFlag(flags []Flag, provided string, hideHelp bool) string {
	var best closest
	consider := func(flags ...Flag) {
		for _, flag := range flags {
			if !isHidden(flag) {
				best.consider(flag.Names(), provided)
			}
		}
	}

	// Score help after the first flag to preserve the order used to break ties.
	first := min(1, len(flags))
	consider(flags[:first]...)
	if !hideHelp && HelpFlag != nil {
		// The flags of a command that is set up include its help flag, or the
		// flag of the user that took the name.
		help := findFlag(flags, firstName(HelpFlag))
		if help == nil {
			help = withFreeNames(HelpFlag, newFlagNameSet(flags))
		}
		if help != nil {
			consider(help)
		}
	}
	consider(flags[first:]...)
	if best.name == "" {
		return ""
	}
	return prefixFor(best.name) + best.name
}

// suggestCommand takes a list of commands and a provided string to suggest a
// command name. The help command is one of the commands unless it is hidden,
// and then it must not be suggested, as it does not exist.
func suggestCommand(commands []*Command, provided string) string {
	var best closest
	for _, command := range commands {
		best.consider(command.Names(), provided)
	}
	return best.name
}

// nameWithPrefix returns the first name or alias of cmd that starts with
// prefix, or "" if there is none.
func (cmd *Command) nameWithPrefix(prefix string) string {
	for _, name := range cmd.Names() {
		if strings.HasPrefix(name, prefix) {
			return name
		}
	}
	return ""
}

// matchCommandPrefix returns the command that PrefixMatchCommands runs for
// prefix, which is not itself the name or alias of a command. It returns nil if
// no name or alias starts with prefix, and an error if those of several
// commands do. Hidden commands count only if no visible command matches, and
// the error does not name them.
func matchCommandPrefix(commands []*Command, prefix string) (*Command, error) {
	if prefix == "" {
		return nil, nil
	}
	for _, hidden := range []bool{false, true} {
		var match *Command
		var names []string
		for _, command := range commands {
			if command.Hidden != hidden {
				continue
			}
			if name := command.nameWithPrefix(prefix); name != "" {
				match = command
				names = append(names, name)
			}
		}
		if len(names) == 1 {
			return match, nil
		}
		if len(names) > 1 {
			msg := fmt.Sprintf("Command %q is ambiguous", prefix)
			if !hidden {
				msg += ": it matches " + strings.Join(names, ", ")
			}
			// the exit code for an unknown command is 3 too
			return nil, Exit(msg, 3)
		}
	}
	return nil, nil
}
