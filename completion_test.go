package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tabComplete enables shell completion for cmd and returns what it suggests
// when a completion script asks it to complete args.
func tabComplete(t *testing.T, cmd *Command, args ...string) string {
	t.Helper()

	cmd.EnableShellCompletion = true
	if !completionSupported {
		// The commands have no default for ShellComplete.
		require.NoError(t, cmd.Walk(func(c *Command) error {
			if c.ShellComplete == nil {
				c.ShellComplete = DefaultCompleteWithFlags
			}
			return nil
		}))
	}
	return mustRun(t, cmd, slices.Concat(args, []string{completionFlag})...)
}

// failAction is the Action of a command that must only complete.
func failAction(context.Context, *Command) error { return errors.New("the action ran") }

func TestCompletionSuggestsCommands(t *testing.T) {
	tests := []struct {
		name string
		cmd  *Command
		want string
	}{
		{name: "no usage", cmd: &Command{Name: "run"}, want: "run\n"},
		{name: "usage", cmd: &Command{Name: "run", Usage: "run: fast"}, want: "run:run: fast\n"},
		{name: "hidden", cmd: &Command{Name: "run", Hidden: true}},
		// The scripts read one suggestion per line.
		{name: "usage of several lines", cmd: &Command{Name: "run", Usage: "runs it\n\nand stops"}, want: "run:runs it\n"},
		{name: "usage with Windows line endings", cmd: &Command{Name: "run", Usage: "runs it\r\non Windows"}, want: "run:runs it\n"},
		// The scripts split a suggestion at the first colon without a backslash.
		{name: "colon in the name", cmd: &Command{Name: "db:migrate"}, want: "db\\:migrate\n"},
		{name: "colons in the name and usage", cmd: &Command{Name: "a:b:c", Usage: "run: fast"}, want: "a\\:b\\:c:run: fast\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{HideHelp: true, Commands: []*Command{tt.cmd}}
			assert.Equal(t, tt.want, tabComplete(t, cmd))
		})
	}
}

func TestCompletionSuggestsFlags(t *testing.T) {
	tests := []struct {
		name string
		flag Flag
		word string
		want string
	}{
		{name: "two dashes", flag: &StringFlag{Name: "config"}, word: "--", want: "--config\n"},
		{name: "start of the name", flag: &StringFlag{Name: "config"}, word: "--co", want: "--config\n"},
		{name: "start of the name after one dash", flag: &StringFlag{Name: "config"}, word: "-co", want: "--config\n"},
		{name: "start of another name", flag: &StringFlag{Name: "config"}, word: "--n"},
		{name: "usage", flag: &BoolFlag{Name: "fast", Usage: "run: fast"}, word: "--", want: "--fast:run: fast\n"},
		{name: "usage of several lines", flag: &StringFlag{Name: "level", Usage: "sets the level\nto low or high"}, word: "--", want: "--level:sets the level\n"},
		{name: "usage with Windows line endings", flag: &StringFlag{Name: "level", Usage: "sets the level\r\non Windows"}, word: "--", want: "--level:sets the level\n"},
		// As in the help output, the backquotes around a placeholder are left out.
		{name: "usage with a placeholder", flag: &StringFlag{Name: "config", Usage: "load configuration from `FILE`"}, word: "--", want: "--config:load configuration from FILE\n"},
		{name: "usage with a placeholder of several lines", flag: &StringFlag{Name: "level", Usage: "set the `log\nlevel`"}, word: "--", want: "--level:set the log\n"},
		{name: "usage with a single backquote", flag: &BoolFlag{Name: "tick", Usage: "print a ` every second"}, word: "--", want: "--tick:print a ` every second\n"},
		{name: "colon in the name", flag: &BoolFlag{Name: "baz:qux"}, word: "--", want: "--baz\\:qux\n"},
		{name: "colons in the name and usage", flag: &StringFlag{Name: "foo:bar", Usage: "sets foo:bar"}, word: "--", want: "--foo\\:bar:sets foo:bar\n"},
		{name: "hidden bool flag", flag: &BoolFlag{Name: "secret", Hidden: true}, word: "--"},
		{name: "hidden string flag", flag: &StringFlag{Name: "secret", Hidden: true}, word: "--"},
		{name: "hidden inverse flag", flag: &BoolWithInverseFlag{Name: "secret", Hidden: true}, word: "--"},
		{name: "custom flag without a visibility", flag: &stubFlag{name: "custom"}, word: "--cus", want: "--custom\n"},

		// "-c" is a flag of its own, and not the start of "--config".
		{name: "short alias", flag: &StringFlag{Name: "config", Aliases: []string{"c"}}, word: "-c"},
		{name: "short alias after two dashes", flag: &StringFlag{Name: "config", Aliases: []string{"c"}}, word: "--c", want: "--config\n"},
		{name: "letter that is no short alias", flag: &StringFlag{Name: "config"}, word: "-c", want: "--config\n"},

		// Only the first name is suggested, but "--v" is not a flag.
		{name: "several long names", flag: &BoolFlag{Name: "verbose", Aliases: []string{"loud", "v"}}, word: "--", want: "--verbose\n"},
		{name: "short name after one dash", flag: &BoolFlag{Name: "v", Aliases: []string{"verbose"}}, word: "-", want: "-v\n"},
		{name: "short name after two dashes", flag: &BoolFlag{Name: "v", Aliases: []string{"verbose"}}, word: "--", want: "--verbose\n"},
		{name: "only a short name after two dashes", flag: &BoolFlag{Name: "x"}, word: "--"},
		// A name in the form of cli v1 ends at the comma.
		{name: "name with a comma", flag: &StringFlag{Name: "some-flag,s"}, word: "--s", want: "--some-flag\n"},

		{name: "inverse flag", flag: &BoolWithInverseFlag{Name: "color"}, word: "--", want: "--color\n--no-color\n"},
		{name: "inverse of a flag", flag: &BoolWithInverseFlag{Name: "color"}, word: "--no", want: "--no-color\n"},
		{name: "inverse of a short flag", flag: &BoolWithInverseFlag{Name: "d", Aliases: []string{"dry-run"}}, word: "--no", want: "--no-dry-run\n"},
		{name: "inverse of a flag with only a short name", flag: &BoolWithInverseFlag{Name: "d"}, word: "--", want: "--no-d\n"},
		{name: "custom inverse of a flag with only a short name", flag: &BoolWithInverseFlag{Name: "d", InversePrefix: "skip-"}, word: "--", want: "--skip-d\n"},
		{name: "inverse flag with a custom prefix", flag: &BoolWithInverseFlag{Name: "keep", InversePrefix: "dont-"}, word: "--", want: "--keep\n--dont-keep\n"},
		{name: "default prefix of a flag with a custom one", flag: &BoolWithInverseFlag{Name: "keep", InversePrefix: "dont-"}, word: "--no"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{HideHelp: true, Flags: []Flag{tt.flag}}
			assert.Equal(t, tt.want, tabComplete(t, cmd, tt.word))
		})
	}
}

