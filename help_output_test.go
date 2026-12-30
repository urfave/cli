package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wrapHelpAt returns a HelpPrinter that wraps the default help at width.
func wrapHelpAt(width int) HelpPrinterFunc {
	return func(w io.Writer, templ string, data any) {
		HelpPrinterCustom(w, templ, data, map[string]any{"wrapAt": func() int { return width }})
	}
}

// helpAuthor is an author with a String method.
type helpAuthor struct{ name string }

func (a helpAuthor) String() string { return a.name + " (stringer)" }

// newHelpOutputTestCommand returns a command that uses every part of the help.
func newHelpOutputTestCommand() *Command {
	type person struct{ Name, Email string }

	return &Command{
		Name:    "app",
		Usage:   "a test application\nwith a multi-line usage",
		Version: "1.2.3",
		Description: "This is a long description of the application,\n" +
			"spanning multiple lines.\n\nAnd paragraphs.",
		Authors: []any{
			"Alice <alice@example.com>",
			person{Name: "Bob", Email: "bob@example.com"},
			&person{Name: "Carol", Email: "carol@example.com"},
			helpAuthor{name: "Dave"},
			nil,
		},
		Copyright: "(c) 2026 Somebody\nAll rights reserved.",
		Arguments: []Argument{&StringArg{Name: "root-arg"}},
		Flags: []Flag{
			&StringFlag{Name: "config", Aliases: []string{"c"}, Usage: "config `FILE`", Category: "Configuration"},
			&BoolFlag{Name: "debug", Usage: "enable debug output", Category: "Logging"},
			&StringFlag{Name: "log", Usage: "log file\nwith a multi-line usage", Category: "Logging"},
			&IntFlag{Name: "level", Value: 3, Usage: "some level"},
			&BoolFlag{Name: "hidden", Hidden: true},
		},
		Commands: []*Command{
			{
				Name:        "create",
				Aliases:     []string{"cr", "new"},
				Usage:       "create a thing",
				Category:    "Lifecycle",
				Description: "Creates a thing.\nWith a multi-line description.",
				Arguments: []Argument{
					&StringArg{Name: "id", Required: true},
					&StringArg{Name: "bundle"},
					&StringArg{Name: "extra", UsageText: "[extra...]"},
				},
				Flags: []Flag{
					&StringFlag{Name: "pid-file", Usage: "write pid to `FILE`", Local: true},
					&BoolFlag{Name: "detach", Aliases: []string{"d"}, Usage: "detach", Category: "Run options", Local: true},
				},
			},
			{
				Name:     "delete",
				Usage:    "delete a thing\nwith a multi-line usage",
				Category: "Lifecycle",
				Flags: []Flag{
					&BoolFlag{Name: "force", Aliases: []string{"f"}, Usage: "force deletion", Local: true},
				},
			},
			{
				Name:      "exec",
				Usage:     "execute a thing",
				ArgsUsage: "<id> <command> [args...]",
			},
			{
				Name:      "list",
				Aliases:   []string{"ls"},
				Usage:     "list things",
				UsageText: "app list [options]\n\napp ls",
			},
			{
				Name:   "hidden-command",
				Hidden: true,
			},
			{
				Name:      "plugin",
				Usage:     "manage plugins",
				UsageText: "app plugin <command>\n\napp plugin help",
				Category:  "Extensions",
				Commands: []*Command{
					{Name: "install", Usage: "install a plugin"},
				},
			},
			{
				Name:    "config",
				Aliases: []string{"cfg"},
				Usage:   "manage configuration",
				Commands: []*Command{
					{Name: "show", Aliases: []string{"s"}, Usage: "show configuration"},
					{
						Name:    "set-a-very-long-name",
						Aliases: []string{"set"},
						Usage:   "set\nconfiguration",
						Flags: []Flag{
							&BoolFlag{Name: "global", Aliases: []string{"g"}, Usage: "set globally", Local: true},
						},
					},
				},
			},
		},
		EnableShellCompletion: true,
	}
}

