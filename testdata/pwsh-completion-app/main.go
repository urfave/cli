// Command pwsh-completion-app is the app that TestCompletionPowershell
// completes in PowerShell.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/urfave/cli/v3"
)

func main() {
	cmd := &cli.Command{
		Name:                  "myapp",
		EnableShellCompletion: true,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "name", Usage: "the name"},
			&cli.IntFlag{Name: "number", Usage: "a number"},
			&cli.BoolFlag{Name: "verbose", Usage: "be loud"},
		},
		Commands: []*cli.Command{
			{Name: "add", Usage: "add a thing"},
			{Name: "db:migrate", Usage: "run migrations"},
			{Name: "quiet", Usage: " \nsecond line"},
			{Name: "status", Usage: "show status"},
			{
				Name:  "items",
				Usage: "list items",
				ShellComplete: func(_ context.Context, cmd *cli.Command) {
					_, _ = fmt.Fprintln(os.Stderr, "completion warning")
					_, _ = fmt.Fprint(cmd.Root().Writer, "\n   \n:orphan\nalpha:\nbeta:   \ngamma:third\n")
				},
			},
			{
				Name:  "sync",
				Usage: "sync it",
				// Suggests the arguments it got, to show how the script passes them.
				ShellComplete: func(_ context.Context, cmd *cli.Command) {
					_, _ = fmt.Fprintln(cmd.Root().Writer, "args="+strings.Join(cmd.Args().Slice(), ","))
				},
			},
		},
	}
	_ = cmd.Run(context.Background(), os.Args)
}
