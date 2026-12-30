package cli

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSuggestJaroWinkler(t *testing.T) {
	tests := []struct {
		a, b string
		want float64
	}{
		{"", "", 1},
		{"a", "", 0},
		{"", "a", 0},
		{"a", "a", 1},
		{"a", "b", 0},
		{"aa", "aa", 1},
		{"aa", "bb", 0},
		{"aaa", "aaa", 1},
		{"aa", "ab", 2.0 / 3},
		{"aa", "ba", 2.0 / 3},
		{"ba", "aa", 2.0 / 3},
		{"ab", "aa", 2.0 / 3},
		// These letters share their first byte.
		{"é", "ê", 0},
		{"éabc", "êabc", 5.0 / 6},
		// Transposed letters, and a boost for the common prefix.
		{"martha", "marhta", 17.0/18 + 0.3*(1-17.0/18)},
		{"dwayne", "duane", 37.0/45 + 0.1*(1-37.0/45)},
	}
	for _, tt := range tests {
		t.Run(tt.a+" "+tt.b, func(t *testing.T) {
			// The last bits depend on the CPU.
			assert.InDelta(t, tt.want, jaroWinkler(tt.a, tt.b), 1e-12)
		})
	}
}

func TestSuggestFlag(t *testing.T) {
	flags := []Flag{
		&StringFlag{Name: "socket", Aliases: []string{"s"}},
		&StringFlag{Name: "flag", Aliases: []string{"fl", "f"}},
		&BoolFlag{Name: "another-flag", Aliases: []string{"b"}},
		&BoolFlag{Name: "hidden-flag", Hidden: true},
		&BoolFlag{Name: "é"},
		&stubFlag{name: "stub"},
	}
	held := &BoolFlag{Name: "held"}
	hidden := &BoolFlag{Name: "other", Hidden: true}

	tests := []struct {
		name     string
		flags    []Flag
		provided string
		hideHelp bool
		want     string
	}{
		{name: "nothing provided", flags: flags},
		{name: "name", flags: flags, provided: "a", want: "--another-flag"},
		{name: "short name", flags: flags, provided: "s", want: "-s"},
		{name: "short name of two bytes", flags: flags, provided: "éé", want: "-é"},
		{name: "letter with the same first byte", flags: flags, provided: "ê", hideHelp: true},
		{name: "nothing similar", flags: flags, provided: "k"},
		{name: "flag without visibility", flags: flags, provided: "stubb", want: "--stub"},
		{name: "hidden flag", flags: flags, provided: "hidden-fla", hideHelp: true, want: "--another-flag"},
		{name: "help", flags: flags, provided: "hlp", want: "--help"},
		{name: "help hidden", flags: flags, provided: "hlp", hideHelp: true, want: "--fl"},
		{name: "replaced help", flags: []Flag{&BoolFlag{Name: "help"}}, provided: "hh", want: "--help"},
		{name: "replaced hidden help", flags: []Flag{&BoolFlag{Name: "help", Hidden: true}}, provided: "hh"},
		{name: "help without its alias", flags: []Flag{&StringFlag{Name: "host", Aliases: []string{"h"}}}, provided: "hlp", want: "--help"},
		{name: "help without the alias of a hidden flag", flags: []Flag{&StringFlag{Name: "host", Aliases: []string{"h"}, Hidden: true}}, provided: "hh", want: "--help"},

		// "held" and "help" are as similar to "hel". Help comes after the
		// first flag, even if that flag is hidden.
		{name: "tie with the first flag", flags: []Flag{held, hidden}, provided: "hel", want: "--held"},
		{name: "tie with the second flag", flags: []Flag{hidden, held}, provided: "hel", want: "--help"},

		{name: "nil flags", provided: "hlp", want: "--help"},
		{name: "empty flags", flags: []Flag{}, provided: "hlp", want: "--help"},
		{name: "nil flags, help hidden", provided: "hlp", hideHelp: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, SuggestFlag(tt.flags, tt.provided, tt.hideHelp))
		})
	}
}

