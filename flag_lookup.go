package cli

import (
	"context"
	"iter"
	"slices"
)

// allFlags returns the flags that cmd itself defines, including those in
// mutually exclusive groups.
func (cmd *Command) allFlags() []Flag {
	var flags []Flag
	flags = append(flags, cmd.Flags...)
	for _, grpf := range cmd.MutuallyExclusiveFlags {
		for _, f1 := range grpf.Flags {
			flags = append(flags, f1...)
		}
	}
	return flags
}

func hasFlag(flags []Flag, fl Flag) bool {
	return slices.Contains(flags, fl)
}

// findFlag returns the first of the flags that has the name, or nil.
func findFlag(flags []Flag, name string) Flag {
	for _, f := range flags {
		if slices.Contains(f.Names(), name) {
			return f
		}
	}
	return nil
}

// isPersistent reports whether subcommands can inherit the flag. A flag that
// does not say so, because it is no LocalFlag, is local.
func isPersistent(f Flag) bool {
	lf, ok := f.(LocalFlag)
	return ok && !lf.IsLocal()
}

// persistentFlags yields each persistent flag of an ancestor of cmd with the
// command that defines it, from the parent up to the root. Whether cmd accepts
// the flag is another question: see inherits.
func (cmd *Command) persistentFlags() iter.Seq2[*Command, Flag] {
	return func(yield func(*Command, Flag) bool) {
		for owner := cmd.parent; owner != nil; owner = owner.parent {
			for _, f := range owner.allFlags() {
				if isPersistent(f) && !yield(owner, f) {
					return
				}
			}
		}
	}
}

// inherits reports whether cmd accepts f, a persistent flag of one of its
// ancestors: cmd must have no flag with any of its names.
func (cmd *Command) inherits(f Flag) bool {
	own := cmd.allFlags()
	return !slices.ContainsFunc(f.Names(), func(name string) bool { return findFlag(own, name) != nil })
}

// initAppliedFlags collects the flags that the parser accepts for cmd: its own
// and the ones it inherits. If ancestors share a name, the nearest one's flag
// comes first and is the one that findFlag returns.
func (cmd *Command) initAppliedFlags() {
	cmd.setFlags = map[Flag]struct{}{}
	cmd.appliedFlags = cmd.allFlags()

	var current *Command
	var nearer []Flag
	for owner, f := range cmd.persistentFlags() {
		if owner != current {
			current, nearer = owner, cmd.appliedFlags
		}
		// cmd or a nearer ancestor can share a flag with owner. Apply it once,
		// so that its action runs once.
		if cmd.inherits(f) && !hasFlag(nearer, f) {
			tracef("applying flag=%[1]q of command=%[2]q (cmd=%[3]q)", f.Names(), owner.Name, cmd.Name)
			cmd.appliedFlags = append(cmd.appliedFlags, f)
		}
	}
}

// lookupFlag returns the flag that the name means in cmd, for code that reads
// or sets a flag by name. If there is none, it calls InvalidFlagAccessHandler.
func (cmd *Command) lookupFlag(name string) Flag {
	// The parser gives cmd the persistent flags of its ancestors, even past
	// an intermediate command with a local flag of the same name.
	for _, f := range cmd.persistentFlags() {
		if slices.Contains(f.Names(), name) && cmd.inherits(f) {
			return f
		}
	}

	// Local flags of ancestors can be read too, but not set by the parser.
	for c := cmd; c != nil; c = c.parent {
		if f := findFlag(c.allFlags(), name); f != nil {
			return f
		}
	}

	cmd.onInvalidFlag(context.TODO(), name)
	return nil
}

// VisiblePersistentFlags returns a slice of [LocalFlag] with Local=false and Hidden=false.
func (cmd *Command) VisiblePersistentFlags() []Flag {
	// Help lists a flag only if each of its names means that flag here. The
	// completion command accepts the flags, but has no use for them.
	own := cmd.allFlags()
	applies := func(f Flag) bool {
		return !cmd.isCompletionCommand && !hasFlag(own, f) &&
			!slices.ContainsFunc(f.Names(), func(name string) bool { return cmd.lookupFlag(name) != f })
	}
	// Unlike the parser, help starts at the root.
	var flags []Flag
	for _, owner := range commandChain(cmd) {
		for _, f := range owner.allFlags() {
			if isPersistent(f) && applies(f) && !hasFlag(flags, f) {
				flags = append(flags, f)
			}
		}
	}
	return visibleFlags(flags)
}
