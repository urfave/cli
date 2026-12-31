package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// genericStub is a Value that holds text. Get returns payload if there is one,
// and the text otherwise, as the values of the flag package do.
type genericStub struct {
	text    string
	payload any
	setErr  error
	gets    int // calls of Get
}

func (v *genericStub) String() string { return v.text }

func (v *genericStub) Set(s string) error {
	if v.setErr != nil {
		return v.setErr
	}
	v.text = s
	return nil
}

func (v *genericStub) Get() any {
	v.gets++
	if v.payload != nil {
		return v.payload
	}
	return v.text
}

func TestGenericFlagLookup(t *testing.T) {
	value := &genericStub{text: "default"}
	f := &GenericFlag{Name: "flag", Aliases: []string{"f"}, Value: value}
	cmd := &Command{Flags: []Flag{f}, Action: noop}

	t.Run("before parsing", func(t *testing.T) {
		assert.Same(t, value, cmd.Generic("flag"))
		assert.Same(t, value, cmd.Value("flag"))
		assert.Zero(t, value.gets)
	})

	mustRun(t, cmd, "--flag", "a", "-f", "b")

	t.Run("Get returns a payload", func(t *testing.T) {
		value.gets = 0
		for _, name := range []string{"flag", "f"} {
			assert.Same(t, value, cmd.Generic(name))
			assert.Equal(t, "b", cmd.Value(name))
		}
		assert.Equal(t, 4, value.gets)
	})

	t.Run("Get returns another Value", func(t *testing.T) {
		other := &genericStub{}
		value.payload = other
		assert.Same(t, other, cmd.Generic("flag"))
		assert.Same(t, other, cmd.Value("flag"))
	})
}

func TestGenericFlagLookupFromSubcommand(t *testing.T) {
	value := &genericStub{}
	var invalid []string
	var got, shadowed, missing Value
	cmd := &Command{
		Flags: []Flag{&GenericFlag{Name: "flag", Value: value}},
		Commands: []*Command{
			{Name: "inherit", Action: func(_ context.Context, cmd *Command) error {
				got = cmd.Generic("flag")
				missing = cmd.Generic("missing")
				return nil
			}},
			{
				Name: "shadow",
				// It hides the flag of the parent even though it is not generic.
				Flags: []Flag{&StringFlag{Name: "flag"}},
				Action: func(_ context.Context, cmd *Command) error {
					shadowed = cmd.Generic("flag")
					return nil
				},
			},
		},
		InvalidFlagAccessHandler: func(_ context.Context, _ *Command, name string) {
			invalid = append(invalid, name)
		},
	}

	mustRun(t, cmd, "shadow")
	assert.Nil(t, shadowed)
	assert.Empty(t, invalid)

	mustRun(t, cmd, "inherit")
	assert.Same(t, value, got)
	assert.Nil(t, missing)
	assert.Equal(t, []string{"missing"}, invalid)
}

// The callbacks get the flag's value as a Value, whatever its Get returns.
func TestGenericFlagCallbacks(t *testing.T) {
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	fs.String("text", "", "")
	standard := fs.Lookup("text").Value.(Value)
	payload := &genericStub{}
	self := &genericStub{}
	self.payload = self
	delegate := &genericStub{payload: payload}

	tests := []struct {
		name  string
		value Value
		want  Value
	}{
		{"standard library value", standard, standard},
		{"Get returns a payload", payload, payload},
		{"Get returns the value itself", self, self},
		{"Get returns another Value", delegate, payload},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			f := &GenericFlag{
				Name:             "flag",
				Value:            tt.value,
				ValidateDefaults: true,
				Validator: func(got Value) error {
					assert.Same(t, tt.want, got)
					calls = append(calls, "validator")
					return nil
				},
				Action: func(_ context.Context, _ *Command, got Value) error {
					assert.Same(t, tt.want, got)
					calls = append(calls, "action")
					return nil
				},
			}
			cmd := &Command{Flags: []Flag{f}, Action: noop}

			mustRun(t, cmd)
			assert.Equal(t, []string{"validator"}, calls)

			calls = nil
			mustRun(t, cmd, "--flag", "a")
			assert.Equal(t, []string{"validator", "validator", "action"}, calls)
			assert.Equal(t, "a", tt.value.String())
			// Get may have side effects, so it is called once for each callback.
			if stub, ok := tt.value.(*genericStub); ok {
				assert.Equal(t, 4, stub.gets)
			}
		})
	}
}

