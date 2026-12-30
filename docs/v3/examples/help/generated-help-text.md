---
tags:
  - v3
search:
  boost: 2
---

The default help flag (`-h/--help`) is defined as `cli.HelpFlag` and is checked
by the cli internals in order to print generated help text for the app, command,
or subcommand, and break execution.

#### Customization

All of the help text generation may be customized, and at multiple levels. The templates
are exposed as variables `RootCommandHelpTemplate`, `CommandHelpTemplate`, and
`SubcommandHelpTemplate` which may be reassigned or augmented, and full override is
possible by assigning a compatible func to the `cli.HelpPrinter` variable, e.g.:

The flag lists can be customized separately with `VisibleFlagTemplate`,
`VisiblePersistentFlagTemplate`, and `VisibleFlagCategoryTemplate`. Each is
executed with the `*cli.Command` being rendered, so a template can read
`.Names` and `.GetUsage` from the flags it ranges over.

<!-- {
  "output": "Ha HA.  I pwnd the help!!1"
} -->
```go
package main

import (
	"fmt"
	"io"
	"os"
	"context"

	"github.com/urfave/cli/v3"
)

func main() {
	// EXAMPLE: Append to an existing template
	cli.RootCommandHelpTemplate = fmt.Sprintf(`%s

WEBSITE: http://awesometown.example.com

SUPPORT: support@awesometown.example.com

`, cli.RootCommandHelpTemplate)

	// EXAMPLE: Override a template
	cli.RootCommandHelpTemplate = `NAME:
   {{.Name}} - {{.Usage}}
USAGE:
   {{.FullName}} {{if .VisibleFlags}}[global options]{{end}}{{if .Commands}} command [command options]{{end}} {{if .ArgsUsage}}{{.ArgsUsage}}{{else}}[arguments...]{{end}}
   {{if len .Authors}}
AUTHOR:
   {{range .Authors}}{{ . }}{{end}}
   {{end}}{{if .Commands}}
COMMANDS:
{{range .Commands}}{{if not .HideHelp}}   {{join .Names ", "}}{{ "\t"}}{{.Usage}}{{ "\n" }}{{end}}{{end}}{{end}}{{if .VisibleFlags}}
GLOBAL OPTIONS:
   {{range .VisibleFlags}}{{.}}
   {{end}}{{end}}{{if .Copyright }}
COPYRIGHT:
   {{.Copyright}}
   {{end}}{{if .Version}}
VERSION:
   {{.Version}}
   {{end}}
`

	// EXAMPLE: Replace the `HelpPrinter` func
	cli.HelpPrinter = func(w io.Writer, templ string, data any) {
		fmt.Println("Ha HA.  I pwnd the help!!1")
	}

	(&cli.Command{}).Run(context.Background(), os.Args)
}
```

The default flag may be customized to something other than `-h/--help` by
setting `cli.HelpFlag`, e.g.:

<!-- {
  "args": ["&#45;&#45halp"],
  "output": "haaaaalp.*HALP"
} -->
```go
package main

import (
	"os"
	"context"

	"github.com/urfave/cli/v3"
)

func main() {
	cli.HelpFlag = &cli.BoolFlag{
		Name:    "haaaaalp",
		Aliases: []string{"halp"},
		Usage:   "HALP",
		Sources: cli.EnvVars("SHOW_HALP", "HALPPLZ"),
	}

	(&cli.Command{}).Run(context.Background(), os.Args)
}
```

#### Formatting a repeatable flag

For a repeatable flag such as a `StringSliceFlag`, the default help repeats the
names in brackets to show that you can pass the flag more than once. For example,
`--interface string, -i string [ --interface string, -i string ]` means you can
pass `--interface eth0 -i eth1`.

To show the names just once, use `SetStringer` on that flag. This changes its
help text without restricting how often you can pass it or changing other flags.
The tab separates the names from the usage text for alignment.

<!-- {
  "args": ["&#45;&#45;help"],
  "output": "&#45;&#45;interface value, &#45;i value[[:space:]]+Select active interface to use"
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
	interfaces := &cli.StringSliceFlag{
		Name:    "interface",
		Aliases: []string{"i"},
		Usage:   "Select active interface to use",
	}
	interfaces.SetStringer(func(f cli.Flag) string {
		return cli.FlagNamePrefixer(f.Names(), "value") + "\t" + interfaces.Usage
	})

	cmd := &cli.Command{Flags: []cli.Flag{interfaces}}
	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```
