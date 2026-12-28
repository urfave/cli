package cli

import (
	"context"
	"slices"
	"strings"
)

// Root returns the Command at the root of the graph
func (cmd *Command) Root() *Command {
	root := cmd
	for root.parent != nil {
		root = root.parent
	}
	return root
}

// Lineage returns *this* command and all of its ancestor commands
// in order from child to parent
func (cmd *Command) Lineage() []*Command {
	if cmd.parent == nil {
		return []*Command{cmd}
	}

	depth := 1
	for c := cmd.parent; c != nil; c = c.parent {
		depth++
	}

	lineage := make([]*Command, 0, depth)
	for c := cmd; c != nil; c = c.parent {
		lineage = append(lineage, c)
	}

	return lineage
}

// commandChain returns the lineage of cmd from the root down to cmd.
func commandChain(cmd *Command) []*Command {
	chain := cmd.Lineage()
	slices.Reverse(chain)
	return chain
}

// FullName returns the full name of the command.
// Includes parent commands separated by space.
func (cmd *Command) FullName() string {
	return strings.Join(cmd.Path(), " ")
}

// Path returns the path of command names from the root to cmd, inclusive.
// Each element is a Command.Name. Path traverses upward via parent pointers
// similar to Lineage. FullName() is equivalent to strings.Join(cmd.Path(), " ").
func (cmd *Command) Path() []string {
	lineage := cmd.Lineage()
	path := make([]string, 0, len(lineage))
	for _, c := range slices.Backward(lineage) {
		path = append(path, c.Name)
	}
	return path
}

// noCommand is what nearest returns if no command matches.
var noCommand Command

// nearest returns the first command that matches, from cmd up to the root. A
// command inherits most settings from the nearest ancestor that sets them. If
// no command matches, nearest returns an empty one, which has no setting either.
func (cmd *Command) nearest(match func(*Command) bool) *Command {
	for c := cmd; c != nil; c = c.parent {
		if match(c) {
			return c
		}
	}
	return &noCommand
}

func (cmd *Command) hideHelp() bool {
	return cmd.nearest(func(c *Command) bool { return c.HideHelp }).HideHelp
}

func (cmd *Command) hideHelpCommand() bool {
	return cmd.nearest(func(c *Command) bool { return c.HideHelpCommand }).HideHelpCommand
}

func (cmd *Command) useShortOptionHandling() bool {
	return cmd.nearest(func(c *Command) bool { return c.UseShortOptionHandling }).UseShortOptionHandling
}

func (cmd *Command) suggestEnabled() bool {
	return cmd.nearest(func(c *Command) bool { return c.Suggest }).Suggest
}

func (cmd *Command) sliceFlagSeparator() string {
	return cmd.nearest(func(c *Command) bool { return c.SliceFlagSeparator != "" }).SliceFlagSeparator
}

func (cmd *Command) mapFlagKeyValueSeparator() string {
	return cmd.nearest(func(c *Command) bool { return c.MapFlagKeyValueSeparator != "" }).MapFlagKeyValueSeparator
}

func (cmd *Command) onUsageError() OnUsageErrorFunc {
	return cmd.nearest(func(c *Command) bool { return c.OnUsageError != nil }).OnUsageError
}

func (cmd *Command) commandNotFound() CommandNotFoundFunc {
	return cmd.nearest(func(c *Command) bool { return c.CommandNotFound != nil }).CommandNotFound
}

func (cmd *Command) argValidator() ArgValidatorFunc {
	return cmd.nearest(func(c *Command) bool { return c.ArgValidator != nil }).ArgValidator
}

// onInvalidFlag calls the nearest InvalidFlagAccessHandler with the command
// that sets it.
func (cmd *Command) onInvalidFlag(ctx context.Context, name string) {
	c := cmd.nearest(func(c *Command) bool { return c.InvalidFlagAccessHandler != nil })
	if c.InvalidFlagAccessHandler != nil {
		c.InvalidFlagAccessHandler(ctx, c, name)
	}
}

// handleExitCoder passes err to the ExitErrHandler of the root command, or to
// HandleExitCoder, which exits the program if err has an exit code.
func (cmd *Command) handleExitCoder(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if root := cmd.Root(); root.ExitErrHandler != nil {
		root.ExitErrHandler(ctx, root, err)
	} else {
		HandleExitCoder(err)
	}
	return err
}
