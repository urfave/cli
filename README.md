# Welcome to urfave/cli

[![Go Reference][goreference_badge]][goreference_link]
[![Go Report Card][goreportcard_badge]][goreportcard_link]
[![codecov][codecov_badge]][codecov_link]
[![CI][ci_badge]][ci_link]

urfave/cli is a **declarative**, simple, fast, and fun package for building
command line tools in Go featuring:

- commands and subcommands with alias and prefix match support
- flexible and permissive help system
- dynamic shell completion for `bash`, `zsh`, `fish`, and `powershell`
- no dependencies except Go standard library
- input flags for simple types, slices of simple types, time, duration, and
  others
- compound short flag support (`-a` `-b` `-c` can be shortened to `-abc`)
- documentation generation in `man` and Markdown (supported via the
  [`urfave/cli-docs`][urfave/cli-docs] module)
- input lookup from:
  - environment variables
  - plain text files
  - structured file formats (supported via the
    [`urfave/cli-altsrc`][urfave/cli-altsrc] module)

## Documentation

See the hosted documentation website at <https://cli.urfave.org>. Contents of
this website are built from the [`./docs`](./docs) directory.

## Build tags

You can use the following build tags:

### `urfave_cli_no_template`

When set, the default help and fish completion are rendered without using
`text/template`, which makes the Go linker disable dead code elimination (see
[Binary Size](https://cli.urfave.org/v3/binary-size/#urfave_cli_no_template)).
The output is the same, but help templates can not be customized:

- `RootCommandHelpTemplate`, `CommandHelpTemplate`, `SubcommandHelpTemplate`
  and `FishCompletionTemplate` are constants;
- if the default help printer is used with a custom template (such as
  `CustomRootCommandHelpTemplate` or `CustomHelpTemplate`), it panics;
- custom template functions other than `wrap` and `wrapAt` are ignored.

Replacing `cli.HelpPrinter` works as usual, except it receives `"root"`,
`"command"` or `"subcommand"` as `templ` instead of the default template text
(a custom template is passed as is).

### `urfave_cli_no_completion`

When set, the built-in shell completion is not compiled in, which makes the
binary smaller (see
[Binary Size](https://cli.urfave.org/v3/binary-size/#urfave_cli_no_completion)):

- the `completion` command and the shell completion scripts it prints are not
  available, so `EnableShellCompletion` does not add the command, and
  `ConfigureShellCompletionCommand` is not called;
- `ShellComplete` of a command is not set by default.

A completion request is still recognized when `EnableShellCompletion` is set,
and is handled by `ShellComplete` if the application sets it (either to its
own function or to `cli.DefaultCompleteWithFlags`). Otherwise, nothing is
suggested.

Note that:

- `ShellComplete` of a command stays nil unless the application sets it, so
  the code calling it (such as a custom `ShellComplete` which calls the one of
  the parent or root command) has to check it for nil first;
- `ToFishCompletion` is still available. Unless `urfave_cli_no_template` is
  also set, it stays in the binary even if the application never calls it.

## Support

Check the [Q&A discussions]. If you don't find answer to your question, [create
a new discussion].

If you found a bug or have a feature request, [create a new issue].

Please keep in mind that this project is run by unpaid volunteers.

### License

See [`LICENSE`](./LICENSE).

[ci_badge]: https://github.com/urfave/cli/actions/workflows/ci.yaml/badge.svg
[ci_link]: https://github.com/urfave/cli/actions/workflows/ci.yaml
[goreference_badge]: https://pkg.go.dev/badge/github.com/urfave/cli/v3.svg
[goreference_link]: https://pkg.go.dev/github.com/urfave/cli/v3
[goreportcard_badge]: https://goreportcard.com/badge/github.com/urfave/cli/v3
[goreportcard_link]: https://goreportcard.com/report/github.com/urfave/cli/v3
[codecov_badge]: https://codecov.io/gh/urfave/cli/branch/main/graph/badge.svg?token=t9YGWLh05g
[codecov_link]: https://codecov.io/gh/urfave/cli
[Q&A discussions]: https://github.com/urfave/cli/discussions/categories/q-a
[create a new discussion]: https://github.com/urfave/cli/discussions/new?category=q-a
[urfave/cli-docs]: https://github.com/urfave/cli-docs
[urfave/cli-altsrc]: https://github.com/urfave/cli-altsrc
[create a new issue]: https://github.com/urfave/cli/issues/new/choose
