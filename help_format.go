package cli

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The functions here lay out the text of the help. The templates call them too,
// so custom templates can depend on what they do.

// wrapFunc returns the function for "wrap" in the help: the one in customFuncs,
// unless they set the length of a line with "wrapAt".
func wrapFunc(customFuncs map[string]any) any {
	lineLength := 10000
	if wrapAt, ok := customFuncs["wrapAt"].(func() int); ok {
		lineLength = wrapAt()
	} else if custom, ok := customFuncs["wrap"]; ok {
		return custom
	}
	return func(input string, offset int) string { return wrap(input, offset, lineLength) }
}

func wrap(input string, offset int, wrapAt int) string {
	var ss []string

	lines := strings.Split(input, "\n")

	padding := strings.Repeat(" ", offset)

	// A tab after other text, like the one after the names of a flag, starts a
	// column. Its width also depends on text outside of input, such as the
	// names of the other flags.
	hasColumn := slices.ContainsFunc(lines, func(line string) bool {
		return strings.Contains(strings.TrimLeft(line, "\t"), "\t")
	})

	for i, line := range lines {
		if line == "" {
			ss = append(ss, line)
		} else {
			wrapped := wrapLine(line, offset, wrapAt, padding, hasColumn)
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

func wrapLine(input string, offset int, wrapAt int, padding string, hasColumn bool) string {
	// The lines that an indented line is wrapped into get its indentation too,
	// unless it has a tab that goes to a column, whose width is not known here.
	text := strings.TrimLeftFunc(input, unicode.IsSpace)
	indentation := input[:len(input)-len(text)]
	if hasColumn && strings.Contains(indentation, "\t") {
		text, indentation = input, ""
	}
	padding += indentation

	// Like offset, count runes rather than bytes. The tabwriter that aligns the
	// help output turns a tab at the start of a line into two spaces.
	lineWidth := wrapAt - offset - utf8.RuneCountInString(strings.ReplaceAll(indentation, "\t", "  "))
	if lineWidth <= 0 || utf8.RuneCountInString(text) <= lineWidth {
		return input
	}

	words := strings.Fields(text)
	if len(words) == 0 {
		return input
	}

	var wrapped strings.Builder
	wrapped.WriteString(indentation + words[0])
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
	longest := 0
	for _, cmd := range cmds {
		longest = max(longest, utf8.RuneCountInString(strings.Join(cmd.Names(), ", ")))
	}
	return longest + fixed
}

// splitFlagString splits the text that FlagStringer returns into the name and
// usage columns. A custom FlagStringer may not use a tab; then the whole text
// belongs to the name column.
func splitFlagString(flag Flag) (name, usage string) {
	name, usage, _ = strings.Cut(flag.String(), "\t")
	return name, usage
}

// flagName returns the name column of flag in help output.
func flagName(flag Flag) string {
	name, _ := splitFlagString(flag)
	return name
}

// flagUsage returns the usage column of flag in help output.
func flagUsage(flag Flag) string {
	_, usage := splitFlagString(flag)
	return usage
}

// offsetFlags returns the width of the longest flag name column plus fixed.
func offsetFlags(flags []Flag, fixed int) int {
	longest := 0
	for _, flag := range flags {
		longest = max(longest, utf8.RuneCountInString(flagName(flag)))
	}
	return longest + fixed
}