func TestCompletionWithoutNames(t *testing.T) {
	cmd := &Command{HideHelp: true, Flags: []Flag{&namelessFlag{}, &StringFlag{Name: "config"}}}
	assert.Equal(t, "--config\n", tabComplete(t, cmd, "--con"))
}

func TestCompletionMutuallyExclusiveFlags(t *testing.T) {
	cmd := &Command{
		MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{
			Flags: [][]Flag{{&BoolFlag{Name: "alpha"}}, {&BoolFlag{Name: "also"}}},
		}},
	}
	assert.Equal(t, "--alpha\n--also\n", tabComplete(t, cmd, "--al"))
}

func TestCompletionAfterFlag(t *testing.T) {
	// The scripts send the same request for "--debug<TAB>" and "--debug <TAB>"
	// and keep what matches the word being typed. So a flag that needs nothing
	// more gets the longer flags and the subcommands.
	tests := []struct {
		name string
		word string
		want string
	}{
		{name: "bool flag", word: "--verbose", want: "sub\n"},
		{name: "short alias of a bool flag", word: "-v", want: "sub\n"},
		{name: "inverse of a bool flag", word: "--no-color", want: "sub\n"},
		{name: "value after an equals sign", word: "--format=json", want: "sub\n"},
		{name: "flag without its value", word: "--format"},
		// Bash sends the equals sign while the value is still being typed.
		{name: "equals sign without a value", word: "--format="},
		{name: "int flag without a value after equals sign", word: "--port="},
		{name: "short alias of a flag without its value", word: "-f"},
		{name: "flag that starts a longer one", word: "--debug", want: "--debug-level\nsub\n"},
		// The main name would look like the value of the alias.
		{name: "long alias without its value", word: "--form"},
		{name: "long alias of a bool flag", word: "--verb", want: "sub\n"},
		{name: "start of a flag and short alias", word: "--f", want: "--format\n"},
		{name: "start of a flag", word: "--ver", want: "--verbose\n"},
		// The user can type the flag that the scripts add.
		{name: "completion flag", word: completionFlag, want: "sub\n"},
	}
	for _, tt := range tests {
		newCmd := func() *Command {
			return &Command{
				Name:     "parent",
				HideHelp: true,
				Flags: []Flag{
					&BoolFlag{Name: "verbose", Aliases: []string{"v", "verb"}},
					&BoolWithInverseFlag{Name: "color"},
					&StringFlag{Name: "format", Aliases: []string{"f", "form"}},
					&IntFlag{Name: "port"},
					&BoolFlag{Name: "debug"},
					&StringFlag{Name: "debug-level"},
				},
				Commands: []*Command{{Name: "sub"}},
			}
		}
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tabComplete(t, newCmd(), tt.word))
			assert.Equal(t, tt.want, tabComplete(t, &Command{HideHelp: true, Commands: []*Command{newCmd()}}, "parent", tt.word))
		})
	}
}

// A value can start with a dash. What comes after it is the same as after any
// other value.
func TestCompletionAfterFlagValue(t *testing.T) {
	for _, value := range []string{"a", "-", "-x", "-f", "--fo"} {
		t.Run(value, func(t *testing.T) {
			newCmd := func() *Command {
				return &Command{
					Name:     "parent",
					HideHelp: true,
					Flags:    []Flag{&StringFlag{Name: "file", Aliases: []string{"f"}}, &BoolFlag{Name: "force"}},
					Commands: []*Command{{Name: "sub"}},
				}
			}
			assert.Equal(t, "sub\n", tabComplete(t, newCmd(), "--file", value))
			assert.Equal(t, "--force\n", tabComplete(t, newCmd(), "--file", value, "--fo"))

			cmd := &Command{HideHelp: true, Commands: []*Command{newCmd()}}
			assert.Equal(t, "sub\n", tabComplete(t, cmd, "parent", "-f", value))
			assert.Equal(t, "--force\n", tabComplete(t, cmd, "parent", "--fo"))
		})
	}
}

func TestCompletionAfterShortFlag(t *testing.T) {
	// "-c" is a flag of its own, and "--config" must not be offered as its value.
	// A hidden flag that takes no value is ignored.
	tests := []struct {
		name string
		flag Flag
		want string
	}{
		{name: "bool flag", flag: &BoolFlag{Name: "c"}},
		{name: "flag without its value", flag: &StringFlag{Name: "c"}},
		{name: "hidden bool flag", flag: &BoolFlag{Name: "c", Hidden: true}, want: "--config\n"},
		{name: "hidden flag without its value", flag: &StringFlag{Name: "c", Hidden: true}},
		{name: "custom flag without a visibility", flag: &stubFlag{name: "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{HideHelp: true, Flags: []Flag{tt.flag, &StringFlag{Name: "config"}}}
			assert.Equal(t, tt.want, tabComplete(t, cmd, "-c"))
		})
	}
}

