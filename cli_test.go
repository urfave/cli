package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func expectFileContent(t *testing.T, file, got string) {
	data, err := os.ReadFile(file)
	// Ignore windows line endings
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))

	r := require.New(t)
	r.NoError(err)
	r.Equal(got, string(data))
}

func buildTestContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	t.Cleanup(cancel)

	return ctx
}

func TestTracing(t *testing.T) {
	olderr := os.Stderr
	oldtracing := isTracingOn
	defer func() {
		os.Stderr = olderr
		isTracingOn = oldtracing
	}()

	file, err := os.CreateTemp(t.TempDir(), "cli*")
	assert.NoError(t, err)
	os.Stderr = file

	// Note we can't really set the env since the isTracingOn
	// result is cached after the first call so any changes
	// mid code won't take effect
	isTracingOn = func() bool { return false }
	tracef("something")

	isTracingOn = func() bool { return true }

	for name, expectedErr := range map[string]error{"app": nil, "fail": errors.New("bad\ninput")} {
		cmd := buildMinimalTestCommand()
		cmd.Action = func(context.Context, *Command) error { return expectedErr }
		assert.ErrorIs(t, cmd.Run(buildTestContext(t), []string{name}), expectedErr, name)
	}

	tracef("foothing")

	_, err = (&IntArg{Name: "count"}).Parse([]string{"42"})
	require.NoError(t, err)
	_, err = (&StringArgs{Name: "files", Max: -1}).Parse([]string{"a", "b"})
	require.NoError(t, err)

	cmd := buildMinimalTestCommand()
	cmd.Version = "1.0.0"
	assert.NoError(t, cmd.Run(buildTestContext(t), []string{"app", "--version"}))

	cmd = buildMinimalTestCommand()
	cmd.EnableShellCompletion = true
	cmd.Flags = []Flag{&FloatSliceFlag{Name: "ratios", Value: []float64{0.5}}}
	assert.NoError(t, cmd.Run(buildTestContext(t), []string{"app", "help"}))
	assert.NoError(t, cmd.Run(buildTestContext(t), []string{"app", "--rat", completionFlag}))
	assert.Equal(t, []float64{0.5}, cmd.FloatSlice("ratios"))
	assert.Nil(t, cmd.FloatSlice("missing"))

	assert.NoError(t, file.Close())

	b, err := os.ReadFile(file.Name())
	assert.NoError(t, err)

	assert.Contains(t, string(b), `returning deferErr (cmd="app") <nil>`)
	assert.Contains(t, string(b), `returning deferErr (cmd="fail") "bad\ninput"`)
	assert.Contains(t, string(b), "foothing")
	assert.NotContains(t, string(b), "something")
	assert.Contains(t, string(b), "shortOptionHandling=false")
	assert.NotContains(t, string(b), "%!")
	assert.Contains(t, string(b), `calling arg "count" parse with args ["42"]`)
	assert.Contains(t, string(b), `set arg "count" to 42`)
	assert.Contains(t, string(b), `calling arg "files" parse with args ["a" "b"]`)
	assert.Contains(t, string(b), `attempting arg "files" parse`)
	assert.Contains(t, string(b), `set arg "files" to b`)
	assert.Contains(t, string(b), `doing help for cmd "help"`)
	if completionSupported {
		assert.Contains(t, string(b), `printing flag suggestion for flag[--rat] on command "app"`)
	}
	assert.Contains(t, string(b), `float64 slice available for flag name "ratios" with value=[0.5] (cmd="app")`)
	assert.Contains(t, string(b), `float64 slice NOT available for flag name "missing" (cmd="app")`)
}
