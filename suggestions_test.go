package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSuggestFlagUnrelatedRunes(t *testing.T) {
	flags := []Flag{&BoolFlag{Name: "é"}}
	assert.Empty(t, suggestFlag(flags, "ê", true))
	assert.Equal(t, "-é", suggestFlag(flags, "é", true))
}

func TestJaroWinkler(t *testing.T) {
	// Given
	for _, testCase := range []struct {
		a, b     string
		expected float64
	}{
		{"", "", 1},
		{"a", "", 0},
		{"", "a", 0},
		{"a", "a", 1},
		{"a", "b", 0},
		{"aa", "aa", 1},
		{"aa", "bb", 0},
		{"aaa", "aaa", 1},
		{"aa", "ab", 0.6666666666666666},
		{"aa", "ba", 0.6666666666666666},
		{"ba", "aa", 0.6666666666666666},
		{"ab", "aa", 0.6666666666666666},
		{"é", "ê", 0},
		{"éabc", "êabc", 0.8333333333333334},
	} {
		// When
		res := jaroWinkler(testCase.a, testCase.b)

		// Then
		assert.Equal(t, testCase.expected, res)
	}
}

func TestSuggestFlag(t *testing.T) {
	// Given
	app := buildExtendedTestCommand()
	app.Flags = append(app.Flags, &BoolFlag{Name: "é"})

	for _, testCase := range []struct {
		provided, expected string
	}{
		{"", ""},
		{"a", "--another-flag"},
		{"hlp", "--help"},
		{"k", ""},
		{"s", "-s"},
		{"éé", "-é"},
	} {
		// When
		res := suggestFlag(app.Flags, testCase.provided, false)

		// Then
		assert.Equal(t, testCase.expected, res)
	}
}

func TestSuggestFlagHideHelp(t *testing.T) {
	// Given
	app := buildExtendedTestCommand()

	// When
	res := suggestFlag(app.Flags, "hlp", true)

	// Then
	assert.Equal(t, "--fl", res)
}

func TestSuggestFlagHiddenFlag(t *testing.T) {
	// Given
	flags := []Flag{
		&BoolFlag{Name: "internal-debug", Hidden: true},
		&BoolFlag{Name: "verbose"},
	}

	// When
	res := suggestFlag(flags, "internal-debu", true)

	// Then
	assert.Equal(t, "--verbose", res)
}

func TestSuggestFlagHiddenFlagFromRun(t *testing.T) {
	// Given
	var out bytes.Buffer
	cmd := &Command{
		Name:      "app",
		Suggest:   true,
		Writer:    &out,
		ErrWriter: &out,
		Flags: []Flag{
			&BoolFlag{Name: "internal-debug", Hidden: true},
			&BoolFlag{Name: "verbose"},
		},
		Action: func(context.Context, *Command) error { return nil },
	}

	// When
	err := cmd.Run(buildTestContext(t), []string{"app", "--internal-debu"})

	// Then
	assert.Error(t, err)
	assert.NotContains(t, out.String(), "internal-debug")
}

func TestSuggestFlagHiddenHelpFlag(t *testing.T) {
	origHelpFlag := HelpFlag
	t.Cleanup(func() { HelpFlag = origHelpFlag })
	HelpFlag = &BoolFlag{Name: "usage", Aliases: []string{"u"}, Hidden: true}

	assert.Empty(t, SuggestFlag(nil, "usag", false))
	assert.Empty(t, SuggestFlag(nil, "u", false))

	var errOut bytes.Buffer
	cmd := &Command{
		Name:      "app",
		Suggest:   true,
		Writer:    io.Discard,
		ErrWriter: &errOut,
		Flags:     []Flag{&BoolFlag{Name: "user"}},
	}
	err := cmd.Run(buildTestContext(t), []string{"app", "--usag"})
	assert.Error(t, err)
	assert.Contains(t, errOut.String(), `Did you mean "--user"?`)
}

func TestSuggestFlagFromError(t *testing.T) {
	// Given
	app := buildExtendedTestCommand()

	for _, testCase := range []struct {
		command, provided, expected string
	}{
		{"", "hel", "--help"},
		{"", "soccer", "--socket"},
		{"config", "anot", "--another-flag"},
	} {
		// When
		res, _ := app.suggestFlagFromError(
			errors.New(providedButNotDefinedErrMsg+testCase.provided),
			testCase.command,
		)

		// Then
		assert.Equal(t, fmt.Sprintf(SuggestDidYouMeanTemplate+"\n\n", testCase.expected), res)
	}
}