func TestCompletionAfterShortFlagGroup(t *testing.T) {
	newCommand := func(flags ...Flag) *Command {
		return &Command{
			UseShortOptionHandling: true,
			HideHelp:               true,
			Flags:                  append([]Flag{&BoolFlag{Name: "v"}, &StringFlag{Name: "o"}}, flags...),
			Commands:               []*Command{{Name: "sub"}},
		}
	}
	for word, want := range map[string]string{
		"-vv":      "sub\n",
		"-vo=file": "sub\n",
		"-vo":      "",
		"-vo=":     "",
		"-o=":      "",
		"-vx":      "",
		"--vv":     "",
	} {
		t.Run(word, func(t *testing.T) {
			assert.Equal(t, want, tabComplete(t, newCommand(), word))
			sub := newCommand()
			sub.Name = "parent"
			assert.Equal(t, want, tabComplete(t, &Command{HideHelp: true, Commands: []*Command{sub}}, "parent", word))
		})
	}

	t.Run("name of a flag", func(t *testing.T) {
		assert.Empty(t, tabComplete(t, newCommand(&StringFlag{Name: "vv"}), "-vv"))
	})

	t.Run("without UseShortOptionHandling", func(t *testing.T) {
		cmd := newCommand()
		cmd.UseShortOptionHandling = false
		assert.Empty(t, tabComplete(t, cmd, "-vo=file"))
	})
}

func TestCompletionSubcommand(t *testing.T) {
	const helpCommand = "help:Shows a list of commands or help for one command\n"
	const helpFlag = "--help:show help\n"

	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "subcommand", args: []string{"remote"}, want: "add\n" + helpCommand},
		{name: "argument", args: []string{"remote", "something"}, want: "add\n" + helpCommand},
		{name: "one dash", args: []string{"remote", "-"}, want: "--url\n" + helpFlag + "--config\n"},
		{name: "two dashes", args: []string{"remote", "--"}, want: "--url\n" + helpFlag + "--config\n"},
		{name: "two dashes after an unknown flag", args: []string{"remote", "--x", "--"}, want: "--url\n" + helpFlag + "--config\n"},
		{name: "start of a flag", args: []string{"remote", "--u"}, want: "--url\n"},
		{name: "nested subcommand", args: []string{"remote", "add"}, want: helpCommand},
		{name: "one dash after a nested subcommand", args: []string{"remote", "add", "-"}, want: "-g\n" + helpFlag + "--config\n--url\n"},
		{name: "two dashes after a nested subcommand", args: []string{"remote", "add", "--"}, want: helpFlag + "--config\n--url\n"},
		{name: "start of the help flag", args: []string{"remote", "add", "--he"}, want: helpFlag},
		{name: "short flag of the root", args: []string{"remote", "-c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{
				Flags: []Flag{&StringFlag{Name: "config", Aliases: []string{"c"}}},
				Commands: []*Command{{
					Name:   "remote",
					Flags:  []Flag{&StringFlag{Name: "url"}},
					Action: failAction,
					Commands: []*Command{{
						Name:   "add",
						Flags:  []Flag{&StringFlag{Name: "g", Aliases: []string{"t"}}},
						Action: failAction,
					}},
				}},
			}
			assert.Equal(t, tt.want, tabComplete(t, cmd, tt.args...))
		})
	}
}

func TestCompletionAbbreviatedSubcommand(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{args: []string{"del", "--fo"}, want: "--force\n"},
		{args: []string{"del", "x"}, want: "leaf\n"},
		{args: []string{"--verbose", "del", "--fo"}, want: "--force\n"},
		{args: []string{"del", "le", "--de"}, want: "--deep\n"},
		// A flag that does not parse, or asks for help, changes nothing.
		{args: []string{"--help", "del", "x", "--count=abc", "--fo"}, want: "--force\n"},
		// The last word is the one being completed.
		{args: []string{"del"}, want: "delete\ndescribe\n"},
		// An ambiguous abbreviation is no error here.
		{args: []string{"de", "--ver"}, want: "--verbose\n"},
		{args: []string{"nope", "--ver"}, want: "--verbose\n"},
		{args: []string{"--", "del", "--fo"}},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			assert.Equal(t, tt.want, tabComplete(t, &Command{
				PrefixMatchCommands: true,
				HideHelpCommand:     true,
				Flags:               []Flag{&BoolFlag{Name: "verbose", Local: true}, &IntFlag{Name: "count"}},
				Action:              failAction,
				Commands: []*Command{
					{
						Name:                "delete",
						PrefixMatchCommands: true,
						HideHelpCommand:     true,
						Flags:               []Flag{&BoolFlag{Name: "force", Local: true}},
						Commands:            []*Command{{Name: "leaf", Flags: []Flag{&BoolFlag{Name: "deep"}}}},
					},
					{Name: "describe"},
				},
			}, tt.args...))
		})
	}
}

// A help or version flag before the subcommand prints nothing.
func TestCompletionAfterHelpOrVersionFlag(t *testing.T) {
	t.Setenv("APP_HELP", "true")
	for _, tt := range []struct {
		args []string
		help Flag
	}{
		{args: []string{"--help", "sub", "--fo"}, help: HelpFlag},
		{args: []string{"--version", "sub", "--fo"}, help: HelpFlag},
		{args: []string{"sub", "--fo"}, help: &BoolFlag{Name: "help", Local: true, Sources: EnvVars("APP_HELP")}},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			swap(t, &HelpFlag, tt.help)
			assert.Equal(t, "--force\n", tabComplete(t, &Command{
				Version:  "1.2.3",
				Commands: []*Command{{Name: "sub", Flags: []Flag{&BoolFlag{Name: "force"}}, Action: failAction}},
			}, tt.args...))
		})
	}
}