// The golden file has the help and the fish completion of the same commands. It
// is the same with and without the build tag urfave_cli_no_template.
func TestHelpGolden(t *testing.T) {
	var got strings.Builder
	section := func(title, text string) {
		got.WriteString("=== " + title + "\n" + text)
	}
	runSection := func(name string, cmd *Command, args ...string) {
		section(name+": "+strings.Join(args, " "), mustRun(t, cmd, args...))
	}

	runSection("root", newHelpOutputTestCommand(), "--help")
	runSection("root help command", newHelpOutputTestCommand(), "help")
	runSection("command", newHelpOutputTestCommand(), "create", "--help")
	runSection("help command", newHelpOutputTestCommand(), "help", "create")
	runSection("command no categories", newHelpOutputTestCommand(), "delete", "--help")
	runSection("command args usage", newHelpOutputTestCommand(), "exec", "--help")
	runSection("command usage text", newHelpOutputTestCommand(), "list", "--help")
	runSection("subcommand", newHelpOutputTestCommand(), "config", "--help")
	runSection("help subcommand", newHelpOutputTestCommand(), "help", "config")
	runSection("subcommand usage text and category", newHelpOutputTestCommand(), "plugin", "--help")
	runSection("sub-subcommand", newHelpOutputTestCommand(), "config", "set", "--help")

	swap(t, &HelpPrinter, wrapHelpAt(40))
	runSection("root wrapped", newHelpOutputTestCommand(), "--help")
	runSection("command wrapped", newHelpOutputTestCommand(), "create", "--help")
	swap(t, &HelpPrinter, wrapHelpAt(30))
	runSection("subcommand wrapped", newHelpOutputTestCommand(), "config", "--help")
	swap(t, &HelpPrinter, DefaultPrintHelp)

	// Without Run, a command has none of the defaults, such as Usage.
	var minimal bytes.Buffer
	require.NoError(t, ShowRootCommandHelp(&Command{
		Name:        "mini",
		Writer:      &minimal,
		Version:     "0.1",
		HideVersion: true,
		Authors:     []any{"Single Author"},
		HideHelp:    true,
	}))
	section("minimal: ", minimal.String())

	runSection("usage text", &Command{
		Name:      "ut",
		UsageText: "ut [options] <thing>\n\nut other-form",
		Flags:     []Flag{&BoolFlag{Name: "yes", Aliases: []string{"y"}, Usage: "assume yes"}},
	}, "--help")

	var argsUsage bytes.Buffer
	require.NoError(t, ShowRootCommandHelp(&Command{
		Name:      "au",
		Writer:    &argsUsage,
		ArgsUsage: "<source> <destination>",
		HideHelp:  true,
	}))
	section("args usage: ", argsUsage.String())

	fish, err := newHelpOutputTestCommand().ToFishCompletion()
	require.NoError(t, err)
	section("fish completion", fish)

	assertGolden(t, "expected-help-output.txt", got.String())
}

