package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	// Report a template error to ErrWriter, which panics on it. A test that
	// expects one calls captureErrWriter.
	os.Setenv("CLI_TEMPLATE_ERROR_DEBUG", "1")
	ErrWriter = templateErrorPanicker{}

	// A test that expects an exit calls captureExit.
	OsExiter = func(code int) { panic(fmt.Sprintf("unexpected exit with code %d", code)) }

	os.Exit(m.Run())
}

// templateErrorPanicker panics on a template error and discards the rest.
type templateErrorPanicker struct{}

func (templateErrorPanicker) Write(p []byte) (int, error) {
	if bytes.HasPrefix(p, []byte("CLI TEMPLATE ERROR")) {
		panic(string(p))
	}
	return len(p), nil
}

// run runs cmd as "app" with args and returns what it wrote to its Writer. It
// sets Writer, and ErrWriter if it is nil.
func run(t *testing.T, cmd *Command, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer
	cmd.Writer = &out
	if cmd.ErrWriter == nil {
		cmd.ErrWriter = io.Discard
	}

	err := cmd.Run(t.Context(), append([]string{"app"}, args...))
	return out.String(), err
}

// mustRun is run for a command line that must succeed.
func mustRun(t *testing.T, cmd *Command, args ...string) string {
	t.Helper()

	out, err := run(t, cmd, args...)
	require.NoError(t, err)
	return out
}

// noop is an Action that does nothing.
func noop(context.Context, *Command) error { return nil }

// printArgs is an Action that prints the full name and the arguments of cmd.
func printArgs(_ context.Context, cmd *Command) error {
	_, err := fmt.Fprintf(cmd.Writer, "%s %q", cmd.FullName(), cmd.Args().Slice())
	return err
}

// swap sets a package variable for the duration of the test.
func swap[T any](t *testing.T, p *T, v T) {
	t.Helper()

	old := *p
	*p = v
	t.Cleanup(func() { *p = old })
}

// captureExit records the codes passed to OsExiter instead of exiting.
func captureExit(t *testing.T) *[]int {
	t.Helper()

	codes := new([]int)
	swap(t, &OsExiter, func(code int) { *codes = append(*codes, code) })
	return codes
}

// captureErrWriter records what is written to the package's ErrWriter.
func captureErrWriter(t *testing.T) *bytes.Buffer {
	t.Helper()

	buf := new(bytes.Buffer)
	swap(t, &ErrWriter, io.Writer(buf))
	return buf
}

// assertGolden compares got with a file in testdata. To update the file, run
// the test with UPDATE_GOLDEN=1.
func assertGolden(t *testing.T, file, got string) {
	t.Helper()

	path := filepath.Join("testdata", file)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
	}

	want, err := os.ReadFile(path)
	require.NoError(t, err)
	// Git may check the file out with Windows line endings.
	assert.Equal(t, strings.ReplaceAll(string(want), "\r\n", "\n"), got)
}

// stubFlag implements Flag and none of the optional flag interfaces. Embed it
// to add one.
type stubFlag struct{ name string }

func (f *stubFlag) String() string           { return "stub:" + f.name }
func (f *stubFlag) Get() any                 { return nil }
func (f *stubFlag) PreParse() error          { return nil }
func (f *stubFlag) PostParse() error         { return nil }
func (f *stubFlag) Set(string, string) error { return nil }
func (f *stubFlag) Names() []string          { return []string{f.name} }
func (f *stubFlag) IsSet() bool              { return false }

// namelessFlag is a custom flag without names. Only its Sources can set it.
type namelessFlag struct{ StringFlag }

func (*namelessFlag) Names() []string { return nil }
