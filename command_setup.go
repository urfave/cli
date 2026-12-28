package cli

import (
	"cmp"
	"flag"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

func (cmd *Command) setupDefaults(osArgs []string) {
	cmd.setupStreams()

	if cmd.didSetupDefaults {
		return
	}

	cmd.didSetupDefaults = true

	isRoot := cmd.parent == nil

	if completionSupported && cmd.ShellComplete == nil {
		cmd.ShellComplete = DefaultCompleteWithFlags
	}

	if cmd.Name == "" && isRoot && len(osArgs) > 0 {
		name := filepath.Base(osArgs[0])
		cmd.Name = name
	}

	if cmd.Usage == "" && isRoot {
		cmd.Usage = "A new cli application"
	}

	// The completion command that ConfigureShellCompletionCommand adds prints
	// a script which asks this program for completions, so it enables them.
	if isRoot && cmd.ConfigureShellCompletionCommand != nil {
		cmd.EnableShellCompletion = true
	}

	if cmd.Version == "" {
		cmd.HideVersion = true
	}

	if cmd.Action == nil {
		cmd.Action = helpCommandAction
	}

	if cmd.AllowExtFlags {
		cmd.addGoFlags()
	}

	for _, subCmd := range cmd.Commands {
		subCmd.parent = cmd
	}

	cmd.ensureHelp()

	if isRoot && !cmd.HideVersion {
		cmd.versionFlag = cmd.addBuiltinFlag(VersionFlag, newFlagNameSet(cmd.allFlags()))
	}

	if completionSupported && (isRoot && cmd.EnableShellCompletion || cmd.ConfigureShellCompletionCommand != nil) {
		name := completionCommandName
		if cmd.ShellCompletionCommandName != "" {
			name = cmd.ShellCompletionCommandName
		}

		completionCommand := buildCompletionCommand(cmd.Name, name)

		tracef("appending completionCommand (cmd=%[1]q)", cmd.Name)
		cmd.appendCommand(completionCommand)
		if cmd.ConfigureShellCompletionCommand != nil {
			cmd.ConfigureShellCompletionCommand(completionCommand)
		}
	}

	cmd.setupFlagGroups()

	if cmd.Metadata == nil {
		cmd.Metadata = map[string]any{}
	}

	cmd.setFlags = map[Flag]struct{}{}
}

// setupStreams sets each stream that the caller has not set to the one of the
// parent command, or to the standard one. It inherits again in every run,
// because the caller can give the root command new streams between runs.
func (cmd *Command) setupStreams() {
	if cmd.parent != nil {
		inheritStream(&cmd.Reader, &cmd.inheritedReader, cmd.parent.Reader)
		inheritStream(&cmd.Writer, &cmd.inheritedWriter, cmd.parent.Writer)
		inheritStream(&cmd.ErrWriter, &cmd.inheritedErrWriter, cmd.parent.ErrWriter)
	}

	cmd.Reader = cmp.Or[io.Reader](cmd.Reader, os.Stdin)
	cmd.Writer = cmp.Or[io.Writer](cmd.Writer, os.Stdout)
	cmd.ErrWriter = cmp.Or[io.Writer](cmd.ErrWriter, os.Stderr)
}

// rootWriter returns the Writer of the root command. Help and version can be
// shown before Run, when setup has not set a nil Writer to os.Stdout yet.
func (cmd *Command) rootWriter() io.Writer {
	return cmp.Or[io.Writer](cmd.Root().Writer, os.Stdout)
}

// inheritStream sets stream to the parent's if it is nil or still the one that
// the last run inherited. A stream whose type == can't compare, such as a func,
// counts as set by the caller.
func inheritStream[T comparable](stream, inherited *T, parent T) {
	var unset T
	if *stream == unset || reflect.ValueOf(*stream).Comparable() && *stream == *inherited {
		*stream, *inherited = parent, parent
	}
}

func (cmd *Command) setupCommandGraph() {
	_ = cmd.Walk(func(sub *Command) error {
		// help can show a command's flags before it runs, or without running
		// it, and a map flag's help shows the key-value separator
		for _, f := range sub.allFlags() {
			sub.setMultiValueParsingConfig(f)
		}
		for _, subCmd := range sub.Commands {
			subCmd.parent = sub
			subCmd.ensureHelp()
			subCmd.setupFlagGroups()
		}
		return nil
	})
}

func (cmd *Command) setupFlagGroups() {
	for _, grp := range cmd.MutuallyExclusiveFlags {
		grp.propagateCategory()
		grp.propagateStringer()
	}
}

// ensureHelp adds the help command and the help flag to cmd, unless they are
// hidden or it has them already.
func (cmd *Command) ensureHelp() {
	if cmd.hideHelp() {
		return
	}

	if cmd.Command(helpName) == nil && !cmd.hideHelpCommand() {
		helpCommand := buildHelpCommand()
		// Drop any alias a user command already claims (e.g. h for history)
		// so the user command wins and help does not list it, as for the help
		// and version flags.
		helpCommand.Aliases = slices.DeleteFunc(helpCommand.Aliases, func(alias string) bool {
			return cmd.Command(alias) != nil
		})
		tracef("appending helpCommand (cmd=%[1]q)", cmd.Name)
		cmd.appendCommand(helpCommand)
	}

	if HelpFlag != nil && cmd.helpFlag == nil {
		// Besides the names of its own flags, cmd can't use those of the
		// persistent flags it inherits, except for the help flag of an
		// ancestor.
		taken := newFlagNameSet(cmd.allFlags())
		for owner, f := range cmd.persistentFlags() {
			// If a nearer flag shadows any name, don't reserve the other
			// aliases of this flag.
			if names := f.Names(); f != owner.helpFlag && !taken.hasAny(names) {
				taken.add(names)
			}
		}
		cmd.helpFlag = cmd.addBuiltinFlag(HelpFlag, taken)
	}
}

// addBuiltinFlag adds HelpFlag or VersionFlag to cmd and returns the added
// flag. A flag of the user wins: an alias that is taken, such as -v by
// --verbose, is dropped (see #2229), and if the name itself is taken, or a
// custom flag has any name that is, addBuiltinFlag adds nothing and returns nil.
func (cmd *Command) addBuiltinFlag(builtin Flag, taken flagNameSet) Flag {
	if bf, ok := builtin.(*BoolFlag); ok {
		fl := *bf // each command needs its own, to hold its value and aliases
		fl.Aliases = slices.DeleteFunc(slices.Clone(bf.Aliases), func(alias string) bool {
			return alias != fl.Name && taken.hasAny([]string{alias})
		})
		builtin = &fl
	}
	names := builtin.Names()
	if taken.hasAny(names) {
		return nil
	}
	tracef("adding flag %[1]q (cmd=%[2]q)", names, cmd.Name)
	cmd.appendFlag(builtin)
	return builtin
}

// addGoFlags adds the flags that other packages define with the flag package,
// except for test flags and flags whose name a flag of this command or a
// persistent flag of an ancestor already has, as that flag wins. The Go flags
// of an ancestor are persistent too.
func (cmd *Command) addGoFlags() {
	taken := newFlagNameSet(cmd.allFlags())
	for _, f := range cmd.persistentFlags() {
		taken.add(f.Names())
	}
	flag.VisitAll(func(f *flag.Flag) {
		if !strings.HasPrefix(f.Name, ignoreFlagPrefix) && !taken.hasAny([]string{f.Name}) {
			cmd.Flags = append(cmd.Flags, &extFlag{f: f, set: flag.CommandLine.Set})
		}
	})
}

// flagNameSet holds the names that flags have taken.
type flagNameSet map[string]struct{}

func newFlagNameSet(flags []Flag) flagNameSet {
	taken := flagNameSet{}
	for _, f := range flags {
		taken.add(f.Names())
	}
	return taken
}

func (taken flagNameSet) add(names []string) {
	for _, name := range names {
		taken[name] = struct{}{}
	}
}

func (taken flagNameSet) hasAny(names []string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		_, ok := taken[name]
		return ok
	})
}