func TestGenericFlagCallbackErrors(t *testing.T) {
	reject := func(Value) error { return errors.New("rejected") }

	tests := []struct {
		name    string
		flag    *GenericFlag
		wantErr string
	}{
		{
			name:    "validator on the default",
			flag:    &GenericFlag{Name: "flag", Value: &genericStub{}, Validator: reject, ValidateDefaults: true},
			wantErr: "rejected",
		},
		{
			name:    "validator on the argument",
			flag:    &GenericFlag{Name: "flag", Value: &genericStub{}, Validator: reject},
			wantErr: `invalid value "a" for flag -flag: rejected`,
		},
		{
			name: "action",
			flag: &GenericFlag{Name: "flag", Value: &genericStub{}, Action: func(context.Context, *Command, Value) error {
				return errors.New("failed")
			}},
			wantErr: "failed",
		},
		{
			// The validator must not see a value that could not be parsed.
			name:    "Set before the validator",
			flag:    &GenericFlag{Name: "flag", Value: &genericStub{setErr: errors.New("bad text")}, Validator: reject},
			wantErr: `invalid value "a" for flag -flag: bad text`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := run(t, &Command{Flags: []Flag{tt.flag}, Action: noop}, "--flag", "a")
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestGenericFlagWithoutValue(t *testing.T) {
	var calls []string
	cmd := &Command{
		Flags: []Flag{&GenericFlag{
			Name:             "flag",
			ValidateDefaults: true,
			Validator: func(v Value) error {
				assert.Nil(t, v)
				calls = append(calls, "validator")
				return nil
			},
			Action: func(_ context.Context, _ *Command, v Value) error {
				assert.Nil(t, v)
				calls = append(calls, "action")
				return nil
			},
		}},
		Action: noop,
	}
	assert.Nil(t, cmd.Generic("flag"))
	assert.Nil(t, cmd.Value("flag"))

	mustRun(t, cmd, "--flag", "ignored")
	assert.Equal(t, []string{"validator", "validator", "action"}, calls)
	// The flag still takes the argument as its value.
	assert.Empty(t, cmd.Args().Slice())
	assert.Nil(t, cmd.Generic("flag"))
	assert.Nil(t, cmd.Value("flag"))
}

func TestGenericFlagWithBoolValue(t *testing.T) {
	newBool := func() Value {
		fs := flag.NewFlagSet("", flag.ContinueOnError)
		fs.Bool("bool", false, "")
		return fs.Lookup("bool").Value.(Value)
	}
	destination := newBool()

	for name, f := range map[string]*GenericFlag{
		"value":       {Name: "flag", Usage: "log more", HideDefault: true, Value: newBool()},
		"destination": {Name: "flag", Usage: "log more", HideDefault: true, Destination: &destination},
	} {
		t.Run(name, func(t *testing.T) {
			assert.False(t, f.TakesValue())
			assert.True(t, f.IsBoolFlag())
			assert.Equal(t, "--flag\tlog more", f.String())

			cmd := &Command{Flags: []Flag{f}, Action: noop}
			mustRun(t, cmd, "--flag", "arg")
			assert.Equal(t, true, cmd.Value("flag"))
			assert.Equal(t, []string{"arg"}, cmd.Args().Slice())
			assert.False(t, f.TakesValue())
		})
	}
}

// An int of the flag package is 0 after a value that doesn't parse.
func TestGenericFlagInvalidValueKeepsPrevious(t *testing.T) {
	tests := []struct {
		name string
		env  string
		args []string
		want int
	}{
		{name: "default", args: []string{"--number=bad"}, want: 5},
		{name: "earlier argument", args: []string{"--number=7", "--number=bad"}, want: 7},
		{name: "environment", env: "bad", want: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_NUMBER", tt.env)
			fs := flag.NewFlagSet("", flag.ContinueOnError)
			number := fs.Int("number", 5, "")

			_, err := run(t, &Command{Flags: []Flag{&GenericFlag{
				Name:    "number",
				Value:   fs.Lookup("number").Value.(Value),
				Sources: EnvVars("APP_NUMBER"),
			}}}, tt.args...)
			assert.Error(t, err)
			assert.Equal(t, tt.want, *number)
		})
	}

	// A list is not changed by the error. Setting it again would append.
	t.Run("list", func(t *testing.T) {
		numbers := NewIntSlice()
		_, err := run(t, &Command{Flags: []Flag{&GenericFlag{Name: "number", Value: numbers}}}, "--number=7", "--number=bad")
		assert.Error(t, err)
		assert.Equal(t, []int{7}, numbers.Value())
	})
}

func TestGenericFlagTypeName(t *testing.T) {
	// The name starts like an integer type.
	type interval struct{ Value }

	assert.Equal(t, "--flag interval\t", (&GenericFlag{Name: "flag", Value: interval{&genericStub{}}}).String())
}

func TestGenericFlagDestination(t *testing.T) {
	tests := []struct {
		name string
		env  string
		args []string
		want string
	}{
		{name: "default", want: "before"},
		{name: "argument", args: []string{"-f", "after"}, want: "after"},
		{name: "environment", env: "after", want: "after"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_FLAG", tt.env)
			value := &genericStub{text: "before"}
			destination := Value(value)
			cmd := &Command{
				Flags:  []Flag{&GenericFlag{Name: "flag", Aliases: []string{"f"}, Destination: &destination, Sources: EnvVars("APP_FLAG")}},
				Action: noop,
			}

			mustRun(t, cmd, tt.args...)
			assert.Same(t, value, destination)
			assert.Same(t, value, cmd.Generic("flag"))
			assert.Equal(t, tt.want, value.text)
		})
	}

	t.Run("replaced by Value", func(t *testing.T) {
		original := &genericStub{text: "original"}
		value := &genericStub{text: "default"}
		destination := Value(original)
		cmd := &Command{
			Flags:  []Flag{&GenericFlag{Name: "flag", Value: value, Destination: &destination}},
			Action: noop,
		}

		mustRun(t, cmd, "--flag", "parsed")
		assert.Same(t, value, destination)
		assert.Equal(t, "parsed", value.text)
		assert.Equal(t, "original", original.text)
	})

	t.Run("kept on a parse error", func(t *testing.T) {
		value := &genericStub{setErr: errors.New("bad text")}
		destination := Value(value)
		cmd := &Command{
			Flags:  []Flag{&GenericFlag{Name: "flag", Destination: &destination}},
			Action: noop,
		}

		_, err := run(t, cmd, "--flag", "a")
		require.EqualError(t, err, `invalid value "a" for flag -flag: bad text`)
		assert.Same(t, value, destination)
	})
}

// nilStub is a Value whose methods work on a nil pointer.
type nilStub struct{}

func (*nilStub) String() string     { return "" }
func (*nilStub) Set(s string) error { return errors.New("called with " + s) }
func (*nilStub) Get() any           { return nil }

// A nil pointer is no default, so it doesn't replace the destination.
func TestGenericFlagTypedNilDefault(t *testing.T) {
	var unset *genericStub

	tests := []struct {
		name string
		env  string
		args []string
		want string
	}{
		{name: "default", want: "before"},
		{name: "argument", args: []string{"--flag", "after"}, want: "after"},
		{name: "environment", env: "after", want: "after"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_FLAG", tt.env)
			value := &genericStub{text: "before"}
			destination := Value(value)
			cmd := &Command{
				Flags:  []Flag{&GenericFlag{Name: "flag", Value: unset, Destination: &destination, Sources: EnvVars("APP_FLAG")}},
				Action: noop,
			}

			mustRun(t, cmd, tt.args...)
			assert.Same(t, value, destination)
			assert.Equal(t, tt.want, value.text)
		})
	}

	t.Run("help", func(t *testing.T) {
		out := mustRun(t, &Command{Flags: []Flag{&GenericFlag{Name: "flag", Value: unset}}}, "--help")
		assert.Contains(t, out, "--flag value")
	})

	t.Run("without a destination", func(t *testing.T) {
		var value *nilStub
		_, err := run(t, &Command{Flags: []Flag{&GenericFlag{Name: "flag", Value: value}}}, "--flag", "a")
		assert.EqualError(t, err, `invalid value "a" for flag -flag: called with a`)
	})
}

