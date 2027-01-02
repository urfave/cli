package cli

import "slices"

// MutuallyExclusiveFlags defines a mutually exclusive flag group
// Multiple option paths can be provided out of which
// only one can be defined on cmdline
// So for example
// [ --foo | [ --bar something --darth somethingelse ] ]
type MutuallyExclusiveFlags struct {
	// Flag list
	Flags [][]Flag

	// whether this group is required
	Required bool

	// Category to apply to all flags within group. If it is empty, the flags
	// keep their own categories.
	Category string

	// Stringer overrides how each flag within this group is displayed in
	// help output. If nil, flags use [FlagStringer] as usual.
	//
	// The returned string must be unique per flag within the group (the
	// default [stringifyFlag] guarantees this by embedding the flag's
	// name). Help rendering keys flags by their String() output
	// ([FlagCategories.AddFlag]), so a Stringer that returns identical text
	// for two or more flags in the same category will cause the later
	// flag to silently overwrite the earlier one in help output.
	Stringer FlagStringFunc `json:"-"`
}

// check reports flags that are set in more than one option of the group, or that
// none is set although one is required.
func (grp MutuallyExclusiveFlags) check() error {
	var set []string // the first flag that is set in each option
	for _, flags := range grp.Flags {
		if i := slices.IndexFunc(flags, Flag.IsSet); i >= 0 {
			set = append(set, firstName(flags[i]))
		}
	}
	switch {
	case len(set) > 1:
		return &mutuallyExclusiveGroup{flag1Name: set[0], flag2Name: set[1]}
	case len(set) == 0 && grp.Required:
		return &mutuallyExclusiveGroupRequiredFlag{flags: &grp}
	}
	return nil
}

// setup gives the flags of the group its Category and Stringer, if it has them. This happens
// once for each command, so a change between runs of a reused [Command] has no
// effect.
func (grp MutuallyExclusiveFlags) setup() {
	for _, f := range slices.Concat(grp.Flags...) {
		if cf, ok := f.(CategorizableFlag); ok && grp.Category != "" {
			cf.SetCategory(grp.Category)
		}
		if sf, ok := f.(StringerSetter); ok && grp.Stringer != nil {
			sf.SetStringer(grp.Stringer)
		}
	}
}
