//go:build urfave_cli_no_template

package cli

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"text/tabwriter"
)

// With urfave_cli_no_template tag, templates are not used, and these are
// only used to tell which help is requested.
const (
	// RootCommandHelpTemplate identifies the help for the root command.
	RootCommandHelpTemplate = "root"
	// CommandHelpTemplate identifies the help for a command.
	CommandHelpTemplate = "command"
	// SubcommandHelpTemplate identifies the help for a command with subcommands.
	SubcommandHelpTemplate = "subcommand"
	// FishCompletionTemplate is not used.
	FishCompletionTemplate = "fish"
)

var errNoTemplate = errors.New("custom templates are not supported when built with urfave_cli_no_template tag")

// DefaultPrintHelpCustom is the default implementation of HelpPrinterCustom.
//
// The customFuncs map will be combined with a default template.FuncMap to
// allow using arbitrary functions in template rendering.
//
// When built with the urfave_cli_no_template tag, text/template is not used
// (as it disables linker's dead code elimination), and the help is rendered
// directly. In this mode, only the default templates are supported (it panics
// otherwise), and the only custom functions used are "wrap" and "wrapAt".
func DefaultPrintHelpCustom(out io.Writer, templ string, data any, customFuncs map[string]any) {
	cmd, ok := data.(*Command)
	if !ok {
		panic(errNoTemplate)
	}

	h := helpRenderer{cmd: cmd}
	if h.wrap, ok = wrapFunc(customFuncs).(func(string, int) string); !ok {
		h.wrap = wrapFunc(nil).(func(string, int) string)
	}

	switch templ {
	case RootCommandHelpTemplate:
		h.root()
	case CommandHelpTemplate:
		h.command()
	case SubcommandHelpTemplate:
		h.subcommand()
	default:
		panic(fmt.Errorf("command %q: %w", cmd.FullName(), errNoTemplate))
	}

	w := tabwriter.NewWriter(out, 1, 8, 2, ' ', 0)
	_, err := io.WriteString(w, h.String())
	handleTemplateError(err)
	_ = w.Flush()
}

// helpRenderer renders the default help templates (see template.go and
// help_template.go) without using text/template.
type helpRenderer struct {
	strings.Builder
	cmd  *Command
	wrap func(string, int) string
}

func (h *helpRenderer) root() {
	c := h.cmd
	h.usage(" [global options]", " [arguments...]")
	if c.Version != "" && !c.HideVersion {
		h.WriteString("\n\nVERSION:\n   " + c.Version)
	}
	h.description()
	h.authors()
	h.commands()
	h.flags("GLOBAL OPTIONS:")
	if c.Copyright != "" {
		h.WriteString("\n\nCOPYRIGHT:\n   " + h.wrap(c.Copyright, 3))
	}
	h.WriteString("\n")
}

func (h *helpRenderer) command() {
	// argsTemplate
	var arguments strings.Builder
	for _, arg := range h.cmd.Arguments {
		arguments.WriteString(" " + arg.Usage())
	}
	h.usage(" [options]", arguments.String())
	h.category()
	h.description()
	h.flags("OPTIONS:")
	h.persistentFlags()
	h.WriteString("\n")
}

func (h *helpRenderer) subcommand() {
	h.usage("", " [arguments...]")
	h.category()
	h.description()
	h.commands()
	h.flags("OPTIONS:")
	h.persistentFlags()
	h.WriteString("\n")
}

// usage renders the sections NAME and USAGE. options and arguments say that the
// command has some.
func (h *helpRenderer) usage(options, arguments string) {
	c := h.cmd
	name := c.FullName()
	h.WriteString("NAME:\n   " + h.wrap(name, 3))
	if c.Usage != "" {
		h.WriteString(" - " + h.wrap(c.Usage, offset(name, 6)))
	}

	h.WriteString("\n\nUSAGE:\n   ")
	if c.UsageText != "" {
		h.WriteString(h.wrap(c.UsageText, 3))
		return
	}
	h.WriteString(name)
	if len(c.VisibleFlags()) > 0 {
		h.WriteString(options)
	}
	if len(c.VisibleCommands()) > 0 {
		h.WriteString(" [command [command options]]")
	}
	if c.ArgsUsage != "" {
		h.WriteString(" " + c.ArgsUsage)
	} else if len(c.Arguments) > 0 {
		h.WriteString(arguments)
	}
}

func (h *helpRenderer) category() {
	if h.cmd.Category != "" {
		h.WriteString("\n\nCATEGORY:\n   " + h.cmd.Category)
	}
}

// description implements descriptionTemplate.
func (h *helpRenderer) description() {
	if h.cmd.Description != "" {
		h.WriteString("\n\nDESCRIPTION:\n   " + h.wrap(h.cmd.Description, 3))
	}
}

