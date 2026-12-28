package cli

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
)

type (
	helpShownKey struct{}
	helpFlagKey  struct{}
	runArgsKey   struct{}
)

func (cmd *Command) parseArgsFromStdin() ([]string, error) {
	type state int
	const (
		stateSearchForToken  state = -1
		stateSearchForString state = 0
	)

	st := stateSearchForToken
	linenum := 1
	var token strings.Builder
	// quoted records that the current token has a quoted part, so that a
	// quoted "--" is an argument rather than the end of the arguments
	quoted := false
	args := []string{}

	breader := bufio.NewReader(cmd.Reader)

outer:
	for {
		ch, _, err := breader.ReadRune()
		if err == io.EOF {
			switch st {
			case stateSearchForToken:
				if value := token.String(); value != "" && (value != "--" || quoted) {
					args = append(args, value)
				}
			case stateSearchForString:
				// make sure string is not empty
				if value := token.String(); strings.TrimSpace(value) != "" {
					args = append(args, value)
				}
			}
			break outer
		}
		if err != nil {
			return nil, err
		}
		switch st {
		case stateSearchForToken:
			if unicode.IsSpace(ch) {
				if ch == '\n' {
					linenum++
				}
				if token.Len() > 0 {
					if token.String() == "--" && !quoted {
						// ReadRune may have buffered input past the terminator.
						cmd.Reader = breader
						// CRLF is one line ending, so its LF is not input either.
						if ch == '\r' {
							if next, err := breader.Peek(1); err == nil && next[0] == '\n' {
								_, _ = breader.Discard(1)
							}
						}
						break outer
					}
					args = append(args, token.String())
					token.Reset()
				}
				// TODO: should an empty quoted string ("") be passed in?
				quoted = false
				continue
			}
			// As in a shell, a quoted string is part of the token it is
			// written in, so --name="a b" is the one argument --name=a b.
			if ch == '"' {
				quoted = true
				st = stateSearchForString
				continue
			}
			token.WriteRune(ch)
		case stateSearchForString:
			if ch != '"' {
				token.WriteRune(ch)
			} else {
				st = stateSearchForToken
			}
		}
	}

	tracef("parsed stdin args as %v (cmd=%[2]q)", args, cmd.Name)

	return args, nil
}

// Run is the entry point to the command graph. The positional
// arguments are parsed according to the Flag and Command
// definitions and the matching Action functions are run.
func (cmd *Command) Run(ctx context.Context, osArgs []string) (deferErr error) {
	_, deferErr = cmd.run(context.WithValue(ctx, runArgsKey{}, osArgs), osArgs)
	return deferErr
}

// runsCompletionCommand reports whether osArgs start with the name of the
// completion command, after the name of the program.
func (cmd *Command) runsCompletionCommand(osArgs []string) bool {
	if len(osArgs) < 2 {
		return false
	}
	subCmd := cmd.Command(osArgs[1])
	return subCmd != nil && subCmd.isCompletionCommand
}

