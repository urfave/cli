---
tags:
  - v3
search:
  boost: 2
---

#### Alternate Names

You can set alternate (or short) names for flags by providing a list of strings for `Aliases`
e.g.

<!-- {
  "args": ["&#45;&#45;help"],
  "output": "&#45;&#45;lang string, &#45;l string.*language for the greeting.*default: \"english\""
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
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "lang",
				Aliases: []string{"l"},
				Value:   "english",
				Usage:   "language for the greeting",
			},
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```

That flag can then be set with `--lang spanish` or `-l spanish`. If both forms
are given in the same command invocation, the last value is used. Set
`OnlyOnce: true` on the flag to make giving it more than once an error.

#### Multiple Values per Single Flag

As noted in the basics for flag, the simple flags allow only one value per flag and only the last
entered value on command line will be returned to user on query. 

`urfave/cli` also supports multi-value flags called slice flags. These flags can take multiple values of same type. 
In addition they can be invoked multiple times on the command line and values will be appended to original value
of the flag and returned to the user as a slice

- `IntSliceFlag`
- `Int8SliceFlag`
- `Int16SliceFlag`
- `Int32SliceFlag`
- `Int64SliceFlag`
- `UintSliceFlag`
- `Uint8SliceFlag`
- `Uint16SliceFlag`
- `Uint32SliceFlag`
- `Uint64SliceFlag`
- `StringSliceFlag`
- `FloatSliceFlag`

<!-- {
  "args": ["&#45;&#45;greeting", "Hello", "&#45;&#45;greeting", "Hola"],
  "output": "Hello, Hola"
} -->
```go
package main

import (
	"fmt"
	"log"
	"os"
	"strings"
	"context"

	"github.com/urfave/cli/v3"
)

