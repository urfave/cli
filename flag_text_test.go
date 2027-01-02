package cli

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// textMarshalError is a text value that can't be shown.
type textMarshalError struct{}

func (textMarshalError) MarshalText() ([]byte, error) { return nil, errors.New("no text") }
func (textMarshalError) UnmarshalText([]byte) error   { return nil }

func TestTextFlag(t *testing.T) {
	tests := []struct {
		name   string
		config StringConfig
		env    string
		args   []string
		want   slog.Level
	}{
		{name: "default", want: slog.LevelError},
		{name: "argument", args: []string{"--level", "WARN"}, want: slog.LevelWarn},
		{name: "environment", env: "DEBUG", want: slog.LevelDebug},
		{name: "trimmed", config: StringConfig{TrimSpace: true}, args: []string{"--level", "  INFO  "}, want: slog.LevelInfo},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_LEVEL", tt.env)

			value := new(slog.LevelVar)
			value.Set(slog.LevelError)
			cmd := &Command{
				Flags:  []Flag{&TextFlag{Name: "level", Value: value, Config: tt.config, Sources: EnvVars("APP_LEVEL")}},
				Action: noop,
			}
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, value.Level())
			assert.Same(t, value, cmd.Text("level"))

			// The destination is used as is when there is no Value.
			value.Set(slog.LevelError)
			destination := TextMarshalUnmarshaler(value)
			cmd = &Command{
				Flags:  []Flag{&TextFlag{Name: "level", Destination: &destination, Config: tt.config, Sources: EnvVars("APP_LEVEL")}},
				Action: noop,
			}
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, value.Level())
			assert.Same(t, value, destination)
		})
	}
}

func TestTextFlagInvalidValue(t *testing.T) {
	cmd := &Command{Flags: []Flag{&TextFlag{Name: "level", Value: new(slog.LevelVar)}}, Action: noop}

	_, err := run(t, cmd, "--level", "NOPE")
	assert.ErrorContains(t, err, `invalid value "NOPE" for flag -level: `)

	// The spaces are kept without TrimSpace.
	_, err = run(t, cmd, "--level", " INFO ")
	assert.ErrorContains(t, err, `invalid value " INFO " for flag -level: `)
}

// A time is zero after text that doesn't parse.
func TestTextFlagInvalidValueKeepsPrevious(t *testing.T) {
	first := time.Date(2026, time.January, 2, 3, 4, 5, 6, time.UTC)
	second := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)

	for name, tt := range map[string]struct {
		args []string
		want time.Time
	}{
		"default":          {args: []string{"--since=bad"}, want: first},
		"earlier argument": {args: []string{"--since=2025-01-01T00:00:00Z", "--since=bad"}, want: second},
	} {
		t.Run(name, func(t *testing.T) {
			since := first
			_, err := run(t, &Command{Flags: []Flag{&TextFlag{Name: "since", Value: &since}}}, tt.args...)
			assert.Error(t, err)
			assert.Equal(t, tt.want, since)
		})
	}
}

// A nil pointer is no default: it doesn't replace the destination, and its
// methods are not called.
func TestTextFlagTypedNilDefault(t *testing.T) {
	var unset *time.Time
	before := time.Date(2026, time.January, 2, 3, 4, 5, 6, time.UTC)
	after := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		env  string
		args []string
		want time.Time
	}{
		{name: "default", want: before},
		{name: "argument", args: []string{"--since", "2025-01-01T00:00:00Z"}, want: after},
		{name: "environment", env: "2025-01-01T00:00:00Z", want: after},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_SINCE", tt.env)
			since := before
			destination := TextMarshalUnmarshaler(&since)
			cmd := &Command{
				Flags:  []Flag{&TextFlag{Name: "since", Value: unset, Destination: &destination, Sources: EnvVars("APP_SINCE")}},
				Action: noop,
			}

			mustRun(t, cmd, tt.args...)
			assert.Same(t, &since, destination)
			assert.Equal(t, tt.want, since)
		})
	}

	t.Run("help", func(t *testing.T) {
		out := mustRun(t, &Command{Flags: []Flag{&TextFlag{Name: "since", Value: unset}}}, "--help")
		assert.Contains(t, out, "--since value")
	})

	t.Run("without a destination", func(t *testing.T) {
		var calls []string
		cmd := &Command{
			Flags: []Flag{&TextFlag{
				Name:             "since",
				Value:            unset,
				ValidateDefaults: true,
				Validator: func(v TextMarshalUnmarshaler) error {
					assert.Same(t, unset, v)
					calls = append(calls, "validator")
					return nil
				},
				Action: func(_ context.Context, _ *Command, v TextMarshalUnmarshaler) error {
					assert.Same(t, unset, v)
					calls = append(calls, "action")
					return nil
				},
			}},
			Action: noop,
		}

		mustRun(t, cmd, "--since", "ignored")
		assert.Equal(t, []string{"validator", "validator", "action"}, calls)
		assert.Same(t, unset, cmd.Text("since"))
	})
}