func TestCompletionInheritedFlags(t *testing.T) {
	newCommand := func(name string, subcommands ...*Command) *Command {
		return &Command{
			Name: name,
			Flags: []Flag{
				&StringFlag{Name: "param-" + name + "-one"},
				&StringFlag{Name: "param-" + name + "-two"},
				&StringFlag{Name: "param-" + name + "-hidden", Hidden: true},
				&BoolFlag{Name: "other-" + name},
			},
			Action:   failAction,
			Commands: subcommands,
		}
	}

	tests := []struct {
		name string
		path []string
		want string
	}{
		{name: "root", want: "--param-app-one\n--param-app-two\n"},
		{name: "subcommand", path: []string{"sub"}, want: "--param-sub-one\n--param-sub-two\n--param-app-one\n--param-app-two\n"},
		{
			name: "nested subcommand",
			path: []string{"sub", "nested"},
			want: "--param-nested-one\n--param-nested-two\n--param-app-one\n--param-app-two\n--param-sub-one\n--param-sub-two\n",
		},
	}
	for _, tt := range tests {
		// Arguments before the flag do not change what is suggested.
		for _, positional := range [][]string{nil, {"first"}, {"first", "second"}} {
			t.Run(fmt.Sprintf("%s with %d arguments", tt.name, len(positional)), func(t *testing.T) {
				cmd := newCommand("app", newCommand("sub", newCommand("nested")))
				assert.Equal(t, tt.want, tabComplete(t, cmd, slices.Concat(tt.path, positional, []string{"--pa"})...))
			})
		}
	}

	t.Run("flag that the subcommand has too", func(t *testing.T) {
		shared := &BoolFlag{Name: "verbose"}
		cmd := &Command{
			Flags:    []Flag{shared},
			Commands: []*Command{{Name: "sub", Flags: []Flag{shared}}},
		}
		assert.Equal(t, "--verbose\n", tabComplete(t, cmd, "sub", "--ver"))
	})

	t.Run("subcommand that skips flag parsing", func(t *testing.T) {
		cmd := &Command{
			Flags:    []Flag{&BoolFlag{Name: "root-flag"}},
			Commands: []*Command{{Name: "exec", SkipFlagParsing: true}},
		}
		assert.Empty(t, tabComplete(t, cmd, "exec", "--r"))
	})

	t.Run("after a persistent flag on a subcommand", func(t *testing.T) {
		for _, tc := range []struct {
			word, want string
		}{
			{"--debug", "--debug-level\nchild\n"},
			{"--secret", "child\n"},
			{"-c", ""},
		} {
			cmd := &Command{
				HideHelp: true,
				Flags: []Flag{
					&BoolFlag{Name: "debug"},
					&BoolFlag{Name: "secret", Hidden: true},
					&StringFlag{Name: "c", Hidden: true},
				},
				Commands: []*Command{{
					Name:     "sub",
					HideHelp: true,
					Flags:    []Flag{&StringFlag{Name: "debug-level"}, &StringFlag{Name: "config"}},
					Commands: []*Command{{Name: "child"}},
				}},
			}
			assert.Equal(t, tc.want, tabComplete(t, cmd, "sub", tc.word), tc.word)
		}
	})

	t.Run("after a persistent flag with a name taken by a nearer one", func(t *testing.T) {
		for _, tc := range []struct {
			word, want string
		}{
			{"--verbose", "child\n"},
			{"--output=json", "child\n"},
			{"-c", "--config\n"}, // nested does not accept the -c of the root
		} {
			cmd := &Command{
				HideHelp: true,
				Flags: []Flag{
					&BoolFlag{Name: "verbose", Aliases: []string{"v"}},
					&StringFlag{Name: "output", Aliases: []string{"o"}},
					&StringFlag{Name: "config", Aliases: []string{"c"}},
				},
				Commands: []*Command{{
					Name:     "sub",
					HideHelp: true,
					Flags: []Flag{
						&StringFlag{Name: "value", Aliases: []string{"v"}},
						&StringFlag{Name: "owner", Aliases: []string{"o"}},
						&StringFlag{Name: "config"},
					},
					Commands: []*Command{{
						Name:     "nested",
						HideHelp: true,
						Commands: []*Command{{Name: "child"}},
					}},
				}},
			}
			assert.Equal(t, tc.want, tabComplete(t, cmd, "sub", "nested", tc.word), tc.word)
		}
	})
}

// A ShellComplete can complete another command, which was not parsed.
func TestCompletionInheritedFlagsOfUnparsedCommand(t *testing.T) {
	cmd := &Command{
		HideHelp: true,
		Flags:    []Flag{&StringFlag{Name: "config"}},
		Commands: []*Command{{Name: "sub", HideHelp: true, Flags: []Flag{&StringFlag{Name: "count"}}}},
		ShellComplete: func(ctx context.Context, cmd *Command) {
			DefaultCompleteWithFlags(ctx, cmd.Command("sub"))
		},
	}
	assert.Equal(t, "--count\n--config\n", tabComplete(t, cmd, "--c"))
}

func TestCompletionAfterFlagThatBeforeRemoved(t *testing.T) {
	cmd := &Command{
		HideHelp: true,
		Flags:    []Flag{&BoolFlag{Name: "old"}},
		Commands: []*Command{{Name: "sub"}},
		Before: func(ctx context.Context, cmd *Command) (context.Context, error) {
			cmd.Flags = nil
			return ctx, nil
		},
	}
	assert.Equal(t, "sub\n", tabComplete(t, cmd, "--old"))
}

func TestCompletionAfterDoubleDash(t *testing.T) {
	// Only arguments are accepted after a "--", so nothing is suggested. The
	// action must not run either: https://github.com/urfave/cli/issues/1993
	newCommand := func() *Command {
		return &Command{
			Flags:  []Flag{&BoolFlag{Name: "verbose"}},
			Action: failAction,
			Commands: []*Command{{
				Name:     "sub",
				Action:   failAction,
				Commands: []*Command{{Name: "nested", Action: failAction}},
			}},
		}
	}

	for _, args := range [][]string{
		{"--", "arg"},
		{"--", "first", "second"},
		{"--", "--verb"},
		{"sub", "--", "arg"},
		{"sub", "--", "--verb"},
		{"sub", "nested", "--", "arg"},
		{"sub", "nested", "--", "--verb"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			assert.Empty(t, tabComplete(t, newCommand(), args...))
		})
	}

	t.Run("does not affect the next run", func(t *testing.T) {
		cmd := newCommand()
		assert.Empty(t, tabComplete(t, cmd, "--", "arg"))
		assert.Equal(t, "--verbose\n", tabComplete(t, cmd, "--verb"))
	})
}

func TestCompletionAfterDoubleDashValue(t *testing.T) {
	cmd := &Command{
		Flags: []Flag{
			&StringFlag{Name: "delimiter"},
			&BoolFlag{Name: "verbose"},
		},
		Action:   failAction,
		Commands: []*Command{{Name: "sub", Action: failAction}},
	}
	for _, args := range [][]string{
		{"--delimiter", "--", "--verb"},
		{"--delimiter", "--", "sub", "--verb"},
		{"sub", "--delimiter", "--", "--verb"},
	} {
		assert.Equal(t, "--verbose\n", tabComplete(t, cmd, args...), args)
		assert.Equal(t, "--", cmd.String("delimiter"))
	}
	// A second double dash still ends flag parsing.
	assert.Empty(t, tabComplete(t, cmd, "--delimiter", "--", "--", "--verb"))
}