func TestHelpText(t *testing.T) {
	tests := []struct {
		name string
		cmd  *Command
		args []string
		want string
	}{
		{
			name: "zero value command without arguments",
			cmd:  &Command{},
			want: `NAME:
   app - A new cli application

USAGE:
   app [global options]

GLOBAL OPTIONS:
   --help, -h  show help
`,
		},
		{
			name: "indented line in the description",
			cmd:  &Command{HideHelp: true, Description: "multi\n  line"},
			want: `NAME:
   app - A new cli application

USAGE:
   app

DESCRIPTION:
   multi
     line
`,
		},
		{
			name: "one command",
			cmd:  &Command{Commands: []*Command{{Name: "frobbly", Aliases: []string{"fr", "frob"}, Usage: "frobs"}}},
			args: []string{"--help"},
			want: `NAME:
   app - A new cli application

USAGE:
   app [global options] [command [command options]]

COMMANDS:
   frobbly, fr, frob  frobs
   help, h            Shows a list of commands or help for one command

GLOBAL OPTIONS:
   --help, -h  show help
`,
		},
		{
			name: "one optional argument",
			cmd:  &Command{Commands: []*Command{{Name: "run", Arguments: []Argument{&StringArg{Name: "sa"}}}}},
			args: []string{"run", "--help"},
			want: `NAME:
   app run

USAGE:
   app run [options] [sa]

OPTIONS:
   --help, -h  show help
`,
		},
		{
			name: "command categories",
			cmd: &Command{
				HideHelp: true,
				Commands: []*Command{
					{Name: "command1", Category: "1"},
					{Name: "command2", Category: "2"},
					{Name: "command3", Category: "1"},
				},
			},
			want: `NAME:
   app - A new cli application

USAGE:
   app [command [command options]]

COMMANDS:

   1:
     command1  
     command3  

   2:
     command2  
`,
		},
		{
			name: "command categories of a subcommand",
			cmd: &Command{
				Commands: []*Command{
					{
						Name:        "main",
						Description: "a group of commands",
						Commands: []*Command{
							{Name: "command1", Category: "CAT1"},
							{Name: "command2", Category: "CAT2"},
							{Name: "command3", Category: "CAT1"},
							{Name: "command4"},
						},
					},
				},
			},
			args: []string{"main", "--help"},
			want: `NAME:
   app main

USAGE:
   app main [command [command options]]

DESCRIPTION:
   a group of commands

COMMANDS:
   command4  

   CAT1:
     command1  
     command3  

   CAT2:
     command2  

OPTIONS:
   --help, -h  show help
`,
		},
		{
			// "é" and "ï" are one column but two bytes.
			name: "columns align by character",
			cmd: &Command{
				HideHelpCommand: true,
				Commands: []*Command{
					{Name: "café", Usage: "order a coffee"},
					{Name: "tea", Usage: "order a tea"},
					{Name: "naïve", Usage: "skip the checks\nand the prompts", Category: "modes"},
					{Name: "fast", Usage: "go fast", Category: "modes"},
				},
			},
			args: []string{"--help"},
			want: `NAME:
   app - A new cli application

USAGE:
   app [global options] [command [command options]]

COMMANDS:
   café  order a coffee
   tea   order a tea

   modes:
     naïve  skip the checks
            and the prompts
     fast   go fast

GLOBAL OPTIONS:
   --help, -h  show help
`,
		},
		{
			name: "persistent flags of the ancestors",
			cmd: &Command{
				Flags: []Flag{
					&StringFlag{Name: "root-flag"},
					&StringFlag{Name: "shared", Usage: "from root"},
					&StringFlag{Name: "root-local", Local: true},
				},
				Commands: []*Command{
					{
						Name: "mid",
						Flags: []Flag{
							&StringFlag{Name: "mid-flag"},
							&StringFlag{Name: "shared", Usage: "from mid"},
						},
						Commands: []*Command{
							{
								Name:            "leaf",
								HideHelpCommand: true,
								Flags:           []Flag{&StringFlag{Name: "bar", Local: true}},
							},
						},
					},
				},
			},
			args: []string{"mid", "leaf", "--help"},
			want: `NAME:
   app mid leaf

USAGE:
   app mid leaf [options]

OPTIONS:
   --bar string  
   --help, -h    show help

GLOBAL OPTIONS:
   --root-flag string  
   --mid-flag string   
   --shared string     from mid
`,
		},
		{
			name: "flag category before the global options",
			cmd: &Command{
				Flags: []Flag{&BoolFlag{Name: "verbose", Usage: "more output"}},
				Commands: []*Command{
					{Name: "deploy", Flags: []Flag{&BoolFlag{Name: "force", Usage: "force it", Category: "Danger"}}},
				},
			},
			args: []string{"deploy", "--help"},
			want: `NAME:
   app deploy

USAGE:
   app deploy [options]

OPTIONS:
   --help, -h  show help

   Danger

   --force  force it

GLOBAL OPTIONS:
   --verbose  more output
`,
		},
		{
			name: "mutually exclusive flags with a Stringer",
			cmd: &Command{
				HideHelp: true,
				MutuallyExclusiveFlags: []MutuallyExclusiveFlags{
					{Flags: [][]Flag{{&StringFlag{Name: "a", Value: "x"}}}},
					{
						Stringer: func(f Flag) string { return "--" + f.Names()[0] + "\tcustom" },
						Flags:    [][]Flag{{&StringFlag{Name: "b", Value: "y"}}, {&StringFlag{Name: "c"}}},
					},
				},
			},
			want: `NAME:
   app - A new cli application

USAGE:
   app [global options]

GLOBAL OPTIONS:
   -a string  (default: "x")
   --b        custom
   --c        custom
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, mustRun(t, tt.cmd, tt.args...))
		})
	}
}

func TestHelpWithRequiredFlag(t *testing.T) {
	for _, arg := range []string{"-h", "help"} {
		t.Run(arg, func(t *testing.T) {
			cmd := &Command{
				Flags:     []Flag{&Int64Flag{Name: "foo", Aliases: []string{"f"}, Required: true}},
				Arguments: AnyArguments,
			}
			assert.Equal(t, `NAME:
   app - A new cli application

USAGE:
   app [global options] [arguments...]

GLOBAL OPTIONS:
   --foo int, -f int  
   --help, -h         show help
`, mustRun(t, cmd, arg))
		})
	}
}

func TestShowRootCommandHelpWithoutRun(t *testing.T) {
	var out bytes.Buffer
	cmd := &Command{
		Name:   "app",
		Writer: &out,
		Commands: []*Command{
			{Name: "push", Category: "remote", Usage: "send changes"},
		},
		MutuallyExclusiveFlags: []MutuallyExclusiveFlags{
			{Flags: [][]Flag{{&StringFlag{Name: "one"}}, {&StringFlag{Name: "two"}}}},
		},
	}

	require.NoError(t, ShowRootCommandHelp(cmd))
	assert.Equal(t, `NAME:
   app

USAGE:
   app [global options] [command [command options]]

COMMANDS:

   remote:
     push  send changes

GLOBAL OPTIONS:
   --one string  
   --two string  
`, out.String())
}

func TestShowHelpWithoutRunOrWriter(t *testing.T) {
	tests := []struct {
		name string
		show func(cmd *Command) error
		want string
	}{
		{
			name: "root command",
			show: ShowRootCommandHelp,
			want: "NAME:\n   app\n",
		},
		{
			name: "root command with ExtraInfo",
			show: func(cmd *Command) error {
				cmd.ExtraInfo = func() map[string]string { return nil }
				return ShowRootCommandHelp(cmd)
			},
			want: "NAME:\n   app\n",
		},
		{
			name: "command",
			show: func(cmd *Command) error { return ShowCommandHelp(t.Context(), cmd, "push") },
			want: "NAME:\n   push\n",
		},
		{
			name: "subcommand",
			show: ShowSubcommandHelp,
			want: "NAME:\n   app\n",
		},
		{
			name: "version",
			show: func(cmd *Command) error {
				ShowVersion(cmd)
				return nil
			},
			want: "app version 1.0\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
			require.NoError(t, err)
			t.Cleanup(func() { _ = stdout.Close() })
			swap(t, &os.Stdout, stdout)

			cmd := &Command{Name: "app", Version: "1.0", Commands: []*Command{{Name: "push"}}}
			require.NoError(t, tt.show(cmd))
			assert.Nil(t, cmd.Writer)

			got, err := os.ReadFile(stdout.Name())
			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(string(got), tt.want), "got %q", got)
		})
	}
}

func TestShowSubcommandHelpWithoutSubcommands(t *testing.T) {
	var out bytes.Buffer

	require.NoError(t, ShowSubcommandHelp(&Command{Name: "leaf", Writer: &out, ArgsUsage: "<file>"}))
	assert.Equal(t, `NAME:
   leaf

USAGE:
   leaf <file>
`, out.String())
}

// A program can print the help of a command with subcommands as that of one
// without. It lists no subcommands then, but the usage mentions them.
func TestHelpCommandTemplateWithSubcommands(t *testing.T) {
	var out bytes.Buffer
	HelpPrinter(&out, CommandHelpTemplate, &Command{
		Name:     "group",
		Commands: []*Command{{Name: "sub"}},
		Flags:    []Flag{&StringFlag{Name: "all", Usage: "show all"}},
	})
	assert.Equal(t, `NAME:
   group

USAGE:
   group [options] [command [command options]]

OPTIONS:
   --all string  show all
`, out.String())
}

func TestHelpWrapAt(t *testing.T) {
	swap(t, &HelpPrinter, wrapHelpAt(30))

	tests := []struct {
		name string
		cmd  *Command
		args []string
		want string
	}{
		{
			name: "root command",
			cmd: &Command{
				Usage:     "here's a sample App.Usage string long enough that it should be wrapped in this test",
				UsageText: "i'm not sure how App.UsageText differs from App.Usage, but this should also be wrapped in this test",
				Description: `here's a sample App.Description string long enough that it should be wrapped in this test

with a newline
   and an indented line`,
				Copyright: `Here's a sample copyright text string long enough that it should be wrapped.
Including newlines.
   And also indented lines.


And then another long line. Blah blah blah does anybody ever read these things?`,
				Flags: []Flag{
					&BoolFlag{
						Name:    "foo",
						Aliases: []string{"f"},
						Usage:   "here's a really long help text line, let's see where it wraps. blah blah blah and so on.",
					},
				},
				HideHelp: true,
			},
			want: `NAME:
   app - here's a sample
         App.Usage string long
         enough that it should
         be wrapped in this
         test

USAGE:
   i'm not sure how
   App.UsageText differs from
   App.Usage, but this should
   also be wrapped in this
   test

DESCRIPTION:
   here's a sample
   App.Description string long
   enough that it should be
   wrapped in this test

   with a newline
      and an indented line

GLOBAL OPTIONS:
   --foo, -f here's a
      really long help text
      line, let's see where it
      wraps. blah blah blah
      and so on.

COPYRIGHT:
   Here's a sample copyright
   text string long enough
   that it should be wrapped.
   Including newlines.
      And also indented lines.


   And then another long line.
   Blah blah blah does anybody
   ever read these things?
`,
		},
		{
			name: "command",
			cmd: &Command{
				Commands: []*Command{
					{
						Name:        "add",
						Usage:       "add a task to the list",
						UsageText:   "this is an even longer way of describing adding a task to the list",
						Description: "and a description long enough to wrap in this test case",
					},
				},
			},
			args: []string{"help", "add"},
			want: `NAME:
   app add - add a task to the
             list

USAGE:
   this is an even longer way
   of describing adding a task
   to the list

DESCRIPTION:
   and a description long
   enough to wrap in this test
   case

OPTIONS:
   --help, -h  show help
`,
		},
		{
			name: "indented lines",
			cmd: &Command{
				Usage: "example",
				Description: `Examples:
  app --in a.txt
  app --in a.txt --out b.txt --force`,
				HideHelp: true,
			},
			want: `NAME:
   app - example

USAGE:
   app

DESCRIPTION:
   Examples:
     app --in a.txt
     app --in a.txt --out
     b.txt --force
`,
		},
		{
			name: "lines indented with a tab",
			cmd: &Command{
				Usage:       "example",
				Description: "Examples:\n\tapp --in a.txt\n\tapp --in a.txt -o b.txt -f",
				Flags: []Flag{
					&StringFlag{Name: "in", Usage: "the input\n\ta file\n\tor - to read standard input"},
				},
				HideHelp: true,
			},
			want: `NAME:
   app - example

USAGE:
   app [global options]

DESCRIPTION:
   Examples:
     app --in a.txt
     app --in a.txt -o b.txt
     -f

GLOBAL OPTIONS:
   --in string  the input
                a file
      or - to read standard
      input
`,
		},
		{
			name: "command of a subcommand",
			cmd: &Command{
				Commands: []*Command{
					{
						Name: "template",
						Commands: []*Command{
							{
								Name:      "remove",
								Usage:     "remove an existing template",
								UsageText: "longer usage text goes here, la la la, hopefully this is long enough to wrap even more",
								Flags:     []Flag{&StringFlag{Name: "test-f", Usage: "my test usage"}},
							},
						},
					},
				},
			},
			args: []string{"template", "help", "remove"},
			want: `NAME:
   app template remove - remove
                         an
                         existing
                         template

USAGE:
   longer usage text goes
   here, la la la, hopefully
   this is long enough to wrap
   even more

OPTIONS:
   --test-f string my test
      usage
   --help, -h  show help
`,
		},
		{
			// Mutually exclusive flags have the category of their group.
			name: "flag categories are not wrapped",
			cmd: &Command{
				Usage: "example",
				Flags: []Flag{
					&StringFlag{Name: "strd"},
					&Int64Flag{Name: "intd", Aliases: []string{"altd1", "altd2"}, Category: "cat1"},
					&BoolWithInverseFlag{Name: "bf"},
				},
				MutuallyExclusiveFlags: []MutuallyExclusiveFlags{
					{Category: "cat1", Flags: [][]Flag{{&StringFlag{Name: "m1", Category: "overridden"}}}},
					{Flags: [][]Flag{{&StringFlag{Name: "m2", Category: "ignored"}}}},
				},
			},
			args: []string{"help"},
			want: `NAME:
   app - example

USAGE:
   app [global options]

GLOBAL OPTIONS:
   --[no-]bf      (default: false)
   --help, -h     show help
   --m2 string    
   --strd string  

   cat1

   --intd int, --altd1 int, --altd2 int  (default: 0)
   --m1 string                           
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, mustRun(t, tt.cmd, tt.args...))
		})
	}
}