type boolText struct{ slog.LevelVar }

func (*boolText) IsBoolFlag() bool { return true }

// Only a generic flag asks its value whether it is a bool.
func TestTextFlagWithBoolValue(t *testing.T) {
	value := new(boolText)
	f := &TextFlag{Name: "level", Value: value}

	mustRun(t, &Command{Flags: []Flag{f}, Action: noop}, "--level", "WARN")
	assert.Equal(t, slog.LevelWarn, value.Level())
	assert.True(t, f.TakesValue())
}

func TestTextFlagWithoutValue(t *testing.T) {
	cmd := &Command{
		Flags:  []Flag{&TextFlag{Name: "level"}, &StringFlag{Name: "string"}},
		Action: noop,
	}

	mustRun(t, cmd, "--level", "ignored", "--string", "a")
	assert.Nil(t, cmd.Text("level"))
	assert.Nil(t, cmd.Text("string"))
	assert.Nil(t, cmd.Text("missing"))
}

func TestTextFlagNilDestinationCallbacks(t *testing.T) {
	var calls []string
	f := &TextFlag{
		Name:             "level",
		ValidateDefaults: true,
		Validator: func(v TextMarshalUnmarshaler) error {
			assert.Nil(t, v)
			calls = append(calls, "validator")
			return nil
		},
		Action: func(_ context.Context, _ *Command, v TextMarshalUnmarshaler) error {
			assert.Nil(t, v)
			calls = append(calls, "action")
			return nil
		},
	}

	mustRun(t, &Command{Flags: []Flag{f}, Action: noop}, "--level", "DEBUG")
	assert.Equal(t, []string{"validator", "validator", "action"}, calls)
}

func TestTextFlagDefaultThatFailsToMarshal(t *testing.T) {
	f := &TextFlag{Name: "text", Value: textMarshalError{}}
	assert.Equal(t, "--text textmarshalerror\t", f.String())
}

func TestTextValueString(t *testing.T) {
	level := new(slog.LevelVar)
	level.Set(slog.LevelWarn)

	assert.Equal(t, "WARN", (&textValue{destination: level}).String())
	assert.Empty(t, (&textValue{destination: textMarshalError{}}).String())
	assert.Empty(t, (&textValue{}).String())
}

