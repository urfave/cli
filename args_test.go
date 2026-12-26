package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAnyArgumentsAreLocalToEachCommand(t *testing.T) {
	action := func(context.Context, *Command) error { return nil }
	first := &Command{Name: "first", Arguments: AnyArguments, Action: action}
	label := &StringArg{Name: "label"}
	second := &Command{
		Name:      "second",
		Arguments: append([]Argument{label}, AnyArguments...),
		Action:    action,
	}

	require.NoError(t, first.Run(t.Context(), []string{"first", "one", "two"}))
	require.Empty(t, second.StringArgs(""))

	require.NoError(t, second.Run(t.Context(), []string{"second", "example", "three"}))
	require.Equal(t, "example", label.Get())
	require.Equal(t, []string{"one", "two"}, first.StringArgs(""))
	require.Equal(t, []string{"three"}, second.StringArgs(""))
	require.Empty(t, AnyArguments[0].Get())
}

func TestDurationArguments(t *testing.T) {
	var delays []time.Duration
	cmd := &Command{
		Name: "retry",
		Arguments: []Argument{
			&DurationArg{Name: "timeout", Required: true},
			&DurationArgs{Name: "delays", Max: -1, Destination: &delays},
		},
		Action: func(context.Context, *Command) error { return nil },
	}
	if err := cmd.Run(context.Background(), []string{"retry", "1m30s", "250ms", "1.5s"}); err != nil {
		t.Fatal(err)
	}
	if got := cmd.DurationArg("timeout"); got != 90*time.Second {
		t.Errorf("timeout = %v, want 90s", got)
	}
	for _, got := range [][]time.Duration{cmd.DurationArgs("delays"), delays} {
		if len(got) != 2 || got[0] != 250*time.Millisecond || got[1] != 1500*time.Millisecond {
			t.Errorf("delays = %v, want [250ms 1.5s]", got)
		}
	}
}

func TestInvalidDurationArgument(t *testing.T) {
	cmd := &Command{
		Name:      "sleep",
		Arguments: []Argument{&DurationArg{Name: "delay"}},
		Action: func(context.Context, *Command) error {
			t.Fatal("action ran with an invalid duration")
			return nil
		},
	}
	if err := cmd.Run(context.Background(), []string{"sleep", "5minutes"}); err == nil {
		t.Fatal("expected invalid duration error")
	}
}

func TestArgsGetBounds(t *testing.T) {
	for _, test := range []struct {
		name  string
		args  []string
		index int
		want  string
	}{
		{name: "negative_empty", index: -1},
		{name: "negative_nonempty", args: []string{"first", "last"}, index: -1},
		{name: "empty", index: 0},
		{name: "first", args: []string{"first", "last"}, index: 0, want: "first"},
		{name: "last", args: []string{"first", "last"}, index: 1, want: "last"},
		{name: "past_end", args: []string{"first", "last"}, index: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			args := &stringSliceArgs{v: test.args}
			require.Equal(t, test.want, args.Get(test.index))
		})
	}
}

func TestArgNotSet(t *testing.T) {
	arg := &StringArg{
		Name:  "sa",
		Value: "foo",
	}

	require.Equal(t, "foo", arg.Get())
}

func TestArgsMaxNotSet(t *testing.T) {
	arg := &StringArgs{
		Name:  "sa",
		Value: "foo",
	}

	cmd := buildMinimalTestCommand()
	cmd.Arguments = []Argument{arg}

	err := cmd.Run(buildTestContext(t), []string{"foo", "bar"})
	require.ErrorContains(t, err, "args sa has max 0, not parsing argument")
}

func TestArgsMinGtMax(t *testing.T) {
	arg := &StringArgs{
		Name:  "sa",
		Value: "foo",
		Min:   2,
		Max:   1,
	}

	cmd := buildMinimalTestCommand()
	cmd.Arguments = []Argument{arg}

	err := cmd.Run(buildTestContext(t), []string{"foo", "bar"})
	require.ErrorContains(t, err, "args sa has min[2] > max[1], not parsing argument")
}

