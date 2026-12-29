package cli

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// parsed is what a command line sets. It stays empty if the action does not run.
type parsed struct {
	flags map[string]any // values of the flags that are set, by the flag's first name
	args  []string
}

// record is an Action that stores the flags and arguments the command got.
func (p *parsed) record(_ context.Context, cmd *Command) error {
	for _, c := range cmd.Lineage() {
		for _, f := range c.Flags {
			if f.IsSet() {
				if p.flags == nil {
					p.flags = map[string]any{}
				}
				p.flags[f.Names()[0]] = f.Get()
			}
		}
	}
	p.args = append(p.args, cmd.Args().Slice()...)
	return nil
}

func TestParseFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want parsed
	}{
		{name: "value in the next argument", args: []string{"--name", "x", "a"}, want: parsed{map[string]any{"name": "x"}, []string{"a"}}},
		{name: "value after an equals sign", args: []string{"--name=x", "a"}, want: parsed{map[string]any{"name": "x"}, []string{"a"}}},
		{name: "single dash", args: []string{"-name", "x", "a"}, want: parsed{map[string]any{"name": "x"}, []string{"a"}}},
		{name: "alias", args: []string{"-n", "x", "a"}, want: parsed{map[string]any{"name": "x"}, []string{"a"}}},
		{name: "dash as the value", args: []string{"--name", "-", "a"}, want: parsed{map[string]any{"name": "-"}, []string{"a"}}},
		{name: "dash as the value after a single dash", args: []string{"-name", "-", "a"}, want: parsed{map[string]any{"name": "-"}, []string{"a"}}},
		{name: "nothing after the equals sign", args: []string{"--name=", "a"}, want: parsed{map[string]any{"name": ""}, []string{"a"}}},
		{name: "nothing after the equals sign of the last argument", args: []string{"--name="}, want: parsed{flags: map[string]any{"name": ""}}},
		{name: "bool", args: []string{"--verbose", "a", "b"}, want: parsed{map[string]any{"verbose": true}, []string{"a", "b"}}},
		{name: "bool with a value", args: []string{"--verbose=false", "a"}, want: parsed{map[string]any{"verbose": false}, []string{"a"}}},
		{name: "inverse bool", args: []string{"--no-color", "a"}, want: parsed{map[string]any{"color": false}, []string{"a"}}},
		{name: "float", args: []string{"--height", "1.93"}, want: parsed{flags: map[string]any{"height": 1.93}}},
		{
			name: "repeated slice flags",
			args: []string{"-p", "22", "-p", "80", "-ip", "8.8.8.8", "-ip", "8.8.4.4"},
			want: parsed{flags: map[string]any{"p": []int64{22, 80}, "ip": []string{"8.8.8.8", "8.8.4.4"}}},
		},
		{
			name: "slice flag splits its value at commas only",
			args: []string{"--ip", "a,b", "--ip", "c:d"},
			want: parsed{flags: map[string]any{"ip": []string{"a", "b", "c:d"}}},
		},
		{
			name: "after a positional argument",
			args: []string{"a", "--name", "x", "b", "--verbose"},
			want: parsed{map[string]any{"name": "x", "verbose": true}, []string{"a", "b"}},
		},
		{
			// https://github.com/urfave/cli/issues/2234
			name: "empty argument after a value",
			args: []string{"--name", "x", "", "a"},
			want: parsed{map[string]any{"name": "x"}, []string{"", "a"}},
		},
		{
			// https://github.com/urfave/cli/issues/2234
			name: "empty argument after a value with an equals sign",
			args: []string{"--name=x", "", "a", "b"},
			want: parsed{map[string]any{"name": "x"}, []string{"", "a", "b"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got parsed
			cmd := &Command{
				Flags: []Flag{
					&StringFlag{Name: "name", Aliases: []string{"n"}},
					&BoolFlag{Name: "verbose"},
					&BoolWithInverseFlag{Name: "color", Value: true},
					&FloatFlag{Name: "height", Value: 1.5},
					&Int64SliceFlag{Name: "p"},
					&StringSliceFlag{Name: "ip"},
				},
				Action: got.record,
			}
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseFlagErrors(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "undefined", args: []string{"--undefined"}, wantErr: "flag provided but not defined: -undefined"},
		{name: "undefined with a single dash", args: []string{"-undefined", "a", "b"}, wantErr: "flag provided but not defined: -undefined"},
		{name: "undefined after an argument", args: []string{"a", "-undefined"}, wantErr: "flag provided but not defined: -undefined"},
		{name: "undefined after a negative number", args: []string{"-5", "--undefined"}, wantErr: "flag provided but not defined: -undefined"},
		{name: "missing value", args: []string{"--level"}, wantErr: "flag needs an argument: --level"},
		{name: "missing value with a single dash", args: []string{"-level"}, wantErr: "flag needs an argument: -level"},
		{name: "group of short flags", args: []string{"-vl=1"}, wantErr: "flag provided but not defined: -vl"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got parsed
			_, err := run(t, &Command{
				Flags:  []Flag{&IntFlag{Name: "level", Aliases: []string{"l"}}, &BoolFlag{Name: "v"}},
				Action: got.record,
			}, tt.args...)
			require.EqualError(t, err, tt.wantErr)
			assert.Empty(t, got)
		})
	}
}

func TestParseInvalidFlagValue(t *testing.T) {
	// The part of the message after these comes from strconv.
	tests := []struct {
		name    string
		arg     string
		wantErr string
	}{
		{name: "int followed by a space", arg: "--level=42 ", wantErr: `invalid value "42 " for flag -level: `},
		{name: "int followed by a tab", arg: "--level=42\t", wantErr: `invalid value "42\t" for flag -level: `},
		{name: "bool followed by a space", arg: "--verbose=true ", wantErr: `invalid value "true " for flag -verbose: `},
		{name: "bool followed by a tab", arg: "--verbose=true\t", wantErr: `invalid value "true\t" for flag -verbose: `},
		{name: "empty bool", arg: "--verbose=", wantErr: `invalid value "" for flag -verbose: `},
		{name: "empty short bool", arg: "-v=", wantErr: `invalid value "" for flag -v: `},
		{name: "empty bool in a group", arg: "-qv=", wantErr: `invalid value "" for flag -v: `},
		{name: "empty inverse bool", arg: "--color=", wantErr: `invalid value "" for flag -color: `},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got parsed
			cmd := &Command{
				UseShortOptionHandling: true,
				Flags: []Flag{
					&IntFlag{Name: "level"},
					&BoolFlag{Name: "verbose", Aliases: []string{"v"}},
					&BoolFlag{Name: "quiet", Aliases: []string{"q"}},
					&BoolWithInverseFlag{Name: "color", Value: true},
				},
				Action: got.record,
			}
			_, err := run(t, cmd, tt.arg)
			require.ErrorContains(t, err, tt.wantErr)
			assert.Empty(t, got)
		})
	}
}