func (cmd *Command) run(ctx context.Context, osArgs []string) (_ context.Context, deferErr error) {
	tracef("running with arguments %[1]q (cmd=%[2]q)", osArgs, cmd.Name)
	cmd.setupDefaults(osArgs)

	// Validate StopOnNthArg
	if cmd.StopOnNthArg != nil && *cmd.StopOnNthArg < 0 {
		return ctx, fmt.Errorf("StopOnNthArg must be non-negative, got %d", *cmd.StopOnNthArg)
	}

	// An action can pass its context on to run its own command or an ancestor
	// again, as in cmd.Root().Run(ctx, args). That command keeps the parent it
	// has, since a link to the running command would close a loop.
	if v, ok := ctx.Value(commandContextKey).(*Command); ok && !slices.Contains(v.Lineage(), cmd) {
		tracef("setting parent (cmd=%[1]q) command from context.Context value (cmd=%[2]q)", v.Name, cmd.Name)
		cmd.parent = v
	}

	if cmd.parent == nil {
		// handle the completion flag separately from the flagset since
		// completion could be attempted after a flag, but before its value was put
		// on the command line. this causes the flagset to interpret the completion
		// flag name as the value of the flag before it which is undesirable
		// note that we can only do this because the shell autocomplete function
		// always appends the completion flag at the end of the command
		tracef("checking osArgs %v (cmd=%[2]q)", osArgs, cmd.Name)
		// completion request state is per-run: a Command answering several
		// requests (tests, REPL, embedded use) must not carry one request
		// into the next
		cmd.shellCompletion = false
		cmd.shellCompletionPastDoubleDash = false
		cmd.shellCompletion, osArgs = checkShellCompleteFlag(cmd, osArgs)

		tracef("setting cmd.shellCompletion=%[1]v from checkShellCompleteFlag (cmd=%[2]q)", cmd.shellCompletion && cmd.EnableShellCompletion, cmd.Name)
		cmd.shellCompletion = cmd.EnableShellCompletion && cmd.shellCompletion

		// A completion request is about the words on the command line. Its
		// stdin is the user's terminal, so reading it would block the shell.
		// So would reading it for the completion command, which a shell runs
		// when it starts, as in "source <(app completion bash)".
		if cmd.ReadArgsFromStdin && !cmd.shellCompletion && !cmd.runsCompletionCommand(osArgs) {
			args, err := cmd.parseArgsFromStdin()
			if err != nil {
				return ctx, err
			}
			osArgs = append(osArgs, args...)
		}
	}

	tracef("using post-checkShellCompleteFlag arguments %[1]q (cmd=%[2]q)", osArgs, cmd.Name)

	tracef("setting self as cmd in context (cmd=%[1]q)", cmd.Name)
	ctx = context.WithValue(ctx, commandContextKey, cmd)

	if cmd.parent == nil {
		cmd.setupCommandGraph()
		if err := cmd.Walk((*Command).checkDuplicateFlagNames); err != nil {
			return ctx, err
		}
	}

	var rargs Args = &stringSliceArgs{v: osArgs}
	var args Args = &stringSliceArgs{rargs.Tail()}

	for _, f := range cmd.allFlags() {
		if cmd.hasPersistentFlagOnAncestor(f) {
			continue
		}
		if err := f.PreParse(); err != nil {
			return ctx, err
		}
	}

	var err error

	// Parsing and dispatch may both need the match for the first positional
	// argument. A custom matcher should see that argument only once.
	var matchedCommand *Command
	var matchErr error
	var resolved bool
	resolveFirstCommand := func(name string) (*Command, error) {
		if !resolved {
			matchedCommand, matchErr = cmd.findCommand(name)
			resolved = true
		}
		return matchedCommand, matchErr
	}

	if cmd.SkipFlagParsing {
		tracef("skipping flag parsing (cmd=%[1]q)", cmd.Name)
		cmd.initAppliedFlags()
		cmd.parsedArgs = args
	} else {
		cmd.parsedArgs, err = cmd.parseFlags(args, resolveFirstCommand)
	}

	tracef("using post-parse arguments %[1]q (cmd=%[2]q)", args, cmd.Name)

	if shouldRunCompletion(cmd) {
		// Before and ShellComplete can read the flags, so apply their Sources
		// first, as a normal run does below. A value that does not parse is
		// ignored, like one on the command line, so completion still works.
		_ = cmd.rereadParentSources()
		for _, flag := range cmd.allFlags() {
			cmd.setMultiValueParsingConfig(flag)
			_ = flag.PostParse()
		}

		return runCompletion(ctx, cmd)
	}

	if err != nil {
		tracef("setting deferErr from %[1]q (cmd=%[2]q)", err, cmd.Name)
		deferErr = err

		cmd.isInError = true
		if cmd.checkHelp() {
			ctx = context.WithValue(ctx, helpShownKey{}, true)
			if cmd.parent == nil {
				_ = ShowRootCommandHelp(cmd)
			} else if helpErr := ShowCommandHelp(ctx, cmd.parent, cmd.Name); helpErr != nil {
				_ = ShowSubcommandHelp(cmd)
			}
			return ctx, nil
		}
		if onUsageError := findOnUsageError(cmd); onUsageError != nil {
			err = onUsageError(ctx, cmd, err, cmd.parent != nil)
			err = cmd.handleExitCoder(ctx, err)
			return ctx, err
		}
		fmt.Fprintf(cmd.Root().ErrWriter, "Incorrect Usage: %s\n\n", err.Error())
		if cmd.suggestEnabled() {
			if suggestion, err := cmd.suggestFlagFromError(err, ""); err == nil {
				fmt.Fprintf(cmd.Root().ErrWriter, "%s", suggestion)
			}
		}
		if !cmd.hideHelp() {
			if cmd.parent == nil {
				tracef("running ShowRootCommandHelp")
				if err := ShowRootCommandHelp(cmd); err != nil {
					tracef("SILENTLY IGNORING ERROR running ShowRootCommandHelp %[1]v (cmd=%[2]q)", err, cmd.Name)
				}
			} else if helpErr := ShowCommandHelp(ctx, cmd.parent, cmd.Name); helpErr != nil {
				_ = ShowSubcommandHelp(cmd)
			}
		}

		return ctx, err
	}

	// The help and version flags are checked before the loop below reads
	// the Sources of every flag, so read theirs now, unless this command was
	// already given --help or --version: that wins over any source, even one
	// that fails to parse.
	if !cmd.checkHelp() && (cmd.parent != nil || cmd.HideVersion || !checkVersion(cmd)) {
		for _, flag := range []Flag{cmd.resolveHelpFlag(), cmd.versionFlag} {
			if flag == nil || flag.IsSet() {
				continue
			}
			cmd.setMultiValueParsingConfig(flag)
			// Completion ignores a value that does not parse, here and below.
			if err := flag.PostParse(); err != nil && !cmd.Root().shellCompletion {
				return ctx, err
			}
			if flag.IsSet() {
				cmd.setFlags[flag] = struct{}{}
			}
		}
	}

	if cmd.checkHelp() {
		ctx = context.WithValue(ctx, helpShownKey{}, true)
		ctx = context.WithValue(ctx, helpFlagKey{}, true)
		return ctx, helpCommandAction(ctx, cmd)
	} else {
		tracef("no help is wanted (cmd=%[1]q)", cmd.Name)
	}

	if cmd.parent == nil && !cmd.HideVersion && checkVersion(cmd) {
		ShowVersion(cmd)
		return ctx, nil
	}

	if err := cmd.rereadParentSources(); err != nil && !cmd.Root().shellCompletion {
		return ctx, err
	}

	for _, flag := range cmd.allFlags() {
		cmd.setMultiValueParsingConfig(flag)
		isSet := flag.IsSet()
		if err := flag.PostParse(); err != nil && !cmd.Root().shellCompletion {
			return ctx, err
		}
		// add env set flags here
		if !isSet && flag.IsSet() {
			cmd.setFlags[flag] = struct{}{}
		}
	}

	if cmd.After != nil && !cmd.Root().shellCompletion {
		defer func() {
			if ctx.Value(helpShownKey{}) != nil {
				return
			}
			if err := cmd.After(ctx, cmd); err != nil {
				err = cmd.handleExitCoder(ctx, err)

				if deferErr != nil {
					deferErr = newMultiError(deferErr, err)
				} else {
					deferErr = err
				}
			}
		}()
	}

	var subCmd *Command
	if cmd.parsedArgs.Present() {
		tracef("checking positional args %[1]q (cmd=%[2]q)", cmd.parsedArgs, cmd.Name)

		name := cmd.parsedArgs.First()

		tracef("using first positional argument as sub-command name=%[1]q (cmd=%[2]q)", name, cmd.Name)

		subCmd, err = resolveFirstCommand(name)
		if err != nil {
			return ctx, cmd.handleExitCoder(ctx, err)
		}
		if subCmd == nil {
			hasDefault := cmd.DefaultCommand != ""

			if hasDefault {
				tracef("using default command=%[1]q (cmd=%[2]q)", cmd.DefaultCommand, cmd.Name)
			}

			if hasDefault {
				argsWithDefault := cmd.argsWithDefaultCommand(cmd.parsedArgs)
				tracef("using default command args=%[1]q (cmd=%[2]q)", argsWithDefault, cmd.Name)
				subCmd = cmd.Command(argsWithDefault.First())
				if subCmd != nil {
					cmd.parsedArgs = argsWithDefault
				}
			}
		}
	} else if cmd.DefaultCommand != "" {
		tracef("no positional args present; checking default command %[1]q (cmd=%[2]q)", cmd.DefaultCommand, cmd.Name)

		if dc := cmd.Command(cmd.DefaultCommand); dc != cmd {
			subCmd = dc
		}
	}

	// If a subcommand has been resolved, let it handle the remaining execution.
	if subCmd != nil {
		tracef("running sub-command %[1]q with arguments %[2]q (cmd=%[3]q)", subCmd.Name, cmd.Args(), cmd.Name)

		// It is important that we overwrite the ctx variable in the current
		// function so any defer'd functions use the new context returned
		// from the sub command.
		ctx, err = subCmd.run(ctx, cmd.Args().Slice())
		return ctx, err
	}

	// An exact name or alias can defer completion to a child that a
	// custom matcher then rejects. If dispatch found no child, complete
	// here before reaching the command or flag actions.
	if cmd.Root().shellCompletion {
		return runCompletion(ctx, cmd)
	}

	// Walk the parent chain to check mutually exclusive flag groups
	// defined on ancestor commands, since persistent flags are inherited.
	// Only the command that is actually executed checks them: a subcommand
	// parses the inherited flags that follow its name, so an ancestor that
	// checked its group before dispatching would not see them.
	// The help and completion commands skip this, as they skip required flags.
	if !cmd.builtInHelp && !cmd.isCompletionCommand {
		for pCmd := cmd; pCmd != nil; pCmd = pCmd.parent {
			for _, grp := range pCmd.MutuallyExclusiveFlags {
				if err := grp.check(cmd); err != nil {
					return cmd.handleUsageError(ctx, err)
				}
			}
		}
	}

	// This code path is the innermost command execution. Here we actually
	// perform the command action.
	//
	// First, resolve the chain of nested commands up to the parent.
	cmdChain := commandChain(cmd)

	printDeprecationWarnings(cmdChain)

	// Run ArgValidator from the nearest ancestor that sets one. The help and
	// completion commands skip this, as they skip required arguments.
	if validator := findArgValidator(cmd); validator != nil && !cmd.builtInHelp && !cmd.isCompletionCommand {
		if err := validator(ctx, cmd); err != nil {
			deferErr = cmd.handleExitCoder(ctx, err)
			return ctx, deferErr
		}
	}

	// Run Before actions in order.
	if ctx, err = runBefore(ctx, cmdChain); err != nil {
		deferErr = err
		return ctx, deferErr
	}

	// Run flag actions in order.
	// These take a context, so this has to happen after Before actions.
	for _, cmd := range cmdChain {
		tracef("running flag actions (cmd=%[1]q)", cmd.Name)
		if err := cmd.runFlagActions(ctx); err != nil {
			deferErr = cmd.handleExitCoder(ctx, err)
			return ctx, deferErr
		}
	}

	var requiredErr error
	if err := cmd.checkAllRequiredFlags(); err != nil {
		requiredErr = err
	} else if err := cmd.checkRequiredArguments(); err != nil {
		requiredErr = err
	}
	if requiredErr != nil {
		return cmd.handleUsageError(ctx, requiredErr)
	}

	// Run the command action.
	if len(cmd.Arguments) > 0 {
		rargs := cmd.Args().Slice()
		tracef("calling argparse with %[1]v", rargs)
		for i, arg := range cmd.Arguments {
			// An argument stores its parsed values, and all commands share
			// the one in AnyArguments, so parse into a copy of it.
			if a, ok := arg.(*StringArgs); ok && len(AnyArguments) > 0 && a == AnyArguments[0] {
				arg = new(*a)
				cmd.Arguments = slices.Clone(cmd.Arguments)
				cmd.Arguments[i] = arg
			}
			var err error
			rargs, err = arg.Parse(rargs)
			if err != nil {
				tracef("calling with %[1]v (cmd=%[2]q)", err, cmd.Name)
				if _, ok := err.(*errRequiredArguments); ok {
					return cmd.handleUsageError(ctx, err)
				}
				if onUsageError := findOnUsageError(cmd); onUsageError != nil {
					err = onUsageError(ctx, cmd, err, cmd.parent != nil)
				}
				err = cmd.handleExitCoder(ctx, err)
				return ctx, err
			}
		}
		cmd.parsedArgs = &stringSliceArgs{v: rargs}
	}

	if err := cmd.Action(ctx, cmd); err != nil {
		tracef("calling handleExitCoder with %[1]v (cmd=%[2]q)", err, cmd.Name)
		deferErr = cmd.handleExitCoder(ctx, err)
	}

	if deferErr == nil {
		tracef("returning deferErr (cmd=%[1]q) %[2]v", cmd.Name, deferErr)
	} else {
		tracef("returning deferErr (cmd=%[1]q) %[2]q", cmd.Name, deferErr)
	}
	return ctx, deferErr
}