func TestTextFlagRerun(t *testing.T) {
	level := func(cmd *Command) slog.Level { return cmd.Text("level").(*slog.LevelVar).Level() }

	t.Run("restores the default", func(t *testing.T) {
		target := TextMarshalUnmarshaler(new(slog.LevelVar))
		for name, f := range map[string]*TextFlag{
			"value":       {Name: "level", Value: new(slog.LevelVar), Sources: EnvVars("APP_LEVEL")},
			"destination": {Name: "level", Destination: &target, Sources: EnvVars("APP_LEVEL")},
		} {
			t.Run(name, func(t *testing.T) {
				cmd := &Command{Flags: []Flag{f}, Action: noop}
				mustRun(t, cmd, "--level", "WARN", "--level", "DEBUG")
				assert.Equal(t, slog.LevelDebug, level(cmd), "the value stays after the run")
				mustRun(t, cmd)
				assert.False(t, cmd.IsSet("level"))
				assert.Equal(t, slog.LevelInfo, level(cmd))

				t.Setenv("APP_LEVEL", "WARN")
				mustRun(t, cmd, "--level", "ERROR")
				assert.Equal(t, slog.LevelError, level(cmd))
				mustRun(t, cmd)
				assert.Equal(t, slog.LevelWarn, level(cmd))
				t.Setenv("APP_LEVEL", "")
				mustRun(t, cmd)
				assert.Equal(t, slog.LevelInfo, level(cmd))
			})
		}
	})

	t.Run("keeps a value set by the program", func(t *testing.T) {
		v := new(slog.LevelVar)
		cmd := &Command{Flags: []Flag{&TextFlag{Name: "level", Value: v}}, Action: noop}
		mustRun(t, cmd, "--level", "DEBUG")
		v.Set(slog.LevelError)
		mustRun(t, cmd)
		assert.Equal(t, slog.LevelError, v.Level())
	})

	t.Run("shared by commands", func(t *testing.T) {
		v := new(slog.LevelVar)
		flags := func() []Flag { return []Flag{&TextFlag{Name: "level", Value: v}} }
		cmd := &Command{Flags: flags(), Commands: []*Command{
			{Name: "one", Flags: flags(), Action: noop},
			{Name: "two", Flags: flags(), Action: noop},
		}}
		for _, tt := range []struct {
			args []string
			want slog.Level
		}{
			{[]string{"one", "--level", "DEBUG"}, slog.LevelDebug},
			{[]string{"--level", "DEBUG", "one"}, slog.LevelDebug},
			{[]string{"--level", "WARN", "one", "--level", "ERROR"}, slog.LevelError},
			{[]string{"two"}, slog.LevelInfo},
		} {
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, v.Level(), "args %q", tt.args)
		}
	})

	t.Run("run by an action", func(t *testing.T) {
		var before, after slog.Level
		mustRun(t, &Command{Commands: []*Command{
			{Name: "other", Action: noop},
			{
				Name:  "shell",
				Flags: []Flag{&TextFlag{Name: "level", Value: new(slog.LevelVar)}},
				Action: func(ctx context.Context, cmd *Command) error {
					before = level(cmd)
					err := cmd.Root().Run(ctx, []string{"app", "other"})
					after = level(cmd)
					return err
				},
			},
		}}, "shell", "--level", "DEBUG")
		assert.Equal(t, slog.LevelDebug, before)
		assert.Equal(t, slog.LevelDebug, after)
	})

	t.Run("shared with a command that is running", func(t *testing.T) {
		flags := []Flag{&TextFlag{Name: "level", Value: new(slog.LevelVar)}}
		var after slog.Level
		mustRun(t, &Command{Commands: []*Command{
			{Name: "other", Action: noop},
			{Name: "unused", Flags: flags, Action: noop},
			{Name: "shell", Flags: flags, Action: func(ctx context.Context, cmd *Command) error {
				err := cmd.Root().Run(ctx, []string{"app", "other"})
				after = level(cmd)
				return err
			}},
		}}, "shell", "--level", "DEBUG")
		assert.Equal(t, slog.LevelDebug, after)
	})

	t.Run("shared by flags in any order", func(t *testing.T) {
		v := new(slog.LevelVar)
		cmd := &Command{
			Flags:    []Flag{&TextFlag{Name: "a", Value: v}, &TextFlag{Name: "b", Value: v}},
			Commands: []*Command{{Name: "sub", Flags: []Flag{&TextFlag{Name: "c", Value: v}}, Action: noop}},
			Action:   noop,
		}
		for _, args := range [][]string{
			{"--a", "WARN", "--b", "ERROR"},
			{"--b", "WARN", "--a", "ERROR"},
			{"--a", "WARN", "sub", "--c", "ERROR"},
			{"sub", "--c", "WARN", "--a", "ERROR"},
		} {
			mustRun(t, cmd, args...)
			assert.Equal(t, slog.LevelError, v.Level(), "args %q", args)
			mustRun(t, cmd)
			assert.Equal(t, slog.LevelInfo, v.Level(), "after args %q", args)
		}
	})

	t.Run("default without text", func(t *testing.T) {
		v := new(noZeroText)
		cmd := &Command{Flags: []Flag{&TextFlag{Name: "flag", Value: v}}, Action: noop}
		mustRun(t, cmd, "--flag", "a", "--flag", "b")
		mustRun(t, cmd)
		assert.Equal(t, noZeroText("b"), *v, "not the first value")
	})
}

// noZeroText has no text for its zero value, like many enums.
type noZeroText string

func (n noZeroText) MarshalText() ([]byte, error) {
	if n == "" {
		return nil, errors.New("no value")
	}
	return []byte(n), nil
}

func (n *noZeroText) UnmarshalText(text []byte) error {
	*n = noZeroText(text)
	return nil
}