func TestCompletionAfterDefaultCommandFlag(t *testing.T) {
	// In a normal run, the default command gets these arguments, so its flags
	// are the ones to suggest.
	tests := []struct {
		args []string
		want string
	}{
		{args: []string{"--delimiter", "--", "--ver"}, want: "--verify\n--verbose\n"},
		{args: []string{"-d", "--", "--ver"}, want: "--verify\n--verbose\n"},
		{args: []string{"-4d", "--", "--ver"}, want: "--verify\n--verbose\n"},
		{args: []string{"--verbose", "--delimiter", "--", "--veri"}, want: "--verify\n"},
		{args: []string{"arg", "--delimiter", "--", "--ver"}, want: "--verify\n--verbose\n"},
		{args: []string{"--delimiter=--", "--ver"}, want: "--verify\n--verbose\n"},
		{args: []string{"--delimiter", "value"}, want: "nested\n"},
		{args: []string{"--delimiter", "--", "--", "--ver"}},
		{args: []string{"--", "--delimiter", "--ver"}},
		// The flag is the word being completed, so the root command answers.
		{args: []string{"--delimiter"}, want: "--delimiter-of-root\n"},
		// Without one before that word, the root command answers and offers the
		// flags of both.
		{args: []string{"arg", "--ver"}, want: "--verbose\n--version-of-root\n--verify\n"},
		{args: []string{"--veri"}, want: "--verify\n"},
		{args: []string{"-d"}},
		{args: []string{"other", "--delimiter", "--", "--ver"}},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			cmd := &Command{
				HideHelp:               true,
				UseShortOptionHandling: true,
				DefaultCommand:         "sub",
				Flags: []Flag{
					&BoolFlag{Name: "verbose"},
					&BoolFlag{Name: "version-of-root", Local: true},
					&BoolFlag{Name: "delimiter-of-root", Local: true},
				},
				Action: failAction,
				Commands: []*Command{
					{
						Name:     "sub",
						HideHelp: true,
						Flags: []Flag{
							&StringFlag{Name: "delimiter", Aliases: []string{"d"}},
							&BoolFlag{Name: "4"},
							&BoolFlag{Name: "verify"},
						},
						Action:   failAction,
						Commands: []*Command{{Name: "nested", Action: failAction}},
					},
					{Name: "other", HideHelp: true, Action: failAction},
				},
			}
			assert.Equal(t, tt.want, tabComplete(t, cmd, tt.args...))
		})
	}
}

func TestCompletionDefaultCommandFlags(t *testing.T) {
	shared := &StringFlag{Name: "shared"}
	newCommand := func() *Command {
		return &Command{
			HideHelp:       true,
			DefaultCommand: "sub",
			Flags:          []Flag{&StringFlag{Name: "config", Aliases: []string{"c"}, Usage: "of root"}, shared},
			Action:         failAction,
			Commands: []*Command{{
				Name:     "sub",
				HideHelp: true,
				Flags: []Flag{
					// These names mean the flags of the root command.
					&StringFlag{Name: "config", Usage: "of sub"},
					&BoolFlag{Name: "c", Aliases: []string{"count"}},
					&BoolFlag{Name: "secret", Hidden: true},
					shared,
				},
				Action: failAction,
			}},
		}
	}
	assert.Equal(t, "--config:of root\n--shared\n--count\n", tabComplete(t, newCommand(), "--"))

	t.Run("without flag parsing", func(t *testing.T) {
		cmd := newCommand()
		cmd.SkipFlagParsing = true
		assert.Equal(t, "--config:of root\n--shared\n", tabComplete(t, cmd, "--"))
	})

	t.Run("fish", func(t *testing.T) {
		script, err := newCommand().ToFishCompletion()
		require.NoError(t, err)
		root := "complete -c  -n '__fish__no_subcommand' -f "
		for _, flag := range []string{"-l config -s c -r -d 'of root'", "-l shared -r", "-l count"} {
			assert.Equal(t, 1, strings.Count(script, root+flag+"\n"), flag)
		}
		assert.NotContains(t, script, root+"-l config -r")
	})
}

func TestCompletionAfterInvalidFlagValue(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{args: []string{"--number", "bad", "--verb"}, want: "--verbose\n"},
		{args: []string{"--number", "--", "--verb"}, want: "--verbose\n"},
		{args: []string{"--number", "bad", "--delimiter", "--", "--verb"}, want: "--verbose\n"},
		{args: []string{"--number", "bad", "sub", "--q"}, want: "--quiet\n"},
		// The word being completed is the value of the flag before it.
		{args: []string{"--number", "bad", "--delimiter", "--verb"}, want: "sub\n"},
		{args: []string{"--number", "bad", "--", "--verb"}},
		{args: []string{"--verbose=bad", "--", "--verb"}},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			cmd := &Command{
				HideHelp: true,
				Flags: []Flag{
					&IntFlag{Name: "number"},
					&StringFlag{Name: "delimiter"},
					&BoolFlag{Name: "verbose"},
				},
				Action:   failAction,
				Commands: []*Command{{Name: "sub", Flags: []Flag{&BoolFlag{Name: "quiet"}}, Action: failAction}},
			}
			assert.Equal(t, tt.want, tabComplete(t, cmd, tt.args...))
		})
	}
}

