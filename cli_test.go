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

	cmd := buildMinimalTestCommand()
	cmd.Version = "1.0.0"
	assert.NoError(t, cmd.Run(buildTestContext(t), []string{"app", "--version"}))

	assert.NoError(t, file.Close())

	b, err := os.ReadFile(file.Name())
	assert.NoError(t, err)

	assert.Contains(t, string(b), `returning deferErr (cmd="app") <nil>`)
	assert.Contains(t, string(b), `returning deferErr (cmd="fail") "bad\ninput"`)
	assert.Contains(t, string(b), "foothing")
	assert.NotContains(t, string(b), "something")
	assert.Contains(t, string(b), "shortOptionHandling=false")
	assert.NotContains(t, string(b), "shortOptionHandling=%!")
}