func TestArgsStringMapType(t *testing.T) {
	cmd := buildMinimalTestCommand()
	var mval map[string]string
	cmd.Arguments = []Argument{
		&StringMapArgs{
			Name:        "ma",
			Destination: &mval,
		},
	}

	err := cmd.Run(buildTestContext(t), []string{"foo", "a=1,b=2"})
	r := require.New(t)
	r.NoError(err)
	r.Equal(map[string]string{"a": "1", "b": "2"}, mval)
	r.Equal(map[string]string{"a": "1", "b": "2"}, cmd.StringMapArgs("ma"))
	r.Nil(cmd.StringMapArgs("missing"))
}

func TestArgsFloatTypes(t *testing.T) {
	cmd := buildMinimalTestCommand()
	var fval float64
	cmd.Arguments = []Argument{
		&FloatArg{
			Name:        "ia",
			Destination: &fval,
		},
	}

	err := cmd.Run(buildTestContext(t), []string{"foo", "10"})
	r := require.New(t)
	r.NoError(err)
	r.Equal(float64(10), fval)
	r.Equal(float64(10), cmd.FloatArg("ia"))
	r.Equal(float64(10), cmd.Float64Arg("ia"))
	r.Equal(float32(0), cmd.Float32Arg("ia"))
	r.Equal(float64(0), cmd.FloatArg("iab"))
	r.Equal(int8(0), cmd.Int8Arg("ia"))
	r.Equal(int16(0), cmd.Int16Arg("ia"))
	r.Equal(int32(0), cmd.Int32Arg("ia"))
	r.Equal(int64(0), cmd.Int64Arg("ia"))
	r.Empty(cmd.StringArg("ia"))

	r.Error(cmd.Run(buildTestContext(t), []string{"foo", "a"}))
}

func TestArgsIntTypes(t *testing.T) {
	cmd := buildMinimalTestCommand()
	var ival int
	cmd.Arguments = []Argument{
		&IntArg{
			Name:        "ia",
			Destination: &ival,
		},
	}

	err := cmd.Run(buildTestContext(t), []string{"foo", "10"})
	r := require.New(t)
	r.NoError(err)
	r.Equal(10, ival)
	r.Equal(10, cmd.IntArg("ia"))
	r.Equal(0, cmd.IntArg("iab"))
	r.Equal(int8(0), cmd.Int8Arg("ia"))
	r.Equal(int16(0), cmd.Int16Arg("ia"))
	r.Equal(int32(0), cmd.Int32Arg("ia"))
	r.Equal(int64(0), cmd.Int64Arg("ia"))
	r.Equal(float64(0), cmd.FloatArg("ia"))
	r.Empty(cmd.StringArg("ia"))

	r.Error(cmd.Run(buildTestContext(t), []string{"foo", "10.0"}))
}

func TestArgsFloatSliceTypes(t *testing.T) {
	cmd := buildMinimalTestCommand()
	var fval []float64
	cmd.Arguments = []Argument{
		&FloatArgs{
			Name:        "ia",
			Min:         1,
			Max:         -1,
			Destination: &fval,
		},
	}

	err := cmd.Run(buildTestContext(t), []string{"foo", "10", "20", "30"})
	r := require.New(t)
	r.NoError(err)
	r.Equal([]float64{10, 20, 30}, fval)
	r.Equal([]float64{10, 20, 30}, cmd.FloatArgs("ia"))
	r.Equal([]float64{10, 20, 30}, cmd.Float64Args("ia"))
	r.Nil(cmd.Float32Args("ia"))

	r.Error(cmd.Run(buildTestContext(t), []string{"foo", "10", "a"}))
}

func TestArgsIntSliceTypes(t *testing.T) {
	cmd := buildMinimalTestCommand()
	var ival []int
	cmd.Arguments = []Argument{
		&IntArgs{
			Name:        "ia",
			Min:         1,
			Max:         -1,
			Destination: &ival,
		},
	}

	err := cmd.Run(buildTestContext(t), []string{"foo", "10", "20", "30"})
	r := require.New(t)
	r.NoError(err)
	r.Equal([]int{10, 20, 30}, ival)
	r.Equal([]int{10, 20, 30}, cmd.IntArgs("ia"))
	r.Nil(cmd.Int8Args("ia"))
	r.Nil(cmd.Int16Args("ia"))
	r.Nil(cmd.Int32Args("ia"))
	r.Nil(cmd.Int64Args("ia"))

	r.Error(cmd.Run(buildTestContext(t), []string{"foo", "10", "20.0"}))
}

