package cli

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnyArgumentsAreLocalToEachCommand(t *testing.T) {
	first := &Command{Name: "first", Arguments: AnyArguments, Action: noop}
	label := &StringArg{Name: "label"}
	second := &Command{
		Name:      "second",
		Arguments: append([]Argument{label}, AnyArguments...),
		Action:    noop,
	}

	mustRun(t, first, "one", "two")
	require.Empty(t, second.StringArgs(""))

	mustRun(t, second, "example", "three")
	require.Equal(t, "example", label.Get())
	require.Equal(t, []string{"one", "two"}, first.StringArgs(""))
	require.Equal(t, []string{"three"}, second.StringArgs(""))
	require.Empty(t, AnyArguments[0].Get())
}

func TestAnyArgumentsSetAfterSetup(t *testing.T) {
	inBefore := &Command{
		Name: "first",
		Before: func(ctx context.Context, cmd *Command) (context.Context, error) {
			cmd.Arguments = AnyArguments
			return ctx, nil
		},
		Action: noop,
	}
	mustRun(t, inBefore, "one")

	betweenRuns := &Command{Name: "second", Action: noop}
	mustRun(t, betweenRuns)
	betweenRuns.Arguments = AnyArguments
	mustRun(t, betweenRuns, "two")

	require.Equal(t, []string{"one"}, inBefore.StringArgs(""))
	require.Equal(t, []string{"two"}, betweenRuns.StringArgs(""))
	require.Empty(t, AnyArguments[0].Get())
}

func TestArgs(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		first string
		tail  []string
	}{
		{name: "none", args: []string{}, tail: []string{}},
		{name: "one", args: []string{"a"}, first: "a", tail: []string{}},
		{name: "several", args: []string{"a", "b", "c"}, first: "a", tail: []string{"b", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Action: noop}
			mustRun(t, cmd, tt.args...)

			args := cmd.Args()
			assert.Equal(t, tt.args, args.Slice())
			assert.Equal(t, tt.first, args.First())
			assert.Equal(t, tt.tail, args.Tail())
			assert.Equal(t, len(tt.args), args.Len())
			assert.Equal(t, len(tt.args), cmd.NArg())
			assert.Equal(t, len(tt.args) > 0, args.Present())
			for i, want := range tt.args {
				assert.Equal(t, want, args.Get(i))
			}
			assert.Empty(t, args.Get(-1))
			assert.Empty(t, args.Get(len(tt.args)))
		})
	}

	t.Run("slices are copies", func(t *testing.T) {
		cmd := &Command{Action: noop}
		mustRun(t, cmd, "a", "b")

		cmd.Args().Slice()[0] = "changed"
		cmd.Args().Tail()[0] = "changed"
		assert.Equal(t, []string{"a", "b"}, cmd.Args().Slice())
	})
}

// testArgumentType checks the argument types for one value and for a list of
// values of type T, and the methods of Command that return their values.
func testArgumentType[T, C any, VC ValueCreator[T, C]](
	t *testing.T, name string,
	one *ArgumentBase[T, C, VC], getOne func(*Command, string) T,
	list *ArgumentsBase[T, C, VC], getList func(*Command, string) []T,
	arg string, want T,
) {
	t.Run(name, func(t *testing.T) {
		var oneDest T
		var listDest []T
		one.Name, one.Destination = "one", &oneDest
		list.Name, list.Destination, list.Max = "list", &listDest, -1
		cmd := &Command{Arguments: []Argument{one, list}, Action: noop}
		assert.Equal(t, []T{}, getList(cmd, "list"), "before a run")

		mustRun(t, cmd, arg, arg, arg)

		assert.Equal(t, want, getOne(cmd, "one"))
		assert.Equal(t, want, oneDest)
		assert.Equal(t, []T{want, want}, getList(cmd, "list"))
		assert.Equal(t, []T{want, want}, listDest)

		assert.Zero(t, getOne(cmd, "missing"))
		assert.Zero(t, getOne(cmd, "list"))
		assert.Nil(t, getList(cmd, "missing"))
		assert.Nil(t, getList(cmd, "one"))
	})
}

