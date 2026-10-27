package cli

import (
	"context"
	"iter"
	"slices"
)

// allFlags returns the flags that cmd itself defines, including those in
// mutually exclusive groups. Without such groups, it returns the elements of
// cmd.Flags without a copy, so the caller must not change them.
func (cmd *Command) allFlags() []Flag {
	// Clip, so that an append does not write to the array of cmd.Flags.
	flags := slices.Clip(cmd.Flags)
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
// the flag is another question: see inheritedFlags.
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

// inheritedFlags returns the persistent flags of its ancestors that cmd, whose
// own flags are own, accepts: those that share no name with a flag of cmd, and
// whose first name is not taken by the flag of a nearer ancestor. If ancestors
// share another name, the nearest one's flag comes first and is the one that
// findFlag returns.
func (cmd *Command) inheritedFlags(own []Flag) []Flag {
	taken := newFlagNameSet(own)
	var current *Command
	var inherited, nearer []Flag
	for owner, f := range cmd.persistentFlags() {
		if owner != current {
			current, nearer = owner, inherited
		}
		// cmd or a nearer ancestor can share a flag with owner. List it once,
		// so that its action runs once.
		if !taken.hasAny(f.Names()) && !hasFlag(own, f) && !hasFlag(nearer, f) &&
			findFlag(nearer, firstName(f)) == nil {
			inherited = append(inherited, f)
		}
	}
	return inherited
}

// initAppliedFlags collects the flags that the parser accepts for cmd: its own
// and the ones it inherits, which an ancestor may have given values already.
func (cmd *Command) initAppliedFlags() {
	cmd.setFlags = map[Flag]struct{}{}
	cmd.given = nil
	if cmd.parent != nil {
		cmd.given = cmd.parent.given
	}
	own := cmd.allFlags()
	// Always a copy, so that a later change to cmd.Flags, such as in Before,
	// does not change which flags the parser accepted.
	cmd.appliedFlags = slices.Concat(own, cmd.inheritedFlags(own))
}

// lookupFlag returns the flag that the name means in cmd, for code that reads
// or sets a flag by name. If there is none, it calls InvalidFlagAccessHandler.
func (cmd *Command) lookupFlag(name string) Flag {
	own := cmd.allFlags()
	if f := findFlag(own, name); f != nil {
		return f
	}
	// The parser gives cmd the persistent flags of its ancestors, even past
	// an intermediate command with a local flag of the same name.
	if f := findFlag(cmd.inheritedFlags(own), name); f != nil {
		return f
	}
	// The other flags of ancestors can be read too, but not set by the parser.
	for c := cmd.parent; c != nil; c = c.parent {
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
	inherited := cmd.inheritedFlags(own)
	applies := func(f Flag) bool {
		return !cmd.isCompletionCommand && !hasFlag(own, f) &&
			!slices.ContainsFunc(f.Names(), func(name string) bool { return findFlag(inherited, name) != f })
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
