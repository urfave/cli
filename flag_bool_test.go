package cli

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoolFlagBeforeParse(t *testing.T) {
	f := &BoolFlag{Name: "flag"}
	assert.True(t, f.IsBoolFlag())
	assert.False(t, f.TakesValue())
}

func TestBoolFlagCount(t *testing.T) {
	types := []struct {
		name string
		make func(BoolConfig, ValueSourceChain) Flag
	}{
		{"bool", func(config BoolConfig, src ValueSourceChain) Flag {
			return &BoolFlag{Name: "flag", Aliases: []string{"f", "alias"}, Config: config, Sources: src}
		}},
		{"bool with inverse", func(config BoolConfig, src ValueSourceChain) Flag {
			return &BoolWithInverseFlag{Name: "flag", Aliases: []string{"f", "alias"}, Config: config, Sources: src}
		}},
	}
	tests := []struct {
		name  string
		args  []string
		value bool
		count int
	}{
		{name: "not set"},
		{name: "once", args: []string{"--flag"}, value: true, count: 1},
		{name: "every name, with one dash", args: []string{"-flag", "-f", "-alias"}, value: true, count: 3},
	}

	for _, typ := range types {
		for _, tt := range tests {
			t.Run(typ.name+"/"+tt.name, func(t *testing.T) {
				var count int
				f := typ.make(BoolConfig{Count: &count}, ValueSourceChain{})
				cmd := &Command{Flags: []Flag{f}, Action: noop}

				mustRun(t, cmd, tt.args...)
				assert.Equal(t, tt.count, count)
				for _, name := range f.Names() {
					assert.Equal(t, tt.value, cmd.Bool(name))
					assert.Equal(t, tt.count, cmd.Count(name))
				}
			})
		}

		t.Run(typ.name+"/run again", func(t *testing.T) {
			var count int
			cmd := &Command{
				Flags:  []Flag{typ.make(BoolConfig{Count: &count}, ValueSourceChain{})},
				Action: noop,
			}

			mustRun(t, cmd, "--flag", "--flag")
			assert.Equal(t, 2, count)
			assert.Equal(t, 2, cmd.Count("flag"))

			mustRun(t, cmd, "--flag")
			assert.Equal(t, 1, count)
			assert.Equal(t, 1, cmd.Count("flag"))

			_, err := run(t, cmd, "--flag", "--flag", "--undefined")
			require.Error(t, err)
			assert.Equal(t, 2, count)

			mustRun(t, cmd)
			assert.Zero(t, count)
		})

		// The root counts its source before the subcommand replaces it.
		t.Run(typ.name+"/source replaced in a subcommand", func(t *testing.T) {
			t.Setenv("APP_FLAG", "true")
			var count int
			cmd := &Command{
				Flags:    []Flag{typ.make(BoolConfig{Count: &count}, EnvVars("APP_FLAG"))},
				Commands: []*Command{{Name: "sub", Action: noop}},
			}

			for range 2 {
				mustRun(t, cmd, "sub", "--flag")
				assert.Equal(t, 1, count)
				assert.Equal(t, 1, cmd.Command("sub").Count("flag"))
			}
		})
	}
}

// Flags of several commands can count together.
func TestBoolFlagSharedCount(t *testing.T) {
	var count int
	newCommand := func() *Command {
		return &Command{
			Flags:  []Flag{&BoolFlag{Name: "verbose", Config: BoolConfig{Count: &count}}},
			Action: noop,
			Commands: []*Command{{
				Name:   "sub",
				Flags:  []Flag{&BoolWithInverseFlag{Name: "debug", Config: BoolConfig{Count: &count}}},
				Action: noop,
			}},
		}
	}

	t.Run("run again", func(t *testing.T) {
		count = 0
		cmd := newCommand()
		for range 2 {
			mustRun(t, cmd, "--verbose", "sub", "--debug", "--verbose")
			assert.Equal(t, 3, count)
		}
		mustRun(t, cmd, "sub")
		assert.Zero(t, count)
	})

	// The counter belongs to the caller, who can change it between runs.
	t.Run("changed between runs", func(t *testing.T) {
		for _, start := range []int{0, 1} {
			cmd := newCommand()
			for range 2 {
				count = start
				mustRun(t, cmd, "--verbose", "sub", "--debug")
				assert.Equal(t, start+2, count)
			}
			mustRun(t, cmd, "--verbose")
			assert.Equal(t, start+1, count)
		}
	})
}

func TestBoolFlagCountReplacedBetweenRuns(t *testing.T) {
	first, second := 0, 5
	f := &BoolFlag{Name: "verbose", Config: BoolConfig{Count: &first}}
	cmd := &Command{Flags: []Flag{f}, Action: noop}
	mustRun(t, cmd, "--verbose", "--verbose")

	f.Config.Count = &second
	mustRun(t, cmd, "--verbose")
	assert.Equal(t, 2, first)
	assert.Equal(t, 6, second)
}

// An action can run another command. It counts on its own, but if it shares the
// counter of the outer command, which is still running, it adds to that one.
func TestBoolFlagCountInNestedRun(t *testing.T) {
	var count, innerCount int
	inner := &Command{Name: "inner", Flags: []Flag{
		&BoolFlag{Name: "verbose", Config: BoolConfig{Count: &count}},
		&BoolFlag{Name: "debug", Config: BoolConfig{Count: &innerCount}},
	}, Action: noop}
	cmd := &Command{
		Flags: []Flag{&BoolFlag{Name: "verbose", Config: BoolConfig{Count: &count}}},
		Action: func(ctx context.Context, _ *Command) error {
			return inner.Run(ctx, []string{"inner", "--verbose", "--debug"})
		},
	}
	for range 2 {
		mustRun(t, cmd, "--verbose")
		assert.Equal(t, 2, count)
		assert.Equal(t, 1, innerCount)
	}
}
