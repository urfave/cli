//go:build !urfave_cli_no_template

package cli

// namedTemplates returns the parts of the help templates. Every template for
// HelpPrinter can use them, so their names and what they print must stay.
//
// When alignFlags is true, the flag templates align the usage in a column of
// its own and wrap it at that column. Aligned templates use the same names, so
// the top-level help templates do not know which variant is in use.
func namedTemplates(alignFlags bool) []struct{ name, text string } {
	flagTemplate := visibleFlagTemplate
	persistentFlagTemplate := visiblePersistentFlagTemplate
	flagCategoryTemplate := visibleFlagCategoryTemplate
	if alignFlags {
		flagTemplate = visibleFlagTemplateAligned
		persistentFlagTemplate = visiblePersistentFlagTemplateAligned
		flagCategoryTemplate = visibleFlagCategoryTemplateAligned
	}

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
		{"visibleFlagCategoryTemplate", flagCategoryTemplate},
		{"visibleGlobalFlagCategoryTemplate", flagCategoryTemplate},
		{"visibleFlagTemplate", flagTemplate},
		{"visiblePersistentFlagTemplate", persistentFlagTemplate},
		{"versionTemplate", `{{if .Version}}{{if not .HideVersion}}

VERSION:
   {{.Version}}{{end}}{{end}}`},
		{"copyrightTemplate", `{{wrap .Copyright 3}}`},
	}
}

const visibleFlagTemplate = `{{range $i, $e := .VisibleFlags}}
   {{wrap $e.String 6}}{{end}}`

const visiblePersistentFlagTemplate = `{{range $i, $e := .VisiblePersistentFlags}}
   {{wrap $e.String 6}}{{end}}`

const visibleFlagCategoryTemplate = `{{range $ci, $c := .VisibleFlagCategories}}{{if $ci}}
{{end}}
   {{if .Name}}{{.Name}}

   {{end}}{{range $i, $e := .Flags}}{{if $i}}
   {{end}}{{hangingIndent $e.String 6}}{{end}}{{end}}`

const visibleFlagTemplateAligned = `{{$offset := offsetFlags .VisibleFlags 5}}{{range $i, $e := .VisibleFlags}}
   {{$name := flagName $e}}{{$name}}{{indent (subtract $offset (offset $name 3)) ""}}{{wrap (flagUsage $e) $offset}}{{end}}`

const visiblePersistentFlagTemplateAligned = `{{$offset := offsetFlags .VisiblePersistentFlags 5}}{{range $i, $e := .VisiblePersistentFlags}}
   {{$name := flagName $e}}{{$name}}{{indent (subtract $offset (offset $name 3)) ""}}{{wrap (flagUsage $e) $offset}}{{end}}`

const visibleFlagCategoryTemplateAligned = `{{range $ci, $c := .VisibleFlagCategories}}{{if $ci}}
{{end}}
   {{if .Name}}{{.Name}}

   {{end}}{{$offset := offsetFlags .Flags 5}}{{range $i, $e := .Flags}}{{if $i}}
   {{end}}{{$name := flagName $e}}{{$name}}{{indent (subtract $offset (offset $name 3)) ""}}{{wrap (flagUsage $e) $offset}}{{end}}{{end}}`
