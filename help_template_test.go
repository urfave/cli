//go:build !urfave_cli_no_template

package cli

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHelpCustomTemplate(t *testing.T) {
	const templ = "{{.FullName}}: {{range .VisibleCommands}}{{join .Names \", \"}} {{end}}\n"

	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "root command, flag", args: []string{"--help"}, want: "app: leaf, l group \n"},
		{name: "root command, help command", args: []string{"help"}, want: "app: leaf, l group \n"},
		{name: "command, flag", args: []string{"leaf", "--help"}, want: "app leaf: \n"},
		{name: "command, help command", args: []string{"help", "leaf"}, want: "app leaf: \n"},
		{name: "subcommand, no action", args: []string{"group"}, want: "app group: sub, s \n"},
		{name: "subcommand, flag", args: []string{"group", "--help"}, want: "app group: sub, s \n"},
		{name: "subcommand, flag alias", args: []string{"group", "-h"}, want: "app group: sub, s \n"},
		{name: "subcommand, its help command", args: []string{"group", "help"}, want: "app group: sub, s \n"},
		{name: "subcommand, help command", args: []string{"help", "group"}, want: "app group: sub, s \n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := newHelpTestCommand(nil)
			cmd.CustomRootCommandHelpTemplate = templ
			cmd.Command("leaf").CustomHelpTemplate = templ
			cmd.Command("group").CustomHelpTemplate = templ
			cmd.Commands = append(cmd.Commands, &Command{Name: "secret", Hidden: true})

			assert.Equal(t, tt.want, mustRun(t, cmd, tt.args...))
		})
	}
}

func TestHelpCustomTemplateExtraInfo(t *testing.T) {
	const templ = "{{.Name}}\n{{range $key, $value := ExtraInfo}}{{$key}}: {{$value}}\n{{end}}"
	extraInfo := func() map[string]string { return map[string]string{"OS": "plan9", "ARCH": "mips"} }

	cmd := newHelpTestCommand(nil)
	cmd.ExtraInfo = extraInfo
	cmd.CustomRootCommandHelpTemplate = templ
	for _, name := range []string{"leaf", "group"} {
		cmd.Command(name).ExtraInfo = extraInfo
		cmd.Command(name).CustomHelpTemplate = templ
	}

	assert.Equal(t, "app\nARCH: mips\nOS: plan9\n", mustRun(t, cmd, "--help"))
	assert.Equal(t, "leaf\nARCH: mips\nOS: plan9\n", mustRun(t, cmd, "leaf", "--help"))
	assert.Equal(t, "group\nARCH: mips\nOS: plan9\n", mustRun(t, cmd, "group", "--help"))
}

// A HelpPrinter can add template functions for the custom templates.
func TestHelpPrinterTemplateFuncs(t *testing.T) {
	swap(t, &HelpPrinter, func(w io.Writer, templ string, data any) {
		HelpPrinterCustom(w, templ, data, map[string]any{"upper": strings.ToUpper})
	})
	cmd := newHelpTestCommand(nil)
	cmd.CustomRootCommandHelpTemplate = "{{upper .Name}}"
	cmd.Command("leaf").CustomHelpTemplate = "{{upper .FullName}}"

	assert.Equal(t, "APP", mustRun(t, cmd, "help"))
	assert.Equal(t, "APP LEAF", mustRun(t, cmd, "help", "leaf"))
}

func TestHelpTemplateDefaultFuncs(t *testing.T) {
	cmds := []*Command{{Name: "a"}, {Name: "bc", Aliases: []string{"d"}}}
	tests := []struct {
		templ string
		data  any
		want  string
	}{
		{templ: `{{join . "+"}}`, data: []string{"a", "b"}, want: "a+b"},
		{templ: `{{subtract 5 3}}`, want: "2"},
		{templ: `{{indent 2 .}}`, data: "a\nb", want: "  a\n  b"},
		{templ: `{{nindent 2 .}}`, data: "a\nb", want: "\n  a\n  b"},
		{templ: `{{trim .}}`, data: " a ", want: "a"},
		{templ: `{{wrap . 2}}`, data: "a\nb", want: "a\n  b"},
		{templ: `{{hangingIndent . 2}}`, data: "a\nb", want: "a\n  b"},
		{templ: `{{offset . 3}}`, data: "éa", want: "5"},
		{templ: `{{offsetCommands . 3}}`, data: cmds, want: "8"},
	}
	for _, tt := range tests {
		t.Run(tt.templ, func(t *testing.T) {
			var out bytes.Buffer
			DefaultPrintHelpCustom(&out, tt.templ, tt.data, nil)
			assert.Equal(t, tt.want, out.String())
		})
	}
}

func TestHelpTemplateParseError(t *testing.T) {
	t.Setenv("CLI_TEMPLATE_ERROR_DEBUG", "true")

	tests := []struct {
		name  string
		templ *string
	}{
		{"helpNameTemplate", &helpNameTemplate},
		{"argsTemplate", &argsTemplate},
		{"usageTemplate", &usageTemplate},
		{"descriptionTemplate", &descriptionTemplate},
		{"visibleCommandTemplate", &visibleCommandTemplate},
		{"copyrightTemplate", &copyrightTemplate},
		{"versionTemplate", &versionTemplate},
		{"visibleFlagCategoryTemplate", &visibleFlagCategoryTemplate},
		{"visibleGlobalFlagCategoryTemplate", &visibleFlagCategoryTemplate},
		{"visibleFlagTemplate", &visibleFlagTemplate},
		{"visiblePersistentFlagTemplate", &visiblePersistentFlagTemplate},
		{"authorsTemplate", &authorsTemplate},
		{"visibleCommandCategoryTemplate", &visibleCommandCategoryTemplate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errOut := captureErrWriter(t)
			swap(t, tt.templ, "{{junk")

			DefaultPrintHelpCustom(io.Discard, "", nil, nil)
			assert.Contains(t, errOut.String(), "CLI TEMPLATE ERROR: ")
			assert.Contains(t, errOut.String(), "template: "+tt.name+":1:")
		})
	}
}
