package cli

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// swapCommandLine gives the test its own flag.CommandLine, where AllowExtFlags
// looks for Go flags.
func swapCommandLine(t *testing.T) {
	t.Helper()

	swap(t, &flag.CommandLine, flag.NewFlagSet("", flag.ContinueOnError))
}

func TestExtFlag(t *testing.T) {
	swapCommandLine(t)
	number := flag.Int("number", 2, "")
	verbose := flag.Bool("verbose", false, "")

	_, err := run(t, &Command{}, "--number", "5")
	assert.EqualError(t, err, "flag provided but not defined: -number")
	assert.Equal(t, 2, *number)

	cmd := &Command{AllowExtFlags: true, Action: noop}
	mustRun(t, cmd, "--number", "5", "--verbose")
	assert.Equal(t, 5, *number)
	assert.Equal(t, 5, cmd.Int("number"))
	assert.True(t, *verbose)
	assert.True(t, cmd.Bool("verbose"))

	_, err = run(t, cmd, "--number", "five")
	assert.EqualError(t, err, `invalid value "five" for flag -number: parse error`)
}

// An external flag counts as set like any other flag, for the command and for
// the flag package.
func TestExtFlagIsSet(t *testing.T) {
	swapCommandLine(t)
	flag.Int("ext", 2, "")
	flag.Int("other", 2, "")

	cmd := &Command{AllowExtFlags: true, Action: noop}
	mustRun(t, cmd, "--ext", "5")
	assert.True(t, cmd.IsSet("ext"))
	assert.Equal(t, 1, cmd.NumFlags())
	assert.Equal(t, []string{"ext"}, cmd.LocalFlagNames())

	var visited []string
	flag.Visit(func(f *flag.Flag) { visited = append(visited, f.Name) })
	assert.Equal(t, []string{"ext"}, visited)

	mustRun(t, cmd)
	assert.False(t, cmd.IsSet("ext"))
}

// An int of the flag package is 0 after a value that doesn't parse.
func TestExtFlagInvalidValueKeepsPrevious(t *testing.T) {
	swapCommandLine(t)
	number := flag.Int("number", 2, "")
	*number = 5 // the program's own default

	cmd := &Command{AllowExtFlags: true, Action: noop}
	_, err := run(t, cmd, "--number", "five")
	assert.Error(t, err)
	assert.Equal(t, 5, *number)
	assert.False(t, cmd.IsSet("number"))

	mustRun(t, cmd)
	assert.Equal(t, 5, *number)
}

