$fn = $($MyInvocation.MyCommand.Name)
$name = $fn -replace "(.*)\.ps1$", '$1'
Register-ArgumentCompleter -Native -CommandName $name -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    # Like the bash and fish scripts, ask for completions of the words before
    # the cursor and pass the word being completed only when it is a flag.
    # Otherwise a fully typed subcommand is completed as if a space followed it.
    # Quoted words are passed by their value and nothing is evaluated, so
    # completing never runs code typed on the command line.
    $words = @($commandAst.CommandElements |
        Where-Object { $_.Extent.EndOffset -lt $cursorPosition } |
        ForEach-Object {
            if ($_ -is [System.Management.Automation.Language.StringConstantExpressionAst] -or
                $_ -is [System.Management.Automation.Language.ExpandableStringExpressionAst]) {
                $_.Value
            } else {
                $_.Extent.Text
            }
        })
    if ($wordToComplete.StartsWith('-')) {
        $words += $wordToComplete
    }
    if ($words.Count -eq 0) {
        return
    }
    $arguments = @($words | Select-Object -Skip 1) + '--generate-shell-completion'
    # Hide what the app writes to stderr. Windows PowerShell 5.1 turns redirected
    # stderr into errors, which would stop the completion if the user's
    # $ErrorActionPreference is 'Stop' and be added to $Error, so ignore them.
    & {
        $ErrorActionPreference = 'Ignore'
        & $words[0] @arguments 2>$null
    } | ForEach-Object {
        $parts = $_ -split '(?<!\\):', 2
        $completion = ($parts[0] -replace '\\:', ':').Trim()
        if (-not $completion) {
            return
        }
        $description = ''
        if ($parts.Count -eq 2) {
            $description = $parts[1].Trim()
        }
        if (-not $description) {
            $description = $completion
        }
        # PowerShell shows the results of a native completer as they are, so
        # keep only the ones that start with the word being completed.
        if ($completion.StartsWith($wordToComplete, [System.StringComparison]::OrdinalIgnoreCase)) {
            [System.Management.Automation.CompletionResult]::new($completion, $completion, 'ParameterValue', $description)
        }
    }
}