func TestSuggestFlagNilHelpFlag(t *testing.T) {
	swap(t, &HelpFlag, nil)

	assert.Empty(t, SuggestFlag(nil, "help", false))
	assert.Equal(t, "--held", SuggestFlag([]Flag{&BoolFlag{Name: "held"}}, "help", false))
}

func TestSuggestFlagHelpFromRun(t *testing.T) {
	tests := []struct {
		name  string
		flags []Flag
		arg   string
		want  string
	}{
		{name: "replaced help", flags: []Flag{&BoolFlag{Name: "help"}}, arg: "--hh", want: "--help"},
		{name: "replaced hidden help", flags: []Flag{&BoolFlag{Name: "help", Hidden: true}}, arg: "--hh"},
		{name: "help without the alias of a hidden flag", flags: []Flag{&StringFlag{Name: "host", Aliases: []string{"h"}, Hidden: true}}, arg: "--hh", want: "--help"},
		// The help flag is the last flag, but it still comes after the first one.
		{name: "tie with the second flag", flags: []Flag{&BoolFlag{Name: "verbose"}, &BoolFlag{Name: "held"}}, arg: "--hel", want: "--help"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var errOut bytes.Buffer
			_, err := run(t, &Command{Suggest: true, ErrWriter: &errOut, Flags: tt.flags}, tt.arg)
			assert.Error(t, err)
			want := fmt.Sprintf("Incorrect Usage: %v\n\n", err)
			if tt.want != "" {
				want += fmt.Sprintf("Did you mean %q?\n\n", tt.want)
			}
			assert.Equal(t, want, errOut.String())
		})
	}
}

// A command does not get a custom help flag if any of its names is taken.
func TestSuggestFlagCustomHelpFlag(t *testing.T) {
	swap(t, &HelpFlag, Flag(&StringFlag{Name: "assist", Aliases: []string{"h"}}))

	host := &StringFlag{Name: "host", Aliases: []string{"h"}}
	assert.Equal(t, "--assist", SuggestFlag(nil, "assis", false))
	assert.Equal(t, "--host", SuggestFlag([]Flag{host}, "assis", false))

	var errOut bytes.Buffer
	_, err := run(t, &Command{Suggest: true, ErrWriter: &errOut, Flags: []Flag{host}}, "--assis")
	assert.Error(t, err)
	assert.Contains(t, errOut.String(), `Did you mean "--host"?`)
}

func TestSuggestFlagHiddenHelpFlag(t *testing.T) {
	swap(t, &HelpFlag, Flag(&BoolFlag{Name: "usage", Aliases: []string{"u"}, Hidden: true}))

	assert.Empty(t, SuggestFlag(nil, "usag", false))
	assert.Empty(t, SuggestFlag(nil, "u", false))

	var errOut bytes.Buffer
	cmd := &Command{
		Suggest:   true,
		ErrWriter: &errOut,
		Flags:     []Flag{&BoolFlag{Name: "user"}},
	}
	_, err := run(t, cmd, "--usag")
	assert.Error(t, err)
	assert.Contains(t, errOut.String(), `Did you mean "--user"?`)
}

func TestSuggestFlagFromRun(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "own flag", args: []string{"--confg"}, want: "--config"},
		{name: "help", args: []string{"--hel"}, want: "--help"},
		{name: "persistent flag of the parent", args: []string{"build", "--confg"}, want: "--config"},
		{name: "mutually exclusive flag", args: []string{"build", "--jsn"}, want: "--json"},
		// The closest flag is not one to suggest, so it is some other flag.
		{name: "hidden flag", args: []string{"--internal-debu"}, want: "--help"},
		{name: "local flag of the parent", args: []string{"build", "--local-onli"}, want: "--json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var errOut bytes.Buffer
			cmd := &Command{
				Suggest:   true,
				ErrWriter: &errOut,
				Flags: []Flag{
					&StringFlag{Name: "config"},
					&StringFlag{Name: "local-only", Local: true},
					&BoolFlag{Name: "internal-debug", Hidden: true},
				},
				Commands: []*Command{
					{
						Name: "build",
						MutuallyExclusiveFlags: []MutuallyExclusiveFlags{
							{Flags: [][]Flag{{&BoolFlag{Name: "json"}}, {&BoolFlag{Name: "yaml"}}}},
						},
					},
				},
			}

			_, err := run(t, cmd, tt.args...)
			assert.Error(t, err)
			assert.Equal(t, fmt.Sprintf("Incorrect Usage: %v\n\nDid you mean %q?\n\n", err, tt.want), errOut.String())
		})
	}
}

