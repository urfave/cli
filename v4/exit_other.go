//go:build !unix

package cli

import "os"

// exitBySignal exits with InterruptedCode. Outside Unix a process cannot end
// itself with a signal the way a shell expects.
func exitBySignal(os.Signal) {
	os.Exit(InterruptedCode)
}