func TestArgumentTypes(t *testing.T) {
	testArgumentType(t, "string", &StringArg{}, (*Command).StringArg, &StringArgs{}, (*Command).StringArgs, "a", "a")
	testArgumentType(t, "int", &IntArg{}, (*Command).IntArg, &IntArgs{}, (*Command).IntArgs, "10", 10)
	testArgumentType(t, "int8", &Int8Arg{}, (*Command).Int8Arg, &Int8Args{}, (*Command).Int8Args, "10", 10)
	testArgumentType(t, "int16", &Int16Arg{}, (*Command).Int16Arg, &Int16Args{}, (*Command).Int16Args, "10", 10)
	testArgumentType(t, "int32", &Int32Arg{}, (*Command).Int32Arg, &Int32Args{}, (*Command).Int32Args, "10", 10)
	testArgumentType(t, "int64", &Int64Arg{}, (*Command).Int64Arg, &Int64Args{}, (*Command).Int64Args, "10", 10)
	testArgumentType(t, "uint", &UintArg{}, (*Command).UintArg, &UintArgs{}, (*Command).UintArgs, "10", 10)
	testArgumentType(t, "uint8", &Uint8Arg{}, (*Command).Uint8Arg, &Uint8Args{}, (*Command).Uint8Args, "10", 10)
	testArgumentType(t, "uint16", &Uint16Arg{}, (*Command).Uint16Arg, &Uint16Args{}, (*Command).Uint16Args, "10", 10)
	testArgumentType(t, "uint32", &Uint32Arg{}, (*Command).Uint32Arg, &Uint32Args{}, (*Command).Uint32Args, "10", 10)
	testArgumentType(t, "uint64", &Uint64Arg{}, (*Command).Uint64Arg, &Uint64Args{}, (*Command).Uint64Args, "10", 10)
	testArgumentType(t, "float", &FloatArg{}, (*Command).FloatArg, &FloatArgs{}, (*Command).FloatArgs, "1.5", 1.5)
	testArgumentType(t, "float32", &Float32Arg{}, (*Command).Float32Arg, &Float32Args{}, (*Command).Float32Args, "1.5", 1.5)
	testArgumentType(t, "float64", &Float64Arg{}, (*Command).Float64Arg, &Float64Args{}, (*Command).Float64Args, "1.5", 1.5)
	testArgumentType(t, "duration", &DurationArg{}, (*Command).DurationArg, &DurationArgs{}, (*Command).DurationArgs,
		"1m30s", 90*time.Second)

	layout := TimestampConfig{Layouts: []string{time.DateOnly}}
	testArgumentType(t, "timestamp", &TimestampArg{Config: layout}, (*Command).TimestampArg,
		&TimestampArgs{Config: layout}, (*Command).TimestampArgs,
		"2006-01-02", time.Date(2006, time.January, 2, 0, 0, 0, 0, time.UTC))

	// There is no list type for maps.
	t.Run("string map", func(t *testing.T) {
		var dest map[string]string
		cmd := &Command{Arguments: []Argument{&StringMapArgs{Name: "one", Destination: &dest}}, Action: noop}
		mustRun(t, cmd, "a=1,b=2")

		want := map[string]string{"a": "1", "b": "2"}
		assert.Equal(t, want, cmd.StringMapArgs("one"))
		assert.Equal(t, want, dest)
		assert.Nil(t, cmd.StringMapArgs("missing"))
	})
}

// A value is only returned as the exact type of its argument.
func TestArgumentTypeIsNotConverted(t *testing.T) {
	cmd := &Command{
		Arguments: []Argument{&IntArg{Name: "one"}, &IntArgs{Name: "list", Max: -1}},
		Action:    noop,
	}
	mustRun(t, cmd, "1", "2", "3")

	assert.Zero(t, cmd.Int64Arg("one"))
	assert.Zero(t, cmd.UintArg("one"))
	assert.Zero(t, cmd.FloatArg("one"))
	assert.Zero(t, cmd.StringArg("one"))
	assert.Zero(t, cmd.TimestampArg("one"))
	assert.Nil(t, cmd.Int64Args("list"))
	assert.Nil(t, cmd.UintArgs("list"))
	assert.Nil(t, cmd.FloatArgs("list"))
	assert.Nil(t, cmd.StringArgs("list"))
	assert.Nil(t, cmd.TimestampArgs("list"))
}

