package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fishCompletions returns the complete commands of the fish script of cmd.
func fishCompletions(t *testing.T, cmd *Command) []string {
	t.Helper()

	script, err := cmd.ToFishCompletion()
	require.NoError(t, err)

	var completions []string
	for line := range strings.Lines(script) {
		if strings.HasPrefix(line, "complete ") {
			completions = append(completions, strings.TrimSuffix(line, "\n"))
		}
	}
	return completions
}

// runFish runs driver in fish, with the path of script as its argument.
func runFish(t *testing.T, script, driver string) string {
	t.Helper()

	fish, err := exec.LookPath("fish")
	if err != nil {
		t.Skip("fish not found")
	}
	dir := t.TempDir()
	scriptPath := filepath.Join(dir, "app.fish")
	require.NoError(t, os.WriteFile(scriptPath, []byte(script), 0o644))
	driverPath := filepath.Join(dir, "driver.fish")
	require.NoError(t, os.WriteFile(driverPath, []byte(driver), 0o644))
	out, err := exec.Command(fish, "--no-config", driverPath, scriptPath).CombinedOutput()
	require.NoError(t, err, string(out))
	return string(out)
}

func TestFishCompletion(t *testing.T) {
	fileFlag := func() Flag {
		return &StringFlag{Name: "flag", Aliases: []string{"fl", "f"}, TakesFile: true}
	}
	anotherFlag := func() Flag {
		return &BoolFlag{Name: "another-flag", Aliases: []string{"b"}, Usage: "another usage text"}
	}
	subCommandFlag := func() Flag {
		return &BoolFlag{Name: "sub-command-flag", Aliases: []string{"s"}, Usage: "some usage text"}
	}

	cmd := &Command{
		Name: "greet",
		Flags: []Flag{
			&StringFlag{Name: "socket", Aliases: []string{"s"}, Usage: "some 'usage' text", TakesFile: true},
			&StringFlag{Name: "flag", Aliases: []string{"fl", "f"}},
			anotherFlag(),
			&BoolFlag{Name: "hidden-flag", Hidden: true},
			&StringFlag{Name: "logfile", TakesFile: true},
			&StringSliceFlag{Name: "foofile", TakesFile: true},
		},
		Commands: []*Command{
			{
				Name:    "config",
				Aliases: []string{"c"},
				Usage:   "another usage test",
				Flags:   []Flag{fileFlag(), anotherFlag()},
				Commands: []*Command{{
					Name:    "sub-config",
					Aliases: []string{"s", "ss"},
					Usage:   "another usage test",
					Flags:   []Flag{&StringFlag{Name: "sub-flag", Aliases: []string{"sub-fl", "s"}}, subCommandFlag()},
				}},
			},
			{Name: "info", Aliases: []string{"i", "in"}, Usage: "retrieve generic information"},
			{Name: "some-command"},
			{Name: "hidden-command", Hidden: true, Flags: []Flag{&BoolFlag{Name: "completable"}}},
			{
				Name:    "usage",
				Aliases: []string{"u"},
				Usage:   "standard usage text",
				Flags:   []Flag{fileFlag(), anotherFlag()},
				Commands: []*Command{{
					Name:    "sub-usage",
					Aliases: []string{"su"},
					Usage:   "standard usage text",
					Flags:   []Flag{subCommandFlag()},
				}},
			},
		},
	}

	// Calling it again changes nothing.
	for range 2 {
		script, err := cmd.ToFishCompletion()
		require.NoError(t, err)
		assertGolden(t, "expected-fish-full.fish", script)
	}
}