func TestGenericFlagAccumulatingDestination(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"set on the root", []string{"--tag", "from-cli", "sub"}, []string{"from-cli"}},
		// The root has read its source by the time the subcommand sets the
		// same destination.
		{"set on the subcommand", []string{"sub", "--tag", "from-cli"}, []string{"from-env", "from-cli"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_TAGS", "from-env")
			tags := NewStringSlice()
			destination := Value(tags)
			var got any
			cmd := &Command{
				Flags: []Flag{&GenericFlag{Name: "tag", Destination: &destination, Sources: EnvVars("APP_TAGS")}},
				Commands: []*Command{{Name: "sub", Action: func(_ context.Context, cmd *Command) error {
					got = cmd.Value("tag")
					return nil
				}}},
			}

			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.want, tags.Value())
		})
	}
}

// listValue appends each value, like many flag.Value types of users.
type listValue []string

func (l *listValue) Set(s string) error { *l = append(*l, s); return nil }
func (l *listValue) String() string     { return strings.Join(*l, ",") }
func (l *listValue) Get() any           { return []string(*l) }

func TestGenericFlagRerun(t *testing.T) {
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	number := fs.Int("number", 5, "")
	list := listValue{"default"}
	cmd := &Command{Flags: []Flag{
		&GenericFlag{Name: "number", Value: fs.Lookup("number").Value.(Value)},
		&GenericFlag{Name: "tag", Value: &list},
	}, Action: noop}

	mustRun(t, cmd, "--number", "7", "--tag", "a", "--tag", "b")
	assert.Equal(t, 7, *number)
	assert.Equal(t, listValue{"default", "a", "b"}, list)

	mustRun(t, cmd)
	assert.False(t, cmd.IsSet("number"))
	assert.Equal(t, 5, *number)
	assert.Equal(t, listValue{"default"}, list)

	mustRun(t, cmd, "--tag", "c")
	assert.Equal(t, listValue{"default", "c"}, list)
}

