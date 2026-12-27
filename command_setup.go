package cli

import (
	"cmp"
	"flag"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
)

func (cmd *Command) setupDefaults(osArgs []string) {
	cmd.setupStreams()

	if cmd.didSetupDefaults {
		tracef("already did setup (cmd=%[1]q)", cmd.Name)
		return
	}

	cmd.didSetupDefaults = true

	isRoot := cmd.parent == nil
	tracef("isRoot? %[1]v (cmd=%[2]q)", isRoot, cmd.Name)

	if completionSupported && cmd.ShellComplete == nil {
		tracef("setting default ShellComplete (cmd=%[1]q)", cmd.Name)
		cmd.ShellComplete = DefaultCompleteWithFlags
	}

	if cmd.Name == "" && isRoot && len(osArgs) > 0 {
		name := filepath.Base(osArgs[0])
		tracef("setting cmd.Name from first arg basename (cmd=%[1]q)", name)
		cmd.Name = name
	}

	if cmd.Usage == "" && isRoot {
		tracef("setting default Usage (cmd=%[1]q)", cmd.Name)
		cmd.Usage = "A new cli application"
	}

	// The completion command that ConfigureShellCompletionCommand adds prints
	// a script which asks this program for completions, so it enables them.
	if isRoot && cmd.ConfigureShellCompletionCommand != nil {
		tracef("setting EnableShellCompletion=true due to ConfigureShellCompletionCommand (cmd=%[1]q)", cmd.Name)
		cmd.EnableShellCompletion = true
	}

	if cmd.Version == "" {
		tracef("setting HideVersion=true due to empty Version (cmd=%[1]q)", cmd.Name)
		cmd.HideVersion = true
	}

	if cmd.Action == nil {
		tracef("setting default Action as help command action (cmd=%[1]q)", cmd.Name)
		cmd.Action = helpCommandAction
	}

	if cmd.AllowExtFlags {
		tracef("visiting all flags given AllowExtFlags=true (cmd=%[1]q)", cmd.Name)
		// add global flags added by other packages
		flag.VisitAll(func(f *flag.Flag) {
			// skip test flags, and flags whose name a flag of this command
			// or a persistent flag of an ancestor already has, as that flag
			// wins. An ancestor's Go flags are persistent too.
			if !strings.HasPrefix(f.Name, ignoreFlagPrefix) &&
				!flagNamesInUse(cmd.allFlags(), []string{f.Name}) &&
				!cmd.hasPersistentFlagNameOnAncestor(f.Name) {
				cmd.Flags = append(cmd.Flags, &extFlag{f: f, set: flag.CommandLine.Set})
			}
		})
	}

	for _, subCmd := range cmd.Commands {
		tracef("setting sub-command (cmd=%[1]q) parent as self (cmd=%[2]q)", subCmd.Name, cmd.Name)
		subCmd.parent = cmd
	}

	cmd.ensureHelp()

	if !cmd.HideVersion && isRoot {
		tracef("appending version flag (cmd=%[1]q)", cmd.Name)
		if !cmd.globaVersionFlagAdded {
			taken := flagNameSet{}
			taken.addFlags(cmd.allFlags())
			var localVersionFlag Flag
			if globalVersionFlag, ok := VersionFlag.(*BoolFlag); ok {
				flag := *globalVersionFlag
				// Drop any alias a user flag already claims (e.g. -v
				// for --verbose) so the user flag wins but --version
				// still works. See #2229.
				flag.Aliases = taken.dropClashingAliases(flag.Aliases, flag.Name)
				localVersionFlag = &flag
			} else {
				localVersionFlag = VersionFlag
			}

			if !taken.containsAny(localVersionFlag.Names()) {
				cmd.appendFlag(localVersionFlag)
				cmd.versionFlag = localVersionFlag
				cmd.globaVersionFlagAdded = true
			}
		}
	}

	if completionSupported && (isRoot && cmd.EnableShellCompletion || cmd.ConfigureShellCompletionCommand != nil) {
		name := completionCommandName
		if cmd.ShellCompletionCommandName != "" {
			tracef(
				"setting completion command name (%[1]q) from "+
					"cmd.ShellCompletionCommandName (cmd=%[2]q)",
				cmd.ShellCompletionCommandName, cmd.Name,
			)
			name = cmd.ShellCompletionCommandName
		}

		completionCommand := buildCompletionCommand(cmd.Name, name)

		tracef("appending completionCommand (cmd=%[1]q)", cmd.Name)
		cmd.appendCommand(completionCommand)
		if cmd.ConfigureShellCompletionCommand != nil {
			cmd.ConfigureShellCompletionCommand(completionCommand)
		}
	}

	tracef("setting command categories (cmd=%[1]q)", cmd.Name)
	cmd.categories = newCommandCategories()

	for _, subCmd := range cmd.Commands {
		// Like VisibleCommands, a subcommand's help leaves out the help command.
		if !isRoot && subCmd.Name == helpName {
			continue
		}
		cmd.categories.AddCommand(subCmd.Category, subCmd)
	}

	tracef("sorting command categories (cmd=%[1]q)", cmd.Name)
	sort.Sort(cmd.categories.(*commandCategories))

	tracef("setting category on mutually exclusive flags (cmd=%[1]q)", cmd.Name)
	for _, grp := range cmd.MutuallyExclusiveFlags {
		grp.propagateCategory()
		grp.propagateStringer()
	}

	tracef("setting flag categories (cmd=%[1]q)", cmd.Name)
	cmd.flagCategories = newFlagCategoriesFromFlags(cmd.allFlags())

	if cmd.Metadata == nil {
		tracef("setting default Metadata (cmd=%[1]q)", cmd.Name)
		cmd.Metadata = map[string]any{}
	}

	cmd.setFlags = map[Flag]struct{}{}
}