func TestArgumentDefault(t *testing.T) {
	var name string
	cmd := &Command{
		Arguments: []Argument{&StringArg{Name: "name", Value: "default", Destination: &name}},
		Action:    noop,
	}
	assert.Equal(t, "default", cmd.StringArg("name"))

	mustRun(t, cmd, "given")
	assert.Equal(t, "given", name)
	assert.Empty(t, cmd.Args().Slice())

	mustRun(t, cmd)
	assert.Equal(t, "default", name)
}

func TestArgumentListReplacesDestination(t *testing.T) {
	names := []string{"old", "values"}
	cmd := &Command{
		Arguments: []Argument{&StringArgs{Name: "names", Max: -1, Destination: &names}},
		Action:    noop,
	}

	mustRun(t, cmd, "a", "b")
	assert.Equal(t, []string{"a", "b"}, names)

	mustRun(t, cmd)
	assert.Equal(t, []string{}, names)
}

func TestArgumentLookupsReturnCopies(t *testing.T) {
	cmd := &Command{
		Arguments: []Argument{&StringMapArgs{Name: "labels"}, &StringArgs{Name: "tags", Max: -1}},
		Action:    noop,
	}
	mustRun(t, cmd, "env=prod", "a", "b")

	delete(cmd.StringMapArgs("labels"), "env")
	cmd.StringArgs("tags")[0] = "c"

	assert.Equal(t, map[string]string{"env": "prod"}, cmd.StringMapArgs("labels"))
	assert.Equal(t, []string{"a", "b"}, cmd.StringArgs("tags"))
}

// Each argument takes its values from what the arguments before it left.
func TestArgumentsInOrder(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantFloats []float64
		wantRest   []string
	}{
		{name: "optional list without values", args: []string{"-10", "11"}, wantFloats: []float64{}, wantRest: []string{}},
		{name: "one value for the list", args: []string{"-10", "11", "10.1"}, wantFloats: []float64{10.1}, wantRest: []string{}},
		{name: "list up to its maximum", args: []string{"-10", "11", "10.1", "11.09"}, wantFloats: []float64{10.1, 11.09}, wantRest: []string{}},
		{name: "more than the maximum", args: []string{"-10", "11", "10.1", "11.09", "12.1"}, wantFloats: []float64{10.1, 11.09}, wantRest: []string{"12.1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var rest []string
			cmd := &Command{
				Arguments: []Argument{
					&IntArg{Name: "int"},
					&UintArgs{Name: "uint", Min: 1, Max: 1},
					&FloatArgs{Name: "floats", Max: 2},
				},
				Action: func(_ context.Context, cmd *Command) error {
					rest = cmd.Args().Slice()
					return nil
				},
			}
			mustRun(t, cmd, tt.args...)

			assert.Equal(t, -10, cmd.IntArg("int"))
			assert.Equal(t, []uint{11}, cmd.UintArgs("uint"))
			assert.Equal(t, tt.wantFloats, cmd.FloatArgs("floats"))
			assert.Equal(t, tt.wantRest, rest)
		})
	}
}

func TestArgumentsInSubcommand(t *testing.T) {
	sub := &Command{
		Name:  "sub",
		Flags: []Flag{&IntFlag{Name: "level"}},
		Arguments: []Argument{
			&StringArg{Name: "first"},
			&StringArgs{Name: "others", Min: 1, Max: 3},
		},
		Action: noop,
	}
	mustRun(t, &Command{Commands: []*Command{sub}}, "sub", "--level", "100", "a", "b", "c")

	assert.Equal(t, 100, sub.Int("level"))
	assert.Equal(t, "a", sub.StringArg("first"))
	assert.Equal(t, []string{"b", "c"}, sub.StringArgs("others"))
}