// rereadParentSources reads the Sources of the flags of cmd's ancestors again if
// the arguments of cmd set a persistent flag. The ancestors read them before cmd
// parsed its arguments, but a source can depend on that flag, as one that reads
// the config file named by --config does. It returns the first error, after
// reading all of them.
func (cmd *Command) rereadParentSources() error {
	setsParentFlag := false
	for f := range cmd.setFlags {
		if cmd.hasPersistentFlagOnAncestor(f) {
			setsParentFlag = true
			break
		}
	}
	if !setsParentFlag {
		return nil
	}

	var firstErr error
	chain := commandChain(cmd)
	for _, pCmd := range chain[:len(chain)-1] {
		for _, f := range pCmd.allFlags() {
			sf, ok := f.(sourceFlag)
			if !ok || pCmd.hasPersistentFlagOnAncestor(f) {
				continue
			}
			pCmd.setMultiValueParsingConfig(f)
			reset, err := sf.resetSource()
			if !reset {
				continue
			}
			delete(pCmd.setFlags, f)
			if err == nil {
				err = f.PostParse()
			}
			if f.IsSet() {
				pCmd.setFlags[f] = struct{}{}
			}
			firstErr = cmp.Or(firstErr, err)
		}
	}
	return firstErr
}

func (cmd *Command) handleUsageError(ctx context.Context, err error) (context.Context, error) {
	cmd.isInError = true
	if onUsageError := findOnUsageError(cmd); onUsageError != nil {
		err = onUsageError(ctx, cmd, err, cmd.parent != nil)
		err = cmd.handleExitCoder(ctx, err)
	} else {
		fmt.Fprintf(cmd.Root().ErrWriter, "Incorrect Usage: %s\n\n", err.Error())
		if !cmd.hideHelp() {
			if cmd.parent == nil {
				_ = ShowRootCommandHelp(cmd)
			} else if helpErr := ShowCommandHelp(ctx, cmd.parent, cmd.Name); helpErr != nil {
				_ = ShowSubcommandHelp(cmd)
			}
		}
	}
	return ctx, err
}