func TestExtFlagRerun(t *testing.T) {
	t.Run("restores the default", func(t *testing.T) {
		swapCommandLine(t)
		number := flag.Int("number", 2, "")
		text := flag.String("text", "", "")

		cmd := &Command{AllowExtFlags: true, Action: noop}
		mustRun(t, cmd, "--number", "4", "--number", "5", "--text", "bob")
		assert.Equal(t, 5, *number)
		assert.Equal(t, "bob", *text)

		mustRun(t, cmd)
		assert.Equal(t, 2, *number)
		assert.Empty(t, *text)
	})

	t.Run("restores a value set by the program", func(t *testing.T) {
		swapCommandLine(t)
		number := flag.Int("number", 2, "")
		require.NoError(t, flag.Set("number", "7"))

		cmd := &Command{AllowExtFlags: true, Action: noop}
		mustRun(t, cmd)
		assert.Equal(t, 7, *number)
		mustRun(t, cmd, "--number", "5")
		assert.Equal(t, 5, *number)
		mustRun(t, cmd)
		assert.Equal(t, 7, *number)
	})

	t.Run("restores a Go flag set by a sibling", func(t *testing.T) {
		swapCommandLine(t)
		number := flag.Int("number", 2, "")
		require.NoError(t, flag.Set("number", "7"))

		cmd := &Command{Commands: []*Command{
			{Name: "one", AllowExtFlags: true, Action: noop},
			{Name: "two", AllowExtFlags: true, Action: noop},
		}}
		mustRun(t, cmd, "one", "--number", "5")
		assert.Equal(t, 5, *number)

		mustRun(t, cmd, "two")
		assert.False(t, cmd.Command("two").IsSet("number"))
		assert.Equal(t, 7, cmd.Command("two").Int("number"))
		assert.Equal(t, 7, *number)
	})

	t.Run("keeps a program update between sibling runs", func(t *testing.T) {
		swapCommandLine(t)
		number := flag.Int("number", 2, "")
		cmd := &Command{Commands: []*Command{
			{Name: "one", AllowExtFlags: true, Action: noop},
			{Name: "two", AllowExtFlags: true, Action: noop},
		}}
		mustRun(t, cmd, "one", "--number", "5")
		require.NoError(t, flag.Set("number", "9"))
		mustRun(t, cmd, "two")
		assert.False(t, cmd.Command("two").IsSet("number"))
		assert.Equal(t, 9, *number)
	})

	t.Run("restores the value after a later one does not parse", func(t *testing.T) {
		swapCommandLine(t)
		limit := sizeValue(1)
		flag.Var(&limit, "limit", "")

		cmd := &Command{AllowExtFlags: true, Action: noop}
		_, err := run(t, cmd, "--limit", "5", "--limit", "x")
		require.Error(t, err)
		mustRun(t, cmd)
		assert.Equal(t, sizeValue(1), limit)
	})

	t.Run("ignores a default that Set rejects", func(t *testing.T) {
		swapCommandLine(t)
		flag.Var(&traceLocation{}, "log_backtrace_at", "")

		cmd := &Command{AllowExtFlags: true, Action: noop}
		mustRun(t, cmd)
		mustRun(t, cmd, "--log_backtrace_at", "main.go:1")
		mustRun(t, cmd)
	})

	t.Run("doesn't repeat callbacks", func(t *testing.T) {
		swapCommandLine(t)
		var calls []string
		flag.Func("include", "", func(s string) error {
			calls = append(calls, "include="+s)
			return nil
		})
		flag.BoolFunc("reload", "", func(s string) error {
			calls = append(calls, "reload="+s)
			return nil
		})

		cmd := &Command{AllowExtFlags: true, Action: noop}
		mustRun(t, cmd, "--include", "first.conf", "--reload")
		mustRun(t, cmd)
		assert.Equal(t, []string{"include=first.conf", "reload=true"}, calls)

		calls = nil
		mustRun(t, cmd, "--include=", "--reload=false")
		assert.Equal(t, []string{"include=", "reload=false"}, calls)
	})
}

// traceLocation does not accept its own default text, like klog's
// -log_backtrace_at.
type traceLocation struct{ loc string }

func (l *traceLocation) String() string { return cmp.Or(l.loc, ":0") }

func (l *traceLocation) Set(s string) error {
	if !strings.Contains(s, ".go:") {
		return errors.New("syntax error: expect file.go:234")
	}
	l.loc = s
	return nil
}

// sizeValue does not accept the text of a value above 1, and is 0 after a value
// that does not parse, like an int of the flag package.
type sizeValue int

func (s *sizeValue) String() string {
	if *s == 1 {
		return "1"
	}
	return fmt.Sprintf("%d MiB", int(*s))
}

func (s *sizeValue) Set(text string) error {
	n, err := strconv.Atoi(text)
	*s = sizeValue(n)
	return err
}