func TestFishCompletionFlags(t *testing.T) {
	tests := []struct {
		name string
		flag Flag
		want string
	}{
		// "-s" takes one character, and "-l" any other name.
		{name: "short alias", flag: &BoolFlag{Name: "verbose", Aliases: []string{"loud", "v"}}, want: "-f -l verbose -l loud -s v"},
		{name: "short name", flag: &StringFlag{Name: "o", Aliases: []string{"output", "out"}}, want: "-f -s o -l output -l out -r"},

		// "-f" stops fish from suggesting files.
		{name: "string flag that takes a file", flag: &StringFlag{Name: "config", TakesFile: true}, want: "-l config -r"},
		{name: "generic flag that takes a file", flag: &GenericFlag{Name: "input", Value: NewStringSlice(), TakesFile: true}, want: "-l input -r"},
		{name: "map flag that takes a file", flag: &StringMapFlag{Name: "env-file", TakesFile: true}, want: "-l env-file -r"},
		{name: "string flag", flag: &StringFlag{Name: "name"}, want: "-f -l name -r"},
		{name: "bool flag has no value to be a file", flag: &BoolFlag{Name: "dry-run", TakesFile: true}, want: "-f -l dry-run"},

		// A backslash before the closing quote would escape it:
		// https://fishshell.com/docs/current/language.html
		{name: "backslashes in the usage", flag: &StringFlag{Name: "path", Usage: `match \d+ then C:\tmp\`}, want: `-f -l path -r -d 'match \\d+ then C:\\tmp\\'`},
		{name: "usage of several lines", flag: &StringFlag{Name: "out", Usage: "write to FILE\r\nor - for stdout"}, want: "-f -l out -r -d 'write to FILE'"},
		{name: "usage with a placeholder", flag: &StringFlag{Name: "config", Usage: "load configuration from `FILE`"}, want: "-f -l config -r -d 'load configuration from FILE'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Name: "greet", Flags: []Flag{tt.flag}}
			assert.Equal(t,
				[]string{"complete -c greet -n '__fish_greet_no_subcommand' " + tt.want},
				fishCompletions(t, cmd))
		})
	}
}

func TestFishCompletionFlagWithoutNames(t *testing.T) {
	cmd := &Command{Name: "greet", Flags: []Flag{&namelessFlag{StringFlag{Usage: "api token"}}}}
	assert.Empty(t, fishCompletions(t, cmd))
}

func TestFishCompletionCommands(t *testing.T) {
	cmd := &Command{
		Name: "greet",
		Commands: []*Command{
			{Name: "win", Usage: `run under C:\sys\`, HideHelp: true},
			{Name: "build", Usage: "build the project\nand its dependencies", HideHelp: true},
			{Name: "clean", Usage: "\nremove build output", HideHelp: true},
		},
	}
	assert.Equal(t, []string{
		`complete -x -c greet -n '__fish_greet_no_subcommand' -a 'win' -d 'run under C:\\sys\\'`,
		"complete -x -c greet -n '__fish_greet_no_subcommand' -a 'build' -d 'build the project'",
		"complete -x -c greet -n '__fish_greet_no_subcommand' -a 'clean'",
	}, fishCompletions(t, cmd))
}

func TestFishCompletionPersistentFlags(t *testing.T) {
	cmd := &Command{
		Name:     "greet",
		HideHelp: true,
		Flags: []Flag{
			&BoolFlag{Name: "verbose"},
			&StringFlag{Name: "name"},
			&BoolFlag{Name: "dry-run", Local: true},
		},
		Commands: []*Command{
			{
				Name: "sub",
				// This flag replaces the one of the root.
				Flags:    []Flag{&IntFlag{Name: "name", Usage: "sub name"}},
				Commands: []*Command{{Name: "deep"}},
			},
			{Name: "exec", SkipFlagParsing: true},
		},
	}
	assert.Equal(t, []string{
		"complete -c greet -n '__fish_greet_no_subcommand' -f -l verbose",
		"complete -c greet -n '__fish_greet_no_subcommand' -f -l name -r",
		"complete -c greet -n '__fish_greet_no_subcommand' -f -l dry-run",
		"complete -x -c greet -n '__fish_greet_no_subcommand' -a 'sub'",
		"complete -c greet -n '__fish_greet_seen_subcommand_from sub; and not __fish_greet_seen_subcommand_from deep' -f -l name -r -d 'sub name'",
		"complete -c greet -n '__fish_greet_seen_subcommand_from sub; and not __fish_greet_seen_subcommand_from deep' -f -l verbose",
		"complete -x -c greet -n '__fish_greet_seen_subcommand_from sub; and not __fish_greet_seen_subcommand_from deep' -a 'deep'",
		"complete -c greet -n '__fish_greet_seen_subcommand_from sub; and __fish_greet_seen_subcommand_from deep' -f -l verbose",
		"complete -c greet -n '__fish_greet_seen_subcommand_from sub; and __fish_greet_seen_subcommand_from deep' -f -l name -r -d 'sub name'",
		"complete -x -c greet -n '__fish_greet_no_subcommand' -a 'exec'",
	}, fishCompletions(t, cmd))
}

// The flag of a command that has subcommands is not one of theirs.
func TestFishCompletionNestedLocalFlag(t *testing.T) {
	cmd := &Command{
		Name:     "greet",
		HideHelp: true,
		Commands: []*Command{{
			Name:     "remote",
			Flags:    []Flag{&BoolFlag{Name: "brief", Local: true}},
			Commands: []*Command{{Name: "show", Aliases: []string{"s"}}},
		}},
	}
	assert.Equal(t, []string{
		"complete -x -c greet -n '__fish_greet_no_subcommand' -a 'remote'",
		"complete -c greet -n '__fish_greet_seen_subcommand_from remote; and not __fish_greet_seen_subcommand_from show s' -f -l brief",
		"complete -x -c greet -n '__fish_greet_seen_subcommand_from remote; and not __fish_greet_seen_subcommand_from show s' -a 'show'",
	}, fishCompletions(t, cmd))
}

// The alias h is also one of the help commands below history. Fish can't tell
// which of them it selects, so the conditions exclude only the name help.
func TestFishCompletionSharedAlias(t *testing.T) {
	cmd := &Command{
		Name: "greet",
		Commands: []*Command{{
			Name:    "history",
			Aliases: []string{"h"},
			Flags:   []Flag{&IntFlag{Name: "limit", Local: true}},
			Commands: []*Command{{
				Name:  "show",
				Flags: []Flag{&BoolFlag{Name: "all", Local: true}},
			}},
		}},
	}
	got := fishCompletions(t, cmd)
	assert.Contains(t, got, "complete -c greet -n '__fish_greet_seen_subcommand_from history h; and not __fish_greet_seen_subcommand_from show help' -f -l limit -r")
	assert.Contains(t, got, "complete -c greet -n '__fish_greet_seen_subcommand_from history h; and __fish_greet_seen_subcommand_from show; and not __fish_greet_seen_subcommand_from help' -f -l all")
}

// fishSplit is what the rules of ShellComplete do with its output.
const fishSplit = `string replace -r "(?<!\x5c):" \t | string replace -ra "\G([^\t]*?)\x5c:" "\$1:"`

func TestFishCompletionShellComplete(t *testing.T) {
	complete := func(context.Context, *Command) {}
	cmd := &Command{
		Name:          "greet",
		HideHelp:      true,
		ShellComplete: complete,
		Commands: []*Command{{
			Name:          "config",
			Aliases:       []string{"c"},
			ShellComplete: complete,
			Commands:      []*Command{{Name: "sub-config", Aliases: []string{"s", "ss"}, ShellComplete: complete}},
		}},
	}
	assert.Equal(t, []string{
		"complete -c greet -n '__fish_greet_no_subcommand' -xa '(greet --generate-shell-completion 2>/dev/null | " + fishSplit + ")'",
		"complete -x -c greet -n '__fish_greet_no_subcommand' -a 'config'",
		"complete -c greet -n '__fish_greet_seen_subcommand_from config c; and not __fish_greet_seen_subcommand_from sub-config s ss' -xa '(greet config --generate-shell-completion 2>/dev/null | " + fishSplit + ")'",
		"complete -x -c greet -n '__fish_greet_seen_subcommand_from config c; and not __fish_greet_seen_subcommand_from sub-config s ss' -a 'sub-config'",
		"complete -c greet -n '__fish_greet_seen_subcommand_from config c; and __fish_greet_seen_subcommand_from sub-config s ss' -xa '(greet config sub-config --generate-shell-completion 2>/dev/null | " + fishSplit + ")'",
	}, fishCompletions(t, cmd))
}

// An action sees the default ShellComplete that Run added to greet and fish.
// Only the function of completion, which the program set, has a rule.
func TestFishCompletionInAction(t *testing.T) {
	var got []string
	cmd := &Command{
		Name:     "greet",
		HideHelp: true,
		Commands: []*Command{{
			Name:          "completion",
			ShellComplete: func(context.Context, *Command) {},
			Commands: []*Command{{
				Name: "fish",
				Action: func(_ context.Context, cmd *Command) error {
					got = fishCompletions(t, cmd.Root())
					return nil
				},
			}},
		}},
	}
	mustRun(t, cmd, "completion", "fish")
	assert.Equal(t, []string{
		"complete -x -c greet -n '__fish_greet_no_subcommand' -a 'completion'",
		"complete -c greet -n '__fish_greet_seen_subcommand_from completion; and not __fish_greet_seen_subcommand_from fish' -xa '(greet completion --generate-shell-completion 2>/dev/null | " + fishSplit + ")'",
		"complete -x -c greet -n '__fish_greet_seen_subcommand_from completion; and not __fish_greet_seen_subcommand_from fish' -a 'fish'",
	}, got)
}

// With completion on, the default keeps its rule, so a function that replaces it
// during the run has one too.
func TestFishCompletionShellCompleteInBefore(t *testing.T) {
	var got []string
	cmd := &Command{
		Name:                  "greet",
		EnableShellCompletion: true,
		Before: func(ctx context.Context, cmd *Command) (context.Context, error) {
			cmd.ShellComplete = func(context.Context, *Command) {}
			return ctx, nil
		},
		Action: func(_ context.Context, cmd *Command) error {
			got = fishCompletions(t, cmd)
			return nil
		},
	}
	mustRun(t, cmd)
	assert.Contains(t, got, "complete -c greet -n '__fish_greet_no_subcommand' -xa '(greet --generate-shell-completion 2>/dev/null | "+fishSplit+")'")
}

// A value that is the name of a subcommand does not select it. Fish can't tell
// whose flag "-s" is, and one of them takes no value.
func TestFishCompletionFlagValue(t *testing.T) {
	cmd := &Command{
		Name:     "greet",
		HideHelp: true,
		Flags:    []Flag{&StringFlag{Name: "color"}},
		Commands: []*Command{
			{
				Name: "remote",
				Flags: []Flag{
					&StringFlag{Name: "format", Aliases: []string{"f"}, Hidden: true},
					&StringFlag{Name: "sort", Aliases: []string{"s"}, Local: true},
				},
				Commands: []*Command{{Name: "show", Flags: []Flag{&BoolFlag{Name: "all", Aliases: []string{"s"}, Local: true}}}},
			},
		},
	}
	script, err := cmd.ToFishCompletion()
	require.NoError(t, err)

	const inRemote, inShow = "--color\n--sort\n", "--all\n--color\n"
	for line, want := range map[string]string{
		"greet --color remote --":                "--color\n",
		"greet --color --color remote --":        inRemote,
		"greet remote --":                        inRemote,
		"greet remote --format show --":          inRemote,
		"greet remote -format show --":           inRemote,
		"greet remote -f show --":                inRemote,
		"greet remote --format=show --":          inRemote,
		"greet remote --format show show --":     inShow,
		"greet remote --color remote show --":    inShow,
		"greet remote --format --format show --": inShow,
		"greet remote -s show --":                inShow,
	} {
		t.Run(line, func(t *testing.T) {
			assert.Equal(t, want, runFish(t, script, "source $argv[1]\ncomplete -C'"+line+"' | string match -- '--*' | sort\n"))
		})
	}
}

func TestFishCompletionShellCompleteOutput(t *testing.T) {
	cmd := &Command{
		Name:          "greet",
		HideHelp:      true,
		ShellComplete: func(context.Context, *Command) {},
		Commands:      []*Command{{Name: "build", Usage: "build it"}},
	}
	script, err := cmd.ToFishCompletion()
	require.NoError(t, err)

	// Two rules offer build.
	out := runFish(t, script, `function greet
    printf '%s\n' 'build:build it' 'db\:migrate:run migrations' 'drive\:\dir' 'match:\d or \: or a: b' 'plain'
end
source $argv[1]
complete -C"greet "
`)
	assert.Equal(t, "build\tbuild it\ndb:migrate\trun migrations\ndrive:\\dir\nmatch\t\\d or \\: or a: b\nplain\n", out)
}
