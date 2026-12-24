package cli

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFishCompletion(t *testing.T) {
	// Given
	cmd := buildExtendedTestCommand()
	cmd.Flags = append(cmd.Flags,
		&StringFlag{
			Name:      "logfile",
			TakesFile: true,
		},
		&StringSliceFlag{
			Name:      "foofile",
			TakesFile: true,
		})

	// When
	res, err := cmd.ToFishCompletion()

	// Then
	require.NoError(t, err)
	expectFileContent(t, "testdata/expected-fish-full.fish", res)

	// calling it again gives the same completions
	res2, err := cmd.ToFishCompletion()
	require.NoError(t, err)
	require.Equal(t, res, res2)
}

func TestFishCompletionShortAndLongNames(t *testing.T) {
	// fish reads the argument of -s as a group of one-character options, so a
	// name that is longer than one character must be given with -l, and a
	// one-character name must be given with -s, wherever it appears in the
	// flag's list of names.
	cmd := &Command{
		Name: "greet",
		Flags: []Flag{
			&BoolFlag{Name: "verbose", Aliases: []string{"loud", "v"}},
			&StringFlag{Name: "o", Aliases: []string{"output", "out"}},
		},
	}

	res, err := cmd.ToFishCompletion()
	require.NoError(t, err)

	assert.Contains(t, res, "complete -c greet -n '__fish_greet_no_subcommand' -f -l verbose -l loud -s v")
	assert.Contains(t, res, "complete -c greet -n '__fish_greet_no_subcommand' -f -s o -l output -l out -r")
	assert.NotContains(t, res, " -s loud")
	assert.NotContains(t, res, " -s output")
	assert.NotContains(t, res, " -l o ")
}