func commandChain(cmd *Command) []*Command {
	var cmdChain []*Command
	for p := cmd; p != nil; p = p.parent {
		cmdChain = append(cmdChain, p)
	}
	slices.Reverse(cmdChain)
	return cmdChain
}

// printDeprecationWarnings writes a warning to the root ErrWriter for each
// deprecated command in the chain and for each deprecated flag that has been
// set, whether on the command line or from one of its Sources.
func printDeprecationWarnings(cmdChain []*Command) {
	w := cmdChain[0].ErrWriter
	warned := map[Flag]struct{}{}
	for _, cmd := range cmdChain {
		if cmd.Deprecated != "" {
			fmt.Fprintf(w, "Command %q is deprecated, %s\n", cmd.Name, cmd.Deprecated)
		}
		for _, fl := range cmd.appliedFlags {
			if _, inSet := cmd.setFlags[fl]; !inSet {
				continue
			}
			if _, done := warned[fl]; done {
				continue
			}
			if df, ok := fl.(DeprecatedFlag); ok && df.GetDeprecated() != "" {
				warned[fl] = struct{}{}
				name := firstName(fl)
				fmt.Fprintf(w, "Flag %s%s has been deprecated, %s\n", prefixFor(name), name, df.GetDeprecated())
			}
		}
	}
}

// findOnUsageError returns the OnUsageError of cmd, or of its nearest ancestor that sets one.
func findOnUsageError(cmd *Command) OnUsageErrorFunc {
	for c := cmd; c != nil; c = c.parent {
		if c.OnUsageError != nil {
			return c.OnUsageError
		}
	}
	return nil
}

// findCommandNotFound returns the CommandNotFound of cmd, or of its nearest ancestor that sets one.
func findCommandNotFound(cmd *Command) CommandNotFoundFunc {
	for c := cmd; c != nil; c = c.parent {
		if c.CommandNotFound != nil {
			return c.CommandNotFound
		}
	}
	return nil
}

func findArgValidator(cmd *Command) ArgValidatorFunc {
	for c := cmd; c != nil; c = c.parent {
		if c.ArgValidator != nil {
			return c.ArgValidator
		}
	}
	return nil
}

func runBefore(ctx context.Context, cmdChain []*Command) (context.Context, error) {
	for _, cmd := range cmdChain {
		if cmd.Before == nil {
			continue
		}
		if bctx, err := cmd.Before(ctx, cmd); err != nil {
			return ctx, cmd.handleExitCoder(ctx, err)
		} else if bctx != nil {
			ctx = bctx
		}
	}
	return ctx, nil
}