func TestSuggestFlagFromErrorAppliedFlags(t *testing.T) {
	for _, testCase := range []struct {
		name, provided, expected, unexpected string
	}{
		{name: "persistent flag of parent", provided: "--confg", expected: "--config"},
		{name: "mutually exclusive flag", provided: "--jsn", expected: "--json"},
		{name: "local flag of parent", provided: "--local-onli", unexpected: "--local-only"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			// Given
			var errOut bytes.Buffer
			cmd := &Command{
				Name:      "app",
				Writer:    io.Discard,
				ErrWriter: &errOut,
				Flags: []Flag{
					&StringFlag{Name: "config"},
					&StringFlag{Name: "local-only", Local: true},
				},
				Commands: []*Command{
					{
						Name:    "build",
						Suggest: true,
						MutuallyExclusiveFlags: []MutuallyExclusiveFlags{
							{Flags: [][]Flag{{&BoolFlag{Name: "json"}}, {&BoolFlag{Name: "yaml"}}}},
						},
						Action: func(context.Context, *Command) error { return nil },
					},
				},
			}

			// When
			err := cmd.Run(buildTestContext(t), []string{"app", "build", testCase.provided})

			// Then
			assert.Error(t, err)
			if testCase.expected != "" {
				assert.Contains(t, errOut.String(), fmt.Sprintf(SuggestDidYouMeanTemplate, testCase.expected))
			}
			if testCase.unexpected != "" {
				assert.NotContains(t, errOut.String(), fmt.Sprintf(SuggestDidYouMeanTemplate, testCase.unexpected))
			}
		})
	}
}

func TestSuggestInheritedBySubcommands(t *testing.T) {
	run := func(t *testing.T, suggest bool, args ...string) (string, error) {
		var errOut bytes.Buffer
		cmd := &Command{
			Name:      "app",
			Suggest:   suggest,
			Writer:    io.Discard,
			ErrWriter: &errOut,
			Commands: []*Command{{
				Name: "remote",
				Commands: []*Command{{
					Name:   "add",
					Flags:  []Flag{&BoolFlag{Name: "fetch"}},
					Action: func(context.Context, *Command) error { return nil },
				}},
			}},
		}
		err := cmd.Run(buildTestContext(t), append([]string{"app"}, args...))
		return errOut.String(), err
	}

	t.Run("flag", func(t *testing.T) {
		out, err := run(t, true, "remote", "add", "--fetc")
		assert.Error(t, err)
		assert.Contains(t, out, `Did you mean "--fetch"?`)
	})
	t.Run("command", func(t *testing.T) {
		_, err := run(t, true, "remote", "ad")
		assert.EqualError(t, err, `No help topic for 'ad'. Did you mean "add"?`)
	})
	t.Run("disabled", func(t *testing.T) {
		out, err := run(t, false, "remote", "add", "--fetc")
		assert.Error(t, err)
		assert.NotContains(t, out, "Did you mean")

		_, err = run(t, false, "remote", "ad")
		assert.EqualError(t, err, "No help topic for 'ad'")
	})
}

func TestSuggestFlagFromErrorWrongError(t *testing.T) {
	// Given
	app := buildExtendedTestCommand()

	// When
	_, err := app.suggestFlagFromError(errors.New("invalid"), "")

	// Then
	assert.Error(t, err)
}

func TestSuggestFlagFromErrorWrongCommand(t *testing.T) {
	// Given
	app := buildExtendedTestCommand()

	// When
	_, err := app.suggestFlagFromError(
		errors.New(providedButNotDefinedErrMsg+"flag"),
		"invalid",
	)

	// Then
	assert.Error(t, err)
}

func TestSuggestFlagFromErrorNoSuggestion(t *testing.T) {
	// Given
	app := buildExtendedTestCommand()

	// When
	_, err := app.suggestFlagFromError(
		errors.New(providedButNotDefinedErrMsg+""),
		"",
	)

	// Then
	assert.Error(t, err)
}

func TestSuggestCommand(t *testing.T) {
	// Given
	app := buildExtendedTestCommand()

	for _, testCase := range []struct {
		provided, expected string
	}{
		{"", ""},
		{"conf", "config"},
		{"i", "i"},
		{"information", "info"},
		{"inf", "info"},
		{"con", "config"},
		{"not-existing", "info"},
	} {
		// When
		res := suggestCommand(app.Commands, testCase.provided)

		// Then
		assert.Equal(t, testCase.expected, res)
	}
}

func TestSuggestCommandWithoutHelpCommand(t *testing.T) {
	// The help command is not suggested by itself: it is in the list of
	// commands unless it is hidden.
	commands := []*Command{{Name: "hello"}}

	assert.Equal(t, "hello", suggestCommand(commands, "hel"))
	assert.Equal(t, "hello", suggestCommand(commands, "h"))
}

func TestPrefixMatchCommandsWithHiddenHelpCommand(t *testing.T) {
	for _, arg := range []string{"h", "he", "hel", "hell"} {
		t.Run(arg, func(t *testing.T) {
			ran := false
			cmd := &Command{
				Name:                "app",
				PrefixMatchCommands: true,
				HideHelpCommand:     true,
				Writer:              io.Discard,
				Commands: []*Command{
					{
						Name: "hello",
						Action: func(context.Context, *Command) error {
							ran = true
							return nil
						},
					},
				},
			}

			assert.NoError(t, cmd.Run(buildTestContext(t), []string{"app", arg}))
			assert.True(t, ran, "expected the hello command to run")
		})
	}
}