func TestFishCompletionBackslashEscaping(t *testing.T) {
	// Inside fish single-quoted strings the only escape sequences are \\ and
	// \', so a backslash in a description must be emitted as \\. An unescaped
	// backslash silently corrupts the description, and a trailing one turns the
	// closing quote into an escaped quote, leaving the string unterminated.
	// Ref: https://fishshell.com/docs/current/language.html
	cmd := &Command{
		Name: "greet",
		Flags: []Flag{
			&StringFlag{
				Name:  "path",
				Usage: `match \d+ then C:\tmp\`,
			},
		},
		Commands: []*Command{
			{
				Name:  "win",
				Usage: `run under C:\sys\`,
			},
		},
	}

	res, err := cmd.ToFishCompletion()
	require.NoError(t, err)

	// Both the flag and the subcommand descriptions must have their backslashes
	// doubled in the generated `-d '...'` tokens.
	assert.Contains(t, res, `-d 'match \\d+ then C:\\tmp\\'`)
	assert.Contains(t, res, `-d 'run under C:\\sys\\'`)
}

func TestFishCompletionShellComplete(t *testing.T) {
	cmd := buildExtendedTestCommand()
	cmd.ShellComplete = func(context.Context, *Command) {}

	configCmd := cmd.Command("config")
	configCmd.ShellComplete = func(context.Context, *Command) {}

	subConfigCmd := configCmd.Command("sub-config")
	subConfigCmd.ShellComplete = func(context.Context, *Command) {}

	res, err := cmd.ToFishCompletion()
	require.NoError(t, err)

	assert.Contains(t, res, fmt.Sprintf("complete -c greet -n '__fish_greet_no_subcommand' -xa '(greet %s 2>/dev/null)'", completionFlag))
	assert.Contains(t, res, fmt.Sprintf("complete -c greet -n '__fish_seen_subcommand_from config c; and not __fish_seen_subcommand_from sub-config s ss help h' -xa '(greet config %s 2>/dev/null)'", completionFlag))
	assert.Contains(t, res, fmt.Sprintf("complete -c greet -n '__fish_seen_subcommand_from config c; and __fish_seen_subcommand_from sub-config s ss; and not __fish_seen_subcommand_from help h' -xa '(greet config sub-config %s 2>/dev/null)'", completionFlag))
}

func TestFishCompletionTakesFileForAllFlagTypes(t *testing.T) {
	cmd := &Command{
		Name: "greet",
		Flags: []Flag{
			&StringFlag{Name: "config", TakesFile: true},
			&GenericFlag{Name: "input", Value: &Parser{}, TakesFile: true},
			&StringMapFlag{Name: "env-file", TakesFile: true},
			&StringFlag{Name: "name"},
			// a boolean takes no value, so there is no file to complete
			&BoolFlag{Name: "dry-run", TakesFile: true},
		},
	}

	res, err := cmd.ToFishCompletion()
	require.NoError(t, err)

	assert.Contains(t, res, "'__fish_greet_no_subcommand' -l config -r")
	assert.Contains(t, res, "'__fish_greet_no_subcommand' -l input -r")
	assert.Contains(t, res, "'__fish_greet_no_subcommand' -l env-file -r")
	assert.Contains(t, res, "'__fish_greet_no_subcommand' -f -l name -r")
	assert.Contains(t, res, "'__fish_greet_no_subcommand' -f -l dry-run")
}

func TestFishCompletionNestedLocalFlag(t *testing.T) {
	cmd := &Command{
		Name: "app",
		Commands: []*Command{{
			Name:     "remote",
			Flags:    []Flag{&BoolFlag{Name: "brief", Local: true}},
			Commands: []*Command{{Name: "show", Aliases: []string{"s"}}},
		}},
	}

	res, err := cmd.ToFishCompletion()
	require.NoError(t, err)
	assert.Contains(t, res, "complete -c app -n '__fish_seen_subcommand_from remote; and not __fish_seen_subcommand_from show s help h' -f -l brief\n")
	assert.Equal(t, 1, strings.Count(res, " -l brief"))
}

func TestFishCompletionSharedAlias(t *testing.T) {
	cmd := &Command{
		Name: "app",
		Commands: []*Command{{
			Name:    "history",
			Aliases: []string{"h"}, // also an alias of the help commands below it
			Flags:   []Flag{&IntFlag{Name: "limit", Local: true}},
			Commands: []*Command{{
				Name:  "show",
				Flags: []Flag{&BoolFlag{Name: "all", Local: true}},
			}},
		}},
	}

	res, err := cmd.ToFishCompletion()
	require.NoError(t, err)
	assert.Contains(t, res, "complete -c app -n '__fish_seen_subcommand_from history h; and not __fish_seen_subcommand_from show help' -f -l limit -r\n")
	assert.Contains(t, res, "complete -c app -n '__fish_seen_subcommand_from history h; and __fish_seen_subcommand_from show; and not __fish_seen_subcommand_from help' -f -l all\n")
}

func TestFishCompletionPersistentFlags(t *testing.T) {
	cmd := &Command{
		Name: "greet",
		Flags: []Flag{
			&BoolFlag{Name: "verbose"},
			&StringFlag{Name: "name"},
			&BoolFlag{Name: "dry-run", Local: true},
		},
		Commands: []*Command{
			{
				Name: "sub",
				// redefines the root's name, so only its own applies
				Flags:    []Flag{&IntFlag{Name: "name", Usage: "sub name"}},
				Commands: []*Command{{Name: "deep"}},
			},
			{Name: "exec", SkipFlagParsing: true},
		},
	}

	res, err := cmd.ToFishCompletion()
	require.NoError(t, err)

	// a subcommand accepts the persistent flags of its ancestors
	assert.Contains(t, res, "complete -c greet -n '__fish_seen_subcommand_from sub; and not __fish_seen_subcommand_from deep help h' -f -l verbose\n")
	assert.Contains(t, res, "complete -c greet -n '__fish_seen_subcommand_from sub; and __fish_seen_subcommand_from deep; and not __fish_seen_subcommand_from help h' -f -l verbose\n")
	assert.Contains(t, res, "complete -c greet -n '__fish_seen_subcommand_from sub; and __fish_seen_subcommand_from deep; and not __fish_seen_subcommand_from help h' -f -l name -r -d 'sub name'\n")
	// but not a local flag, or the root's flag that the subcommand redefines
	assert.NotContains(t, res, "__fish_seen_subcommand_from sub; and not __fish_seen_subcommand_from deep help h' -f -l dry-run")
	assert.Equal(t, 1, strings.Count(res, "__fish_seen_subcommand_from sub; and not __fish_seen_subcommand_from deep help h' -f -l name"))
	// nor a root flag after a subcommand that skips flag parsing
	assert.NotContains(t, res, "__fish_seen_subcommand_from exec; and not __fish_seen_subcommand_from help h' -f -l verbose")
}

func TestFishCompletionUsesFirstLineOfUsage(t *testing.T) {
	cmd := &Command{
		Name: "greet",
		Flags: []Flag{
			&StringFlag{Name: "out", Usage: "write to FILE\r\nor - for stdout"},
		},
		Commands: []*Command{
			{Name: "build", Usage: "build the project\nand its dependencies"},
			{Name: "clean", Usage: "\nremove build output"},
		},
	}

	res, err := cmd.ToFishCompletion()
	require.NoError(t, err)

	// fish reads one candidate per line, so the next lines of a usage would be listed on their own
	assert.Contains(t, res, "-l out -r -d 'write to FILE'")
	assert.Contains(t, res, "-a 'build' -d 'build the project'")
	assert.Contains(t, res, "-a 'clean'")
	assert.NotContains(t, res, "-a 'clean' -d")
	assert.NotContains(t, res, "dependencies")
	assert.NotContains(t, res, "stdout")
	assert.NotContains(t, res, "remove build output")
}

func TestFishCompletionFlagUsagePlaceholder(t *testing.T) {
	cmd := &Command{
		Name: "greet",
		Flags: []Flag{
			&StringFlag{Name: "config", Usage: "load configuration from `FILE`"},
		},
	}

	res, err := cmd.ToFishCompletion()
	require.NoError(t, err)

	assert.Contains(t, res, "-l config -r -d 'load configuration from FILE'\n")
}