// uniqueValue keeps its state in a map as well, which a copy of it shares.
type uniqueValue struct {
	seen [1]map[string]bool
	list listValue
}

func (u *uniqueValue) Set(s string) error {
	if u.seen[0][s] {
		return nil
	}
	u.seen[0][s] = true
	return u.list.Set(s)
}
func (u *uniqueValue) String() string { return u.list.String() }
func (u *uniqueValue) Get() any       { return u.list.Get() }

// pairsValue is a list of arrays, which a copy of it does not share.
type pairsValue [][2]string

func (p *pairsValue) Set(s string) error {
	k, v, _ := strings.Cut(s, "=")
	*p = append(*p, [2]string{k, v})
	return nil
}
func (p *pairsValue) String() string { return fmt.Sprint(*p) }
func (p *pairsValue) Get() any       { return [][2]string(*p) }

// A value that a copy can't restore as a whole is left alone.
func TestGenericFlagRerunSharedMemory(t *testing.T) {
	spare := append(make(listValue, 0, 8), "default")
	tests := []struct {
		name  string
		value Value
		want  []any // after --flag a=1, no flag, and --flag a=1 again
	}{
		{"map", &uniqueValue{seen: [1]map[string]bool{{}}}, []any{[]string{"a=1"}, []string{"a=1"}, []string{"a=1"}}},
		{"spare capacity", &spare, []any{
			[]string{"default", "a=1"}, []string{"default", "a=1"}, []string{"default", "a=1", "a=1"},
		}},
		{"list of arrays", &pairsValue{{"k", "v"}}, []any{
			[][2]string{{"k", "v"}, {"a", "1"}}, [][2]string{{"k", "v"}}, [][2]string{{"k", "v"}, {"a", "1"}},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{&GenericFlag{Name: "flag", Value: tt.value}}, Action: noop}
			var got []any
			for _, args := range [][]string{{"--flag", "a=1"}, nil, {"--flag", "a=1"}} {
				mustRun(t, cmd, args...)
				got = append(got, tt.value.Get())
			}
			assert.Equal(t, tt.want, got)
		})
	}
}