func TestParseFlagValueWhitespace(t *testing.T) {
	flags := func(config StringConfig) []Flag {
		return []Flag{
			&StringFlag{Name: "text", Aliases: []string{"t"}, Config: config},
			&StringSliceFlag{Name: "list", Aliases: []string{"l"}, Config: config},
			&StringMapFlag{Name: "map", Aliases: []string{"m"}, Config: config},
		}
	}

	for _, value := range []string{"", " x ", "\t", "x\n", "x\u00a0", "a=b "} {
		t.Run(strconv.Quote(value), func(t *testing.T) {
			want := parsed{
				map[string]any{"text": value, "list": []string{value}, "map": map[string]string{"key": value}},
				[]string{"a"},
			}
			for _, args := range [][]string{
				{"--text", value, "--list", value, "--map", "key=" + value, "a"},
				{"--text=" + value, "--list=" + value, "--map=key=" + value, "a"},
				{"-t", value, "-l", value, "-m", "key=" + value, "a"},
				{"-t=" + value, "-l=" + value, "-m=key=" + value, "a"},
				// Whitespace before the dashes does not hide a flag.
				{"\t --text", value, "\t --list", value, "\t --map", "key=" + value, "a"},
				{"\t --text=" + value, "\t --list=" + value, "\t --map=key=" + value, "a"},
			} {
				var got parsed
				mustRun(t, &Command{Flags: flags(StringConfig{}), Action: got.record}, args...)
				assert.Equal(t, want, got)
			}
		})
	}

	t.Run("trimmed by the flag", func(t *testing.T) {
		want := parsed{
			map[string]any{"text": "x", "list": []string{"x"}, "map": map[string]string{"key": "x"}},
			[]string{"a"},
		}
		for _, args := range [][]string{
			{"--text", "\t x \n", "--list", "\t x \n", "--map", "key=\t x \n", "a"},
			{"--text=\t x \n", "--list=\t x \n", "--map=key=\t x \n", "a"},
		} {
			var got parsed
			mustRun(t, &Command{Flags: flags(StringConfig{TrimSpace: true}), Action: got.record}, args...)
			assert.Equal(t, want, got)
		}
	})
}

func TestParsePositionalsUnchanged(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "whitespace around arguments", args: []string{"  padded  ", "\ttabbed\t"}},
		{name: "only whitespace", args: []string{"a", "  ", "b"}},
		{name: "empty", args: []string{"a", "", "b"}},
		{name: "empty first", args: []string{"", "a"}},
		{name: "dash last", args: []string{"a", "-"}},
		{name: "dash first", args: []string{"-", "a", "b"}},
		{name: "whitespace around a dash", args: []string{" - ", "a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got parsed
			mustRun(t, &Command{Action: got.record}, tt.args...)
			assert.Equal(t, parsed{args: tt.args}, got)
		})
	}
}