// authors implements authorsTemplate.
func (h *helpRenderer) authors() {
	switch len(h.cmd.Authors) {
	case 0:
		return
	case 1:
		h.WriteString("\n\nAUTHOR:")
	default:
		h.WriteString("\n\nAUTHORS:")
	}
	for _, author := range h.cmd.Authors {
		h.WriteString("\n   " + printableValue(author))
	}
}

// commands implements visibleCommandCategoryTemplate.
func (h *helpRenderer) commands() {
	if len(h.cmd.VisibleCommands()) == 0 {
		return
	}
	h.WriteString("\n\nCOMMANDS:")
	for _, cat := range h.cmd.VisibleCategories() {
		margin := 3
		if cat.Name() != "" {
			margin = 5
			h.WriteString("\n\n   " + cat.Name() + ":")
		}
		cmds := cat.VisibleCommands()
		column := offsetCommands(cmds, margin+2)
		for _, cmd := range cmds {
			names := strings.Join(cmd.Names(), ", ")
			h.WriteString("\n" + strings.Repeat(" ", margin) + names + strings.Repeat(" ", column-offset(names, margin)) + h.wrap(cmd.Usage, column))
		}
	}
}

// flags implements the OPTIONS (or GLOBAL OPTIONS) section,
// using visibleFlagCategoryTemplate or visibleFlagTemplate.
func (h *helpRenderer) flags(title string) {
	if cats := h.cmd.VisibleFlagCategories(); len(cats) > 0 {
		h.WriteString("\n\n" + title)
		for ci, cat := range cats {
			if ci > 0 {
				h.WriteString("\n")
			}
			h.WriteString("\n   ")
			flags := cat.Flags()
			column := 0
			if h.cmd.Root().AlignFlagUsage {
				column = offsetFlags(flags, 5)
			}
			if cat.Name() != "" {
				h.WriteString(cat.Name() + "\n\n   ")
			}
			for i, f := range flags {
				if i > 0 {
					h.WriteString("\n   ")
				}
				if column == 0 {
					h.WriteString(hangingIndent(f.String(), 6))
				} else {
					h.writeFlag(f, column)
				}
			}
		}
	} else if flags := h.cmd.VisibleFlags(); len(flags) > 0 {
		h.WriteString("\n\n" + title)
		h.visibleFlags(flags)
	}
}

// persistentFlags implements the GLOBAL OPTIONS section
// of command and subcommand help.
func (h *helpRenderer) persistentFlags() {
	if flags := h.cmd.VisiblePersistentFlags(); len(flags) > 0 {
		h.WriteString("\n\nGLOBAL OPTIONS:")
		h.visibleFlags(flags)
	}
}

// visibleFlags implements visibleFlagTemplate
// and visiblePersistentFlagTemplate.
func (h *helpRenderer) visibleFlags(flags []Flag) {
	column := 0
	if h.cmd.Root().AlignFlagUsage {
		column = offsetFlags(flags, 5)
	}
	for _, f := range flags {
		h.WriteString("\n   ")
		if column == 0 {
			h.WriteString(h.wrap(f.String(), 6))
		} else {
			h.writeFlag(f, column)
		}
	}
}

// writeFlag writes one flag without its three-space line prefix, with its
// usage in the given column.
func (h *helpRenderer) writeFlag(f Flag, column int) {
	name, usage := splitFlagString(f)
	h.WriteString(name)
	h.WriteString(strings.Repeat(" ", column-offset(name, 3)))
	h.WriteString(h.wrap(usage, column))
}

// printableValue formats v the same way text/template prints a value.
func printableValue(v any) string {
	if v == nil {
		return "<no value>"
	}
	switch v.(type) {
	case error, fmt.Stringer:
		return fmt.Sprint(v)
	}
	// An author can be a pointer to any type of the user.
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer && !rv.IsNil() {
		rv = rv.Elem()
	}
	return fmt.Sprint(rv.Interface())
}

func renderFishCompletion(data *fishCommandCompletionTemplate) (string, error) {
	name := data.Command.Name
	var b strings.Builder
	b.WriteString("# " + name + " fish shell completion\n\n" +
		"function __fish_" + name + "_no_subcommand --description 'Test if there has been any subcommand yet'\n" +
		"    for i in (commandline -opc)\n" +
		"        if contains -- $i")
	for _, c := range data.AllCommands {
		b.WriteString(" " + c)
	}
	b.WriteString("\n" +
		"            return 1\n" +
		"        end\n" +
		"    end\n" +
		"    return 0\n" +
		"end\n\n")
	for _, c := range data.Completions {
		b.WriteString(c + "\n")
	}
	return b.String(), nil
}