func TestArgsUintTypes(t *testing.T) {
	cmd := buildMinimalTestCommand()
	var ival uint
	cmd.Arguments = []Argument{
		&UintArg{
			Name:        "ia",
			Destination: &ival,
		},
	}

	err := cmd.Run(buildTestContext(t), []string{"foo", "10"})
	r := require.New(t)
	r.NoError(err)
	r.Equal(uint(10), ival)
	r.Equal(uint(10), cmd.UintArg("ia"))
	r.Equal(uint(0), cmd.UintArg("iab"))
	r.Equal(uint8(0), cmd.Uint8Arg("ia"))
	r.Equal(uint16(0), cmd.Uint16Arg("ia"))
	r.Equal(uint32(0), cmd.Uint32Arg("ia"))
	r.Equal(uint64(0), cmd.Uint64Arg("ia"))

	r.Error(cmd.Run(buildTestContext(t), []string{"foo", "10.0"}))
}

func TestArgsUintSliceTypes(t *testing.T) {
	cmd := buildMinimalTestCommand()
	var ival []uint
	cmd.Arguments = []Argument{
		&UintArgs{
			Name:        "ia",
			Min:         1,
			Max:         -1,
			Destination: &ival,
		},
	}

	err := cmd.Run(buildTestContext(t), []string{"foo", "10", "20", "30"})
	r := require.New(t)
	r.NoError(err)
	r.Equal([]uint{10, 20, 30}, ival)
	r.Equal([]uint{10, 20, 30}, cmd.UintArgs("ia"))
	r.Nil(cmd.Uint8Args("ia"))
	r.Nil(cmd.Uint16Args("ia"))
	r.Nil(cmd.Uint32Args("ia"))
	r.Nil(cmd.Uint64Args("ia"))

	r.Error(cmd.Run(buildTestContext(t), []string{"foo", "10", "20.0"}))
}

func TestArgumentsRootCommand(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		expectedIvals  []int
		expectedUivals []uint
		expectedFvals  []float64
		errStr         string
	}{
		{
			name:           "set ival",
			args:           []string{"foo", "10"},
			expectedIvals:  []int{10},
			expectedUivals: []uint{},
			expectedFvals:  []float64{},
		},
		{
			name:           "set invalid ival",
			args:           []string{"foo", "10.0"},
			expectedIvals:  []int{},
			expectedUivals: []uint{},
			expectedFvals:  []float64{},
			errStr:         "strconv.ParseInt: parsing \"10.0\": invalid syntax",
		},
		{
			name:           "set ival uival",
			args:           []string{"foo", "-10", "11"},
			expectedIvals:  []int{-10},
			expectedUivals: []uint{11},
			expectedFvals:  []float64{},
		},
		{
			name:           "set ival uival fval",
			args:           []string{"foo", "-12", "14", "10.1"},
			expectedIvals:  []int{-12},
			expectedUivals: []uint{14},
			expectedFvals:  []float64{10.1},
		},
		{
			name:           "set ival uival multu fvals",
			args:           []string{"foo", "-13", "12", "10.1", "11.09"},
			expectedIvals:  []int{-13},
			expectedUivals: []uint{12},
			expectedFvals:  []float64{10.1, 11.09},
		},
		{
			name:           "set fvals beyond max",
			args:           []string{"foo", "13", "10", "10.1", "11.09", "12.1"},
			expectedIvals:  []int{13},
			expectedUivals: []uint{10},
			expectedFvals:  []float64{10.1, 11.09},
			errStr:         "No help topic for '12.1'",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cmd := buildMinimalTestCommand()
			var ivals []int
			var uivals []uint
			var fvals []float64
			cmd.Arguments = []Argument{
				&IntArgs{
					Name:        "ia",
					Min:         1,
					Max:         1,
					Destination: &ivals,
				},
				&UintArgs{
					Name:        "uia",
					Min:         1,
					Max:         1,
					Destination: &uivals,
				},
				&FloatArgs{
					Name:        "fa",
					Min:         0,
					Max:         2,
					Destination: &fvals,
				},
			}

			err := cmd.Run(buildTestContext(t), test.args)

			r := require.New(t)

			if test.errStr != "" {
				r.ErrorContains(err, test.errStr)
			} else {
				r.Equal(test.expectedIvals, ivals)
			}
			r.Equal(test.expectedIvals, cmd.IntArgs("ia"))
			r.Equal(test.expectedFvals, cmd.FloatArgs("fa"))
			r.Equal(test.expectedUivals, cmd.UintArgs("uia"))
			/*if test.expectedFvals != nil {
				r.Equal(test.expectedFvals, fvals)
			}*/
		})
	}
}