func TestParseTerminator(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want parsed
	}{
		{name: "after arguments", args: []string{"a", "--", "b"}, want: parsed{args: []string{"a", "b"}}},
		{
			name: "after a flag and an argument",
			args: []string{"--name", "x", "a", "--", "--undefined"},
			want: parsed{map[string]any{"name": "x"}, []string{"a", "--undefined"}},
		},
		{
			name: "after a flag",
			args: []string{"--name", "x", "--", "a", "b", "c"},
			want: parsed{map[string]any{"name": "x"}, []string{"a", "b", "c"}},
		},
		{name: "last", args: []string{"--name", "x", "--"}, want: parsed{flags: map[string]any{"name": "x"}}},
		{
			name: "before flags",
			args: []string{"--", "a", "--name=x", "--verbose=true"},
			want: parsed{args: []string{"a", "--name=x", "--verbose=true"}},
		},
		{name: "after a bool flag", args: []string{"--verbose", "--", "a"}, want: parsed{map[string]any{"verbose": true}, []string{"a"}}},
		{
			name: "after a bool flag with a value",
			args: []string{"--verbose=false", "--", "a"},
			want: parsed{map[string]any{"verbose": false}, []string{"a"}},
		},
		{name: "after a dash", args: []string{"-", "--", "--name", "a"}, want: parsed{args: []string{"-", "--name", "a"}}},
		{name: "not after a dash", args: []string{"-", "--name", "x", "a"}, want: parsed{map[string]any{"name": "x"}, []string{"-", "a"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got parsed
			cmd := &Command{
				Flags:  []Flag{&StringFlag{Name: "name"}, &BoolFlag{Name: "verbose"}},
				Action: got.record,
			}
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, got)
		})
	}

	t.Run("undefined flag after a dash", func(t *testing.T) {
		_, err := run(t, &Command{Action: noop}, "-", "--undefined")
		assert.EqualError(t, err, "flag provided but not defined: -undefined")
	})
}

func TestParseDigits(t *testing.T) {
	tests := []struct {
		name         string
		shortOptions bool
		args         []string
		want         parsed
	}{
		{name: "digit flag", args: []string{"-4", "a"}, want: parsed{map[string]any{"4": true}, []string{"a"}}},
		{
			name: "digit flags before another flag",
			args: []string{"-4", "-6", "-level", "high", "a"},
			want: parsed{map[string]any{"4": true, "6": true, "level": "high"}, []string{"a"}},
		},
		{name: "flag name that starts with a digit", args: []string{"-2fa=on", "a"}, want: parsed{map[string]any{"level": "on"}, []string{"a"}}},
		{
			name:         "group of digit flags",
			shortOptions: true,
			args:         []string{"-46", "a"},
			want:         parsed{map[string]any{"4": true, "6": true}, []string{"a"}},
		},
		{
			name: "negative number before a digit flag",
			args: []string{"-5", "-4"},
			want: parsed{map[string]any{"4": true}, []string{"-5"}},
		},
		{
			name:         "negative number with short options",
			shortOptions: true,
			args:         []string{"-5", "-46"},
			want:         parsed{map[string]any{"4": true, "6": true}, []string{"-5"}},
		},
		{
			// https://github.com/urfave/cli/issues/2665
			name: "flags after negative numbers",
			args: []string{"-5", "3", "--level", "high", "-1.5", "-6"},
			want: parsed{map[string]any{"6": true, "level": "high"}, []string{"-5", "3", "-1.5"}},
		},
		{
			name: "negative number after another argument",
			args: []string{"3", "-5", "--level", "high"},
			want: parsed{map[string]any{"level": "high"}, []string{"3", "-5"}},
		},
		{name: "terminator after a negative number", args: []string{"-5", "--", "-4"}, want: parsed{args: []string{"-5", "-4"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got parsed
			cmd := &Command{
				UseShortOptionHandling: tt.shortOptions,
				Flags: []Flag{
					&BoolFlag{Name: "4"},
					&BoolFlag{Name: "6"},
					&StringFlag{Name: "level", Aliases: []string{"2fa"}},
				},
				Action: got.record,
			}
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, got)
		})
	}
}

