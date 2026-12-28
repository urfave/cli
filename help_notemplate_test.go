//go:build urfave_cli_no_template

package cli

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHelpNoTemplateCustomTemplate(t *testing.T) {
	const wantErr = "custom templates are not supported when built with urfave_cli_no_template tag"

	cmd := newHelpTestCommand(noop)
	cmd.CustomRootCommandHelpTemplate = "{{.Name}}"
	cmd.Command("leaf").CustomHelpTemplate = "{{.Name}}"

	assert.PanicsWithError(t, `command "app": `+wantErr, func() { _, _ = run(t, cmd, "--help") })
	assert.PanicsWithError(t, `command "app leaf": `+wantErr, func() { _, _ = run(t, cmd, "leaf", "--help") })
	assert.PanicsWithError(t, wantErr, func() {
		DefaultPrintHelpCustom(io.Discard, RootCommandHelpTemplate, "not a command", nil)
	})

	assert.Empty(t, mustRun(t, cmd), "a template that is not used is fine")
}

// A HelpPrinter may use the custom templates, and tells the default ones apart
// by their name.
func TestHelpNoTemplateHelpPrinter(t *testing.T) {
	swap(t, &HelpPrinter, func(w io.Writer, templ string, data any) {
		fmt.Fprintf(w, "%s: %s", templ, data.(*Command).FullName())
	})
	custom := newHelpTestCommand(noop)
	custom.CustomRootCommandHelpTemplate = "my template"

	assert.Equal(t, "my template: app", mustRun(t, custom, "--help"))
	assert.Equal(t, "root: app", mustRun(t, newHelpTestCommand(noop), "--help"))
	assert.Equal(t, "command: app leaf", mustRun(t, newHelpTestCommand(noop), "leaf", "--help"))
	assert.Equal(t, "command: app group sub", mustRun(t, newHelpTestCommand(noop), "group", "help", "sub"))
	assert.Equal(t, "subcommand: app group", mustRun(t, newHelpTestCommand(noop), "group", "--help"))
}

// The renderer uses a custom function only if it can call it.
func TestHelpNoTemplateWrap(t *testing.T) {
	for _, tt := range []struct {
		name string
		wrap any
		want string
	}{
		{"custom", func(text string, _ int) string { return strings.ToUpper(text) }, "APP - A USAGE\n"},
		{"other type", strings.ToUpper, "app - a usage\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			DefaultPrintHelpCustom(&out, CommandHelpTemplate, &Command{Name: "app", Usage: "a usage"}, map[string]any{"wrap": tt.wrap})
			assert.Contains(t, out.String(), tt.want)
		})
	}
}