func TestHelpCustomWrapFunc(t *testing.T) {
	swap(t, &HelpPrinter, func(w io.Writer, templ string, data any) {
		HelpPrinterCustom(w, templ, data, map[string]any{
			"wrap": func(text string, _ int) string { return strings.ToUpper(text) },
		})
	})

	assert.Equal(t, `NAME:
   APP - EXAMPLE

USAGE:
   app
`, mustRun(t, &Command{Usage: "example", HideHelp: true}))
}

func TestHelpWrapAtWithCustomWrapFunc(t *testing.T) {
	customFuncs := map[string]any{
		"wrapAt": func() int { return 30 },
		"wrap":   func(string, int) string { return "custom" },
	}
	var out bytes.Buffer

	DefaultPrintHelpCustom(&out, RootCommandHelpTemplate, &Command{Name: "app", Usage: "example"}, customFuncs)

	assert.Contains(t, out.String(), "app - example", "wrapAt has priority over wrap")
	assert.Equal(t, "custom", customFuncs["wrap"].(func(string, int) string)("", 0), "the map of the caller is not modified")
}

func TestHelpWrapFunc(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		offset, wrapAt int
		want           string
	}{
		{name: "empty", offset: 4, wrapAt: 16},
		{name: "only spaces", input: "    ", wrapAt: 3, want: "    "},
		{name: "no room", input: "a b", offset: 4, wrapAt: 4, want: "a b"},
		{name: "fits exactly", input: "ab  éé", wrapAt: 6, want: "ab  éé"},
		{name: "width in characters", input: "éé éé éé éé éé éé éé", wrapAt: 8, want: "éé éé éé\néé éé éé\néé"},
		{name: "next lines get the offset", input: "a b\n\nc", offset: 2, wrapAt: 3, want: "a\n  b\n\n  c"},
		{name: "indented line", input: "a\n  b c d\ne f g", offset: 1, wrapAt: 6, want: "a\n   b c\n   d\n e f g"},
		{name: "line indented with a tab", input: "\ta b c", wrapAt: 6, want: "\ta b\n\tc"},
		{name: "tab to a column", input: "a\tb\n\tc d e", offset: 1, wrapAt: 5, want: "a\tb\n c d\n e"},
		{name: "only tabs to a column", input: "a\tb\n\t\t\t\t", wrapAt: 3, want: "a\tb\n\t\t\t\t"},
		{name: "no room after the indent", input: "    a b", wrapAt: 4, want: "    a b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, wrap(tt.input, tt.offset, tt.wrapAt))
		})
	}
}