// An argument such as -5 can also be the name of a command or a flag of the
// default command, which then parses the flags after it.
func TestParseDigitsWithCommands(t *testing.T) {
	tests := []struct {
		name           string
		defaultCommand string
		args           []string
		want           parsed
	}{
		{name: "command name", args: []string{"-123", "--level", "high", "a"}, want: parsed{map[string]any{"level": "high"}, []string{"a"}}},
		{name: "command prefix", args: []string{"-12", "--level", "high", "a"}, want: parsed{map[string]any{"level": "high"}, []string{"a"}}},
		{name: "command alias prefix", args: []string{"-98", "--level", "high", "a"}, want: parsed{map[string]any{"level": "high"}, []string{"a"}}},
		{
			name:           "flag of the default command",
			defaultCommand: "sub",
			args:           []string{"-5", "3", "--level", "high"},
			want:           parsed{map[string]any{"5": true, "level": "high"}, []string{"3"}},
		},
		{
			name:           "flag of the default command after an argument",
			defaultCommand: "sub",
			args:           []string{"3", "-5", "--level", "high"},
			want:           parsed{map[string]any{"5": true, "level": "high"}, []string{"3"}},
		},
		{
			name:           "group of flags of the default command",
			defaultCommand: "sub",
			args:           []string{"-56", "--level", "high"},
			want:           parsed{flags: map[string]any{"5": true, "6": true, "level": "high"}},
		},
		{
			// The same as "7 --level high".
			name:           "argument of the default command",
			defaultCommand: "sub",
			args:           []string{"-7", "--level", "high"},
			want:           parsed{map[string]any{"root-level": "high"}, []string{"-7"}},
		},
		{
			name:           "argument of the default command before one of its flags",
			defaultCommand: "sub",
			args:           []string{"-7", "--name", "x"},
			want:           parsed{map[string]any{"name": "x"}, []string{"-7"}},
		},
		{
			name:           "unknown default command",
			defaultCommand: "unknown",
			args:           []string{"-5", "--level", "high"},
			want:           parsed{map[string]any{"root-level": "high"}, []string{"-5"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got parsed
			cmd := &Command{
				DefaultCommand:      tt.defaultCommand,
				PrefixMatchCommands: true,
				// The alias shows which command parsed --level.
				Flags: []Flag{&StringFlag{Name: "root-level", Aliases: []string{"level"}, Local: true}},
				Commands: []*Command{
					{
						Name:                   "sub",
						UseShortOptionHandling: true,
						Flags:                  []Flag{&BoolFlag{Name: "5"}, &BoolFlag{Name: "6"}, &StringFlag{Name: "level"}, &StringFlag{Name: "name"}},
						Action:                 got.record,
					},
					{
						Name:    "-123",
						Aliases: []string{"-987"},
						Flags:   []Flag{&StringFlag{Name: "level"}},
						Action:  got.record,
					},
				},
				Action: got.record,
			}
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, got)
		})
	}
}

// A name of one rune is a short flag, however many bytes the rune has.
func TestParseSingleRuneFlag(t *testing.T) {
	var got parsed
	f := &StringFlag{Name: "ש"}
	assert.Equal(t, "-ש string\t", f.String())

	mustRun(t, &Command{Flags: []Flag{f}, Action: got.record}, "-ש", "x", "a")
	assert.Equal(t, parsed{map[string]any{"ש": "x"}, []string{"a"}}, got)
}

