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

func TestHelpNindentFunc(t *testing.T) {
	tests := []struct {
		spaces      int
		input, want string
	}{
		{0, "foo", "\nfoo"},
		{0, "foo\n", "\nfoo\n"},
		{2, "foo", "\n  foo"},
		{3, "foo\n", "\n   foo\n   "},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, nindent(tt.spaces, tt.input))
	}
}

func TestHelpCustomVisibleFlagTemplates(t *testing.T) {
	cmd := &Command{
		Name: "app",
		Flags: []Flag{
			&StringFlag{Name: "config", Aliases: []string{"c"}, Usage: "config file", Category: "Global"},
		},
	}
	sub := &Command{Name: "sub"}
	cmd.appendCommand(sub)
	sub.Flags = []Flag{
		&BoolFlag{Name: "force", Aliases: []string{"f"}, Usage: "force it", Local: true},
	}

	t.Run("flags", func(t *testing.T) {
		swap(t, &VisibleFlagTemplate, `{{range .VisibleFlags}}{{join .Names "|"}}={{.GetUsage}};{{end}}`)
		var out bytes.Buffer
		DefaultPrintHelpCustom(&out, `{{template "visibleFlagTemplate" .}}`, sub, nil)
		assert.Equal(t, "force|f=force it;", out.String())
	})

	t.Run("persistent flags", func(t *testing.T) {
		swap(t, &VisiblePersistentFlagTemplate, `{{range .VisiblePersistentFlags}}{{join .Names "|"}}={{.GetUsage}};{{end}}`)
		var out bytes.Buffer
		DefaultPrintHelpCustom(&out, `{{template "visiblePersistentFlagTemplate" .}}`, sub, nil)
		assert.Equal(t, "config|c=config file;", out.String())
	})

	t.Run("flag categories", func(t *testing.T) {
		swap(t, &VisibleFlagCategoryTemplate, `{{range .VisibleFlagCategories}}{{range .Flags}}{{join .Names "|"}};{{end}}{{end}}`)
		var out bytes.Buffer
		DefaultPrintHelpCustom(&out, `{{template "visibleFlagCategoryTemplate" .}}`, cmd, nil)
		assert.Equal(t, "config|c;", out.String())
	})
}