func TestHelpWriteError(t *testing.T) {
	errOut := captureErrWriter(t)
	r, w := io.Pipe()
	require.NoError(t, r.CloseWithError(errors.New("closed")))
	cmd := &Command{Writer: w}

	t.Setenv("CLI_TEMPLATE_ERROR_DEBUG", "")
	require.NoError(t, cmd.Run(t.Context(), []string{"app", "--help"}))
	assert.Empty(t, errOut.String())

	t.Setenv("CLI_TEMPLATE_ERROR_DEBUG", "true")
	require.NoError(t, cmd.Run(t.Context(), []string{"app", "--help"}))
	assert.Equal(t, "CLI TEMPLATE ERROR: &errors.errorString{s:\"closed\"}\n", errOut.String())
}

func TestHelpAlignFlagUsage(t *testing.T) {
	cmd := &Command{
		Name:           "app",
		AlignFlagUsage: true,
		Flags: []Flag{
			&StringFlag{Name: "short", Usage: "short usage"},
			&StringFlag{Name: "very-long-flag", Usage: "this usage text is long enough to wrap at the description column and continue"},
		},
	}
	swap(t, &HelpPrinter, wrapHelpAt(50))
	assert.Equal(t, `NAME:
   app - A new cli application

USAGE:
   app [global options]

GLOBAL OPTIONS:
   --short string           short usage
   --very-long-flag string  this usage text is
                            long enough to wrap at
                            the description column
                            and continue
   --help, -h               show help
`, mustRun(t, cmd, "--help"))
}

