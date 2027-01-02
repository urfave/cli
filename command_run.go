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
	"unicode/utf8"
)

type (
	helpShownKey struct{}
	runStateKey  struct{}
)

func (cmd *Command) parseArgsFromStdin() ([]string, error) {
	type state int
	const (
		stateSearchForToken  state = -1
		stateSearchForString state = 0
	)

	st := stateSearchForToken
	var token strings.Builder
	// quoted records that the current token has a quoted part. This keeps
	// empty quoted arguments and distinguishes a quoted "--" from the terminator.
	quoted := false
	args := []string{}

	breader := bufio.NewReader(cmd.Reader)

outer:
	for {
		ch, size, err := breader.ReadRune()
		if err == io.EOF {
			switch st {
			case stateSearchForToken:
				if value := token.String(); quoted || (value != "" && value != "--") {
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
		if ch == utf8.RuneError && size == 1 {
			// Preserve the original byte just consumed by ReadRune. With no
			// intervening read, it can be unread and read back from the buffer.
			_ = breader.UnreadRune()
			b, _ := breader.ReadByte()
			token.WriteByte(b)
			continue
		}
		switch st {
		case stateSearchForToken:
			if unicode.IsSpace(ch) {
				if token.Len() > 0 || quoted {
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

// runState is the state of one call of Run.
type runState struct {
	args     []string
	outer    *runState    // the call whose action made this one, or nil
	given    []*givenFlag // the flags whose Validator has not run yet
	counters []runCounter
}

// Run is the entry point to the command graph. The positional
// arguments are parsed according to the Flag and Command
// definitions and the matching Action functions are run.
func (cmd *Command) Run(ctx context.Context, osArgs []string) (deferErr error) {
	outer, _ := ctx.Value(runStateKey{}).(*runState)
	r := &runState{args: osArgs, outer: outer}
	r.startCounters(cmd)
	defer r.stopCounters(cmd)
	_, deferErr = cmd.run(context.WithValue(ctx, runStateKey{}, r), osArgs)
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

// run runs cmd with its arguments, which start with its name. It returns the
// context that After gets: the one that the innermost command ended with.
func (cmd *Command) run(ctx context.Context, osArgs []string) (_ context.Context, deferErr error) {
	tracef("running with arguments %[1]q (cmd=%[2]q)", osArgs, cmd.Name)
	cmd.current = ctx.Value(runStateKey{}).(*runState)

	ctx, args, err := cmd.prepare(ctx, osArgs)
	if err != nil {
		return ctx, err
	}

	runsAfter := false
	// ctx is the variable, so that After gets its last value.
	defer func() {
		// An error, or a flag that asks for help, can end the run before the
		// Validators have seen every value.
		_, _ = cmd.current.validateGiven()
		if runsAfter {
			deferErr = cmd.runAfter(ctx, deferErr)
		}
	}()

	p := parser{cmd: cmd, rest: args, args: []string{}}
	cmd.initAppliedFlags()
	if cmd.SkipFlagParsing {
		p.keepRest()
	} else {
		err = p.parse()
	}
	cmd.parsedArgs = &stringSliceArgs{p.args}
	cmd.lastArgIsValue = p.lastIsValue

	if cmd.completing() {
		return cmd.complete(ctx, &p)
	}
	if err != nil {
		_, _ = cmd.current.validateGiven() // OnUsageError can read the flags
		// "app --help --undefined" asks for help, so show it and no error.
		if cmd.checkHelp() {
			ctx = context.WithValue(ctx, helpShownKey{}, true)
			cmd.showUsage(ctx)
			return ctx, nil
		}
		return ctx, cmd.handleUsageError(ctx, err)
	}

	if ctx, shown, err := cmd.showHelpOrVersion(ctx); shown || err != nil {
		return ctx, err
	}

	if err := cmd.rereadParentSources(); err != nil {
		return ctx, err
	}
	if err := cmd.readSources(cmd.allFlags()...); err != nil {
		return ctx, err
	}

	subCmd, err := cmd.selectSubcommand(&p)
	if subCmd == nil {
		// No other command can give a flag one more value.
		if giver, invalid := cmd.current.validateGiven(); err == nil && invalid != nil {
			return ctx, giver.handleUsageError(ctx, invalid)
		}
	}
	runsAfter = cmd.After != nil
	if err != nil {
		return ctx, cmd.handleExitCoder(ctx, err)
	}
	if subCmd != nil {
		tracef("running sub-command %[1]q with arguments %[2]q (cmd=%[3]q)", subCmd.Name, cmd.Args(), cmd.Name)
		ctx, err = subCmd.run(ctx, cmd.Args().Slice())
	} else {
		ctx, err = cmd.execute(ctx)
	}

	if err == nil {
		tracef("returning deferErr (cmd=%[1]q) %[2]v", cmd.Name, err)
	} else {
		tracef("returning deferErr (cmd=%[1]q) %[2]q", cmd.Name, err)
	}
	return ctx, err
}

// prepare sets up cmd, and the whole graph if cmd is its root, and resets the
// state of the last run. It returns the arguments to parse.
func (cmd *Command) prepare(ctx context.Context, osArgs []string) (context.Context, []string, error) {
	running, isNested := ctx.Value(commandContextKey).(*Command)
	if !isNested && cmd.parent != nil && !slices.Contains(cmd.parent.Commands, cmd) {
		// An action ran cmd with its context before. This run is not part of
		// that one.
		cmd.parent = nil
	}

	cmd.setupDefaults(osArgs)

	if cmd.StopOnNthArg != nil && *cmd.StopOnNthArg < 0 {
		return ctx, nil, fmt.Errorf("StopOnNthArg must be non-negative, got %d", *cmd.StopOnNthArg)
	}

	// An action can pass its context on to run its own command or an ancestor
	// again, as in cmd.Root().Run(ctx, args). That command keeps the parent it
	// has, since a link to the running command would close a loop.
	if isNested && !slices.Contains(running.Lineage(), cmd) {
		cmd.parent = running
	}
	isRoot := cmd.parent == nil

	var stdinArgs []string
	if isRoot {
		osArgs = cmd.takeCompletionFlag(osArgs)
		tracef("setting cmd.shellCompletion=%[1]v (cmd=%[2]q)", cmd.shellCompletion, cmd.Name)

		// A completion request is about the words on the command line. Its
		// stdin is the user's terminal, so reading it would block the shell.
		// So would reading it for the completion command, which a shell runs
		// when it starts, as in "source <(app completion bash)".
		if cmd.ReadArgsFromStdin && !cmd.shellCompletion && !cmd.runsCompletionCommand(osArgs) {
			var err error
			stdinArgs, err = cmd.parseArgsFromStdin()
			if err != nil {
				return ctx, nil, err
			}
		}
	}

	ctx = context.WithValue(ctx, commandContextKey, cmd)

	if isRoot {
		cmd.setupCommandGraph()
		cmd.restoreFlagValues(running)
		if err := cmd.Walk((*Command).checkDuplicateFlagNames); err != nil {
			return ctx, nil, err
		}
	}

	for _, f := range cmd.allFlags() {
		// An ancestor that shares the flag has set it up and may have set it.
		if isPersistent(f) && cmd.parent.definesFlag(f) {
			continue
		}
		if err := f.PreParse(); err != nil {
			return ctx, nil, err
		}
	}

	// Skip the program name before appending stdin. Tail returns a copy,
	// so the append can't change the caller's slice.
	args := (&stringSliceArgs{osArgs}).Tail()
	return ctx, append(args, stdinArgs...), nil
}

// restoreFlagValues undoes what the last run changed in the objects that flags
// parse into. Flags of different commands can share one, such as a
// *slog.LevelVar, so this happens before any command parses its arguments, and
// for commands that won't run this time too. If an action started this run, the
// flags of the commands that are running are still in use, and another command
// can have the same ones.
func (cmd *Command) restoreFlagValues(running *Command) {
	// A subcommand saves the value after its parent parsed, so undo that first.
	for _, sub := range slices.Backward(cmd.Commands) {
		sub.restoreFlagValues(running)
	}
	for _, f := range slices.Backward(cmd.allFlags()) {
		if rf, ok := f.(restorableFlag); ok && !running.definesFlag(f) {
			rf.restoreValue()
		}
	}
}

// readSources gives the flags that the command line did not set their value
// from Sources, and records the ones that get one as set. Completion ignores a
// value that does not parse, like one on the command line.
func (cmd *Command) readSources(flags ...Flag) error {
	for _, f := range flags {
		// Not before the loop: if an earlier flag fails, this one keeps what a
		// command that shares it has set, and help shows that.
		cmd.useSeparators(f)
		wasSet := f.IsSet()
		if err := f.PostParse(); err != nil && !cmd.completing() {
			return err
		}
		if !wasSet && f.IsSet() {
			cmd.setFlags[f] = struct{}{}
		}
	}
	return nil
}

// rereadParentSources reads the Sources of the flags of cmd's ancestors again if
// the arguments of cmd set a persistent flag. The ancestors read them before cmd
// parsed its arguments, but a source can depend on that flag, as one that reads
// the config file named by --config does. It returns the first error, after
// reading all of them. Completion ignores errors, as in readSources.
func (cmd *Command) rereadParentSources() error {
	setsParentFlag := false
	for f := range cmd.setFlags {
		if isPersistent(f) && cmd.parent.definesFlag(f) {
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
			if !ok || isPersistent(f) && pCmd.parent.definesFlag(f) {
				continue
			}
			reset, err := sf.resetSource()
			if !reset {
				continue
			}
			delete(pCmd.setFlags, f)
			if err == nil {
				err = pCmd.readSources(f)
			}
			firstErr = cmp.Or(firstErr, err)
		}
	}
	if cmd.completing() {
		return nil
	}
	return firstErr
}

// showHelpOrVersion shows what the help or version flag asks for, if one does.
func (cmd *Command) showHelpOrVersion(ctx context.Context) (_ context.Context, shown bool, _ error) {
	// Both are checked before the Sources of every flag are read, so read
	// theirs now, unless this command was already given --help or --version:
	// that wins over any source, even one that fails to parse.
	if !cmd.checkHelp() && !cmd.checkVersion() {
		for _, f := range []Flag{cmd.resolveHelpFlag(), cmd.versionFlag} {
			if !hasFlag(cmd.appliedFlags, f) || f.IsSet() {
				continue
			}
			if err := cmd.readSources(f); err != nil {
				return ctx, false, err
			}
		}
	}

	if cmd.checkHelp() {
		ctx = context.WithValue(ctx, helpShownKey{}, true)
		return ctx, true, cmd.showRequestedHelp(ctx, true)
	}
	if cmd.checkVersion() {
		ShowVersion(cmd)
		return ctx, true, nil
	}
	return ctx, false, nil
}

// selectSubcommand returns the subcommand that the arguments select, or nil if
// cmd itself has to run. If it is the default command, its name becomes the
// first argument.
func (cmd *Command) selectSubcommand(p *parser) (*Command, error) {
	hasArgs := cmd.parsedArgs.Present()
	if hasArgs {
		if subCmd, err := p.firstCommand(cmd.parsedArgs.First()); subCmd != nil || err != nil {
			return subCmd, err
		}
	}
	if cmd.DefaultCommand == "" {
		return nil, nil
	}

	subCmd := cmd.Command(cmd.DefaultCommand)
	if hasArgs && subCmd != nil {
		cmd.parsedArgs = &stringSliceArgs{append([]string{cmd.DefaultCommand}, cmd.parsedArgs.Slice()...)}
	}
	return subCmd, nil
}

// execute runs cmd, the innermost command: the checks of the command line, the
// callbacks of its lineage from the root down, and its action.
func (cmd *Command) execute(ctx context.Context) (context.Context, error) {
	// Only the innermost command checks the mutually exclusive flags of its
	// ancestors: a subcommand parses the inherited flags that follow its name,
	// so an ancestor that checked its group before dispatching would not see
	// them.
	if err := cmd.checkFlagGroups(); err != nil {
		return ctx, cmd.handleUsageError(ctx, err)
	}

	cmdChain := commandChain(cmd)
	printDeprecationWarnings(cmdChain)

	if validator := cmd.argValidator(); validator != nil && !cmd.isBuiltin() {
		if err := validator(ctx, cmd); err != nil {
			return ctx, cmd.handleExitCoder(ctx, err)
		}
	}

	ctx, err := runBefore(ctx, cmdChain)
	if err != nil {
		return ctx, err
	}

	// Flag actions take a context, so they run after Before.
	for _, c := range cmdChain {
		if err := c.runFlagActions(ctx); err != nil {
			return ctx, c.handleExitCoder(ctx, err)
		}
	}

	// Before and the flag actions can still set a required flag.
	if err := cmd.checkRequiredFlags(); err != nil {
		return ctx, cmd.handleUsageError(ctx, err)
	}
	if err := cmd.checkRequiredArguments(); err != nil {
		return ctx, cmd.handleUsageError(ctx, err)
	}

	if err := cmd.parseArguments(); err != nil {
		// A value that does not parse prints nothing by itself.
		if _, missing := err.(*errRequired); !missing && cmd.onUsageError() == nil {
			return ctx, cmd.handleExitCoder(ctx, err)
		}
		return ctx, cmd.handleUsageError(ctx, err)
	}

	return ctx, cmd.handleExitCoder(ctx, cmd.Action(ctx, cmd))
}

// parseArguments gives Arguments their values. The arguments that are left
// over are what Args returns from then on.
func (cmd *Command) parseArguments() error {
	if len(cmd.Arguments) == 0 {
		return nil
	}
	rargs := cmd.Args().Slice()
	for i, arg := range cmd.Arguments {
		// An argument stores its parsed values, and all commands share
		// the one in AnyArguments, so parse into a copy of it.
		if a, ok := arg.(*StringArgs); ok && len(AnyArguments) > 0 && a == AnyArguments[0] {
			arg = new(*a)
			cmd.Arguments = slices.Clone(cmd.Arguments)
			cmd.Arguments[i] = arg
		}
		var err error
		if rargs, err = arg.Parse(rargs); err != nil {
			return err
		}
	}
	cmd.parsedArgs = &stringSliceArgs{v: rargs}
	return nil
}

// runAfter runs After, unless a flag asked for help, and adds its error to err.
func (cmd *Command) runAfter(ctx context.Context, err error) error {
	if ctx.Value(helpShownKey{}) != nil {
		return err
	}
	afterErr := cmd.handleExitCoder(ctx, cmd.After(ctx, cmd))
	if err != nil && afterErr != nil {
		return newMultiError(err, afterErr)
	}
	return cmp.Or(err, afterErr)
}

// handleUsageError is where every mistake on the command line ends up. It
// passes err to the nearest OnUsageError, or prints it with the help of cmd.
func (cmd *Command) handleUsageError(ctx context.Context, err error) error {
	if onUsageError := cmd.onUsageError(); onUsageError != nil {
		err = onUsageError(ctx, cmd, err, cmd.parent != nil)
		return cmd.handleExitCoder(ctx, err)
	}
	fmt.Fprintf(cmd.Root().ErrWriter, "Incorrect Usage: %s\n\n", err.Error())
	if suggestion := cmd.flagSuggestion(err); suggestion != "" {
		fmt.Fprint(cmd.Root().ErrWriter, suggestion)
	}
	if !cmd.hideHelp() {
		cmd.showUsage(ctx)
	}
	return err
}

// showUsage prints the help of cmd after a mistake on the command line.
func (cmd *Command) showUsage(ctx context.Context) {
	if err := cmd.showHelp(ctx); err != nil {
		_ = ShowSubcommandHelp(cmd)
	}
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
