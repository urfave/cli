package cli

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"unicode/utf8"
)

func prefixFor(name string) (prefix string) {
	if utf8.RuneCountInString(name) == 1 {
		prefix = "-"
	} else {
		prefix = "--"
	}

	return prefix
}

// Returns the placeholder, if any, and the unquoted usage string.
func unquoteUsage(usage string) (string, string) {
	for i := 0; i < len(usage); i++ {
		if usage[i] == '`' {
			for j := i + 1; j < len(usage); j++ {
				if usage[j] == '`' {
					name := usage[i+1 : j]
					usage = usage[:i] + name + usage[j+1:]
					return name, usage
				}
			}
			break
		}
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

func envFormat(envVars []string, prefix, sep, suffix string) string {
	if len(envVars) > 0 {
		return fmt.Sprintf(" [%s%s%s]", prefix, strings.Join(envVars, sep), suffix)
	}
	return ""
}

func defaultEnvFormat(envVars []string) string {
	return envFormat(envVars, "$", ", $", "")
}

func withEnvHint(envVars []string, str string) string {
	envText := ""
	if runtime.GOOS != "windows" || os.Getenv("PSHOME") != "" {
		envText = defaultEnvFormat(envVars)
	} else {
		envText = envFormat(envVars, "%", "%, %", "%")
	}
	// A flag with no usage text: the hint starts the usage column, so it
	// must not add a space in front of it.
	if strings.HasSuffix(str, "\t") {
		envText = strings.TrimPrefix(envText, " ")
	}
	return str + envText
}

func withFileHint(filePath, str string) string {
	fileText := ""
	if filePath != "" {
		fileText = fmt.Sprintf(" [%s]", filePath)
	}
	return str + fileText
}

func formatDefault(format string) string {
	return " (default: " + format + ")"
}

func (f *FlagBase[T, C, V]) onlyOnce() bool { return f.OnlyOnce }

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
				defaultValueString = fmt.Sprintf(formatDefault("%s"), s)
			} else if df.TakesValue() && df.GetValue() != "" {
				defaultValueString = fmt.Sprintf(formatDefault("%s"), df.GetValue())
			}
		}
	}

	usageWithDefault := strings.TrimSpace(usage + defaultValueString)

	pn := FlagNamePrefixer(f.Names(), placeholder)
	sliceFlag, ok := f.(DocGenerationMultiValueFlag)
	once, restricted := f.(interface{ onlyOnce() bool })
	if ok && sliceFlag.IsMultiValueFlag() && (!restricted || !once.onlyOnce()) {
		pn = pn + " [ " + pn + " ]"
	}

	return FlagEnvHinter(df.GetEnvVars(), fmt.Sprintf("%s\t%s", pn, usageWithDefault))
}
