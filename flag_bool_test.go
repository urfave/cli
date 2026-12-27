package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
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

		// The root counts its source before the subcommand replaces it.
		t.Run(typ.name+"/source replaced in a subcommand", func(t *testing.T) {
			t.Setenv("APP_FLAG", "true")
			var count int
			cmd := &Command{
				Flags:    []Flag{typ.make(BoolConfig{Count: &count}, EnvVars("APP_FLAG"))},
				Commands: []*Command{{Name: "sub", Action: noop}},
			}

			mustRun(t, cmd, "sub", "--flag")
			assert.Equal(t, 1, count)
			assert.Equal(t, 1, cmd.Command("sub").Count("flag"))
		})
	}
}