func TestArgumentRequired(t *testing.T) {
	first := &StringArg{Name: "first", Required: true}
	second := &StringArg{Name: "second", Required: true}
	tests := []struct {
		name      string
		arguments []Argument
		args      []string
		wantErr   string
	}{
		{name: "given", arguments: []Argument{first, second}, args: []string{"a", "b"}},
		{name: "given but empty", arguments: []Argument{first}, args: []string{""}},
		{name: "missing", arguments: []Argument{first}, wantErr: `Required argument "first" not set`},
		{
			name:      "missing with a default value",
			arguments: []Argument{&StringArg{Name: "first", Value: "default", Required: true}},
			wantErr:   `Required argument "first" not set`,
		},
		{name: "all missing", arguments: []Argument{first, second}, wantErr: `Required arguments "first, second" not set`},
		{name: "last missing", arguments: []Argument{first, second}, args: []string{"a"}, wantErr: `Required argument "second" not set`},
		{name: "given after an optional argument", arguments: []Argument{&StringArg{Name: "optional"}, second}, args: []string{"a", "b"}},
		{
			name:      "missing after an optional argument",
			arguments: []Argument{&StringArg{Name: "optional"}, second},
			args:      []string{"a"},
			wantErr:   `Required argument "second" not set`,
		},
		{
			// The list takes both values, so only parsing the arguments finds the error.
			name:      "missing after a list",
			arguments: []Argument{&StringArgs{Name: "list", Max: -1}, second},
			args:      []string{"a", "b"},
			wantErr:   `Required argument "second" not set`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var errOut bytes.Buffer
			out, err := run(t, &Command{Arguments: tt.arguments, ErrWriter: &errOut, Action: noop}, tt.args...)
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				assert.Equal(t, "Incorrect Usage: "+tt.wantErr+"\n\n", errOut.String())
				assert.Contains(t, out, "USAGE:")
				return
			}
			require.NoError(t, err)
			assert.Empty(t, errOut.String())
		})
	}
}

func TestArgumentRequiredSkipsBuiltInCommands(t *testing.T) {
	// The built-in commands have no arguments of their own, so set them directly.
	arguments := []Argument{&StringArg{Name: "name", Required: true}}

	assert.NoError(t, (&Command{Arguments: arguments, builtInHelp: true}).checkRequiredArguments())
	assert.NoError(t, (&Command{Arguments: arguments, isCompletionCommand: true}).checkRequiredArguments())
}

func TestArgumentInvalidValue(t *testing.T) {
	tests := []struct {
		name     string
		argument Argument
		args     []string
		invalid  string
	}{
		{name: "int", argument: &IntArg{Name: "n"}, invalid: "10.0"},
		{name: "uint", argument: &UintArg{Name: "n"}, invalid: "10.0"},
		{name: "float", argument: &FloatArg{Name: "n"}, invalid: "a"},
		{name: "duration", argument: &DurationArg{Name: "n"}, invalid: "5minutes"},
		{name: "list of ints", argument: &IntArgs{Name: "n", Max: -1}, args: []string{"10"}, invalid: "20.0"},
		{name: "list of uints", argument: &UintArgs{Name: "n", Max: -1}, args: []string{"10"}, invalid: "20.0"},
		{name: "list of floats", argument: &FloatArgs{Name: "n", Max: -1}, args: []string{"10"}, invalid: "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ran := false
			cmd := &Command{
				Arguments: []Argument{tt.argument},
				Action:    func(context.Context, *Command) error { ran = true; return nil },
			}
			_, err := run(t, cmd, append(tt.args, tt.invalid)...)
			require.ErrorContains(t, err, `invalid value "`+tt.invalid+`" for argument n: `)
			assert.False(t, ran)
		})
	}
}

