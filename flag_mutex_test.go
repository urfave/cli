package cli

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMutuallyExclusiveFlags(t *testing.T) {
	const (
		errFileStdin = "option file cannot be set along with option stdin"
		errRequired  = "one of these flags needs to be provided: file f line, stdin s color no-color"
	)

	tests := []struct {
		name     string
		required bool
		env      string
		args     []string
		wantErr  string
	}{
		{name: "none set"},
		{name: "one set", args: []string{"--file", "a"}},
		{name: "two set in the same list", args: []string{"--file", "a", "--line", "1"}},
		{name: "two lists", args: []string{"--file", "a", "--stdin"}, wantErr: errFileStdin},
		{name: "two lists, by alias", args: []string{"-f", "a", "-s"}, wantErr: errFileStdin},
		{
			name:    "two lists, by their second flags",
			args:    []string{"--line", "1", "--no-color"},
			wantErr: "option line cannot be set along with option color",
		},
		{name: "two lists, one from the environment", env: "a", args: []string{"--stdin"}, wantErr: errFileStdin},

		{name: "required, none set", required: true, wantErr: errRequired},
		{name: "required, one set", required: true, args: []string{"--stdin"}},
		{name: "required, one set from the environment", required: true, env: "a"},
		{name: "required, two lists", required: true, args: []string{"--file", "a", "--stdin"}, wantErr: errFileStdin},

		// A subcommand accepts the persistent flags of its ancestors, so the
		// command that runs checks their groups too.
		{name: "subcommand, none set", args: []string{"sub"}},
		{name: "subcommand, one set after it", args: []string{"sub", "--file", "a"}},
		{name: "subcommand, two lists before it", args: []string{"--file", "a", "--stdin", "sub"}, wantErr: errFileStdin},
		{name: "subcommand, two lists after it", args: []string{"sub", "--file", "a", "--stdin"}, wantErr: errFileStdin},
		{name: "subcommand, two lists around it", args: []string{"--file", "a", "sub", "--stdin"}, wantErr: errFileStdin},
		{name: "nested subcommand, two lists", args: []string{"sub", "leaf", "--file", "a", "--stdin"}, wantErr: errFileStdin},
		{
			name:    "subcommand, two lists of its own group",
			args:    []string{"sub", "--json", "--yaml"},
			wantErr: "option json cannot be set along with option yaml",
		},
		{name: "subcommand, one set in each group", args: []string{"sub", "--file", "a", "--json"}},
		{name: "subcommand, required, none set", required: true, args: []string{"sub"}, wantErr: errRequired},
		{name: "subcommand, required, one set before it", required: true, args: []string{"--stdin", "sub"}},
		{name: "subcommand, required, one set after it", required: true, args: []string{"sub", "--stdin"}},
		{name: "help command, required, none set", required: true, args: []string{"help", "sub"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.env != "" {
				t.Setenv("APP_FILE", tt.env)
			}

			_, err := run(t, &Command{
				MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{
					Required: tt.required,
					Flags: [][]Flag{
						{
							&StringFlag{Name: "file", Aliases: []string{"f"}, Sources: EnvVars("APP_FILE")},
							&IntFlag{Name: "line"},
						},
						{
							&BoolFlag{Name: "stdin", Aliases: []string{"s"}},
							&BoolWithInverseFlag{Name: "color"},
						},
					},
				}},
				Action: noop,
				Commands: []*Command{{
					Name: "sub",
					MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{
						Flags: [][]Flag{{&BoolFlag{Name: "json"}}, {&BoolFlag{Name: "yaml"}}},
					}},
					Action:   noop,
					Commands: []*Command{{Name: "leaf", Action: noop}},
				}},
			}, tt.args...)

			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestMutuallyExclusiveFlagsZeroValue(t *testing.T) {
	mustRun(t, &Command{MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{}}, Action: noop})
}

// The command that runs reports the error, as it does for a missing required
// flag, wherever the flags are on the command line.
func TestMutuallyExclusiveFlagsOnUsageError(t *testing.T) {
	const errBoth = "option json cannot be set along with option yaml"

	tests := []struct {
		args       []string
		wantCaller string
		wantErr    string
	}{
		{args: []string{"--json", "--yaml"}, wantCaller: "app", wantErr: errBoth},
		{args: []string{"--json", "--yaml", "sub"}, wantCaller: "sub", wantErr: errBoth},
		{args: []string{"sub", "--json", "--yaml"}, wantCaller: "sub", wantErr: errBoth},
		{args: []string{"sub"}, wantCaller: "sub", wantErr: "one of these flags needs to be provided: json, yaml"},
	}

	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			var callers []string
			onUsageError := func(_ context.Context, cmd *Command, err error, _ bool) error {
				callers = append(callers, cmd.Name)
				return fmt.Errorf("handled: %w", err)
			}

			out, err := run(t, &Command{
				MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{
					Required: true,
					Flags:    [][]Flag{{&BoolFlag{Name: "json"}}, {&BoolFlag{Name: "yaml"}}},
				}},
				OnUsageError: onUsageError,
				Action:       noop,
				Commands:     []*Command{{Name: "sub", OnUsageError: onUsageError, Action: noop}},
			}, tt.args...)

			require.EqualError(t, err, "handled: "+tt.wantErr)
			assert.Equal(t, []string{tt.wantCaller}, callers)
			assert.Empty(t, out)
		})
	}
}

