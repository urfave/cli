package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// formattedError formats itself, like the errors of github.com/pkg/errors.
type formattedError struct{ msg string }

func (e formattedError) Error() string { return e.msg }
func (e formattedError) Format(s fmt.State, _ rune) {
	_, _ = fmt.Fprintf(s, "formatted %s", e.msg)
}

// formattedExit is a formattedError that is an ExitCoder too.
type formattedExit struct {
	formattedError
	code int
}

func (e formattedExit) ExitCode() int { return e.code }

type multiExit struct {
	MultiError
	code int
}

func (e multiExit) ExitCode() int { return e.code }

// asError has no Unwrap method, only its own As method.
type asError struct{ error }

func (e asError) As(target any) bool { return errors.As(e.error, target) }

// wrappedAsError implements both As (for another type) and Unwrap() error.
type wrappedAsError struct{ err error }

func (e wrappedAsError) Error() string { return "wrapped: " + e.err.Error() }
func (e wrappedAsError) Unwrap() error { return e.err }
func (wrappedAsError) As(any) bool     { return false }

// joinedAsError implements both As (for another type) and Unwrap() []error.
type joinedAsError struct{ errs []error }

func (e joinedAsError) Error() string   { return errors.Join(e.errs...).Error() }
func (e joinedAsError) Unwrap() []error { return e.errs }
func (joinedAsError) As(any) bool       { return false }

// multiAsExit is a MultiError that exposes its own exit code via As.
type multiAsExit struct {
	MultiError
	code int
}

func (e multiAsExit) As(target any) bool {
	if p, ok := target.(*ExitCoder); ok {
		*p = Exit("", e.code)
		return true
	}
	return false
}

func TestExit(t *testing.T) {
	tests := []struct {
		name    string
		message any
		want    string
	}{
		{name: "string", message: "boom", want: "boom"},
		{name: "error", message: errors.New("boom"), want: "boom"},
		{name: "error with its own format", message: formattedError{"boom"}, want: "formatted boom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Exit(tt.message, 2)

			assert.Equal(t, 2, err.ExitCode())
			assert.EqualError(t, err, tt.want)
			assert.EqualError(t, errors.Unwrap(err), tt.want)
		})
	}
}

// https://github.com/urfave/cli/issues/1090
func TestExitUnwrap(t *testing.T) {
	err := Exit(&fs.PathError{Op: "open", Path: "x", Err: fs.ErrNotExist}, 2)
	assert.ErrorIs(t, err, fs.ErrNotExist)
	assert.ErrorAs(t, err, new(*fs.PathError))

	// Exit wraps an error with its own format once more, to keep the
	// formatted message.
	err = Exit(formattedError{"boom"}, 2)
	assert.ErrorIs(t, err, formattedError{"boom"})
	assert.ErrorAs(t, err, new(formattedError))
}

