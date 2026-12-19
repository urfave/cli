//go:build unix

package cli

import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

// exitBySignal ends the process with sig, as if it had never been caught, so
// the parent sees a signalled child. If the signal does not end the process,
// it exits 128 plus the signal number, the code a shell would report.
func exitBySignal(sig os.Signal) {
	s, ok := sig.(syscall.Signal)
	if !ok {
		os.Exit(InterruptedCode)
	}
	signal.Reset(s)
	_ = syscall.Kill(syscall.Getpid(), s)
	time.Sleep(time.Second)
	os.Exit(128 + int(s))
}