// setupStreams sets each stream that the caller has not set to the one of the
// parent command, or to the standard one. It inherits again in every run,
// because the caller can give the root command new streams between runs.
func (cmd *Command) setupStreams() {
	tracef("setting up streams (cmd=%[1]q)", cmd.Name)

	if cmd.parent != nil {
		inheritStream(&cmd.Reader, &cmd.inheritedReader, cmd.parent.Reader)
		inheritStream(&cmd.Writer, &cmd.inheritedWriter, cmd.parent.Writer)
		inheritStream(&cmd.ErrWriter, &cmd.inheritedErrWriter, cmd.parent.ErrWriter)
	}

	cmd.Reader = cmp.Or[io.Reader](cmd.Reader, os.Stdin)
	cmd.Writer = cmp.Or[io.Writer](cmd.Writer, os.Stdout)
	cmd.ErrWriter = cmp.Or[io.Writer](cmd.ErrWriter, os.Stderr)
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
	tracef("setting up command graph (cmd=%[1]q)", cmd.Name)

	_ = cmd.Walk(func(sub *Command) error {
		// help can show a command's flags before it runs, or without running
		// it, and a map flag's help shows the key-value separator
		for _, f := range sub.allFlags() {
			sub.setMultiValueParsingConfig(f)
		}
		for _, subCmd := range sub.Commands {
			subCmd.parent = sub
			subCmd.setupSubcommand()
		}
		return nil
	})
}

func (cmd *Command) setupSubcommand() {
	tracef("setting up self as sub-command (cmd=%[1]q)", cmd.Name)

	cmd.ensureHelp()

	tracef("setting command categories (cmd=%[1]q)", cmd.Name)
	cmd.categories = newCommandCategories()

	for _, subCmd := range cmd.Commands {
		// Like VisibleCommands, a subcommand's help leaves out the help command.
		if subCmd.Name == helpName {
			continue
		}
		cmd.categories.AddCommand(subCmd.Category, subCmd)
	}

	tracef("sorting command categories (cmd=%[1]q)", cmd.Name)
	sort.Sort(cmd.categories.(*commandCategories))

	tracef("setting category on mutually exclusive flags (cmd=%[1]q)", cmd.Name)
	for _, grp := range cmd.MutuallyExclusiveFlags {
		grp.propagateCategory()
		grp.propagateStringer()
	}

	tracef("setting flag categories (cmd=%[1]q)", cmd.Name)
	cmd.flagCategories = newFlagCategoriesFromFlags(cmd.allFlags())
}