func TestArgumentListCount(t *testing.T) {
	tests := []struct {
		name     string
		argument *StringArgs
		args     []string
		wantErr  string
	}{
		{name: "no maximum", argument: &StringArgs{Name: "list"}, args: []string{"a"}, wantErr: "args list has max 0, not parsing argument"},
		{
			name:     "minimum above the maximum",
			argument: &StringArgs{Name: "list", Min: 2, Max: 1},
			args:     []string{"a"},
			wantErr:  "args list has min[2] > max[1], not parsing argument",
		},
		{
			name:     "none given",
			argument: &StringArgs{Name: "list", Min: 1, Max: 3},
			wantErr:  "sufficient count of arg list not provided, given 0 expected 1",
		},
		{
			name:     "too few given",
			argument: &StringArgs{Name: "list", Min: 2, Max: -1},
			args:     []string{"a"},
			wantErr:  "sufficient count of arg list not provided, given 1 expected 2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := run(t, &Command{Arguments: []Argument{tt.argument}, Action: noop}, tt.args...)
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestArgumentErrorKeepsValue(t *testing.T) {
	t.Run("one value", func(t *testing.T) {
		var number int
		cmd := &Command{Arguments: []Argument{&IntArg{Name: "number", Destination: &number}}, Action: noop}
		mustRun(t, cmd, "4")

		_, err := run(t, cmd, "bad")
		require.Error(t, err)
		assert.Equal(t, 4, number)
		assert.Equal(t, 4, cmd.IntArg("number"))
	})

	t.Run("list", func(t *testing.T) {
		var numbers []int
		cmd := &Command{
			Arguments: []Argument{&IntArgs{Name: "numbers", Min: 2, Max: 2, Destination: &numbers}},
			Action:    noop,
		}
		mustRun(t, cmd, "4", "5")

		for _, args := range [][]string{{"7", "bad"}, {"7"}} {
			_, err := run(t, cmd, args...)
			require.Error(t, err)
			assert.Equal(t, []int{4, 5}, numbers)
			assert.Equal(t, []int{4, 5}, cmd.IntArgs("numbers"))
		}
	})

	t.Run("valid value before an invalid one", func(t *testing.T) {
		var first, second int
		cmd := &Command{Arguments: []Argument{
			&IntArg{Name: "first", Destination: &first},
			&IntArg{Name: "second", Destination: &second},
		}}

		_, err := run(t, cmd, "1", "bad")
		require.Error(t, err)
		assert.Equal(t, 1, first)
		assert.Equal(t, 1, cmd.IntArg("first"))
		assert.Zero(t, second)
	})

	t.Run("missing required value", func(t *testing.T) {
		name := "unchanged"
		cmd := &Command{Arguments: []Argument{
			&StringArg{Name: "name", Value: "default", Destination: &name, Required: true},
		}}

		_, err := run(t, cmd)
		require.Error(t, err)
		assert.Equal(t, "unchanged", name)
		assert.Equal(t, "default", cmd.StringArg("name"))
	})
}

func TestPositionalArgumentParseError(t *testing.T) {
	for _, tt := range []struct {
		name  string
		arg   Argument
		input []string
		cause error
	}{
		{"single", &Int8Arg{Name: "level"}, []string{"128"}, strconv.ErrRange},
		{"multiple", &Int8Args{Name: "level", Max: -1}, []string{"5", "bad"}, strconv.ErrSyntax},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Arguments: []Argument{tt.arg}, Action: noop}
			_, err := run(t, cmd, tt.input...)
			require.ErrorIs(t, err, tt.cause)

			var numErr *strconv.NumError
			require.ErrorAs(t, err, &numErr)
			assert.Equal(t, tt.input[len(tt.input)-1], numErr.Num)
			assert.EqualError(t, err, "invalid value "+strconv.Quote(numErr.Num)+" for argument level: "+numErr.Error())
		})
	}
}

func TestPositionalArgumentExitCode(t *testing.T) {
	codes := captureExit(t)
	out := captureErrWriter(t)
	cause := Exit("choose another label", 64)
	arg := &ArgumentBase[Value, NoConfig, genericValue]{
		Name: "label", Value: &genericStub{setErr: cause},
	}

	_, err := run(t, &Command{Arguments: []Argument{arg}, Action: noop}, "reserved")
	require.ErrorIs(t, err, cause)
	assert.Equal(t, []int{64}, *codes)
	assert.Equal(t, "invalid value \"reserved\" for argument label: choose another label\n", out.String())
}

func TestArgumentOnUsageError(t *testing.T) {
	var got []string
	handled := errors.New("handled")
	_, err := run(t, &Command{
		Commands: []*Command{{
			Name:      "sub",
			Arguments: []Argument{&StringArgs{Name: "names", Min: 2, Max: 2}},
			OnUsageError: func(_ context.Context, _ *Command, err error, _ bool) error {
				got = append(got, err.Error())
				return handled
			},
		}},
	}, "sub", "a")

	require.ErrorIs(t, err, handled)
	assert.Equal(t, []string{"sufficient count of arg names not provided, given 1 expected 2"}, got)
}