func TestCompletionNotRequested(t *testing.T) {
	const undefined = "flag provided but not defined: "

	tests := []struct {
		name    string
		enabled bool
		args    []string
		wantErr string
	}{
		{name: "disabled", args: []string{completionFlag}, wantErr: undefined + "-generate-shell-completion"},
		{name: "disabled for a subcommand", args: []string{"sub", completionFlag}, wantErr: undefined + "-generate-shell-completion"},
		{name: "disabled after an unknown flag", args: []string{"sub", "arg", "--pa", completionFlag}, wantErr: undefined + "-pa"},
		{name: "not the last argument", enabled: true, args: []string{completionFlag, "arg"}, wantErr: undefined + "-generate-shell-completion"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{
				EnableShellCompletion: tt.enabled,
				Action:                failAction,
				Commands: []*Command{{
					Name:   "sub",
					Flags:  []Flag{&StringFlag{Name: "param"}},
					Action: failAction,
				}},
			}
			_, err := run(t, cmd, tt.args...)
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestCompletionWithoutProgramName(t *testing.T) {
	var out strings.Builder
	cmd := &Command{
		EnableShellCompletion: true,
		HideHelp:              true,
		ShellComplete:         DefaultCompleteWithFlags,
		Writer:                &out,
		Action: func(_ context.Context, cmd *Command) error {
			fmt.Fprintln(cmd.Writer, "the action ran")
			return nil
		},
		Commands: []*Command{{Name: "sub"}},
	}

	require.NoError(t, cmd.Run(t.Context(), nil))
	assert.Equal(t, "the action ran\n", out.String())

	out.Reset()
	require.NoError(t, cmd.Run(t.Context(), []string{completionFlag}))
	assert.Equal(t, "sub\n", out.String())
}

func TestCompletionArguments(t *testing.T) {
	t.Run("come from Run", func(t *testing.T) {
		// https://github.com/urfave/cli/issues/2486
		swap(t, &os.Args, []string{"app", "--verb"})

		cmd := &Command{
			HideHelp: true,
			Flags:    []Flag{&BoolFlag{Name: "verbose"}},
			Commands: []*Command{{
				Name: "sub",
				// A custom function may pass a Command without a parent.
				ShellComplete: func(ctx context.Context, cmd *Command) {
					DefaultCompleteWithFlags(ctx, &Command{Flags: cmd.Flags, Writer: cmd.Root().Writer})
				},
				Flags: []Flag{&BoolFlag{Name: "quiet"}},
			}},
		}
		assert.Equal(t, "sub\n", tabComplete(t, cmd))
		assert.Equal(t, "--quiet\n", tabComplete(t, cmd, "sub", "--q"))
	})

	t.Run("come from a subcommand if the context is not from Run", func(t *testing.T) {
		cmd := &Command{
			HideHelp: true,
			Commands: []*Command{{
				Name: "sub",
				ShellComplete: func(_ context.Context, cmd *Command) {
					DefaultCompleteWithFlags(t.Context(), cmd)
				},
				Flags: []Flag{&BoolFlag{Name: "quiet"}},
			}},
		}
		assert.Equal(t, "--quiet\n", tabComplete(t, cmd, "sub", "--q"))
	})

	t.Run("come from a nested Run", func(t *testing.T) {
		cmd := &Command{
			HideHelp: true,
			Commands: []*Command{{
				Name: "sub",
				ShellComplete: func(ctx context.Context, _ *Command) {
					plugin := &Command{
						Name:          "plugin",
						HideHelp:      true,
						ShellComplete: DefaultCompleteWithFlags,
						Flags:         []Flag{&BoolFlag{Name: "quiet"}},
					}
					assert.NoError(t, plugin.Run(ctx, []string{"plugin", "--q", completionFlag}))
				},
			}},
		}
		assert.Equal(t, "--quiet\n", tabComplete(t, cmd, "sub", "arg"))
	})

	t.Run("come from os.Args outside Run", func(t *testing.T) {
		swap(t, &os.Args, []string{"app", "--verb", completionFlag})

		for name, complete := range map[string]ShellCompleteFunc{
			"DefaultCompleteWithFlags":   DefaultCompleteWithFlags,
			"DefaultRootCommandComplete": DefaultRootCommandComplete,
			"DefaultAppComplete":         DefaultAppComplete,
		} {
			t.Run(name, func(t *testing.T) {
				var out strings.Builder
				complete(t.Context(), &Command{Writer: &out, Flags: []Flag{&BoolFlag{Name: "verbose"}}})
				assert.Equal(t, "--verbose\n", out.String())
			})
		}
	})
}

// A completion script leaves stdin connected to the terminal, so reading
// arguments from it would block until the user types something.
func TestCompletionReadArgsFromStdin(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "command", want: "sub\n"},
		{name: "flag", args: []string{"--na"}, want: "--name\n"},
		{name: "subcommand flag", args: []string{"sub", "--q"}, want: "--quiet\n"},
		{name: "after a double dash", args: []string{"--", "a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdin := strings.NewReader("typed later\n")
			cmd := &Command{
				ReadArgsFromStdin: true,
				Reader:            stdin,
				HideHelp:          true,
				Flags:             []Flag{&StringFlag{Name: "name"}},
				Action:            failAction,
				Commands:          []*Command{{Name: "sub", Flags: []Flag{&BoolFlag{Name: "quiet"}}, Action: failAction}},
			}
			assert.Equal(t, tt.want, tabComplete(t, cmd, tt.args...))
			assert.Equal(t, int(stdin.Size()), stdin.Len(), "stdin was read")
		})
	}
}

func TestCompletionNilCommand(t *testing.T) {
	for _, word := range []string{"sub", "--verb"} {
		swap(t, &os.Args, []string{"app", word, completionFlag})
		assert.NotPanics(t, func() { DefaultCompleteWithFlags(t.Context(), nil) })
	}
}

// A custom function may pass a Command that never ran, which has no arguments.
func TestCompletionStopOnNthArgWithoutRun(t *testing.T) {
	swap(t, &os.Args, []string{"app", "--verb", completionFlag})

	var out strings.Builder
	cmd := &Command{StopOnNthArg: new(0), Flags: []Flag{&BoolFlag{Name: "verbose"}}, Writer: &out}
	DefaultCompleteWithFlags(t.Context(), cmd)
	assert.Equal(t, "--verbose\n", out.String())
}

func TestCompletionCustomFunction(t *testing.T) {
	// The function gets the arguments that are left after parsing. A flag that
	// is unknown, or whose value is missing or invalid, is not an error.
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{name: "unknown flag", args: []string{"--undefined"}, want: []string{"--undefined"}},
		{name: "unknown flag after an argument", args: []string{"value", "--undefined"}, want: []string{"value", "--undefined"}},
		{name: "flag without its value", args: []string{"--number"}, want: []string{"--number"}},
		{name: "flag with an invalid value", args: []string{"--number", "forty-two"}, want: []string{}},
		{name: "argument after an invalid value", args: []string{"--number", "forty-two", "arg"}, want: []string{"arg"}},
		{name: "flag with a value", args: []string{"--number", "42"}, want: []string{}},
		{name: "argument after a flag", args: []string{"--number", "42", "arg"}, want: []string{"arg"}},
		{name: "short flags without a value", args: []string{"-an"}, want: []string{"-an"}},
		{name: "short flags with an unknown one", args: []string{"-ax"}, want: []string{"-ax"}},
		{name: "short flags with a value in the middle", args: []string{"-na"}, want: []string{"-na"}},
		{name: "short flags with a value", args: []string{"-an", "42"}, want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			cmd := &Command{
				UseShortOptionHandling: true,
				Flags: []Flag{
					&BoolFlag{Name: "a"},
					&IntFlag{Name: "number", Aliases: []string{"n"}},
				},
				ShellComplete: func(_ context.Context, cmd *Command) { got = cmd.Args().Slice() },
				Action:        failAction,
			}
			assert.Empty(t, tabComplete(t, cmd, tt.args...))
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCompletionWithCustomCommandMatcher(t *testing.T) {
	for _, tc := range []struct {
		name, match, defaultCommand, want string
	}{
		{"declined alias", "", "", "tasks"},
		{"declined alias with a default command", "", "archive", "archive"},
		{"accepted alias", "review", "", "review"},
		{"redirected alias", "archive", "", "archive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls, before int
			var completed, ran []string
			complete := func(_ context.Context, cmd *Command) {
				completed = append(completed, cmd.Name)
			}
			action := func(_ context.Context, cmd *Command) error {
				ran = append(ran, cmd.Name)
				return nil
			}
			cmd := &Command{
				Name:           "tasks",
				DefaultCommand: tc.defaultCommand,
				SuggestCommandFunc: func(_ []*Command, arg string) string {
					calls++
					assert.Equal(t, "rv", arg)
					return tc.match
				},
				Before: func(ctx context.Context, _ *Command) (context.Context, error) {
					before++
					return ctx, nil
				},
				ShellComplete: complete,
				Action:        action,
				Commands: []*Command{
					{Name: "review", Aliases: []string{"rv"}, ShellComplete: complete, Action: action},
					{Name: "archive", ShellComplete: complete, Action: action},
				},
			}

			tabComplete(t, cmd, "rv")
			assert.Empty(t, ran)
			assert.Equal(t, []string{tc.want}, completed)
			assert.Equal(t, 1, calls)
			assert.Equal(t, 1, before)
		})
	}
}

func TestCompletionBefore(t *testing.T) {
	type contextKey struct{}

	t.Run("runs for every command", func(t *testing.T) {
		addName := func(ctx context.Context, cmd *Command) (context.Context, error) {
			names, _ := ctx.Value(contextKey{}).(string)
			return context.WithValue(ctx, contextKey{}, names+cmd.Name+" "), nil
		}
		cmd := &Command{
			Before: addName,
			After:  failAction,
			Commands: []*Command{{
				Name:   "index",
				Before: addName,
				Commands: []*Command{{
					Name:   "show",
					Before: addName,
					ShellComplete: func(ctx context.Context, cmd *Command) {
						fmt.Fprintln(cmd.Root().Writer, ctx.Value(contextKey{}))
					},
					Action: failAction,
				}},
			}},
		}
		assert.Equal(t, "app index show \n", tabComplete(t, cmd, "index", "show"))
	})

	t.Run("its error stops the completion", func(t *testing.T) {
		beforeErr := errors.New("load config")
		cmd := &Command{
			EnableShellCompletion: true,
			Before:                func(context.Context, *Command) (context.Context, error) { return nil, beforeErr },
			Commands:              []*Command{{Name: "sub"}},
		}
		out, err := run(t, cmd, completionFlag)
		assert.ErrorIs(t, err, beforeErr)
		assert.Empty(t, out)
	})
}

// Before and ShellComplete see the values that Sources give the flags, as in a
// normal run.
func TestCompletionFlagSources(t *testing.T) {
	tests := []struct {
		name string
		args []string
		port string
		want string
	}{
		{name: "root", port: "80", want: "[token] token=secret\n"},
		{
			name: "subcommand",
			args: []string{"deploy"},
			port: "80",
			want: "[token region zones port] token=secret region=eu zones=[a b] port=80\n",
		},
		{
			name: "command line takes precedence",
			args: []string{"deploy", "--region", "us"},
			port: "80",
			want: "[token region zones port] token=secret region=us zones=[a b] port=80\n",
		},
		{
			name: "invalid value is ignored",
			args: []string{"deploy"},
			port: "http",
			want: "[token region zones] token=secret region=eu zones=[a b] port=8080\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_TOKEN", "secret")
			t.Setenv("APP_REGION", "eu")
			t.Setenv("APP_ZONES", "a;b")
			t.Setenv("APP_PORT", tt.port)

			cmd := &Command{
				Flags: []Flag{&StringFlag{Name: "token", Sources: EnvVars("APP_TOKEN")}},
				Before: func(ctx context.Context, cmd *Command) (context.Context, error) {
					if cmd.String("token") == "" {
						return ctx, errors.New("no token")
					}
					return ctx, nil
				},
				ShellComplete: func(_ context.Context, cmd *Command) {
					fmt.Fprintf(cmd.Writer, "%v token=%s\n", cmd.FlagNames(), cmd.String("token"))
				},
				Action: failAction,
				Commands: []*Command{{
					Name:               "deploy",
					SliceFlagSeparator: ";",
					Flags: []Flag{
						&StringFlag{Name: "region", Sources: EnvVars("APP_REGION")},
						&StringSliceFlag{Name: "zones", Sources: EnvVars("APP_ZONES")},
						&IntFlag{Name: "port", Value: 8080, Sources: EnvVars("APP_PORT")},
					},
					ShellComplete: func(_ context.Context, cmd *Command) {
						fmt.Fprintf(cmd.Writer, "%v token=%s region=%s zones=%v port=%d\n", cmd.FlagNames(),
							cmd.String("token"), cmd.String("region"), cmd.StringSlice("zones"), cmd.Int("port"))
					},
					Action: failAction,
				}},
			}
			assert.Equal(t, tt.want, tabComplete(t, cmd, tt.args...))
		})
	}
}

