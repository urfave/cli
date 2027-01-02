package cli

import (
	"context"
	"slices"
)

// allFlags returns the flags that cmd itself defines, including those in
// mutually exclusive groups. Without such groups, it returns the elements of
// cmd.Flags without a copy, so the caller must not change them.
//
// It has so many callers that a copy in each of them adds 11 KB to a program.
//
//go:noinline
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

// hasFlag reports whether fl is one of the flags. Inlining it adds 2 KB.
//
//go:noinline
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

// eachPersistentFlag calls fn with each persistent flag of an ancestor of cmd and
// the command that defines it, from the parent up to the root. Whether cmd
// accepts the flag is another question: see inheritedFlags.
func (cmd *Command) eachPersistentFlag(fn func(owner *Command, f Flag)) {
	for owner := cmd.parent; owner != nil; owner = owner.parent {
		for _, f := range owner.allFlags() {
			if isPersistent(f) {
				fn(owner, f)
			}
		}
	}
}

// definesFlag reports whether f is a flag that cmd or one of its ancestors
// defines. Commands can share a flag.
func (cmd *Command) definesFlag(f Flag) bool {
	for c := cmd; c != nil; c = c.parent {
		if hasFlag(c.allFlags(), f) {
			return true
		}
	}
	return false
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
	cmd.eachPersistentFlag(func(owner *Command, f Flag) {
		if owner != current {
			current, nearer = owner, inherited
		}
		// cmd or a nearer ancestor can share a flag with owner. List it once,
		// so that its action runs once.
		names := f.Names()
		if !taken.hasAny(names) && !hasFlag(own, f) && !hasFlag(nearer, f) &&
			(len(names) == 0 || findFlag(nearer, names[0]) == nil) {
			inherited = append(inherited, f)
		}
	})
	return inherited
}

// initAppliedFlags collects the flags that the parser accepts for cmd: its own
// and the ones it inherits, which an ancestor may have given values already.
func (cmd *Command) initAppliedFlags() {
	cmd.setFlags = map[Flag]struct{}{}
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
	// Unlike the parser, help starts at the root. The completion command accepts
	// the flags, but has no use for them.
	inherited := cmd.inheritedFlags(cmd.allFlags())
	var flags []Flag
	for _, owner := range commandChain(cmd) {
		for _, f := range owner.allFlags() {
			if !cmd.isCompletionCommand && isVisible(f) && hasFlag(inherited, f) && !hasFlag(flags, f) {
				flags = append(flags, f)
			}
		}
	}
	return flags
}

// ownNames returns the names of f that mean owner, and no flag before it in the
// flags. That is f itself, or the type that embeds it.
func ownNames(flags []Flag, f, owner Flag) []string {
	var names []string
	for _, name := range f.Names() {
		if findFlag(flags, name) == owner {
			names = append(names, name)
		}
	}
	return names
}

// defaultCommand returns the command that DefaultCommand names, or nil.
func (cmd *Command) defaultCommand() *Command {
	if cmd.DefaultCommand == "" {
		return nil
	}
	return cmd.Command(cmd.DefaultCommand)
}

// defaultCommandFlags returns the flags of the default command. They can be
// given before its name, unless a flag of cmd has the same name.
func (cmd *Command) defaultCommandFlags() []Flag {
	dc := cmd.defaultCommand()
	if dc == nil || cmd.SkipFlagParsing {
		return nil
	}
	return dc.allFlags()
}