func TestArgumentErrorWithoutName(t *testing.T) {
	required := &StringArg{Required: true}
	tests := []struct {
		name      string
		arguments []Argument
		args      []string
		want      string
	}{
		{name: "required", arguments: []Argument{required}, want: "Required argument not set"},
		{name: "all required", arguments: []Argument{required, required}, want: "Required arguments not set"},
		{
			name:      "one of the required has a name",
			arguments: []Argument{&StringArg{Name: "first", Required: true}, required},
			want:      "Required arguments not set",
		},
		{
			// The list takes the value, so only parsing the arguments finds the error.
			name:      "required after a list",
			arguments: []Argument{&StringArgs{Max: -1}, required},
			args:      []string{"a"},
			want:      "Required argument not set",
		},
		{
			name:      "invalid value",
			arguments: []Argument{&IntArg{}},
			args:      []string{"x"},
			want:      `invalid value "x" for argument: ` + errParseInt.Error(),
		},
		{
			name:      "invalid value in a list",
			arguments: []Argument{&IntArgs{Max: -1}},
			args:      []string{"1", "x"},
			want:      `invalid value "x" for argument: ` + errParseInt.Error(),
		},
		{
			name:      "no maximum",
			arguments: []Argument{&StringArgs{}},
			args:      []string{"a"},
			want:      "args has max 0, not parsing argument",
		},
		{
			name:      "minimum above the maximum",
			arguments: []Argument{&StringArgs{Min: 2, Max: 1}},
			args:      []string{"a"},
			want:      "args has min[2] > max[1], not parsing argument",
		},
		{
			name:      "too few given",
			arguments: []Argument{&StringArgs{Min: 2, Max: 2}},
			args:      []string{"a"},
			want:      "sufficient count of arg not provided, given 1 expected 2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := run(t, &Command{Arguments: tt.arguments, Action: noop}, tt.args...)
			assert.EqualError(t, err, tt.want)
		})
	}
}

func TestArgumentUsage(t *testing.T) {
	tests := []struct {
		name     string
		argument Argument
		want     string
	}{
		{name: "optional", argument: &IntArg{Name: "n"}, want: "[n]"},
		{name: "required", argument: &IntArg{Name: "n", Required: true}, want: "n"},
		{name: "usage text", argument: &IntArg{Name: "n", UsageText: "a number"}, want: "a number"},
		{name: "list of at most one", argument: &IntArgs{Name: "n", Max: 1}, want: "[n]"},
		{name: "list of at most two", argument: &IntArgs{Name: "n", Max: 2}, want: "[n ...]"},
		{name: "list of exactly one", argument: &IntArgs{Name: "n", Min: 1, Max: 1}, want: "n"},
		{name: "list of exactly three", argument: &IntArgs{Name: "n", Min: 3, Max: 3}, want: "n n n"},
		{name: "list of one or two", argument: &IntArgs{Name: "n", Min: 1, Max: 2}, want: "n [n]"},
		{name: "list of two or three", argument: &IntArgs{Name: "n", Min: 2, Max: 3}, want: "n n [n]"},
		{name: "list of three to five", argument: &IntArgs{Name: "n", Min: 3, Max: 5}, want: "n n n [n ...]"},
		{name: "list of one or more", argument: &IntArgs{Name: "n", Min: 1, Max: -1}, want: "n [n ...]"},
		{name: "list of two or more", argument: &IntArgs{Name: "n", Min: 2, Max: -1}, want: "n n [n ...]"},
		{name: "list without a maximum", argument: &IntArgs{Name: "n", Min: 2}, want: "n n [n ...]"},
		{name: "list with its maximum below its minimum", argument: &IntArgs{Name: "n", Min: 2, Max: 1}, want: "n n [n ...]"},
		{name: "list with a negative minimum", argument: &IntArgs{Name: "n", Min: -1, Max: -1}, want: "[n ...]"},
		{name: "list with a negative minimum, at most one", argument: &IntArgs{Name: "n", Min: -1, Max: 1}, want: "[n]"},
		{name: "list with usage text", argument: &IntArgs{Name: "n", Max: 1, UsageText: "[numbers]"}, want: "[numbers]"},
		{name: "optional without a name", argument: &IntArg{}, want: "[argument]"},
		{name: "required without a name", argument: &IntArg{Required: true}, want: "argument"},
		{name: "any arguments", argument: AnyArguments[0], want: "[argument ...]"},
		{name: "list of one or more without a name", argument: &IntArgs{Min: 1, Max: -1}, want: "argument [argument ...]"},
		{name: "list without a name, at most one", argument: &IntArgs{Max: 1}, want: "[argument]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.argument.Usage())
		})
	}
}
