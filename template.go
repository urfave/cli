//go:build !urfave_cli_no_template

package cli

// namedTemplates returns the parts of the help templates. Every template for
// HelpPrinter can use them, so their names and what they print must stay.
//
// The flag templates are read from their exported variables on every call, so
// that a program can replace them before rendering help.
func namedTemplates() []struct{ name, text string } {
	return []struct{ name, text string }{
		{"helpNameTemplate", `{{$v := offset .FullName 6}}{{wrap .FullName 3}}{{if .Usage}} - {{wrap .Usage $v}}{{end}}`},
		{"argsTemplate", `{{range $i, $a := .Arguments}}{{if $i}} {{end}}{{$a.Usage}}{{end}}`},
		{"usageTemplate", `{{if .UsageText}}{{wrap .UsageText 3}}{{else}}{{.FullName}}{{if .VisibleFlags}} [options]{{end}}{{if .VisibleCommands}} [command [command options]]{{end}}{{if .ArgsUsage}} {{.ArgsUsage}}{{else}}{{if .Arguments}} {{template "argsTemplate" .}}{{end}}{{end}}{{end}}`},
		{"descriptionTemplate", `{{wrap .Description 3}}`},
		{"authorsTemplate", `{{with $length := len .Authors}}{{if ne 1 $length}}S{{end}}{{end}}:
   {{range $index, $author := .Authors}}{{if $index}}
   {{end}}{{$author}}{{end}}`},
		{"visibleCommandTemplate", `{{ $cv := offsetCommands .VisibleCommands 5}}{{range .VisibleCommands}}
   {{$s := join .Names ", "}}{{$s}}{{ $sp := subtract $cv (offset $s 3) }}{{ indent $sp ""}}{{wrap .Usage $cv}}{{end}}`},
		{"visibleCommandCategoryTemplate", `{{range .VisibleCategories}}{{if .Name}}

   {{.Name}}:{{ $cv := offsetCommands .VisibleCommands 7}}{{range .VisibleCommands}}
     {{$s := join .Names ", "}}{{$s}}{{ $sp := subtract $cv (offset $s 5) }}{{ indent $sp ""}}{{wrap .Usage $cv}}{{end}}{{else}}{{template "visibleCommandTemplate" .}}{{end}}{{end}}`},
		{"visibleFlagCategoryTemplate", VisibleFlagCategoryTemplate},
		{"visibleGlobalFlagCategoryTemplate", VisibleFlagCategoryTemplate},
		{"visibleFlagTemplate", VisibleFlagTemplate},
		{"visiblePersistentFlagTemplate", VisiblePersistentFlagTemplate},
		{"versionTemplate", `{{if .Version}}{{if not .HideVersion}}

VERSION:
   {{.Version}}{{end}}{{end}}`},
		{"copyrightTemplate", `{{wrap .Copyright 3}}`},
	}
}

// VisibleFlagTemplate is the text template for the flags of a command. Replace
// it to change how the default help templates render flags. The template is
// executed with a [Command].
var VisibleFlagTemplate = `{{range $i, $e := .VisibleFlags}}
   {{wrap $e.String 6}}{{end}}`

// VisiblePersistentFlagTemplate is the text template for the persistent flags
// shown in the GLOBAL OPTIONS section of a command's help. The template is
// executed with a [Command].
var VisiblePersistentFlagTemplate = `{{range $i, $e := .VisiblePersistentFlags}}
   {{wrap $e.String 6}}{{end}}`

// VisibleFlagCategoryTemplate is the text template for the categorized flags
// of a command. The template is executed with a [Command].
var VisibleFlagCategoryTemplate = `{{range $ci, $c := .VisibleFlagCategories}}{{if $ci}}
{{end}}
   {{if .Name}}{{.Name}}

   {{end}}{{range $i, $e := .Flags}}{{if $i}}
   {{end}}{{hangingIndent $e.String 6}}{{end}}{{end}}`