func TestHandleExitCoder(t *testing.T) {
	zeroThenThree := newMultiError(Exit("a", 0), Exit("b", 3))
	tests := []struct {
		name       string
		err        error
		wantCodes  []int
		wantOutput string
	}{
		{
			name: "nil",
		},
		{
			name: "error without an exit code",
			err:  errors.New("boom"),
		},
		{
			name:       "exit with a string",
			err:        Exit("boom", 9),
			wantCodes:  []int{9},
			wantOutput: "boom\n",
		},
		{
			name:       "exit with an error",
			err:        Exit(errors.New("boom"), 9),
			wantCodes:  []int{9},
			wantOutput: "boom\n",
		},
		{
			name:      "exit with an empty message",
			err:       Exit("", 42),
			wantCodes: []int{42},
		},
		{
			name:       "exit with an error that has its own format",
			err:        Exit(formattedError{"boom"}, 1),
			wantCodes:  []int{1},
			wantOutput: "formatted boom\n",
		},
		{
			name:       "exit coder with its own format",
			err:        formattedExit{formattedError{"boom"}, 7},
			wantCodes:  []int{7},
			wantOutput: "formatted boom\n",
		},
		{
			name:       "wrapped exit coder",
			err:        fmt.Errorf("deploy: %w", Exit("boom", 9)),
			wantCodes:  []int{9},
			wantOutput: "deploy: boom\n",
		},
		{
			name:       "exit coder found by a custom As method",
			err:        asError{Exit("boom", 4)},
			wantCodes:  []int{4},
			wantOutput: "boom\n",
		},
		{
			name: "joined errors without an exit coder",
			err:  errors.Join(errors.New("a"), errors.New("b")),
		},
		{
			name:       "first exit code of joined errors",
			err:        errors.Join(errors.New("a"), Exit("b", 2), Exit("c", 3)),
			wantCodes:  []int{2},
			wantOutput: "a\nb\nc\n",
		},
		{
			name:       "multi error without an exit coder",
			err:        newMultiError(errors.New("a"), errors.New("b")),
			wantCodes:  []int{1},
			wantOutput: "a\nb\n",
		},
		{
			name:       "last exit code of a multi error",
			err:        newMultiError(errors.New("a"), Exit("b", 9), Exit("c", 11)),
			wantCodes:  []int{11},
			wantOutput: "a\nb\nc\n",
		},
		{
			name:       "multi error with a wrapped exit coder",
			err:        newMultiError(errors.New("a"), fmt.Errorf("deploy: %w", Exit("b", 11))),
			wantCodes:  []int{11},
			wantOutput: "a\ndeploy: b\n",
		},
		{
			name:       "multi error with errors that have their own format",
			err:        newMultiError(formattedError{"a"}, formattedExit{formattedError{"b"}, 12}),
			wantCodes:  []int{12},
			wantOutput: "formatted a\nformatted b\n",
		},
		{
			name:       "multi error keeps its own exit code",
			err:        multiExit{newMultiError(Exit("a", 3)), 75},
			wantCodes:  []int{75},
			wantOutput: "a\n",
		},
		{
			name:       "nested multi error keeps its own exit code",
			err:        newMultiError(Exit("action", 0), multiExit{newMultiError(Exit("cleanup", 3)), 75}),
			wantCodes:  []int{75},
			wantOutput: "action\ncleanup\n",
		},
		{
			name:       "multi error with an empty message",
			err:        newMultiError(Exit("", 2), errors.New("after")),
			wantCodes:  []int{2},
			wantOutput: "after\n",
		},
		{
			name:       "multi error with a nil error",
			err:        newMultiError(errors.New("a"), nil, Exit("b", 3)),
			wantCodes:  []int{3},
			wantOutput: "a\nb\n",
		},
		{
			name:       "nested multi error without an exit coder",
			err:        newMultiError(Exit("a", 75), newMultiError(errors.New("b"), errors.New("c"))),
			wantCodes:  []int{75},
			wantOutput: "a\nb\nc\n",
		},
		{
			name:       "nested multi error with exit coders",
			err:        newMultiError(Exit("a", 75), newMultiError(Exit("b", 9), Exit("c", 1))),
			wantCodes:  []int{1},
			wantOutput: "a\nb\nc\n",
		},
		{
			name:       "nested multi error with exit code zero",
			err:        newMultiError(Exit("a", 75), newMultiError(errors.New("b"), Exit("c", 0))),
			wantCodes:  []int{0},
			wantOutput: "a\nb\nc\n",
		},
		{
			name:       "exit with a multi error keeps its own code",
			err:        newMultiError(errors.New("a"), Exit(newMultiError(errors.New("b"), errors.New("c")), 5)),
			wantCodes:  []int{5},
			wantOutput: "a\nb\nc\n",
		},
		{
			name:       "wrapped multi error keeps the message of the wrapper",
			err:        newMultiError(fmt.Errorf("after: %w", newMultiError(errors.New("a"), errors.New("b")))),
			wantCodes:  []int{1},
			wantOutput: "after: a\nb\n",
		},
		{
			name:       "last exit code of a wrapped multi error",
			err:        fmt.Errorf("deploy: %w", zeroThenThree),
			wantCodes:  []int{3},
			wantOutput: "deploy: a\nb\n",
		},
		{
			name:       "last exit code of a multi error that is wrapped twice",
			err:        fmt.Errorf("run: %w", fmt.Errorf("deploy: %w", zeroThenThree)),
			wantCodes:  []int{3},
			wantOutput: "run: deploy: a\nb\n",
		},
		{
			name:       "last exit code of a wrapped multi error in a multi error",
			err:        newMultiError(errors.New("x"), fmt.Errorf("deploy: %w", zeroThenThree)),
			wantCodes:  []int{3},
			wantOutput: "x\ndeploy: a\nb\n",
		},
		{
			name:       "wrapped multi error that ends without an exit coder",
			err:        fmt.Errorf("deploy: %w", newMultiError(Exit("a", 2), errors.New("b"))),
			wantCodes:  []int{2},
			wantOutput: "deploy: a\nb\n",
		},
		{
			name:       "wrapped multi error with a nested one",
			err:        fmt.Errorf("deploy: %w", newMultiError(Exit("a", 1), newMultiError(errors.New("b"), Exit("c", 3)))),
			wantCodes:  []int{3},
			wantOutput: "deploy: a\nb\nc\n",
		},
		{
			name:       "wrapped exit with a multi error keeps its own code",
			err:        fmt.Errorf("run: %w", Exit(zeroThenThree, 5)),
			wantCodes:  []int{5},
			wantOutput: "run: a\nb\n",
		},
		{
			name:       "last exit code of a multi error in joined errors",
			err:        errors.Join(zeroThenThree, errors.New("c")),
			wantCodes:  []int{3},
			wantOutput: "a\nb\nc\n",
		},
		{
			name:       "wrapped multi error without an exit coder",
			err:        fmt.Errorf("deploy: %w", newMultiError(errors.New("a"), errors.New("b"))),
			wantCodes:  []int{1},
			wantOutput: "deploy: a\nb\n",
		},
		{
			name:       "multi error without an exit coder in joined errors",
			err:        errors.Join(newMultiError(errors.New("a"), errors.New("b")), errors.New("c")),
			wantCodes:  []int{1},
			wantOutput: "a\nb\nc\n",
		},
		{
			name:       "multi error without an exit coder found by a custom As method",
			err:        asError{newMultiError(errors.New("a"), errors.New("b"))},
			wantCodes:  []int{1},
			wantOutput: "a\nb\n",
		},
		{
			name:       "last exit code of a multi error wrapped with another error",
			err:        fmt.Errorf("%w: %w", errors.New("deploy"), zeroThenThree),
			wantCodes:  []int{3},
			wantOutput: "deploy: a\nb\n",
		},
		{
			name:       "last exit code of a multi error wrapped by a custom As error",
			err:        wrappedAsError{zeroThenThree},
			wantCodes:  []int{3},
			wantOutput: "wrapped: a\nb\n",
		},
		{
			name:       "last exit code of a multi error joined by a custom As error",
			err:        joinedAsError{[]error{errors.New("deploy"), zeroThenThree}},
			wantCodes:  []int{3},
			wantOutput: "deploy\na\nb\n",
		},
		{
			name:       "wrapped multi error with a custom As method matching ExitCoder",
			err:        fmt.Errorf("run: %w", multiAsExit{newMultiError(Exit("cleanup", 3)), 75}),
			wantCodes:  []int{75},
			wantOutput: "run: cleanup\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			codes := captureExit(t)
			output := captureErrWriter(t)

			HandleExitCoder(tt.err)

			assert.Equal(t, tt.wantCodes, *codes)
			assert.Equal(t, tt.wantOutput, output.String())
		})
	}
}