func main() {
	cmd := &cli.Command{
		Flags: []cli.Flag{
			&cli.StringSliceFlag{
				Name:  "greeting",
				Usage: "Pass multiple greetings",
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			fmt.Println(strings.Join(cmd.StringSlice("greeting"), `, `))
			return nil
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```

Multiple values need to be passed as separate, repeating flags, e.g. `--greeting Hello --greeting Hola`.

#### Count for bool flag

For bool flags you can specify the flag multiple times to get a count(e.g -v -v -v or -vvv)

> If you want to support the `-vvv` flag, you need to set `Command.UseShortOptionHandling`.

<!-- {
  "args": ["&#45;&#45;foo", "&#45;&#45;foo", "&#45;fff"],
  "output": "count 5"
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
	var count int

	cmd := &cli.Command{
		UseShortOptionHandling: true,
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:        "foo",
				Usage:       "foo greeting",
				Aliases:     []string{"f"},
				Config: cli.BoolConfig{
					Count: &count,
				},
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			fmt.Println("count", count)
			return nil
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```

#### Placeholder Values

Sometimes it's useful to specify a flag's value within the usage string itself.
Such placeholders are indicated with back quotes.

For example this:

<!-- {
  "args": ["&#45;&#45;help"],
  "output": "&#45;&#45;config FILE, &#45;c FILE"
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
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "config",
				Aliases: []string{"c"},
				Usage:   "Load configuration from `FILE`",
			},
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```

Will result in help output like:

```
--config FILE, -c FILE   Load configuration from FILE
```

Note that only the first placeholder is used. Subsequent back-quoted words will
be left as-is.


#### Ordering

Flags for the application and commands are shown in the order they are defined.
However, it's possible to sort them from outside this library by using `FlagsByName`
or `CommandsByName` with `sort`.

For example this:

<!-- {
  "args": ["&#45;&#45;help"],
  "output": ".*Load configuration from FILE\n.*Language for the greeting.*"
} -->
```go
package main

import (
	"log"
	"os"
	"sort"
	"context"

	"github.com/urfave/cli/v3"
)

func main() {
	cmd := &cli.Command{
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "lang",
				Aliases: []string{"l"},
				Value:   "english",
				Usage:   "Language for the greeting",
			},
			&cli.StringFlag{
				Name:    "config",
				Aliases: []string{"c"},
				Usage:   "Load configuration from `FILE`",
			},
		},
		Commands: []*cli.Command{
			{
				Name:    "complete",
				Aliases: []string{"c"},
				Usage:   "complete a task on the list",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return nil
				},
			},
			{
				Name:    "add",
				Aliases: []string{"a"},
				Usage:   "add a task to the list",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return nil
				},
			},
		},
	}

	sort.Sort(cli.FlagsByName(cmd.Flags))

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```

Will result in help output like:

```
--config FILE, -c FILE    Load configuration from FILE
--lang string, -l string  Language for the greeting (default: "english")
```

#### Required Flags

You can mark a flag as *required* by setting the `Required` field to `true`. If a user
does not provide a required flag, they will be shown an error message.

Take for example this app that requires the `lang` flag:

<!-- {
  "error": "Required flag \"lang\" not set"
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
	cmd := &cli.Command{
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:     "lang",
				Value:    "english",
				Usage:    "language for the greeting",
				Required: true,
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			output := "Hello"
			if cmd.String("lang") == "spanish" {
				output = "Hola"
			}
			fmt.Println(output)
			return nil
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```

If the command is run without the `lang` flag, the user will see the following message

```
Required flag "lang" not set
```

#### Deprecated Flags

You can mark a flag as *deprecated* by setting the `Deprecated` field to a message
explaining what to use instead. When a deprecated flag is set, either on the command
line or from one of its `Sources` such as an environment variable, a warning is
written to the root command's `ErrWriter` and the command continues to run.

A deprecated flag is still shown in help output. Set `Hidden: true` as well to hide it.

<!-- {
  "args": ["&#45;&#45;lang", "spanish"],
  "output": "Hola"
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
	cmd := &cli.Command{
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:       "lang",
				Value:      "english",
				Usage:      "language for the greeting",
				Deprecated: "use --language instead",
			},
			&cli.StringFlag{
				Name:  "language",
				Value: "english",
				Usage: "language for the greeting",
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			output := "Hello"
			if cmd.String("lang") == "spanish" || cmd.String("language") == "spanish" {
				output = "Hola"
			}
			fmt.Println(output)
			return nil
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```

If the command is run with `--lang spanish`, the user will see the following warning
before the output

```
Flag --lang has been deprecated, use --language instead
```

#### Flag Groups

You can make groups of flags that are mutually exclusive of each other.
This provides the ability to provide configuration options out of which
only one can be defined on the command line.

Take for example this app that looks up a user using one of multiple options:

<!-- {
  "error": "one of these flags needs to be provided: login, id"
} -->
```go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/urfave/cli/v3"
)

func main() {
	cmd := &cli.Command{
		Name: "authors",
		MutuallyExclusiveFlags: []cli.MutuallyExclusiveFlags{
			{
				Required: true,
				Flags: [][]cli.Flag{
					{
						&cli.StringFlag{
							Name:  "login",
							Usage: "the username of the user",
						},
					},
					{
						&cli.StringFlag{
							Name:  "id",
							Usage: "the user id (defaults to 'me' for current user)",
						},
					},
				},
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			u, err := getUser(ctx, cmd)
			if err != nil {
				return err
			}
			data, err := json.Marshal(u)
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}

type User struct {
	Id        string `json:"id"`
	Login     string `json:"login"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
}

// Mock function that returns a static user value.
// Would retrieve a user from an API or database with other functions.
func getUser(ctx context.Context, cmd *cli.Command) (User, error) {
	u := User{
		Id:        "abc123",
		Login:     "vwoolf@example.com",
		FirstName: "Virginia",
		LastName:  "Woolf",
	}
	if login := cmd.String("login"); login != "" {
		fmt.Printf("Getting user by login: %s\n", login)
		u.Login = login
	}
	if id := cmd.String("id"); id != "" {
		fmt.Printf("Getting user by id: %s\n", id)
		u.Id = id
	}
	return u, nil
}
```

You can also customize how the flags within a group are rendered in `--help`
output by setting `MutuallyExclusiveFlags.Stringer` to a `cli.FlagStringFunc`.
It's applied to every flag in the group that supports overriding its string
representation (i.e. implements `cli.StringerSetter`, which all `FlagBase`-based
flags do). The stringer's output must be unique per flag within the group,
since help rendering keys flags by their string representation.

If the command is run without either the `login` or `id` flag, the user will
see the following message

```
one of these flags needs to be provided: login, id
```


#### Default Values for help output

Sometimes it's useful to specify a flag's default help-text value within the
flag declaration. This can be useful if the default value for a flag is a
computed value. The default value can be set via the `DefaultText` struct field.

For example this:

<!-- {
  "args": ["&#45;&#45;help"],
  "output": "&#45;&#45;port int"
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
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:        "port",
				Usage:       "Use a randomized port",
				Value:       0,
				DefaultText: "random",
			},
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
```

Will result in help output like:

```
--port int  Use a randomized port (default: random)
```

To hide the default from help output entirely, set `HideDefault: true` on the flag. This suppresses both the `DefaultText` and the default `Value`, without changing the value the flag actually defaults to. This is useful when the default is a long path, a value derived from the environment, or anything else that would only add noise to the help output.

#### Flag Actions

Handlers can be registered per flag which are triggered after a flag has been processed. 
This can be used for a variety of purposes, one of which is flag validation

<!-- {
  "args": ["&#45;&#45;port","70000"],
  "error": "Flag port value 70000 out of range\\[0-65535\\]"
} -->
```go
package main

import (
	"log"
	"os"
	"fmt"
	"context"

	"github.com/urfave/cli/v3"
)

func main() {
	cmd := &cli.Command{
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:        "port",
				Usage:       "Use a randomized port",
				Value:       0,
				DefaultText: "random",
				Action: func(ctx context.Context, cmd *cli.Command, v int) error {
					if v >= 65536 {
						return fmt.Errorf("Flag port value %v out of range[0-65535]", v)
					}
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

Will result in help output like:

```
Flag port value 70000 out of range[0-65535]
```

A slice or map flag can be given more than once, and a persistent flag both before and after the name of a subcommand. Its `Validator` runs once, with all of these values, after the whole command line is parsed. It can therefore check the number of values or look for a required key. If it rejects them, the flag keeps none of them.

A value that the `Validator` rejects is not stored. The flag keeps its previous value, `IsSet` and `Count` do not change, and an `OnlyOnce` flag can still be set. A `GenericFlag` or `TextFlag` parses into your own object, which cannot always be restored. The object keeps the rejected value if it is a `GenericFlag` value that contains a map, a pointer or a slice with spare capacity, or a `TextFlag` value whose previous state has no text that it can read back.

#### Validating Default Values

A flag's `Validator` function is called when the flag is set, either on the command line or from a source such as an environment variable. It is not called with the flag's default `Value`, so an invalid default is used without an error when the flag is not set.

Set `ValidateDefaults: true` alongside `Validator` to validate the default `Value` too. The check runs before command-line parsing, so an invalid default makes the command fail even when the user supplies a valid value or only asks for `--help`. Only enable it when the default is expected to satisfy the same rules as a user-supplied value. A flag without a `Value` is checked with the zero value of its type.
