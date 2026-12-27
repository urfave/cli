package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTracing(t *testing.T) {
	// trace returns what f writes to os.Stderr with tracing on or off.
	trace := func(t *testing.T, on bool, f func()) string {
		t.Helper()

		file, err := os.Create(filepath.Join(t.TempDir(), "trace"))
		require.NoError(t, err)
		swap(t, &os.Stderr, file)
		// The environment variable is read only once per process, so setting
		// it here would have no effect.
		swap(t, &isTracingOn, func() bool { return on })

		f()

		require.NoError(t, file.Close())
		out, err := os.ReadFile(file.Name())
		require.NoError(t, err)
		return string(out)
	}

	t.Run("off", func(t *testing.T) {
		assert.Empty(t, trace(t, false, func() { tracef("hello") }))
	})

	t.Run("one line with the caller", func(t *testing.T) {
		out := trace(t, true, func() { tracef("hello %q", "world") })
		assert.Regexp(t, `^## URFAVE CLI TRACE .*cli_test\.go:\d+ \(.*TestTracing.*\) hello "world"\n$`, out)
	})

	t.Run("successful run", func(t *testing.T) {
		out := trace(t, true, func() { mustRun(t, &Command{Name: "app", Action: noop}) })
		assert.Contains(t, out, `returning deferErr (cmd="app") <nil>`)
		assert.NotContains(t, out, "%!")
	})

	t.Run("failed run", func(t *testing.T) {
		errAction := errors.New("bad\ninput")
		cmd := &Command{
			Name:   "app",
			Action: func(context.Context, *Command) error { return errAction },
		}
		out := trace(t, true, func() {
			_, err := run(t, cmd)
			assert.ErrorIs(t, err, errAction)
		})
		// The error is quoted, so that it stays on one line.
		assert.Contains(t, out, `returning deferErr (cmd="app") "bad\ninput"`)
		assert.NotContains(t, out, "%!")
	})

	t.Run("flag parsing", func(t *testing.T) {
		cmd := &Command{Name: "app", Version: "1.0.0"}
		out := trace(t, true, func() { mustRun(t, cmd, "--version") })
		assert.Contains(t, out, "(shortOptionHandling=false)")
		assert.NotContains(t, out, "%!")
	})

	t.Run("argument parsing", func(t *testing.T) {
		cmd := &Command{
			Arguments: []Argument{&IntArg{Name: "count"}, &StringArgs{Name: "files", Max: -1}},
			Action:    noop,
		}
		out := trace(t, true, func() { mustRun(t, cmd, "42", "a", "b") })
		assert.Contains(t, out, `calling arg "count" parse with args ["42" "a" "b"]`)
		assert.Contains(t, out, `attempting arg "count" parse`)
		assert.Contains(t, out, `set arg "count" to 42`)
		assert.Contains(t, out, `calling arg "files" parse with args ["a" "b"]`)
		assert.Contains(t, out, `attempting arg "files" parse`)
		assert.Contains(t, out, `set arg "files" to b`)
		assert.NotContains(t, out, "%!")
	})

	t.Run("number slices", func(t *testing.T) {
		cmd := &Command{Name: "app", Flags: []Flag{&FloatSliceFlag{Name: "ratios", Value: []float64{0.5}}}}
		out := trace(t, true, func() {
			cmd.FloatSlice("ratios")
			cmd.FloatSlice("missing")
		})
		assert.Contains(t, out, `float64 slice available for flag name "ratios" with value=[0.5] (cmd="app")`)
		assert.Contains(t, out, `float64 slice NOT available for flag name "missing" (cmd="app")`)
		assert.NotContains(t, out, "%!")
	})

	t.Run("help", func(t *testing.T) {
		out := trace(t, true, func() { mustRun(t, &Command{}, "help") })
		assert.Contains(t, out, `doing help for cmd "help"`)
		assert.NotContains(t, out, "%!")
	})

	t.Run("completion", func(t *testing.T) {
		cmd := &Command{EnableShellCompletion: true, ShellComplete: DefaultCompleteWithFlags}
		out := trace(t, true, func() { mustRun(t, cmd, "--he", completionFlag) })
		assert.Contains(t, out, `printing flag suggestion for flag[--he] on command "app"`)
		assert.NotContains(t, out, "%!")
	})
}