func TestArgumentsInvalidType(t *testing.T) {
	cmd := buildMinimalTestCommand()
	cmd.Arguments = []Argument{
		&IntArgs{
			Name: "ia",
			Min:  1,
			Max:  1,
		},
	}
	r := require.New(t)
	r.Nil(cmd.StringArgs("ia"))
	r.Nil(cmd.FloatArgs("ia"))
	r.Nil(cmd.Int8Args("ia"))
	r.Nil(cmd.Int16Args("ia"))
	r.Nil(cmd.Int32Args("ia"))
	r.Nil(cmd.Int64Args("ia"))
	r.Equal(time.Time{}, cmd.TimestampArg("ia"))
	r.Nil(cmd.TimestampArgs("ia"))
	r.Nil(cmd.UintArgs("ia"))
	r.Nil(cmd.Uint8Args("ia"))
	r.Nil(cmd.Uint16Args("ia"))
	r.Nil(cmd.Uint32Args("ia"))
	r.Nil(cmd.Uint64Args("ia"))
}

func TestArgumentsSubcommand(t *testing.T) {
	tests := []struct {
		name          string
		args          []string
		expectedIval  int
		expectedSvals []string
		expectedTVals []time.Time
		errStr        string
	}{
		{
			name:   "insuff args",
			args:   []string{"foo", "subcmd", "2006-01-02T15:04:05Z"},
			errStr: "sufficient count of arg sa not provided, given 0 expected 1",
		},
		{
			name:          "set sval and tval",
			args:          []string{"foo", "subcmd", "2006-01-02T15:04:05Z", "fubar"},
			expectedIval:  10,
			expectedTVals: []time.Time{time.Date(2006, time.January, 2, 15, 4, 5, 0, time.UTC)},
			expectedSvals: []string{"fubar"},
		},
		{
			name:          "set sval, tval and ival",
			args:          []string{"foo", "subcmd", "--foo", "100", "2006-01-02T15:04:05Z", "fubar", "some"},
			expectedIval:  100,
			expectedTVals: []time.Time{time.Date(2006, time.January, 2, 15, 4, 5, 0, time.UTC)},
			expectedSvals: []string{"fubar", "some"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cmd := buildMinimalTestCommand()
			var ival int
			var svals []string
			var tvals []time.Time
			cmd.Commands = []*Command{
				{
					Name: "subcmd",
					Flags: []Flag{
						&IntFlag{
							Name:        "foo",
							Value:       10,
							Destination: &ival,
						},
					},
					Arguments: []Argument{
						&TimestampArgs{
							Name:        "ta",
							Min:         1,
							Max:         1,
							Destination: &tvals,
							Config: TimestampConfig{
								Layouts: []string{time.RFC3339},
							},
						},
						&StringArgs{
							Name:        "sa",
							Min:         1,
							Max:         3,
							Destination: &svals,
						},
					},
				},
			}

			numUsageErrors := 0
			cmd.Commands[0].OnUsageError = func(ctx context.Context, cmd *Command, err error, isSubcommand bool) error {
				numUsageErrors++
				return err
			}

			err := cmd.Run(buildTestContext(t), test.args)

			r := require.New(t)

			if test.errStr != "" {
				r.ErrorContains(err, test.errStr)
				r.Equal(1, numUsageErrors)
			} else {
				if test.expectedSvals != nil {
					r.Equal(test.expectedSvals, svals)
					r.Equal(test.expectedSvals, cmd.Commands[0].StringArgs("sa"))
				}
				if test.expectedTVals != nil {
					r.Equal(test.expectedTVals, tvals)
					r.Equal(test.expectedTVals, cmd.Commands[0].TimestampArgs("ta"))
				}
				r.Equal(test.expectedIval, ival)
			}
		})
	}
}