// An invalid value for a flag of a parent command does not keep a subcommand
// from completing.
func TestCompletionInvalidParentFlagSource(t *testing.T) {
	for _, env := range []string{"APP_PORT", "APP_HELP", "APP_VERSION"} {
		t.Run(env, func(t *testing.T) {
			t.Setenv(env, "invalid")
			swap[Flag](t, &HelpFlag, &BoolFlag{Name: "help", Sources: EnvVars("APP_HELP"), Local: true})
			swap[Flag](t, &VersionFlag, &BoolFlag{Name: "version", Sources: EnvVars("APP_VERSION"), Local: true})

			newCmd := func() *Command {
				return &Command{
					Version: "1.0",
					Flags:   []Flag{&IntFlag{Name: "port", Sources: EnvVars("APP_PORT")}},
					Commands: []*Command{{
						Name:     "deploy",
						HideHelp: true,
						Commands: []*Command{{Name: "status"}},
						Action:   noop,
					}},
				}
			}
			assert.Equal(t, "status\n", tabComplete(t, newCmd(), "deploy"))

			// A normal run still reports it.
			_, err := run(t, newCmd(), "deploy")
			assert.ErrorContains(t, err, env)
		})
	}
}

// A flag listed in two commands is split with the separators of the command
// being completed.
func TestCompletionSharedFlagSources(t *testing.T) {
	t.Setenv("APP_ZONES", "a;b")
	zones := &StringSliceFlag{Name: "zones", Sources: EnvVars("APP_ZONES")}
	cmd := &Command{Commands: []*Command{
		{
			Name:               "deploy",
			SliceFlagSeparator: ";",
			Flags:              []Flag{zones},
			ShellComplete: func(_ context.Context, cmd *Command) {
				fmt.Fprintln(cmd.Writer, cmd.StringSlice("zones"))
			},
			Action: failAction,
		},
		{Name: "list", Flags: []Flag{zones}},
	}}
	assert.Equal(t, "[a b]\n", tabComplete(t, cmd, "deploy"))
}