func TestExtFlagSubcommand(t *testing.T) {
	t.Run("accepts a root flag", func(t *testing.T) {
		swapCommandLine(t)
		number := flag.Int("number", 2, "")

		cmd := &Command{AllowExtFlags: true, Commands: []*Command{{Name: "sub", Action: noop}}}
		mustRun(t, cmd, "sub", "--number", "5")
		assert.Equal(t, 5, *number)
	})

	t.Run("keeps a value set on the root", func(t *testing.T) {
		swapCommandLine(t)
		number := flag.Int("number", 2, "")

		cmd := &Command{
			AllowExtFlags: true,
			Commands: []*Command{{
				Name:          "sub",
				AllowExtFlags: true,
				Action: func(_ context.Context, cmd *Command) error {
					assert.Equal(t, 5, *number)
					assert.True(t, cmd.IsSet("number"))
					return nil
				},
			}},
		}
		mustRun(t, cmd, "--number", "5", "sub")
	})

	t.Run("shown by help before running the subcommand", func(t *testing.T) {
		swapCommandLine(t)
		flag.Int("ext", 2, "ext usage")

		cmd := &Command{
			Commands: []*Command{{
				Name:          "sub",
				AllowExtFlags: true,
				Action:        noop,
				Commands:      []*Command{{Name: "leaf", Action: noop}},
			}},
		}

		subHelp := mustRun(t, cmd, "help", "sub")
		assert.Equal(t, mustRun(t, cmd, "sub", "--help"), subHelp)
		assert.Contains(t, subHelp, "--ext int   ext usage (default: 2)")

		leafHelp := mustRun(t, cmd, "help", "sub", "leaf")
		assert.Contains(t, leafHelp, "GLOBAL OPTIONS:\n   --ext int  ext usage (default: 2)")
	})

	t.Run("wins -h over the help flag alias", func(t *testing.T) {
		for _, args := range [][]string{nil, {"sub"}} {
			swapCommandLine(t)
			human := flag.Bool("h", false, "human-readable")

			cmd := &Command{
				AllowExtFlags: len(args) == 0,
				Action:        noop,
				Commands: []*Command{{
					Name:          "sub",
					AllowExtFlags: true,
					Action:        noop,
				}},
			}

			out := mustRun(t, cmd, append(args, "-h")...)
			assert.Empty(t, out)
			assert.True(t, *human)

			helpOut := mustRun(t, cmd, append(args, "--help")...)
			assert.Contains(t, helpOut, "-h      human-readable (default: false)")
			assert.Contains(t, helpOut, "--help  show help")
			assert.NotContains(t, helpOut, "--help, -h")
		}
	})

	t.Run("included in fish completion before Run", func(t *testing.T) {
		swapCommandLine(t)
		flag.Int("ext", 2, "ext usage")

		cmd := &Command{
			Name:          "app",
			AllowExtFlags: true,
			Commands:      []*Command{{Name: "sub", Action: noop}},
		}
		fish, err := cmd.ToFishCompletion()
		require.NoError(t, err)
		assert.Contains(t, fish, "-l ext")

		subOnly := &Command{
			Name:     "app",
			Commands: []*Command{{Name: "sub", AllowExtFlags: true, Action: noop}},
		}
		fish, err = subOnly.ToFishCompletion()
		require.NoError(t, err)
		assert.Contains(t, fish, "-l ext")
	})
}

// A flag of the command hides a Go flag that has one of its names.
func TestExtFlagNameTaken(t *testing.T) {
	newVerbose := func() Flag { return &BoolFlag{Name: "verbose", Aliases: []string{"v"}} }
	tests := []struct {
		name string
		cmd  *Command
		args []string
	}{
		{
			name: "by the alias of a flag",
			cmd:  &Command{AllowExtFlags: true, Flags: []Flag{newVerbose()}, Action: noop},
			args: []string{"-v"},
		},
		{
			name: "by a parent flag",
			cmd: &Command{
				Flags:    []Flag{newVerbose()},
				Commands: []*Command{{Name: "sub", AllowExtFlags: true, Action: noop}},
			},
			args: []string{"sub", "--verbose"},
		},
		{
			name: "by the alias of a parent flag",
			cmd: &Command{
				Flags:    []Flag{newVerbose()},
				Commands: []*Command{{Name: "sub", AllowExtFlags: true, Action: noop}},
			},
			args: []string{"sub", "-v"},
		},
		{
			name: "by a mutually exclusive flag",
			cmd: &Command{
				AllowExtFlags:          true,
				MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{Flags: [][]Flag{{newVerbose()}, {&BoolFlag{Name: "quiet"}}}}},
				Action:                 noop,
			},
			args: []string{"-v"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			swapCommandLine(t)
			ext := flag.Bool("v", false, "")

			mustRun(t, tt.cmd, tt.args...)
			assert.True(t, tt.cmd.Bool("verbose"))
			assert.False(t, *ext)
		})
	}
}