func TestArgUsage(t *testing.T) {
	arg := &IntArg{
		Name: "ia",
	}
	tests := []struct {
		name     string
		usage    string
		required bool
		expected string
	}{
		{
			name:     "default",
			expected: "[ia]",
		},
		{
			name:     "required",
			required: true,
			expected: "ia",
		},
		{
			name:     "usage",
			usage:    "foo-usage",
			expected: "foo-usage",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			arg.UsageText, arg.Required = test.usage, test.required
			require.Equal(t, test.expected, arg.Usage())
		})
	}
}

func TestArgsUsage(t *testing.T) {
	arg := &IntArgs{
		Name: "ia",
		Min:  0,
		Max:  1,
	}
	tests := []struct {
		name     string
		min      int
		max      int
		usage    string
		expected string
	}{
		{
			name:     "optional",
			min:      0,
			max:      1,
			expected: "[ia]",
		},
		{
			name:     "optional",
			min:      0,
			max:      1,
			usage:    "[my optional usage]",
			expected: "[my optional usage]",
		},
		{
			name:     "zero or more",
			min:      0,
			max:      2,
			expected: "[ia ...]",
		},
		{
			name:     "one",
			min:      1,
			max:      1,
			expected: "ia",
		},
		{
			name:     "exactly two",
			min:      2,
			max:      2,
			expected: "ia ia",
		},
		{
			name:     "exactly three",
			min:      3,
			max:      3,
			expected: "ia ia ia",
		},
		{
			name:     "many",
			min:      2,
			max:      1,
			expected: "ia ia [ia ...]",
		},
		{
			name:     "many2",
			min:      2,
			max:      0,
			expected: "ia ia [ia ...]",
		},
		{
			name:     "at least one",
			min:      1,
			max:      -1,
			expected: "ia [ia ...]",
		},
		{
			name:     "unlimited",
			min:      2,
			max:      -1,
			expected: "ia ia [ia ...]",
		},
		{
			name:     "one or two",
			min:      1,
			max:      2,
			expected: "ia [ia]",
		},
		{
			name:     "two or three",
			min:      2,
			max:      3,
			expected: "ia ia [ia]",
		},
		{
			name:     "negative min, at most one",
			min:      -1,
			max:      1,
			expected: "[ia]",
		},
		{
			name:     "negative min, unlimited",
			min:      -1,
			max:      -1,
			expected: "[ia ...]",
		},
		{
			name:     "three to five",
			min:      3,
			max:      5,
			expected: "ia ia ia [ia ...]",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			arg.Min, arg.Max, arg.UsageText = test.min, test.max, test.usage
			require.Equal(t, test.expected, arg.Usage())
		})
	}
}

func TestArgsConsumedByNamedArguments(t *testing.T) {
	var namedVal string
	cmd := buildMinimalTestCommand()
	cmd.Arguments = []Argument{
		&StringArg{
			Name:        "first",
			Destination: &namedVal,
		},
	}

	var leftover []string
	cmd.Action = func(_ context.Context, c *Command) error {
		leftover = c.Args().Slice()
		return nil
	}

	err := cmd.Run(buildTestContext(t), []string{"foo", "boo", "bar"})
	r := require.New(t)
	r.NoError(err)
	r.Equal("boo", namedVal)
	r.Equal("boo", cmd.StringArg("first"))
	r.Equal([]string{"bar"}, leftover)
}

func TestSingleOptionalArg(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		argValue string
		exp      string
	}{
		{
			name: "no args",
			args: []string{"foo"},
			exp:  "",
		},
		{
			name:     "no arg with def value",
			args:     []string{"foo"},
			argValue: "bar",
			exp:      "bar",
		},
		{
			name: "one arg",
			args: []string{"foo", "zbar"},
			exp:  "zbar",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cmd := buildMinimalTestCommand()
			var s1 string
			arg := &StringArg{
				Value:       test.argValue,
				Destination: &s1,
			}
			cmd.Arguments = []Argument{
				arg,
			}

			err := cmd.Run(buildTestContext(t), test.args) //
			r := require.New(t)
			r.NoError(err)
			r.Equal(test.exp, s1)
		})
	}
}

