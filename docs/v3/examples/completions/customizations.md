---
tags:
  - v3
search:
  boost: 2
---

If default completion isn't sufficient additional customizations are available 

- custom auto-completion
- customizing completion command

#### Custom auto-completion
<!-- {
  "args": ["complete", "&#45;&#45;generate&#45;shell&#45;completion"],
  "output": "laundry"
} -->
```go
package main

import (
	"fmt"
	"log"
	"os"
	"context"

	"github.com/urfave/cli/v3"
)

func main() {
	tasks := []string{"cook", "clean", "laundry", "eat", "sleep", "code"}

	cmd := &cli.Command{
		EnableShellCompletion: true,
		Commands: []*cli.Command{
			{
				Name:    "complete",
				Aliases: []string{"c"},
				Usage:   "complete a task on the list",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					fmt.Println("completed task: ", cmd.Args().First())
					return nil
				},
				ShellComplete: func(ctx context.Context, cmd *cli.Command) {
					// This will complete if no args are passed
					if cmd.NArg() > 0 {
						return
					}
					for _, t := range tasks {
						fmt.Println(t)
					}
				},
			},
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```
![](../../images/custom-bash-autocomplete.gif)

#### Customize a completion command

By default, a completion command is hidden, meaning the command isn't included in the help message.
You can customize it by setting root Command's `ConfigureShellCompletionCommand`.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/urfave/cli/v3"
)

func main() {
	cmd := &cli.Command{
		Name: "greet",
		// EnableShellCompletion is unnecessary
		ConfigureShellCompletionCommand: func(cmd *cli.Command) { // cmd is a completion command
			cmd.Hidden = false // Make a completion command public
			cmd.Usage = "..." // Customize Usage
			cmd.Description = "..." // Customize Description
		},
		Commands: []*cli.Command{
			{
				Name:  "hello",
				Usage: "Say hello",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					fmt.Println("Hello")
					return nil
				},
			},
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```

You can also rename the completion subcommand from its default (`completion`) by
setting `ShellCompletionCommandName` on the root `Command` (when either
`EnableShellCompletion: true` or `ConfigureShellCompletionCommand != nil` is
set). This also updates the setup examples in the completion command's
`Description`:

<!-- {
  "args": ["complete", "&#45;&#45;help"],
  "output": "source .*greet complete bash"
} -->
```go
package main

import (
	"context"
	"log"
	"os"

	"github.com/urfave/cli/v3"
)

func main() {
	cmd := &cli.Command{
		Name:                       "greet",
		EnableShellCompletion:      true,
		ShellCompletionCommandName: "complete",
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```

If you rename `cmd.Name` inside `ConfigureShellCompletionCommand` instead, note
that the callback runs after `Description` is built, so you should also update
`cmd.Description` there.

#### Completion flag

When `EnableShellCompletion` is `true` on the root `Command`, passing the hidden
`--generate-shell-completion` flag prints completion candidates for the current
arguments instead of running the command action.

Unlike `cli.HelpFlag` and `cli.VersionFlag`, `--generate-shell-completion` is
fixed in v3 (hardcoded in completion detection, fish completion generation, and
all four embedded shell completion scripts), and `cli.GenerateShellCompletionFlag`
is not used to detect completion requests:

<!-- {
  "args": ["&#45;&#45;generate&#45;shell&#45;completion"],
  "output": "wat\nhelp:Shows a list of commands or help for one command\n"
} -->
```go
package main

import (
	"log"
	"os"
	"context"

	"github.com/urfave/cli/v3"
)

func main() {
	cmd := &cli.Command{
		EnableShellCompletion: true,
		Commands: []*cli.Command{
			{
				Name: "wat",
			},
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```
