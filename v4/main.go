package cli

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
)

// InterruptedCode is the exit code after SIGINT, following the shell
// convention of 128 plus the signal number. On Unix, Main ends the process
// with the signal itself instead, and the shell reports this code.
const InterruptedCode = 130

// Main runs cmd with os.Args and exits the process. The context passed to the
// action is cancelled on the first SIGINT or SIGTERM; a second one kills the
// process with the default handler.
//
// After an interrupt, Main reports any error the action returned and then, on
// Unix, ends the process with the same signal. A shell can then tell that the
// user interrupted the program: bash stops a loop or script only when the
// command it waits on was killed by SIGINT, not when it exited with 130.
func Main(ctx context.Context, cmd *Command) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	runCtx, cancel := context.WithCancel(ctx)
	received := make(chan os.Signal, 1)
	go func() {
		sig := <-sigs
		signal.Stop(sigs) // a second signal gets the default handler
		received <- sig
		cancel()
	}()

	err := cmd.Run(runCtx, os.Args)
	signal.Stop(sigs)
	cancel()

	select {
	case sig := <-received:
		if err != nil && !errors.Is(err, context.Canceled) {
			Handle(cmd, err)
		}
		exitBySignal(sig)
	default:
	}
	os.Exit(Handle(cmd, err))
}