// Once StopOnNthArg stops flag parsing, remaining dash-prefixed tokens are
// positional arguments and must not be completed as flags.
func TestCompletionStopOnNthArg(t *testing.T) {
	newCmd := func(stop *int) *Command {
		return &Command{
			HideHelp:     true,
			StopOnNthArg: stop,
			Flags: []Flag{
				&BoolFlag{Name: "verbose"},
				&StringFlag{Name: "name"},
			},
			Action: failAction,
			Commands: []*Command{{
				Name:     "sub",
				HideHelp: true,
				Flags:    []Flag{&BoolFlag{Name: "quiet"}},
				Action:   failAction,
			}},
		}
	}

	tests := []struct {
		name string
		stop *int
		args []string
		want string
	}{
		{name: "zero stops partial flag", stop: new(0), args: []string{"--ver"}, want: ""},
		{name: "zero stops complete flag", stop: new(0), args: []string{"--verbose"}, want: ""},
		{name: "zero stops double dash", stop: new(0), args: []string{"--"}, want: ""},
		{name: "zero still completes commands", stop: new(0), want: "sub\n"},
		{name: "zero still completes subcommand flags", stop: new(0), args: []string{"sub", "--q"}, want: "--quiet\n"},
		{name: "one completes flag before arg", stop: new(1), args: []string{"--ver"}, want: "--verbose\n"},
		{name: "one completes flag after flag value", stop: new(1), args: []string{"--name", "val", "--ver"}, want: "--verbose\n"},
		{name: "one stops partial flag after arg", stop: new(1), args: []string{"arg1", "--ver"}, want: ""},
		{name: "one stops complete flag after arg", stop: new(1), args: []string{"arg1", "--verbose"}, want: ""},
		{name: "one stops double dash after arg", stop: new(1), args: []string{"arg1", "--"}, want: ""},
		{name: "one stops single dash after arg", stop: new(1), args: []string{"arg1", "-"}, want: ""},
		{name: "one stops flag after flag value and arg", stop: new(1), args: []string{"--name", "val", "arg1", "--ver"}, want: ""},
		{name: "two completes flag after first arg", stop: new(2), args: []string{"arg1", "--ver"}, want: "--verbose\n"},
		{name: "two stops flag after second arg", stop: new(2), args: []string{"arg1", "arg2", "--ver"}, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tabComplete(t, newCmd(tt.stop), tt.args...))
		})
	}

	t.Run("subcommand StopOnNthArg stops persistent and local flags", func(t *testing.T) {
		cmd := &Command{
			HideHelp: true,
			Flags:    []Flag{&BoolFlag{Name: "global"}},
			Commands: []*Command{{
				Name:         "exec",
				HideHelp:     true,
				StopOnNthArg: new(1),
				Flags:        []Flag{&BoolFlag{Name: "local"}},
				Action:       failAction,
			}},
		}
		assert.Equal(t, "--global\n", tabComplete(t, cmd, "exec", "--g"))
		assert.Equal(t, "--local\n", tabComplete(t, cmd, "exec", "--l"))
		assert.Empty(t, tabComplete(t, cmd, "exec", "host", "--g"))
		assert.Empty(t, tabComplete(t, cmd, "exec", "host", "--l"))
	})

	// In a normal run, the default command parses the arguments that are left.
	t.Run("default command completes its flags", func(t *testing.T) {
		cmd := newCmd(new(1))
		cmd.DefaultCommand = "sub"
		assert.Equal(t, "--quiet\n--verbose\n--name\n", tabComplete(t, cmd, "arg1", "--"))
		cmd.Commands[0].StopOnNthArg = new(1)
		assert.Empty(t, tabComplete(t, cmd, "arg1", "--"))
	})

	t.Run("does not affect the next run", func(t *testing.T) {
		cmd := newCmd(new(1))
		assert.Empty(t, tabComplete(t, cmd, "arg1", "--ver"))
		assert.Equal(t, "--verbose\n", tabComplete(t, cmd, "--ver"))
	})

	t.Run("custom ShellComplete still runs after StopOnNthArg", func(t *testing.T) {
		cmd := &Command{
			HideHelp:     true,
			StopOnNthArg: new(1),
			Flags:        []Flag{&BoolFlag{Name: "verbose"}},
			ShellComplete: func(_ context.Context, cmd *Command) {
				fmt.Fprintln(cmd.Writer, strings.Join(cmd.Args().Slice(), ","))
			},
			Action: failAction,
		}
		assert.Equal(t, "host,--remote\n", tabComplete(t, cmd, "host", "--remote"))
	})
}