func TestSuggestInSubcommand(t *testing.T) {
	tests := []struct {
		name       string
		suggest    bool
		args       []string
		wantErr    string
		wantErrOut string
	}{
		{
			name:       "flag",
			suggest:    true,
			args:       []string{"remote", "add", "--fetc"},
			wantErr:    "flag provided but not defined: -fetc",
			wantErrOut: "Incorrect Usage: flag provided but not defined: -fetc\n\nDid you mean \"--fetch\"?\n\n",
		},
		{
			name:    "command",
			suggest: true,
			args:    []string{"remote", "ad"},
			wantErr: `No help topic for 'ad'. Did you mean "add"?`,
		},
		{
			name:       "flag, not enabled",
			args:       []string{"remote", "add", "--fetc"},
			wantErr:    "flag provided but not defined: -fetc",
			wantErrOut: "Incorrect Usage: flag provided but not defined: -fetc\n\n",
		},
		{
			name:    "command, not enabled",
			args:    []string{"remote", "ad"},
			wantErr: "No help topic for 'ad'",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			captureExit(t)
			var errOut bytes.Buffer
			_, err := run(t, &Command{
				Suggest:   tt.suggest,
				ErrWriter: &errOut,
				Commands: []*Command{{
					Name:     "remote",
					Commands: []*Command{{Name: "add", Flags: []Flag{&BoolFlag{Name: "fetch"}}}},
				}},
			}, tt.args...)
			assert.EqualError(t, err, tt.wantErr)
			assert.Equal(t, tt.wantErrOut, errOut.String())
		})
	}
}

func TestFlagSuggestion(t *testing.T) {
	cmd := &Command{Suggest: true, Flags: []Flag{&StringFlag{Name: "socket"}}}
	cmd.initAppliedFlags()

	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "similar flag", err: undefinedFlagError("soccer"), want: "Did you mean \"--socket\"?\n\n"},
		{name: "nothing similar", err: undefinedFlagError("")},
		{name: "other error", err: errors.New("invalid")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, cmd.flagSuggestion(tt.err))
		})
	}
}

func TestSuggestCommand(t *testing.T) {
	commands := []*Command{
		{Name: "config", Aliases: []string{"c"}},
		{Name: "info", Aliases: []string{"i", "in"}},
		{Name: "some-command"},
		{Name: "hidden-command", Hidden: true},
		{Name: "usage", Aliases: []string{"u"}},
	}
	tests := []struct{ provided, want string }{
		{"", ""},
		{"conf", "config"},
		{"con", "config"},
		{"i", "i"},
		{"inf", "info"},
		{"information", "info"},
		{"not-existing", "info"},
	}
	for _, tt := range tests {
		t.Run(tt.provided, func(t *testing.T) {
			assert.Equal(t, tt.want, SuggestCommand(commands, tt.provided))
		})
	}

	t.Run("help is not added", func(t *testing.T) {
		commands := []*Command{{Name: "hello"}}
		assert.Equal(t, "hello", SuggestCommand(commands, "hel"))
		assert.Equal(t, "hello", SuggestCommand(commands, "h"))
	})
}

func BenchmarkSuggestFlagWithHelp(b *testing.B) {
	flags := make([]Flag, 100)
	for i := range flags {
		flags[i] = &BoolFlag{Name: fmt.Sprintf("option-%d", i)}
	}
	b.ReportAllocs()
	for b.Loop() {
		SuggestFlag(flags, "opton-42", false)
	}
}
