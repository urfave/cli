package cli

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStringMapFlag_InvalidAssignmentPreservesValue(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want map[string]string
		err  string
	}{
		{
			name: "invalid first assignment preserves defaults",
			args: []string{"--label", "extra=two,malformed"},
			want: map[string]string{"default": "value"},
			err:  "missing separator",
		},
		{
			name: "invalid later assignment preserves previous entries",
			args: []string{"--label", "first=one", "--label", "first=changed,extra=two,malformed"},
			want: map[string]string{"first": "one"},
			err:  "missing separator",
		},
		{
			name: "valid assignments replace defaults then merge",
			args: []string{"--label", "first=one", "--label", "first=changed,extra=two"},
			want: map[string]string{"first": "changed", "extra": "two"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var labels map[string]string
			c := &Command{
				Name:      "test",
				Writer:    io.Discard,
				ErrWriter: io.Discard,
				Action:    func(context.Context, *Command) error { return nil },
				Flags: []Flag{
					&StringMapFlag{Name: "label", Value: map[string]string{"default": "value"}, Destination: &labels},
				},
			}
			err := c.Run(t.Context(), append([]string{c.Name}, tt.args...))
			if tt.err == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.err)
			}
			assert.Equal(t, tt.want, labels)
		})
	}
}

func TestStringMap_InvalidFirstSerializedAssignmentPreservesValue(t *testing.T) {
	labels := NewStringMap(map[string]string{"default": "value"})
	require.ErrorContains(t, labels.Set(slPfx()+"{"), "could not parse serialized map")
	assert.Equal(t, map[string]string{"default": "value"}, labels.Value())
	require.NoError(t, labels.Set("first=one"))
	assert.Equal(t, map[string]string{"first": "one"}, labels.Value())
}