func flagNamesInUse(flags []Flag, names []string) bool {
	for _, name := range names {
		for _, fl := range flags {
			if slices.Contains(fl.Names(), name) {
				return true
			}
		}
	}

	return false
}

func (cmd *Command) hideHelp() bool {
	tracef("hide help (cmd=%[1]q)", cmd.Name)
	for c := cmd; c != nil; c = c.parent {
		if c.HideHelp {
			return true
		}
	}

	return false
}

func (cmd *Command) hideHelpCommand() bool {
	tracef("hide help command (cmd=%[1]q)", cmd.Name)
	for c := cmd; c != nil; c = c.parent {
		if c.HideHelpCommand {
			return true
		}
	}

	return false
}

func (cmd *Command) ensureHelp() {
	tracef("ensuring help (cmd=%[1]q)", cmd.Name)

	helpCommand := buildHelpCommand(true)

	if !cmd.hideHelp() {
		if cmd.Command(helpCommand.Name) == nil {
			if !cmd.hideHelpCommand() {
				// Drop any alias a user command already claims (e.g. h
				// for history) so the user command wins and help does not
				// list it, as for the help and version flags.
				helpCommand.Aliases = slices.DeleteFunc(helpCommand.Aliases, func(alias string) bool {
					return cmd.Command(alias) != nil
				})
				tracef("appending helpCommand (cmd=%[1]q)", cmd.Name)
				cmd.appendCommand(helpCommand)
			}
		}

		if HelpFlag != nil {
			if !cmd.globaHelpFlagAdded {
				taken := flagNameSet{}
				cmd.collectHelpConflictNames(taken)
				var localHelpFlag Flag
				if globalHelpFlag, ok := HelpFlag.(*BoolFlag); ok {
					flag := *globalHelpFlag
					// Drop any alias a user flag (including an inherited
					// persistent flag) already claims (e.g. -h for --host)
					// so the user flag wins but --help still works, as for
					// the version flag.
					flag.Aliases = taken.dropClashingAliases(flag.Aliases, flag.Name)
					localHelpFlag = &flag
				} else {
					localHelpFlag = HelpFlag
				}

				if !taken.containsAny(localHelpFlag.Names()) {
					tracef("appending HelpFlag (cmd=%[1]q)", cmd.Name)
					cmd.appendFlag(localHelpFlag)
					cmd.helpFlag = localHelpFlag
					cmd.globaHelpFlagAdded = true
				}
			} else {
				tracef("HelpFlag already added, skip (cmd=%[1]q)", cmd.Name)
			}
		}
	}
}

type flagNameSet map[string]struct{}

func (taken flagNameSet) addFlags(flags []Flag) {
	for _, f := range flags {
		taken.add(f.Names())
	}
}

func (taken flagNameSet) add(names []string) {
	for _, name := range names {
		taken[name] = struct{}{}
	}
}

func (taken flagNameSet) containsAny(names []string) bool {
	for _, name := range names {
		if _, ok := taken[name]; ok {
			return true
		}
	}
	return false
}

// collectHelpConflictNames records the names that must not be claimed by the
// auto-added help flag on cmd: cmd's own flags plus persistent flags inherited
// from ancestors (excluding an ancestor's own auto-added help flag).
func (cmd *Command) collectHelpConflictNames(taken flagNameSet) {
	taken.addFlags(cmd.allFlags())
	for pCmd := cmd.parent; pCmd != nil; pCmd = pCmd.parent {
		for _, fl := range pCmd.allFlags() {
			if fl == pCmd.helpFlag {
				continue
			}
			pfl, ok := fl.(LocalFlag)
			if !ok || pfl.IsLocal() {
				continue
			}
			// If a nearer flag shadows any name, don't reserve the
			// other aliases of this flag.
			names := fl.Names()
			if taken.containsAny(names) {
				continue
			}
			taken.add(names)
		}
	}
}

// dropClashingAliases removes aliases already in use, except for the
// flag's own primary name.
func (taken flagNameSet) dropClashingAliases(aliases []string, selfName string) []string {
	if len(aliases) == 0 || len(taken) == 0 {
		return aliases
	}
	kept := aliases[:0:0]
	for _, a := range aliases {
		if _, clash := taken[a]; !clash || a == selfName {
			kept = append(kept, a)
		}
	}
	return kept
}
