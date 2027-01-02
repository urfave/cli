package cli

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"unicode/utf8"
)

// prefixFor returns the dashes in front of a flag. A name with one character is
// short, no matter how many bytes it has.
func prefixFor(name string) string {
	if utf8.RuneCountInString(name) == 1 {
		return "-"
	}
	return "--"
}

// Returns the placeholder, if any, and the unquoted usage string.
func unquoteUsage(usage string) (string, string) {
	before, rest, _ := strings.Cut(usage, "`")
	if name, after, ok := strings.Cut(rest, "`"); ok {
		return name, before + name + after
	}
	return "", usage
}

func prefixedNames(names []string, placeholder string) string {
	var prefixed strings.Builder
	for _, name := range names {
		if name == "" {
			continue
		}
		if prefixed.Len() > 0 {
			prefixed.WriteString(", ")
		}

		prefixed.WriteString(prefixFor(name) + name)
		if placeholder != "" {
			prefixed.WriteString(" " + placeholder)
		}
	}
	return prefixed.String()
}

// envHint names the variables the way the user's shell does: as %NAME% in
// cmd.exe, and as $NAME in other shells, which on Windows means PowerShell.
func envHint(envVars []string, goos, psHome string) string {
	switch {
	case len(envVars) == 0:
		return ""
	case goos == "windows" && psHome == "":
		return " [%" + strings.Join(envVars, "%, %") + "%]"
	}
	return " [$" + strings.Join(envVars, ", $") + "]"
}

func withEnvHint(envVars []string, str string) string {
	hint := envHint(envVars, runtime.GOOS, os.Getenv("PSHOME"))
	// A flag with no usage text: the hint starts the usage column, so it
	// must not add a space in front of it.
	if strings.HasSuffix(str, "\t") {
		hint = strings.TrimPrefix(hint, " ")
	}
	return str + hint
}

func withFileHint(filePath, str string) string {
	fileText := ""
	if filePath != "" {
		fileText = fmt.Sprintf(" [%s]", filePath)
	}
	return str + fileText
}

func (f *FlagBase[T, C, V]) onlyOnce() bool { return f.OnlyOnce }

// shownNames returns the names of f to show. In the help of a command that
// inherits f, a nearer flag can have taken some of its names.
func shownNames(f Flag) []string {
	if h, ok := f.(interface{ helpCommand() *Command }); ok {
		if cmd := h.helpCommand(); cmd != nil && cmd.helpFlags != nil {
			if owner := findFlag(*cmd.helpFlags, firstName(f)); owner != nil {
				return ownNames(*cmd.helpFlags, f, owner)
			}
		}
	}
	return f.Names()
}

func stringifyFlag(f Flag) string {
	// enforce DocGeneration interface on flags to avoid reflection
	df, ok := f.(DocGenerationFlag)
	if !ok {
		return ""
	}
	placeholder, usage := unquoteUsage(df.GetUsage())
	if !df.TakesValue() {
		placeholder = ""
	} else if placeholder == "" {
		// try to get type from flag
		if tname := df.TypeName(); tname != "" {
			placeholder = tname
		} else {
			placeholder = defaultPlaceholder
		}
	}

	defaultValueString := ""

	// don't print default text for required flags
	if rf, ok := f.(RequiredFlag); !ok || !rf.IsRequired() {
		if df.IsDefaultVisible() {
			if s := df.GetDefaultText(); s != "" {
				defaultValueString = " (default: " + s + ")"
			} else if df.TakesValue() && df.GetValue() != "" {
				defaultValueString = " (default: " + df.GetValue() + ")"
			}
		}
	}

	usageWithDefault := strings.TrimSpace(usage + defaultValueString)

	pn := FlagNamePrefixer(shownNames(f), placeholder)
	sliceFlag, ok := f.(DocGenerationMultiValueFlag)
	once, restricted := f.(interface{ onlyOnce() bool })
	if ok && sliceFlag.IsMultiValueFlag() && (!restricted || !once.onlyOnce()) {
		pn = pn + " [ " + pn + " ]"
	}

	return FlagEnvHinter(df.GetEnvVars(), fmt.Sprintf("%s\t%s", pn, usageWithDefault))
}
