package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// OsExiter is the function used when the app exits. If not set defaults to os.Exit.
var OsExiter = os.Exit

// ErrWriter is used to write errors to the user. This can be anything
// implementing the io.Writer interface and defaults to os.Stderr.
var ErrWriter io.Writer = os.Stderr

// MultiError is an error that wraps multiple errors.
type MultiError interface {
	error
	Errors() []error
}

// newMultiError creates a new MultiError. Pass in one or more errors.
func newMultiError(err ...error) MultiError {
	ret := multiError(err)
	return &ret
}

type multiError []error

// Error implements the error interface.
func (m *multiError) Error() string {
	errs := make([]string, len(*m))
	for i, err := range *m {
		errs[i] = err.Error()
	}

	return strings.Join(errs, "\n")
}

// Errors returns a copy of the errors slice
func (m *multiError) Errors() []error {
	errs := make([]error, len(*m))
	copy(errs, *m)
	return errs
}

// Unwrap returns a copy of the wrapped errors so [errors.Is] and [errors.As]
// can match any error combined into this [MultiError].
func (m *multiError) Unwrap() []error {
	return m.Errors()
}

// errRequired is the error for flags or arguments that are required and not set.
type errRequired struct {
	what    string // "flag" or "argument"
	missing []string
}

func (e *errRequired) Error() string {
	what := e.what
	if len(e.missing) != 1 {
		what += "s"
	}
	// Unlike a flag, an argument does not need a name.
	if e.what == "argument" && slices.Contains(e.missing, "") {
		return "Required " + what + " not set"
	}
	return fmt.Sprintf("Required %s %q not set", what, strings.Join(e.missing, ", "))
}

type mutuallyExclusiveGroup struct {
	flag1Name string
	flag2Name string
}

func (e *mutuallyExclusiveGroup) Error() string {
	return fmt.Sprintf("option %s cannot be set along with option %s", e.flag1Name, e.flag2Name)
}

type mutuallyExclusiveGroupRequiredFlag struct {
	flags *MutuallyExclusiveFlags
}

func (e *mutuallyExclusiveGroupRequiredFlag) Error() string {
	var missingFlags []string
	for _, grpf := range e.flags.Flags {
		var grpString []string
		for _, f := range grpf {
			grpString = append(grpString, f.Names()...)
		}
		missingFlags = append(missingFlags, strings.Join(grpString, " "))
	}

	return fmt.Sprintf("one of these flags needs to be provided: %s", strings.Join(missingFlags, ", "))
}

// ErrorFormatter is the interface that will suitably format the error output
type ErrorFormatter interface {
	Format(s fmt.State, verb rune)
}

// ExitCoder is the interface checked by `Command` for a custom exit code.
type ExitCoder interface {
	error
	ExitCode() int
}

type exitError struct {
	exitCode int
	err      error
}

// Exit wraps a message and exit code into an error, which by default is
// handled with a call to os.Exit during default error handling.
//
// This is the simplest way to trigger a non-zero exit code for a Command without
// having to call os.Exit manually. During testing, this behavior can be avoided
// by overriding the ExitErrHandler function on a Command or the package-global
// OsExiter function.
func Exit(message any, exitCode int) ExitCoder {
	var err error

	switch e := message.(type) {
	case error:
		err = e
		if _, ok := e.(ErrorFormatter); ok {
			err = fmt.Errorf("%+w", e)
		}
	default:
		err = fmt.Errorf("%+v", message)
	}

	return &exitError{
		err:      err,
		exitCode: exitCode,
	}
}

func (ee *exitError) Error() string {
	return ee.err.Error()
}

func (ee *exitError) ExitCode() int {
	return ee.exitCode
}

// Unwrap exposes the error passed to [Exit] to [errors.Is] and [errors.As],
// including when the error is wrapped to preserve its formatted message.
func (ee *exitError) Unwrap() error {
	return ee.err
}

// HandleExitCoder handles errors implementing ExitCoder by printing their
// message and calling OsExiter with the given exit code.
//
// If the given error instead implements MultiError, each error will be checked
// for the ExitCoder interface, and OsExiter will be called with the last exit
// code found, or exit code 1 if no ExitCoder is found.
//
// An ExitCoder or MultiError that is wrapped with fmt.Errorf("%w") is handled
// the same way, so adding context to an error does not lose its exit code.
//
// This function is the default error-handling behavior for a Command.
func HandleExitCoder(err error) {
	if err == nil {
		return
	}

	_, isExitCoder := err.(ExitCoder)
	// A MultiError is handled as a whole: each error is printed separately, and
	// the exit code is 1 if there is no ExitCoder.
	if multiErr, ok := err.(MultiError); ok && !isExitCoder {
		code := handleMultiError(multiErr, 1)
		OsExiter(code)
		return
	}

	if exitErr, ok := findExitCoder(err); ok {
		if msg := err.Error(); msg != "" {
			if _, ok := exitErr.(ErrorFormatter); ok {
				_, _ = fmt.Fprintf(ErrWriter, "%+v\n", err)
			} else {
				_, _ = fmt.Fprintln(ErrWriter, err)
			}
		}
		OsExiter(exitErr.ExitCode())
		return
	}

	// A wrapped or joined MultiError without an ExitCoder exits with code 1,
	// like a bare one.
	if _, ok := errors.AsType[MultiError](err); ok {
		if msg := err.Error(); msg != "" {
			_, _ = fmt.Fprintln(ErrWriter, err)
		}
		OsExiter(1)
	}
}

func handleMultiError(multiErr MultiError, code int) int {
	for _, merr := range multiErr.Errors() {
		_, isExitCoder := merr.(ExitCoder)
		if multiErr2, ok := merr.(MultiError); ok && !isExitCoder {
			code = handleMultiError(multiErr2, code)
		} else if merr != nil {
			if merr.Error() != "" {
				fmt.Fprintln(ErrWriter, merr)
			}
			if exitErr, ok := findExitCoder(merr); ok {
				code = exitErr.ExitCode()
			}
		}
	}
	return code
}

// findExitCoder searches a wrapped MultiError from the end so the last exit
// code wins. The caller prints the original error to keep the wrapper's context.
func findExitCoder(err error) (ExitCoder, bool) {
	for err != nil {
		if exitErr, ok := err.(ExitCoder); ok {
			return exitErr, true
		}
		if as, ok := err.(interface{ As(any) bool }); ok {
			var exitErr ExitCoder
			if as.As(&exitErr) && exitErr != nil {
				return exitErr, true
			}
		}
		switch e := err.(type) {
		case MultiError:
			for _, child := range slices.Backward(e.Errors()) {
				if exitErr, ok := findExitCoder(child); ok {
					return exitErr, true
				}
			}
			return nil, false
		case interface{ Unwrap() []error }:
			// Like errors.As, use the first match among joined errors.
			for _, child := range e.Unwrap() {
				if exitErr, ok := findExitCoder(child); ok {
					return exitErr, true
				}
			}
			return nil, false
		}
		err = errors.Unwrap(err)
	}
	return nil, false
}