func TestSingleRequiredArg(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		argValue string
		exp      string
		expErr   string
	}{
		{
			name:   "no args",
			args:   []string{"foo"},
			expErr: `Required argument "sa" not set`,
		},
		{
			name:     "no arg with def value",
			args:     []string{"foo"},
			argValue: "bar",
			expErr:   `Required argument "sa" not set`,
		},
		{
			name: "one arg",
			args: []string{"foo", "zbar"},
			exp:  "zbar",
		},
		{
			name: "empty string arg",
			args: []string{"foo", ""},
			exp:  "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cmd := buildMinimalTestCommand()
			var s1 string
			arg := &StringArg{
				Name:        "sa",
				Value:       test.argValue,
				Destination: &s1,
				Required:    true,
			}
			cmd.Arguments = []Argument{
				arg,
			}

			err := cmd.Run(buildTestContext(t), test.args)
			r := require.New(t)
			if test.expErr != "" {
				r.EqualError(err, test.expErr)
				return
			}
			r.NoError(err)
			r.Equal(test.exp, s1)
		})
	}
}

func TestInvalidPositionalArgDoesNotCommitValue(t *testing.T) {
	var destination int
	checked := false
	cmd := &Command{
		Name:      "app",
		Writer:    io.Discard,
		ErrWriter: io.Discard,
		Arguments: []Argument{&IntArg{Name: "number", Destination: &destination}},
		Action:    func(context.Context, *Command) error { return nil },
		OnUsageError: func(_ context.Context, cmd *Command, err error, _ bool) error {
			checked = true
			require.Equal(t, 4, destination)
			require.Equal(t, 4, cmd.IntArg("number"))
			return err
		},
	}
	require.NoError(t, cmd.Run(context.Background(), []string{"app", "4"}))
	require.Equal(t, 4, cmd.IntArg("number"))
	require.ErrorContains(t, cmd.Run(context.Background(), []string{"app", "bad"}), "invalid value")
	require.True(t, checked)
}

func TestInvalidPositionalListDoesNotCommitPartialValues(t *testing.T) {
	for _, tt := range []struct {
		name      string
		args      []string
		wantError string
	}{
		{name: "invalid element", args: []string{"app", "7", "bad"}, wantError: "invalid value"},
		{name: "not enough elements", args: []string{"app", "7"}, wantError: "sufficient count"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var destination []int
			checked := false
			cmd := &Command{
				Name:      "app",
				Writer:    io.Discard,
				ErrWriter: io.Discard,
				Arguments: []Argument{
					&IntArgs{Name: "numbers", Destination: &destination, Min: 2, Max: 2},
				},
				Action: func(context.Context, *Command) error { return nil },
				OnUsageError: func(_ context.Context, cmd *Command, err error, _ bool) error {
					checked = true
					require.Equal(t, []int{4, 5}, destination)
					require.Equal(t, destination, cmd.IntArgs("numbers"))
					return err
				},
			}
			require.NoError(t, cmd.Run(context.Background(), []string{"app", "4", "5"}))
			require.Equal(t, []int{4, 5}, cmd.IntArgs("numbers"))
			require.ErrorContains(t, cmd.Run(context.Background(), tt.args), tt.wantError)
			require.True(t, checked)
		})
	}
}

func TestMissingRequiredArgDoesNotMutateValue(t *testing.T) {
	destination := "unchanged"
	arg := &StringArg{
		Name:        "sa",
		Value:       "default",
		Destination: &destination,
		Required:    true,
	}
	initialValue := arg.Get()
	writer := &bytes.Buffer{}
	errWriter := &bytes.Buffer{}
	cmd := buildMinimalTestCommand()
	cmd.Writer = writer
	cmd.ErrWriter = errWriter
	cmd.Arguments = []Argument{arg}

	err := cmd.Run(buildTestContext(t), []string{"foo"})

	r := require.New(t)
	r.IsType(&errRequiredArguments{}, err)
	r.Equal("unchanged", destination)
	r.Equal(initialValue, arg.Get())
	r.Contains(errWriter.String(), `Incorrect Usage: Required argument "sa" not set`)
	r.Contains(writer.String(), "NAME:")
}