func TestMutuallyExclusiveFlagsAfter(t *testing.T) {
	afterRan := false
	_, err := run(t, &Command{
		MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{
			Flags: [][]Flag{{&BoolFlag{Name: "json"}}, {&BoolFlag{Name: "yaml"}}},
		}},
		After: func(context.Context, *Command) error {
			afterRan = true
			return nil
		},
	}, "--json", "--yaml")

	require.Error(t, err)
	assert.True(t, afterRan)
}

func TestMutuallyExclusiveFlagsCategory(t *testing.T) {
	json := &BoolFlag{Name: "json"}
	yaml := &BoolFlag{Name: "yaml", Category: "Other"}
	quiet := &BoolFlag{Name: "quiet"}
	cmd := &Command{
		MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{
			Category: "Format",
			Flags:    [][]Flag{{json}, {yaml}, {&stubFlag{name: "uncategorizable"}}},
		}},
		Action: noop,
		Commands: []*Command{{
			Name:                   "sub",
			MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{Category: "Log", Flags: [][]Flag{{quiet}}}},
		}},
	}
	mustRun(t, cmd)

	assert.Equal(t, "Format", json.GetCategory())
	assert.Equal(t, "Format", yaml.GetCategory())
	// Help can show a subcommand that does not run.
	assert.Equal(t, "Log", quiet.GetCategory())
}

func TestMutuallyExclusiveFlagsStringer(t *testing.T) {
	stringer := func(f Flag) string { return f.Names()[0] + "\tcustom" }

	file := &StringFlag{Name: "file"}
	color := &BoolWithInverseFlag{Name: "color"}
	stub := &stubFlag{name: "stub"} // has no SetStringer method
	json := &BoolFlag{Name: "json"}
	quiet := &BoolFlag{Name: "quiet"}
	cmd := &Command{
		MutuallyExclusiveFlags: []MutuallyExclusiveFlags{
			{Stringer: stringer, Flags: [][]Flag{{file, color}, {stub}}},
			{Flags: [][]Flag{{json}}},
		},
		Action: noop,
		Commands: []*Command{{
			Name:                   "sub",
			MutuallyExclusiveFlags: []MutuallyExclusiveFlags{{Stringer: stringer, Flags: [][]Flag{{quiet}}}},
		}},
	}
	mustRun(t, cmd)

	assert.Equal(t, "file\tcustom", file.String())
	assert.Equal(t, "--[no-]color\tcustom", color.String())
	assert.Equal(t, "stub:stub", stub.String())
	assert.Equal(t, FlagStringer(json), json.String())
	// Help can show a subcommand that does not run.
	assert.Equal(t, "quiet\tcustom", quiet.String())

	file.SetStringer(nil)
	assert.Equal(t, FlagStringer(file), file.String())
}

type unnamedSetFlag struct {
	*BoolFlag
}

func (unnamedSetFlag) Names() []string { return nil }
func (unnamedSetFlag) IsSet() bool     { return true }

func TestMutuallyExclusiveFlagsUnnamedFlag(t *testing.T) {
	grp := MutuallyExclusiveFlags{
		Flags: [][]Flag{
			{unnamedSetFlag{BoolFlag: &BoolFlag{}}},
		},
	}
	name, idx, ok := grp.findSetFlag(0)
	if !ok || idx != 0 || name != "" {
		t.Fatalf("expected (\"\", 0, true), got (%q, %d, %v)", name, idx, ok)
	}
	if err := grp.check(nil); err != nil {
		t.Fatalf("expected nil error for single unnamed flag, got %v", err)
	}

	conflict := MutuallyExclusiveFlags{
		Flags: [][]Flag{
			{unnamedSetFlag{BoolFlag: &BoolFlag{}}},
			{unnamedSetFlag{BoolFlag: &BoolFlag{}}},
		},
	}
	if err := conflict.check(nil); err == nil {
		t.Fatal("expected error when two mutually exclusive unnamed flags are set")
	}
}