func TestHelpAlignFlagUsageCategories(t *testing.T) {
	cmd := &Command{
		Name:           "app",
		AlignFlagUsage: true,
		Flags: []Flag{
			&StringFlag{Name: "short", Usage: "short usage", Category: "First"},
			&StringFlag{Name: "very-long-flag", Usage: "this usage text is long enough to wrap", Category: "First"},
			&BoolFlag{Name: "other", Usage: "other usage", Category: "Second"},
		},
	}
	swap(t, &HelpPrinter, wrapHelpAt(50))
	assert.Equal(t, `NAME:
   app - A new cli application

USAGE:
   app [global options]

GLOBAL OPTIONS:
   --help, -h  show help

   First

   --short string           short usage
   --very-long-flag string  this usage text is
                            long enough to wrap

   Second

   --other  other usage
`, mustRun(t, cmd, "--help"))
}

func TestHelpAlignFlagUsageFromRoot(t *testing.T) {
	root := &Command{
		Name:           "app",
		AlignFlagUsage: true,
		Flags:          []Flag{&StringFlag{Name: "token", Usage: "auth token"}},
	}
	root.Commands = []*Command{{
		Name: "run",
		Flags: []Flag{
			&StringFlag{Name: "config", Usage: "config file", Local: true},
			&BoolFlag{Name: "verbose", Usage: "verbose output", Local: true},
		},
	}}
	swap(t, &HelpPrinter, wrapHelpAt(40))
	assert.Equal(t, `NAME:
   app run

USAGE:
   app run [options]

OPTIONS:
   --config string  config file
   --verbose        verbose output
   --help, -h       show help

GLOBAL OPTIONS:
   --token string  auth token
`, mustRun(t, root, "run", "--help"))
}