func TestChainedRequiredArgs(t *testing.T) {
	cmd := buildMinimalTestCommand()
	cmd.Arguments = []Argument{
		&StringArg{
			Name:     "first",
			Required: true,
		},
		&StringArg{
			Name:     "second",
			Required: true,
		},
	}

	r := require.New(t)
	r.EqualError(cmd.Run(buildTestContext(t), []string{"foo"}), `Required arguments "first, second" not set`)
	r.EqualError(cmd.Run(buildTestContext(t), []string{"foo", "one"}), `Required argument "second" not set`)
	r.NoError(cmd.Run(buildTestContext(t), []string{"foo", "one", "two"}))
}

func TestRequiredArgAfterOptionalArg(t *testing.T) {
	cmd := buildMinimalTestCommand()
	cmd.Arguments = []Argument{
		&StringArg{Name: "optional"},
		&StringArg{Name: "required", Required: true},
	}

	r := require.New(t)
	r.EqualError(cmd.Run(buildTestContext(t), []string{"foo", "one"}), `Required argument "required" not set`)
	r.NoError(cmd.Run(buildTestContext(t), []string{"foo", "one", "two"}))
}

func TestRequiredArgAfterMultiValueArgUsesRequiredErrorHandling(t *testing.T) {
	writer := &bytes.Buffer{}
	errWriter := &bytes.Buffer{}
	cmd := buildMinimalTestCommand()
	cmd.Writer = writer
	cmd.ErrWriter = errWriter
	cmd.Arguments = []Argument{
		&StringArgs{Name: "rest", Min: 0, Max: -1},
		&StringArg{Name: "required", Required: true},
	}

	err := cmd.Run(buildTestContext(t), []string{"foo", "one", "two"})

	r := require.New(t)
	r.IsType(&errRequiredArguments{}, err)
	r.True(cmd.isInError)
	r.Contains(errWriter.String(), `Incorrect Usage: Required argument "required" not set`)
	r.Contains(writer.String(), "NAME:")
}

func TestCheckRequiredArgumentsSkipsHelpAndCompletionCommands(t *testing.T) {
	tests := []struct {
		name string
		cmd  *Command
	}{
		{
			name: "built-in help",
			cmd:  &Command{builtInHelp: true},
		},
		{
			name: "completion",
			cmd:  &Command{isCompletionCommand: true},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.cmd.Arguments = []Argument{
				&StringArg{Name: "required", Required: true},
			}

			require.NoError(t, test.cmd.checkRequiredArguments())
		})
	}
}

func TestRequiredArgWithOnUsageError(t *testing.T) {
	expectedErr := errors.New("OnUsageError")
	cmd := buildMinimalTestCommand()
	cmd.Arguments = []Argument{
		&StringArg{Name: "required", Required: true},
	}
	cmd.OnUsageError = func(_ context.Context, _ *Command, err error, _ bool) error {
		require.IsType(t, &errRequiredArguments{}, err)
		return expectedErr
	}

	require.ErrorIs(t, cmd.Run(buildTestContext(t), []string{"foo"}), expectedErr)
}

func TestUnboundedArgs(t *testing.T) {
	arg := &StringArgs{
		Min: 0,
		Max: -1,
	}
	tests := []struct {
		name      string
		args      []string
		defValues []string
		values    []string
		expected  []string
	}{
		{
			name:     "cmd accepts no args",
			args:     []string{"foo"},
			expected: []string{},
		},
		{
			name:     "cmd uses given args",
			args:     []string{"foo", "bar", "baz"},
			expected: []string{"bar", "baz"},
		},
		{
			name:     "cmd uses default values",
			args:     []string{"foo"},
			expected: []string{},
		},
		{
			name:     "given args override default values",
			args:     []string{"foo", "bar", "baz"},
			values:   []string{"zbar", "zbaz"},
			expected: []string{"bar", "baz"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cmd := buildMinimalTestCommand()
			cmd.Arguments = []Argument{arg}
			arg.Destination = &test.values
			require.NoError(t, cmd.Run(t.Context(), test.args))
			require.Equal(t, test.expected, *arg.Destination)
		})
	}
}