func TestParseShortOptions(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want parsed
	}{
		{name: "one flag", args: []string{"-a"}, want: parsed{flags: map[string]any{"all": true}}},
		{name: "one flag with a value", args: []string{"-n", "x", "y"}, want: parsed{map[string]any{"name": "x"}, []string{"y"}}},
		{name: "bool flags", args: []string{"-ab", "x", "y"}, want: parsed{map[string]any{"all": true, "brief": true}, []string{"x", "y"}}},
		{
			name: "long flag after a group",
			args: []string{"-ab", "--name", "x"},
			want: parsed{flags: map[string]any{"all": true, "brief": true, "name": "x"}},
		},
		{
			// https://github.com/urfave/cli/issues/2254
			name: "value for the last flag",
			args: []string{"-abn", "x", "y"},
			want: parsed{map[string]any{"all": true, "brief": true, "name": "x"}, []string{"y"}},
		},
		{
			name: "value for the last flag after an equals sign",
			args: []string{"-an=x", "y"},
			want: parsed{map[string]any{"all": true, "name": "x"}, []string{"y"}},
		},
		{name: "nothing after the equals sign", args: []string{"-an=", "y"}, want: parsed{map[string]any{"all": true, "name": ""}, []string{"y"}}},
		{
			name: "nothing after the equals sign of the last argument",
			args: []string{"-an="},
			want: parsed{flags: map[string]any{"all": true, "name": ""}},
		},
		{name: "value for the last bool flag", args: []string{"-ab=false"}, want: parsed{flags: map[string]any{"all": true, "brief": false}}},
		{
			name: "value for a last flag of several bytes",
			args: []string{"-aש", "x", "y"},
			want: parsed{map[string]any{"all": true, "ש": "x"}, []string{"y"}},
		},
		{
			name: "group after a slice flag",
			args: []string{"-e", "x", "-an", "y"},
			want: parsed{flags: map[string]any{"env": []string{"x"}, "all": true, "name": "y"}},
		},
		{name: "inverse bool outside a group", args: []string{"-c", "-a"}, want: parsed{flags: map[string]any{"color": true, "all": true}}},
		{name: "inverse bool first", args: []string{"-ca"}, want: parsed{flags: map[string]any{"color": true, "all": true}}},
		{name: "inverse bool last", args: []string{"-ac"}, want: parsed{flags: map[string]any{"color": true, "all": true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got parsed
			cmd := &Command{
				UseShortOptionHandling: true,
				Flags: []Flag{
					&BoolFlag{Name: "all", Aliases: []string{"a"}},
					&BoolFlag{Name: "brief", Aliases: []string{"b"}},
					&BoolWithInverseFlag{Name: "color", Aliases: []string{"c"}},
					&StringSliceFlag{Name: "env", Aliases: []string{"e"}},
					&StringFlag{Name: "name", Aliases: []string{"n"}, Value: "default"},
					&StringFlag{Name: "ש"},
				},
				Action: got.record,
			}
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseShortOptionErrors(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "group with two dashes", args: []string{"--ab"}, wantErr: "flag provided but not defined: -ab"},
		{name: "undefined flag", args: []string{"--undefined"}, wantErr: "flag provided but not defined: -undefined"},
		{name: "undefined first flag", args: []string{"-xa"}, wantErr: "flag provided but not defined: -xa"},
		{name: "undefined last flag", args: []string{"-ax"}, wantErr: "flag provided but not defined: -ax"},
		{name: "undefined flag before a missing value", args: []string{"-nx"}, wantErr: "flag provided but not defined: -nx"},
		{name: "undefined group after a group", args: []string{"-ab", "-xy"}, wantErr: "flag provided but not defined: -xy"},
		{name: "undefined long flag after a group", args: []string{"-ab", "--xy"}, wantErr: "flag provided but not defined: -xy"},
		{name: "undefined group after an argument", args: []string{"-ab", "c", "-xy"}, wantErr: "flag provided but not defined: -xy"},
		{name: "undefined long flag after an argument", args: []string{"-ab", "c", "--xy"}, wantErr: "flag provided but not defined: -xy"},
		{name: "undefined group after a value", args: []string{"-abn", "c", "d", "-xy"}, wantErr: "flag provided but not defined: -xy"},
		{name: "missing value", args: []string{"-n"}, wantErr: "flag needs an argument: -n"},
		{name: "missing value in a group", args: []string{"-an"}, wantErr: "flag needs an argument: -n"},
		{name: "missing value for a flag of several bytes", args: []string{"-aש"}, wantErr: "flag needs an argument: -ש"},
		{name: "flag with a value is first", args: []string{"-na"}, wantErr: "flag needs an argument: -n"},
		{name: "flag with a value is first, before an argument", args: []string{"-na", "x"}, wantErr: "flag needs an argument: -n"},
		{name: "flag with a value is in the middle", args: []string{"-anb"}, wantErr: "flag needs an argument: -n"},
		{name: "flag with a value is not the one before the equals sign", args: []string{"-nb=x"}, wantErr: "flag needs an argument: -n"},
		{name: "invalid bool", args: []string{"-ab=x"}, wantErr: `invalid value "x" for flag -b: parse error`},
		{name: "invalid int", args: []string{"-ai=x"}, wantErr: `invalid value "x" for flag -i: strconv.ParseInt: parsing "x": invalid syntax`},
		{name: "empty int", args: []string{"-ai="}, wantErr: `invalid value "" for flag -i: strconv.ParseInt: parsing "": invalid syntax`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got parsed
			cmd := &Command{
				UseShortOptionHandling: true,
				Flags: []Flag{
					&BoolFlag{Name: "a"},
					&BoolFlag{Name: "b"},
					&IntFlag{Name: "i"},
					&StringFlag{Name: "n"},
					&StringFlag{Name: "ש"},
				},
				Action: got.record,
			}
			_, err := run(t, cmd, tt.args...)
			require.EqualError(t, err, tt.wantErr)
			assert.Empty(t, got)
		})
	}
}

// Subcommands inherit UseShortOptionHandling and the flags that are not Local.
func TestParseShortOptionsInSubcommand(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    parsed
		wantErr string
	}{
		{name: "own flags", args: []string{"-xy"}, want: parsed{flags: map[string]any{"x": true, "y": true}}},
		{name: "value for the last flag", args: []string{"-xs", "a"}, want: parsed{flags: map[string]any{"x": true, "s": "a"}}},
		{name: "inherited flag", args: []string{"-xv"}, want: parsed{flags: map[string]any{"x": true, "verbose": true}}},
		{name: "missing value", args: []string{"-s"}, wantErr: "flag needs an argument: -s"},
		{name: "local flag of the parent", args: []string{"-d"}, wantErr: "flag provided but not defined: -d"},
		{name: "local flag of the parent last", args: []string{"-xd"}, wantErr: "flag provided but not defined: -xd"},
		{name: "local flag of the parent first", args: []string{"-dx"}, wantErr: "flag provided but not defined: -dx"},
		{name: "local flag of the parent after a missing value", args: []string{"-sd"}, wantErr: "flag provided but not defined: -sd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got parsed
			cmd := &Command{
				UseShortOptionHandling: true,
				Flags: []Flag{
					&BoolFlag{Name: "verbose", Aliases: []string{"v"}},
					&BoolFlag{Name: "debug", Aliases: []string{"d"}, Local: true},
				},
				Commands: []*Command{{
					Name: "group",
					Commands: []*Command{{
						Name:   "sub",
						Flags:  []Flag{&BoolFlag{Name: "x"}, &BoolFlag{Name: "y"}, &StringFlag{Name: "s"}},
						Action: got.record,
					}},
				}},
			}
			_, err := run(t, cmd, append([]string{"group", "sub"}, tt.args...)...)
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseShortOptionsOnlyInSubcommand(t *testing.T) {
	var got parsed
	mustRun(t, &Command{Commands: []*Command{{
		Name:                   "sub",
		UseShortOptionHandling: true,
		Flags:                  []Flag{&BoolFlag{Name: "x"}, &BoolFlag{Name: "y"}},
		Action:                 got.record,
	}}}, "sub", "-xy")
	assert.Equal(t, parsed{flags: map[string]any{"x": true, "y": true}}, got)
}

// Only the first argument selects a subcommand. A command name after it is a
// plain argument, and the flags that follow belong to the same command.
func TestParseCommandName(t *testing.T) {
	verbose := map[string]any{"verbose": true}
	tests := []struct {
		name     string
		args     []string
		wantRoot parsed
		wantSub  parsed
	}{
		{name: "first", args: []string{"deploy", "--verbose"}, wantSub: parsed{flags: verbose}},
		{name: "after an argument", args: []string{"a", "deploy", "--verbose"}, wantRoot: parsed{verbose, []string{"a", "deploy"}}},
		{name: "alias after an argument", args: []string{"a", "d", "--verbose"}, wantRoot: parsed{verbose, []string{"a", "d"}}},
		{name: "with whitespace", args: []string{" deploy ", "--verbose"}, wantRoot: parsed{verbose, []string{" deploy "}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var root, sub parsed
			cmd := &Command{
				Flags:    []Flag{&BoolFlag{Name: "verbose"}},
				Commands: []*Command{{Name: "deploy", Aliases: []string{"d"}, Action: sub.record}},
				Action:   root.record,
			}
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.wantRoot, root)
			assert.Equal(t, tt.wantSub, sub)
		})
	}
}

func TestParseCollectUnknownFlags(t *testing.T) {
	cases := []struct {
		args    []string
		unknown []string
		name    string
		verbose bool
		pos     []string
	}{
		{args: []string{"--name", "a", "--extra", "file"}, unknown: []string{"--extra"}, name: "a", pos: []string{"file"}},
		{args: []string{"--extra=file", "--name=a"}, unknown: []string{"--extra=file"}, name: "a"},
		{args: []string{"-v", "-z"}, unknown: []string{"-z"}, verbose: true},
		{args: []string{"-vz"}, unknown: []string{"-vz"}},
	}
	for _, tc := range cases {
		c := &Command{
			CollectUnknownFlags:    true,
			UseShortOptionHandling: true,
			Flags: []Flag{
				&StringFlag{Name: "name"},
				&BoolFlag{Name: "v"},
			},
			Action: func(context.Context, *Command) error { return nil },
		}
		mustRun(t, c, tc.args...)
		assert.Equal(t, tc.unknown, c.UnknownFlags, "%v", tc.args)
		if len(tc.pos) == 0 {
			assert.Empty(t, c.Args().Slice(), "%v", tc.args)
		} else {
			assert.Equal(t, tc.pos, c.Args().Slice(), "%v", tc.args)
		}
		if tc.name != "" {
			assert.Equal(t, tc.name, c.String("name"), "%v", tc.args)
		} else {
			assert.False(t, c.IsSet("name"), "%v", tc.args)
		}
		assert.Equal(t, tc.verbose, c.Bool("v"), "%v", tc.args)
	}

	errCmd := &Command{Flags: []Flag{&StringFlag{Name: "name"}}, Action: func(context.Context, *Command) error { return nil }}
	_, err := run(t, errCmd, "--extra")
	assert.EqualError(t, err, "flag provided but not defined: -extra")
}

func TestParseSkipFlagParsing(t *testing.T) {
	for _, args := range [][]string{
		{"a", "b"},
		{"a", "--name", "x"},
		{"a", "--name=x"},
		{"a", "-undefined"},
		{"a", "-help"},
		{"--", "a", "b"},
	} {
		var got parsed
		mustRun(t, &Command{SkipFlagParsing: true, Flags: []Flag{&StringFlag{Name: "name"}}, Action: got.record}, args...)
		assert.Equal(t, parsed{args: args}, got)
	}
}

func TestParseSkipFlagParsingSource(t *testing.T) {
	t.Setenv("APP_NAME", "from env")
	var calls []string
	cmd := &Command{
		SkipFlagParsing: true,
		Flags: []Flag{&StringFlag{
			Name:    "name",
			Sources: EnvVars("APP_NAME"),
			Action: func(_ context.Context, _ *Command, value string) error {
				calls = append(calls, value)
				return nil
			},
		}},
	}

	var got parsed
	cmd.Action = got.record
	mustRun(t, cmd, "--name=x")
	assert.Equal(t, parsed{flags: map[string]any{"name": "from env"}, args: []string{"--name=x"}}, got)
	assert.Equal(t, []string{"from env"}, calls)

	// The next run starts without the value.
	require.NoError(t, os.Unsetenv("APP_NAME"))
	got = parsed{}
	mustRun(t, cmd, "--name=x")
	assert.Equal(t, parsed{args: []string{"--name=x"}}, got)
	assert.Equal(t, []string{"from env"}, calls)
}

// A command that parses no flags can't be given its required ones. Its parent
// still can.
func TestParseSkipFlagParsingRequiredFlag(t *testing.T) {
	newCmd := func(got *parsed) *Command {
		return &Command{
			Flags: []Flag{&StringFlag{Name: "root", Required: true}},
			Commands: []*Command{{
				Name:            "sub",
				SkipFlagParsing: true,
				Flags:           []Flag{&StringFlag{Name: "name", Required: true}},
				Action:          got.record,
			}},
		}
	}

	var got parsed
	mustRun(t, newCmd(&got), "--root", "x", "sub", "--name", "y")
	assert.Equal(t, parsed{flags: map[string]any{"root": "x"}, args: []string{"--name", "y"}}, got)

	got = parsed{}
	_, err := run(t, newCmd(&got), "sub", "--name", "y")
	assert.EqualError(t, err, `Required flag "root" not set`)
	assert.Empty(t, got)

	mustRun(t, &Command{
		SkipFlagParsing: true,
		Flags:           []Flag{&StringFlag{Name: "name", Required: true}},
		Action:          got.record,
	}, "--name", "y")
	assert.Equal(t, parsed{args: []string{"--name", "y"}}, got)
}

func TestParseSkipFlagParsingPersistentFlag(t *testing.T) {
	var calls, set int
	var name string
	mustRun(t, &Command{
		Flags: []Flag{&StringFlag{
			Name:   "name",
			Action: func(context.Context, *Command, string) error { calls++; return nil },
		}},
		Commands: []*Command{{
			Name:            "sub",
			SkipFlagParsing: true,
			Action: func(_ context.Context, cmd *Command) error {
				name, set = cmd.String("name"), cmd.NumFlags()
				return nil
			},
		}},
	}, "--name", "x", "sub", "--raw")

	assert.Equal(t, "x", name)
	assert.Equal(t, 1, set)
	assert.Equal(t, 1, calls)
}

func TestParseStopOnNthArg(t *testing.T) {
	tests := []struct {
		name string
		stop *int
		args []string
		want parsed
	}{
		{
			name: "unset",
			args: []string{"--name", "x", "a", "--verbose", "b"},
			want: parsed{map[string]any{"name": "x", "verbose": true}, []string{"a", "b"}},
		},
		{
			name: "zero",
			stop: new(0),
			args: []string{"--name", "x", "a", "--verbose", "b"},
			want: parsed{args: []string{"--name", "x", "a", "--verbose", "b"}},
		},
		{
			name: "zero before an empty argument",
			stop: new(0),
			args: []string{"", "--verbose", "a"},
			want: parsed{args: []string{"", "--verbose", "a"}},
		},
		{
			name: "zero before a terminator",
			stop: new(0),
			args: []string{"--", "--verbose", "a"},
			want: parsed{args: []string{"--", "--verbose", "a"}},
		},
		{
			name: "one",
			stop: new(1),
			args: []string{"--name", "x", "a", "--verbose", "b"},
			want: parsed{map[string]any{"name": "x"}, []string{"a", "--verbose", "b"}},
		},
		{
			name: "one with only flags",
			stop: new(1),
			args: []string{"--name", "x", "--verbose"},
			want: parsed{flags: map[string]any{"name": "x", "verbose": true}},
		},
		{
			name: "one before undefined flags",
			stop: new(1),
			args: []string{"machine", "ls", "-la"},
			want: parsed{args: []string{"machine", "ls", "-la"}},
		},
		{
			name: "one before an empty argument",
			stop: new(1),
			args: []string{"a", "", "--verbose", "b"},
			want: parsed{args: []string{"a", "", "--verbose", "b"}},
		},
		{
			name: "one before a terminator",
			stop: new(1),
			args: []string{"a", "--", "--verbose", "b"},
			want: parsed{args: []string{"a", "--", "--verbose", "b"}},
		},
		{
			name: "one after a terminator",
			stop: new(1),
			args: []string{"--name", "x", "--", "a", "--undefined"},
			want: parsed{map[string]any{"name": "x"}, []string{"a", "--undefined"}},
		},
		{
			name: "two",
			stop: new(2),
			args: []string{"--name", "x", "a", "b", "--verbose", "c"},
			want: parsed{map[string]any{"name": "x"}, []string{"a", "b", "--verbose", "c"}},
		},
		{
			name: "more than there are",
			stop: new(100),
			args: []string{"--name", "x", "a", "b", "--verbose"},
			want: parsed{map[string]any{"name": "x", "verbose": true}, []string{"a", "b"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got parsed
			cmd := &Command{
				StopOnNthArg: tt.stop,
				Flags:        []Flag{&StringFlag{Name: "name"}, &BoolFlag{Name: "verbose"}},
				Action:       got.record,
			}
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, got)
		})
	}

	t.Run("negative", func(t *testing.T) {
		_, err := run(t, &Command{StopOnNthArg: new(-1), Action: noop}, "a")
		assert.EqualError(t, err, "StopOnNthArg must be non-negative, got -1")
	})
}

func TestParseStopOnNthArgInSubcommand(t *testing.T) {
	tests := []struct {
		name      string
		root, sub *int
		args      []string
		want      parsed
	}{
		{
			name: "zero",
			sub:  new(0),
			args: []string{"--name", "x", "a", "--undefined"},
			want: parsed{args: []string{"--name", "x", "a", "--undefined"}},
		},
		{
			name: "one",
			sub:  new(1),
			args: []string{"--name", "x", "a", "--undefined"},
			want: parsed{map[string]any{"name": "x"}, []string{"a", "--undefined"}},
		},
		{
			name: "two",
			sub:  new(2),
			args: []string{"--name", "x", "a", "b", "--undefined"},
			want: parsed{map[string]any{"name": "x"}, []string{"a", "b", "--undefined"}},
		},
		{
			name: "more than there are",
			sub:  new(100),
			args: []string{"--name", "x", "a", "b", "--name", "y"},
			want: parsed{map[string]any{"name": "y"}, []string{"a", "b"}},
		},
		{
			// The name of the subcommand is the first argument of the root.
			name: "also set on the root",
			root: new(1),
			sub:  new(1),
			args: []string{"--name", "x", "a", "--undefined"},
			want: parsed{map[string]any{"name": "x"}, []string{"a", "--undefined"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got parsed
			cmd := &Command{
				StopOnNthArg: tt.root,
				Commands: []*Command{{
					Name:         "sub",
					StopOnNthArg: tt.sub,
					Flags:        []Flag{&StringFlag{Name: "name"}},
					Action:       got.record,
				}},
			}
			mustRun(t, cmd, append([]string{"sub"}, tt.args...)...)
			assert.Equal(t, tt.want, got)
		})
	}
}

// The handler is for lookups by the program, not for what the user types.
func TestParseSkipsInvalidFlagAccessHandler(t *testing.T) {
	flags := []Flag{&BoolFlag{Name: "a"}, &BoolFlag{Name: "b"}}
	tests := []struct {
		name    string
		cmd     *Command
		args    []string
		wantErr string
	}{
		{name: "short option group", cmd: &Command{UseShortOptionHandling: true, Flags: flags}, args: []string{"-ab"}},
		{
			name:    "undefined flag in a short option group",
			cmd:     &Command{UseShortOptionHandling: true, Flags: flags},
			args:    []string{"-ax"},
			wantErr: "flag provided but not defined: -ax",
		},
		{name: "undefined flag", cmd: &Command{}, args: []string{"--undefined"}, wantErr: "flag provided but not defined: -undefined"},
		{name: "negative number", cmd: &Command{}, args: []string{"-5"}},
		{name: "negative number with short options", cmd: &Command{UseShortOptionHandling: true}, args: []string{"-5"}},
		{
			name: "flag of the default command",
			cmd:  &Command{DefaultCommand: "sub", Commands: []*Command{{Name: "sub", Flags: flags, Action: noop}}},
			args: []string{"-a"},
		},
		{
			name: "partial flag in shell completion",
			cmd:  &Command{EnableShellCompletion: true, Flags: []Flag{&BoolFlag{Name: "verbose"}}},
			args: []string{"--ver", "--generate-shell-completion"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var invalid []string
			tt.cmd.Action = noop
			tt.cmd.InvalidFlagAccessHandler = func(_ context.Context, _ *Command, name string) {
				invalid = append(invalid, name)
			}
			_, err := run(t, tt.cmd, tt.args...)
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Empty(t, invalid)
		})
	}
}