func TestMultiErrorErrors(t *testing.T) {
	errs := []error{errors.New("a"), errors.New("b")}
	err := newMultiError(errs...)

	assert.EqualError(t, err, "a\nb")

	// The caller gets a copy and cannot change the error.
	err.Errors()[0] = nil
	assert.Equal(t, errs, err.Errors())
	err.(interface{ Unwrap() []error }).Unwrap()[0] = nil
	assert.Equal(t, errs, err.Errors())
}

func TestMultiErrorUnwrap(t *testing.T) {
	errA, errB := errors.New("a"), errors.New("b")
	pathErr := &fs.PathError{Op: "close", Path: "x", Err: fs.ErrPermission}
	err := newMultiError(fmt.Errorf("wrapped: %w", errA), newMultiError(errB, pathErr))

	assert.ErrorIs(t, err, errA)
	assert.ErrorIs(t, err, errB)
	assert.ErrorIs(t, err, fs.ErrPermission)
	assert.ErrorAs(t, err, new(*fs.PathError))
}

func TestMultiErrorFromRun(t *testing.T) {
	errAction, errAfter := errors.New("action"), errors.New("after")
	codes := captureExit(t)

	_, err := run(t, &Command{
		Action: func(context.Context, *Command) error { return Exit(errAction, 7) },
		After:  func(context.Context, *Command) error { return errAfter },
	})

	assert.EqualError(t, err, "action\nafter")
	assert.Implements(t, (*MultiError)(nil), err)
	assert.ErrorIs(t, err, errAction)
	assert.ErrorIs(t, err, errAfter)
	exitErr, ok := errors.AsType[ExitCoder](err)
	require.True(t, ok)
	assert.Equal(t, 7, exitErr.ExitCode())
	assert.Equal(t, []int{7}, *codes)
}