func TestExtFlagHelp(t *testing.T) {
	swapCommandLine(t)
	flag.Int("ext", 2, "ext usage")
	flag.Bool("ext-bool", false, "ext bool usage")
	flag.String("ext-string", "", "ext string usage")
	flag.Bool("v", false, "ext v usage")
	// The help shows the default, not the current value.
	require.NoError(t, flag.Set("ext", "3"))

	cmd := &Command{
		AllowExtFlags: true,
		Flags:         []Flag{&BoolFlag{Name: "verbose", Aliases: []string{"v"}, Usage: "print more", Category: "Main"}},
		Action:        noop,
	}
	assert.Equal(t, `NAME:
   app - A new cli application

USAGE:
   app [global options]

GLOBAL OPTIONS:
   --ext int            ext usage (default: 2)
   --ext-bool           ext bool usage (default: false)
   --ext-string string  ext string usage
   --help, -h           show help

   Main

   --verbose, -v  print more
`, mustRun(t, cmd, "--ext-string", "bob", "--help"))
}

func TestExtFlagWithoutGet(t *testing.T) {
	swapCommandLine(t)
	var got string
	flag.Func("ext", "", func(s string) error {
		got = s
		return nil
	})

	cmd := &Command{AllowExtFlags: true, Action: noop}
	mustRun(t, cmd, "--ext", "bob")
	assert.Equal(t, "bob", got)
	assert.Implements(t, (*flag.Value)(nil), cmd.Value("ext"))
	assert.Empty(t, cmd.String("ext"))
}

func TestExtFlagDocumentation(t *testing.T) {
	swapCommandLine(t)
	flag.Int("ext", 10, "")
	flag.String("ext-string", "", "")
	require.NoError(t, flag.Set("ext", "11"))

	cmd := &Command{AllowExtFlags: true, HideHelp: true, Action: noop}
	mustRun(t, cmd)
	require.Len(t, cmd.Flags, 2)

	doc := cmd.Flags[0].(DocGenerationFlag)
	assert.Equal(t, "11", doc.GetValue())
	assert.Equal(t, "10", doc.GetDefaultText())
	assert.Empty(t, doc.GetEnvVars())
	assert.True(t, doc.IsDefaultVisible())
	assert.False(t, cmd.Flags[1].(DocGenerationFlag).IsDefaultVisible())
	assert.False(t, cmd.Flags[0].(LocalFlag).IsLocal())

	categorizable := cmd.Flags[0].(CategorizableFlag)
	assert.Empty(t, categorizable.GetCategory())
	categorizable.SetCategory("Go flags")
	assert.Equal(t, "Go flags", categorizable.GetCategory())
}

func TestExtFlagSchemaType(t *testing.T) {
	swapCommandLine(t)
	flag.Bool("bool", false, "")
	flag.Int("int", 0, "")
	flag.Uint64("uint", 0, "")
	flag.Float64("float", 0, "")
	flag.String("string", "", "")
	flag.Duration("duration", 0, "")
	flag.Var(timestampValue{}.Create(time.Time{}, new(time.Time), TimestampConfig{}), "timestamp", "")
	flag.Var(&genericStub{payload: struct{}{}}, "other", "")
	flag.Func("func", "a value without Get", func(string) error { return nil })

	cmd := &Command{AllowExtFlags: true, HideHelp: true, Action: noop}
	mustRun(t, cmd)

	got := map[string]string{}
	for _, fl := range cmd.Flags {
		got[fl.Names()[0]] = fl.(SchemaTyper).SchemaType()
		assert.Empty(t, fl.(SchemaItemsTyper).SchemaItemsType())
	}
	assert.Equal(t, map[string]string{
		"bool":      "boolean",
		"int":       "integer",
		"uint":      "integer",
		"float":     "number",
		"string":    "string",
		"duration":  "duration",
		"timestamp": "date-time",
		"other":     "",
		"func":      "",
	}, got)
}
