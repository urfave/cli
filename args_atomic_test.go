package cli

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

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
