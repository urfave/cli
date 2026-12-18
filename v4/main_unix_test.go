//go:build unix

package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// TestMainDiesFromSignal checks that a program interrupted while its action
// runs ends by the signal itself, not by an exit code. Shells tell the two
// apart: bash keeps running a loop when a command exits normally after Ctrl-C,
// and stops it only when the command was killed by SIGINT.
func TestMainDiesFromSignal(t *testing.T) {
	if os.Getenv("URFAVE_CLI_TEST_MAIN") == "1" {
		Main(context.Background(), &Command{
			Name:    "sleeper",
			MaxArgs: -1,
			Action: func(ctx context.Context, cmd *Command) error {
				fmt.Fprintln(cmd.Out(), "ready")
				<-ctx.Done()
				return ctx.Err()
			},
		})
		return
	}

	tests := []struct {
		name string
		sig  syscall.Signal
	}{
		{"interrupt", syscall.SIGINT},
		{"terminate", syscall.SIGTERM},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			child := exec.Command(os.Args[0], "-test.run=^TestMainDiesFromSignal$")
			child.Env = append(os.Environ(), "URFAVE_CLI_TEST_MAIN=1")
			out, err := child.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || line != "ready\n" {
				t.Fatalf("child did not start: %q, %v", line, err)
			}
			if err := child.Process.Signal(tt.sig); err != nil {
				t.Fatal(err)
			}
			_ = child.Wait()

			ws := child.ProcessState.Sys().(syscall.WaitStatus)
			if !ws.Signaled() || ws.Signal() != tt.sig {
				t.Errorf("child ended with %v, want it killed by %v", child.ProcessState, tt.sig)
			}
		})
	}
}
