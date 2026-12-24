package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompletionHelp(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "short help flag",
			args: []string{"foo", completionCommandName, "-h"},
		},
		{
			name: "long help flag",
			args: []string{"foo", completionCommandName, "--help"},
		},
		{
			name: "completion bash short help flag",
			args: []string{"foo", completionCommandName, "bash", "-h"},
		},
		{
			name: "completion bash long help flag",
			args: []string{"foo", completionCommandName, "bash", "--help"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out := &bytes.Buffer{}

			cmd := &Command{
				EnableShellCompletion: true,
				Writer:                out,
				Flags: []Flag{
					&StringFlag{
						Name:     "required-flag",
						Required: true,
					},
				},
			}

			r := require.New(t)

			r.NoError(cmd.Run(buildTestContext(t), test.args))
			r.Contains(out.String(), "USAGE")
			r.NotContains(out.String(), "GLOBAL OPTIONS")
		})
	}
}

func TestCompletionDisable(t *testing.T) {
	cmd := &Command{}

	err := cmd.Run(buildTestContext(t), []string{"foo", completionCommandName})
	assert.Error(t, err, "Expected error for no help topic for completion")
}

func TestCompletionEnable(t *testing.T) {
	out := &bytes.Buffer{}

	cmd := &Command{
		EnableShellCompletion: true,
		Writer:                out,
		Flags: []Flag{
			&StringFlag{
				Name:     "goo",
				Required: true,
			},
		},
	}

	r := require.New(t)
	r.NoError(cmd.Run(buildTestContext(t), []string{"foo", completionCommandName}))
	r.Contains(out.String(), "USAGE")
}

func TestCompletionEnableDiffCommandName(t *testing.T) {
	out := &bytes.Buffer{}

	cmd := &Command{
		EnableShellCompletion:      true,
		ShellCompletionCommandName: "junky",
		Writer:                     out,
	}

	r := require.New(t)
	r.NoError(cmd.Run(buildTestContext(t), []string{"foo", "junky"}))
	r.Contains(out.String(), "USAGE")
	// the setup instructions must use the renamed command
	r.Contains(out.String(), "source <(foo junky bash)")
	r.Contains(out.String(), "foo junky fish > ~/.config/fish/completions/foo.fish")
	r.NotContains(out.String(), "foo completion")
}

func TestCompletionConfigureCommandEnablesCompletion(t *testing.T) {
	out := &bytes.Buffer{}

	cmd := &Command{
		Writer: out,
		// EnableShellCompletion is not needed with ConfigureShellCompletionCommand
		ConfigureShellCompletionCommand: func(cmd *Command) {
			cmd.Hidden = false
		},
		Commands: []*Command{
			{
				Name:  "hello",
				Usage: "say hello",
				Action: func(context.Context, *Command) error {
					return errors.New("action must not run")
				},
			},
		},
	}

	r := require.New(t)
	// the script printed by the completion command asks for completions
	// with the completion flag, so the program has to answer it
	r.NoError(cmd.Run(buildTestContext(t), []string{"foo", completionFlag}))
	r.Contains(out.String(), "hello:say hello")

	out.Reset()
	r.NoError(cmd.Run(buildTestContext(t), []string{"foo", "hello", completionFlag}))
}

func TestCompletionShell(t *testing.T) {
	for k := range shellCompletions {
		out := &bytes.Buffer{}

		t.Run(k, func(t *testing.T) {
			cmd := &Command{
				EnableShellCompletion: true,
				Writer:                out,
			}

			r := require.New(t)

			r.NoError(cmd.Run(buildTestContext(t), []string{"foo", completionCommandName, k}))
			r.NotEmpty(out.String(), "Expected non-empty completion output for shell %q", k)
		})
	}
}

func TestCompletionSubcommandOrder(t *testing.T) {
	// The completion subcommands must appear in a deterministic order so that
	// help output (and docs generated from it) does not change between runs.
	// Previously they were built by iterating a map, whose order Go randomizes.
	want := []string{"bash", "zsh", "fish", "pwsh"}

	// Build several times to guard against intra-process variation.
	for range 10 {
		cmd := buildCompletionCommand("foo", completionCommandName)

		got := make([]string, 0, len(cmd.Commands))
		for _, sub := range cmd.Commands {
			got = append(got, sub.Name)
		}

		assert.Equal(t, want, got)
	}

	// Every shell in shellCompletions must be represented in the ordered list.
	assert.Len(t, completionShells, len(shellCompletions))
	for shell := range shellCompletions {
		assert.Contains(t, completionShells, shell)
	}
}

func TestCompletionBashNoShebang(t *testing.T) {
	// Regression test for https://github.com/urfave/cli/issues/2259
	// Bash completion scripts are sourced, not executed, so they must not
	// start with a `#!` shebang (flagged by Debian lintian as
	// `bash-completion-with-hashbang`).

	cmd := &Command{
		EnableShellCompletion: true,
	}

	r := require.New(t)

	bashRender := shellCompletions["bash"]
	r.NotNil(bashRender, "bash completion renderer should exist")

	output, err := bashRender(cmd, "myapp")
	r.NoError(err)
	r.NotEmpty(output, "bash completion output should not be empty")
	r.False(strings.HasPrefix(output, "#!"), "bash completion should not start with a shebang")
}

func TestCompletionBashAppendsSpace(t *testing.T) {
	// Regression test for https://github.com/urfave/cli/issues/2332
	// Do not register bash completions with `-o nospace`: after a command or
	// subcommand completion, Bash should append a space so the next word can be
	// completed without manually typing one.

	cmd := &Command{
		EnableShellCompletion: true,
	}

	r := require.New(t)

	bashRender := shellCompletions["bash"]
	r.NotNil(bashRender, "bash completion renderer should exist")

	output, err := bashRender(cmd, "myapp")
	r.NoError(err)
	r.NotContains(output, "-o nospace", "bash completion should append spaces after completed words")
	r.Contains(output, "complete -o bashdefault -o default -F __myapp_bash_autocomplete myapp")
}

func TestCompletionBashGreedyColonParsing(t *testing.T) {
	// Regression test for https://github.com/urfave/cli/issues/2335
	// The bash completion template uses fmt.Sprintf, so
	// literal "%" in the template must be escaped as "%%". The token
	// extraction must use the greedy ${line%%:*} (double %%) to split on
	// the *first* colon. A single % would use ${line%:*} which splits on
	// the *last* colon, breaking descriptions that contain colons
	// (e.g. "export:Export configs such as: compose-config").

	cmd := &Command{
		EnableShellCompletion: true,
	}

	r := require.New(t)

	bashRender := shellCompletions["bash"]
	r.NotNil(bashRender, "bash completion renderer should exist")

	output, err := bashRender(cmd, "myapp")
	r.NoError(err)

	// After fmt.Sprintf, the rendered script must contain ${line%%:*}
	// (greedy match) not ${line%:*} (non-greedy match).
	r.Contains(output, `${line%%:*}`, "token extraction should use greedy %% to match first colon")
	r.NotContains(output, `${line%:*}`, "token extraction must not use non-greedy single % (splits on last colon)")
}

func TestCompletionFishFormat(t *testing.T) {
	// Regression test for https://github.com/urfave/cli/issues/2285
	// Fish completion was broken due to incorrect format specifiers

	cmd := &Command{
		Name:                  "myapp",
		EnableShellCompletion: true,
	}

	r := require.New(t)

	// Test the fish shell completion renderer directly
	fishRender := shellCompletions["fish"]
	r.NotNil(fishRender, "fish completion renderer should exist")

	output, err := fishRender(cmd, "myapp")
	r.NoError(err)

	// Verify the function name is correctly formatted
	r.Contains(output, "function __myapp_perform_completion", "function name should contain app name")

	// Verify no format errors (like %! or (string=) which indicate broken fmt.Sprintf)
	r.NotContains(output, "%!", "output should not contain format errors")
	r.NotContains(output, "(string=", "output should not contain invalid fish syntax")

	// Verify the complete commands reference the app correctly
	r.Contains(output, "complete -c myapp", "complete command should reference app name")
	r.Contains(output, "(__myapp_perform_completion)", "completion function should be registered")
}

func TestCompletionFishOmitsPositionalTokenFromDynamicCompletion(t *testing.T) {
	cmd := &Command{
		Name:                  "myapp",
		EnableShellCompletion: true,
	}

	r := require.New(t)

	fishRender := shellCompletions["fish"]
	r.NotNil(fishRender, "fish completion renderer should exist")

	output, err := fishRender(cmd, "myapp")
	r.NoError(err)

	r.Contains(output, `if string match -q -- "-*" $lastArg`)
	r.Contains(output, "set results ($args[1] $args[2..-1] $lastArg --generate-shell-completion 2> /dev/null)")
	r.Contains(output, "set results ($args[1] $args[2..-1] --generate-shell-completion 2> /dev/null)")
}

func TestCompletionFishKeepsSuggestionsStartingWithAppName(t *testing.T) {
	cmd := &Command{
		Name:                  "app",
		EnableShellCompletion: true,
	}

	r := require.New(t)

	output, err := shellCompletions["fish"](cmd, "app")
	r.NoError(err)

	// A subcommand like "apply" for an app named "app" has to reach fish too
	r.NotContains(output, `string match -q -- "app*"`)
	r.Contains(output, `set -l parts (string split -m 1 ":" -- "$line")`)
}

func TestCompletionBashOmitsPositionalTokenFromDynamicCompletion(t *testing.T) {
	cmd := &Command{
		Name:                  "myapp",
		EnableShellCompletion: true,
	}

	r := require.New(t)

	bashRender := shellCompletions["bash"]
	r.NotNil(bashRender, "bash completion renderer should exist")

	output, err := bashRender(cmd, "myapp")
	r.NoError(err)

	r.Contains(output, `if [[ "${current_word}" == "-"* ]]; then`)
	r.Contains(output, `printf '%s %s --generate-shell-completion' "${words_before_cursor[*]}" "${current_word}"`)
	r.Contains(output, `printf '%s --generate-shell-completion' "${words_before_cursor[*]}"`)
}

func TestCompletionBashDoesNotExpandCandidates(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("bash completion is not tested on Windows")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}

	r := require.New(t)

	script, err := shellCompletions["bash"](&Command{}, "app")
	r.NoError(err)

	// The fake app prints a candidate that runs touch if bash expands it.
	cmd := exec.Command(bash, "-c", `
app() { echo build; echo '$(touch${IFS}expanded)'; }
# Stub for bash-completion's _comp_initialize.
_comp_initialize() { cur=${COMP_WORDS[COMP_CWORD]}; words=("${COMP_WORDS[@]}"); cword=$COMP_CWORD; }
eval "$1"
# COMP_TYPE 9 is the first TAB, 63 the second (the listing).
COMP_WORDS=(app '') COMP_CWORD=1
for COMP_TYPE in 9 63; do
	__app_bash_autocomplete
	printf '%s\n' "${COMPREPLY[@]}"
done
`, "bash", script)
	cmd.Dir = t.TempDir()

	out, err := cmd.Output()
	r.NoError(err)
	r.Equal(strings.Repeat("build\n$(touch${IFS}expanded)\n", 2), string(out))
	r.NoFileExists(filepath.Join(cmd.Dir, "expanded"))
}

func TestCompletionBashWithoutBashCompletion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("bash completion is not tested on Windows")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}

	r := require.New(t)

	script, err := shellCompletions["bash"](&Command{}, "app")
	r.NoError(err)

	// A plain bash has none of bash-completion's helpers, so the script must
	// not depend on them to produce completions.
	cmd := exec.Command(bash, "--noprofile", "--norc", "-c", `
unset -f _init_completion _comp_initialize _get_comp_words_by_ref 2>/dev/null || true
app() { printf -- '--verbose:verbose mode\nport:port\nhelp:show help\n'; }
eval "$1"
COMP_WORDS=(app '--verb') COMP_CWORD=1
__app_bash_autocomplete
printf '%s\n' "${COMPREPLY[@]}"
# With the default COMP_WORDBREAKS, bash splits --format=po at '='.
COMP_WORDS=(app '--format' 'po') COMP_CWORD=2
__app_bash_autocomplete
printf '%s\n' "${COMPREPLY[@]}"
# A custom COMP_WORDBREAKS can keep '=' inside the word.
COMP_WORDS=(app '--format=po') COMP_CWORD=1
__app_bash_autocomplete
printf '%s\n' "${COMPREPLY[@]}"
`, "bash", script)

	out, err := cmd.CombinedOutput()
	r.NoError(err)
	r.NotContains(string(out), "command not found")
	r.Equal("--verbose\nport\nport\n", string(out))
}

func TestCompletionBashJoinsWordsSplitByBash(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("bash completion is not tested on Windows")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}

	script, err := shellCompletions["bash"](&Command{}, "app")
	require.NoError(t, err)

	// words is COMP_WORDS as bash fills it: '=', ':' and '@' are in COMP_WORDBREAKS,
	// so they are words of their own even where the line has no space.
	tests := []struct{ line, words, args string }{
		{"app --config=app.yml server ", "app --config = app.yml server ''", "<--config=app.yml><server>"},
		{"app --config localhost:80 server ", "app --config localhost : 80 server ''", "<--config><localhost:80><server>"},
		{"app --url=http://me@lo:80 server ", "app --url = http : //me @ lo : 80 server ''", "<--url=http://me@lo:80><server>"},
		{"app db:migrate ", "app db : migrate ''", "<db:migrate>"},
		{"app x=:y ", "app x =: y ''", "<x=:y>"},
		{`app --config="a b" `, `app --config = '"a b"' ''`, "<--config=a b>"},
		{"app --config= app.yml ", "app --config = app.yml ''", "<--config=><app.yml>"},
		{"app a = b : c @ d ", "app a = b : c @ d ''", "<a><=><b><:><c><@><d>"},
		{"app  --config=app.yml  server ", "app --config = app.yml server ''", "<--config=app.yml><server>"},
		// An alias wrapper may rewrite COMP_WORDS but not COMP_LINE.
		{"server ", "app server ''", "<server>"},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			r := require.New(t)

			// The fake app reports the arguments it was asked to complete.
			cmd := exec.Command(bash, "--noprofile", "--norc", "-c", `
app() { printf '<%s>' "$@" >&3; }
exec 3>&1
eval "$1"
COMP_LINE=$2
eval "COMP_WORDS=($3)"
COMP_CWORD=$((${#COMP_WORDS[@]} - 1))
__app_bash_autocomplete
`, "bash", script, tt.line, tt.words)

			out, err := cmd.CombinedOutput()
			r.NoError(err, string(out))
			r.Equal(tt.args+"<--generate-shell-completion>", string(out))
		})
	}
}

func TestCompletionZshPassesWordsBeforeCursor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("zsh completion is not tested on Windows")
	}
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh not found")
	}

	script, err := shellCompletions["zsh"](&Command{}, "app")
	require.NoError(t, err)

	// The fake app reports the arguments it was asked to complete.
	home := t.TempDir()
	app := `#!/bin/sh
printf '<%s>' "$@" >&3
if [ "$1" = --bad ]; then echo failed >&2; fi
echo build
`
	require.NoError(t, os.WriteFile(filepath.Join(home, "app"), []byte(app), 0o755))

	const completed = "<--generate-shell-completion>build"
	// words is the line as zsh fills it, with the quotes and the ~ as typed, and
	// current is the word the cursor is in.
	tests := []struct {
		name, words string
		current     int
		want        string
	}{
		{"at the end", "app server ''", 3, "<server>" + completed},
		{"flag at the end", "app server --po", 3, "<server><--po>" + completed},
		{"before a flag", "app server '' --port 80", 3, "<server>" + completed},
		{"flag before a word", "app --po server", 2, "<--po>" + completed},
		{"before a word", "app ser stop", 2, completed},
		{"quoted value", `app --name "'a b'" "--dir=c\\ d" "''" ''`, 6, "<--name><a b><--dir=c d><>" + completed},
		{"nothing is evaluated", `app '$(echo x)' ''`, 3, "<$(echo x)>" + completed},
		{"error output is dropped", "app --bad ''", 3, "<--bad>" + completed},
		{"path from the home directory", "'~/app' server ''", 3, "<server>" + completed},
		{"path from an unknown user", "'~nosuchuser/app' server ''", 3, "files"},
		{"path with a glob qualifier runs nothing", "'~+(e:app:)/app' server ''", 3, "files"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := require.New(t)

			cmd := exec.Command(zsh, "-f", "-c", `
compdef() { }
_describe() { print -rn -- "${(P)2}" }
_files() { print -rn -- files }
path=($HOME $path)
exec 3>&1
eval "$1"
eval "words=($2)"
CURRENT=$3
_app
`, "zsh", script, tt.words, strconv.Itoa(tt.current))
			cmd.Env = append(os.Environ(), "HOME="+home)

			out, err := cmd.CombinedOutput()
			r.NoError(err, string(out))
			r.Equal(tt.want, string(out))
		})
	}
}

func TestCompletionPowershell(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go not found")
	}
	var shells []string
	for _, name := range []string{"pwsh", "powershell"} {
		if path, err := exec.LookPath(name); err == nil {
			shells = append(shells, path)
		}
	}
	if len(shells) == 0 {
		t.Skip("PowerShell not found")
	}

	r := require.New(t)
	dir := t.TempDir()

	script, err := shellCompletions["pwsh"](&Command{}, "myapp")
	r.NoError(err)
	scriptPath := filepath.Join(dir, "myapp.ps1")
	r.NoError(os.WriteFile(scriptPath, []byte(script), 0o644))

	binDir := filepath.Join(dir, "bin")
	exe := "myapp"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	out, err := exec.Command(goTool, "build", "-o", filepath.Join(binDir, exe), "./testdata/pwsh-completion-app").CombinedOutput()
	r.NoError(err, string(out))

	tests := []struct{ line, completions string }{
		{"myapp st", "status"},
		{"myapp sync", "sync"},
		{"myapp sync ", "args="},
		{"myapp --n", "--name,--number"},
		{"myapp db", "db:migrate"},
		{"myapp sync 'my file' ", "args=my file"},
		{`myapp sync "$(Set-Content ran x)" `, "args=$(Set-Content ran x)"},
	}
	var driver strings.Builder
	driver.WriteString(". $args[0]\n")
	for _, tt := range tests {
		fmt.Fprintf(&driver, "(TabExpansion2 -inputScript '%[1]s' -cursorColumn '%[1]s'.Length).CompletionMatches.CompletionText -join ','\n",
			strings.ReplaceAll(tt.line, "'", "''"))
	}
	driverPath := filepath.Join(dir, "driver.ps1")
	r.NoError(os.WriteFile(driverPath, []byte(driver.String()), 0o644))

	for _, shell := range shells {
		t.Run(filepath.Base(shell), func(t *testing.T) {
			r := require.New(t)
			workDir := t.TempDir()
			cmd := exec.Command(shell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", driverPath, scriptPath)
			cmd.Dir = workDir
			cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			r.NoError(err, string(out))

			got := strings.Split(strings.TrimRight(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n"), "\n")
			r.Len(got, len(tests), string(out))
			for i, tt := range tests {
				assert.Equal(t, tt.completions, got[i], "completing %q", tt.line)
			}
			// Completing must not run code typed on the command line.
			r.NoFileExists(filepath.Join(workDir, "ran"))
		})
	}
}

func TestCompletionSubcommand(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		contains    string
		msg         string
		msgArgs     []any
		notContains bool
		// wantNoAction asserts that the command action must not run, even
		// though shell completion is requested (https://github.com/urfave/cli/issues/1993).
		wantNoAction bool
	}{
		{
			name:     "subcommand general completion",
			args:     []string{"foo", "bar", completionFlag},
			contains: "xyz",
			msg:      "Expected output to contain shell name %[1]q",
			msgArgs: []any{
				"xyz",
			},
		},
		{
			name:     "subcommand flag completion",
			args:     []string{"foo", "bar", "-", completionFlag},
			contains: "l1",
			msg:      "Expected output to contain shell name %[1]q",
			msgArgs: []any{
				"l1",
			},
		},
		{
			name:     "subcommand double dash shows long flags",
			args:     []string{"foo", "bar", "--", completionFlag},
			contains: "--l1",
			msg:      "Expected output to contain flag %[1]q",
			msgArgs: []any{
				"--l1",
			},
		},
		{
			name:     "sub sub command general completion",
			args:     []string{"foo", "bar", "xyz", completionFlag},
			contains: "-g",
			msg:      "Expected output to contain flag %[1]q",
			msgArgs: []any{
				"-g",
			},
			notContains: true,
		},
		{
			name:     "sub sub command flag completion",
			args:     []string{"foo", "bar", "xyz", "-", completionFlag},
			contains: "-g",
			msg:      "Expected output to contain flag %[1]q",
			msgArgs: []any{
				"-g",
			},
		},
		{
			name:     "sub sub command double dash shows flags",
			args:     []string{"foo", "bar", "xyz", "--", completionFlag},
			contains: "--help",
			msg:      "Expected output to contain flag %[1]q",
			msgArgs: []any{
				"--help",
			},
		},
		{
			name:     "sub sub command no completion extra args",
			args:     []string{"foo", "bar", "xyz", "--", "sargs", completionFlag},
			contains: "-g",
			msg:      "Expected output to contain flag %[1]q",
			msgArgs: []any{
				"-g",
			},
			notContains:  true,
			wantNoAction: true,
		},
		{
			name:     "subcommand partial double dash flag completion",
			args:     []string{"foo", "bar", "--l", completionFlag},
			contains: "--l1",
			msg:      "Expected output to contain flag %[1]q",
			msgArgs: []any{
				"--l1",
			},
		},
		{
			name:     "sub sub command partial double dash flag completion",
			args:     []string{"foo", "bar", "xyz", "--he", completionFlag},
			contains: "--help",
			msg:      "Expected output to contain flag %[1]q",
			msgArgs: []any{
				"--help",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out := &bytes.Buffer{}
			actionRan := false

			cmd := &Command{
				EnableShellCompletion: true,
				Writer:                out,
				Commands: []*Command{
					{
						Name: "bar",
						Flags: []Flag{
							&StringFlag{
								Name: "l1",
							},
						},
						Action: func(ctx context.Context, c *Command) error {
							actionRan = true
							return nil
						},
						Commands: []*Command{
							{
								Name: "xyz",
								Flags: []Flag{
									&StringFlag{
										Name: "g",
										Aliases: []string{
											"t",
										},
									},
								},
								Action: func(ctx context.Context, c *Command) error {
									actionRan = true
									return nil
								},
							},
						},
					},
				},
			}

			r := require.New(t)

			r.NoError(cmd.Run(buildTestContext(t), test.args))
			if test.notContains {
				r.NotContainsf(out.String(), test.contains, test.msg, test.msgArgs...)
			} else {
				r.Containsf(out.String(), test.contains, test.msg, test.msgArgs...)
			}
			if test.wantNoAction {
				r.False(actionRan, "command action must not run for a completion request")
			}
		})
	}
}

func TestCompletionAfterCompleteRootFlag(t *testing.T) {
	// The root command completes the arguments passed to Run, which still
	// hold the flags. Flag suggestions are printed for the last argument,
	// and a flag that needs nothing more also lists the subcommands. The
	// shell keeps only the suggestions that match the word being typed.

	tests := []struct {
		name string
		arg  string
		want []string
	}{
		{name: "bool flag", arg: "--verbose", want: []string{"sub"}},
		{name: "inverse bool flag", arg: "--no-color", want: []string{"sub"}},
		{name: "value after equals", arg: "--format=json", want: []string{"sub"}},
		{name: "flag waiting for a value", arg: "--format", want: []string{}},
		{name: "start of a longer flag", arg: "--debug", want: []string{"--debug-level", "sub"}},
		{name: "partial flag", arg: "--verb", want: []string{"--verbose"}},
		{name: "short alias", arg: "-v", want: []string{"sub"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out := &bytes.Buffer{}
			cmd := &Command{
				EnableShellCompletion: true,
				HideHelp:              true,
				Writer:                out,
				Flags: []Flag{
					&BoolFlag{Name: "verbose", Aliases: []string{"v"}},
					&BoolWithInverseFlag{Name: "color"},
					&StringFlag{Name: "format"},
					&BoolFlag{Name: "debug"},
					&StringFlag{Name: "debug-level"},
				},
				Commands: []*Command{
					{Name: "sub"},
				},
			}

			r := require.New(t)
			r.NoError(cmd.Run(buildTestContext(t), []string{"foo", test.arg, completionFlag}))
			r.Equal(test.want, strings.Fields(out.String()))
		})
	}
}

func TestCompletionAfterDoubleDashNeverRunsAction(t *testing.T) {
	// Regression test for https://github.com/urfave/cli/issues/1993:
	// pressing tab on a command line that holds a "--" must never execute
	// the command action, and nothing is suggested past the "--" because
	// only positional arguments are accepted after it.

	tests := []struct {
		name string
		args []string
	}{
		{
			name: "root command past double dash",
			args: []string{"foo", "--", "somearg", completionFlag},
		},
		{
			name: "root command past double dash multiple words",
			args: []string{"foo", "--", "bar", "baz", completionFlag},
		},
		{
			name: "subcommand past double dash",
			args: []string{"foo", "sub", "--", "somearg", completionFlag},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out := &bytes.Buffer{}
			actionRan := false

			cmd := &Command{
				EnableShellCompletion: true,
				Writer:                out,
				Action: func(ctx context.Context, c *Command) error {
					actionRan = true
					return nil
				},
				Commands: []*Command{
					{
						Name: "sub",
						Action: func(ctx context.Context, c *Command) error {
							actionRan = true
							return nil
						},
					},
				},
			}

			r := require.New(t)
			r.NoError(cmd.Run(buildTestContext(t), test.args))
			r.Empty(out.String(), "no suggestions expected past a --")
			r.False(actionRan, "command action must not run for a completion request")
		})
	}
}

func TestCompletionAfterDoubleDashDoesNotLeakToNextRun(t *testing.T) {
	// A Command answering several completion requests must answer each one
	// on its own terms: a request past a "--" must not make the next
	// request behave as though it were past one too.
	out := &bytes.Buffer{}

	cmd := &Command{
		EnableShellCompletion: true,
		Writer:                out,
		Flags: []Flag{
			&BoolFlag{
				Name: "verbose",
			},
		},
		Commands: []*Command{
			{
				Name: "sub",
			},
		},
	}

	r := require.New(t)

	r.NoError(cmd.Run(buildTestContext(t), []string{"foo", "--", "somearg", completionFlag}))
	r.Empty(out.String())

	out.Reset()
	r.NoError(cmd.Run(buildTestContext(t), []string{"foo", "-", completionFlag}))
	r.Contains(out.String(), "-verbose")
}

func TestCompletionUsesRunArguments(t *testing.T) {
	// Completion must use the arguments passed to Run, not os.Args, which
	// holds the go test flags here
	// (https://github.com/urfave/cli/issues/2486).
	out := &bytes.Buffer{}

	cmd := &Command{
		EnableShellCompletion: true,
		Writer:                out,
		Commands: []*Command{
			{
				Name: "sub",
				Flags: []Flag{
					&BoolFlag{
						Name: "verbose",
					},
				},
				// a custom completer may pass a Command without a parent
				ShellComplete: func(ctx context.Context, cmd *Command) {
					DefaultCompleteWithFlags(ctx, &Command{Flags: cmd.Flags, Writer: cmd.Root().Writer})
				},
			},
		},
	}

	r := require.New(t)
	r.NoError(cmd.Run(buildTestContext(t), []string{"foo", completionFlag}))
	r.Contains(out.String(), "sub")

	out.Reset()
	r.NoError(cmd.Run(buildTestContext(t), []string{"foo", "sub", "--v", completionFlag}))
	r.Equal("--verbose\n", out.String())
}

func TestCompletionSubcommandCustomShellComplete(t *testing.T) {
	out := &bytes.Buffer{}

	cmd := &Command{
		EnableShellCompletion: true,
		Writer:                out,
		Commands: []*Command{
			{
				Name: "index",
				Commands: []*Command{
					{
						Name: "show",
						ShellComplete: func(ctx context.Context, cmd *Command) {
							fmt.Fprintln(cmd.Root().Writer, "custom-index")
						},
						Action: func(ctx context.Context, cmd *Command) error { return nil },
					},
				},
			},
		},
	}

	r := require.New(t)
	r.NoError(cmd.Run(buildTestContext(t), []string{"foo", "index", "show", completionFlag}))
	r.Equal("custom-index\n", out.String())
}

func TestCompletionAfterShortFlag(t *testing.T) {
	// "-c" is the short flag itself, so it must not suggest the long flags
	// whose names start with "c". With a space after it, the shells would
	// offer "--config" as the value of "-c".

	tests := []struct {
		name string
		args []string
		want []string
	}{
		{name: "short flag", args: []string{"foo", "-c"}, want: []string{}},
		{name: "short flag on a subcommand", args: []string{"foo", "sub", "-c"}, want: []string{}},
		{name: "start of long flags", args: []string{"foo", "-co"}, want: []string{"--config", "--count"}},
		{name: "start of long flags after two dashes", args: []string{"foo", "--c"}, want: []string{"--config", "--count"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out := &bytes.Buffer{}
			cmd := &Command{
				EnableShellCompletion: true,
				HideHelp:              true,
				Writer:                out,
				Flags: []Flag{
					&StringFlag{Name: "config", Aliases: []string{"c"}},
					&IntFlag{Name: "count"},
				},
				Commands: []*Command{
					{Name: "sub"},
				},
			}

			r := require.New(t)
			r.NoError(cmd.Run(buildTestContext(t), append(test.args, completionFlag)))
			r.Equal(test.want, strings.Fields(out.String()))
		})
	}
}

func TestCompletionMultilineUsage(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		expected string
	}{
		{
			name:     "command usage",
			args:     []string{"foo", "bar", completionFlag},
			expected: "baz:runs baz\nqux:runs qux\n",
		},
		{
			name:     "flag usage",
			args:     []string{"foo", "bar", "--", completionFlag},
			expected: "--level:sets the level\n--name:sets the name\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out := &bytes.Buffer{}
			cmd := &Command{
				EnableShellCompletion: true,
				Writer:                out,
				Commands: []*Command{
					{
						Name:     "bar",
						HideHelp: true,
						Flags: []Flag{
							&StringFlag{Name: "level", Usage: "sets the level\nto one of low or high"},
							&StringFlag{Name: "name", Usage: "sets the name\r\non Windows"},
						},
						Commands: []*Command{
							{Name: "baz", Usage: "runs baz\n\nand then stops"},
							{Name: "qux", Usage: "runs qux\r\non Windows"},
						},
					},
				},
			}

			r := require.New(t)
			r.NoError(cmd.Run(buildTestContext(t), test.args))
			r.Equal(test.expected, out.String())
		})
	}
}

func TestCompletionRunsBeforeChain(t *testing.T) {
	type contextKey struct{}

	out := &bytes.Buffer{}
	cmd := &Command{
		EnableShellCompletion: true,
		Writer:                out,
		Before: func(ctx context.Context, cmd *Command) (context.Context, error) {
			return context.WithValue(ctx, contextKey{}, "ready"), nil
		},
		Commands: []*Command{
			{
				Name: "index",
				Commands: []*Command{
					{
						Name: "show",
						ShellComplete: func(ctx context.Context, cmd *Command) {
							fmt.Fprintln(cmd.Root().Writer, ctx.Value(contextKey{}))
						},
						Action: func(ctx context.Context, cmd *Command) error { return nil },
					},
				},
			},
		},
	}

	r := require.New(t)
	r.NoError(cmd.Run(buildTestContext(t), []string{"foo", "index", "show", completionFlag}))
	r.Equal("ready\n", out.String())
}

func TestCompletionReturnsBeforeError(t *testing.T) {
	beforeErr := errors.New("load config")
	completed := false

	cmd := &Command{
		EnableShellCompletion: true,
		Writer:                io.Discard,
		Before: func(ctx context.Context, cmd *Command) (context.Context, error) {
			return nil, beforeErr
		},
		ShellComplete: func(ctx context.Context, cmd *Command) {
			completed = true
		},
	}

	err := cmd.Run(buildTestContext(t), []string{"foo", completionFlag})

	require.ErrorIs(t, err, beforeErr)
	assert.False(t, completed)
}

func TestCompletionInvalidShell(t *testing.T) {
	cmd := &Command{
		EnableShellCompletion: true,
	}

	unknownShellName := "junky-sheell"
	err := cmd.Run(buildTestContext(t), []string{"foo", completionCommandName, unknownShellName})
	assert.ErrorContains(t, err, fmt.Sprintf("No help topic for '%s'", unknownShellName))
}

func TestCompletionShellRenderError(t *testing.T) {
	unknownShellName := "junky-sheell"

	enableError := true
	shellCompletions[unknownShellName] = func(c *Command, appName string) (string, error) {
		if enableError {
			return "", fmt.Errorf("can't do completion")
		}
		return "something", nil
	}
	// buildCompletionCommand only turns shells listed in completionShells into
	// subcommands, so register the injected shell there too (restoring the
	// original slice afterward) for it to be reachable.
	defer func(orig []string) { completionShells = orig }(completionShells)
	completionShells = append(completionShells, unknownShellName)
	defer func() {
		delete(shellCompletions, unknownShellName)
	}()

	cmd := &Command{
		EnableShellCompletion: true,
	}

	err := cmd.Run(buildTestContext(t), []string{"foo", completionCommandName, unknownShellName})
	assert.ErrorContains(t, err, "can't do completion")
}

type mockWriter struct {
	err error
}

func (mw *mockWriter) Write(p []byte) (int, error) {
	if mw.err != nil {
		return 0, mw.err
	}
	return len(p), nil
}

func TestCompletionShellWriteError(t *testing.T) {
	shellName := "mock-shell"
	shellCompletions[shellName] = func(c *Command, appName string) (string, error) {
		return "something", nil
	}
	// buildCompletionCommand only turns shells listed in completionShells into
	// subcommands, so register the injected shell there too (restoring the
	// original slice afterward) for it to be reachable.
	defer func(orig []string) { completionShells = orig }(completionShells)
	completionShells = append(completionShells, shellName)
	defer func() {
		delete(shellCompletions, shellName)
	}()

	cmd := &Command{
		EnableShellCompletion: true,
		Writer:                &mockWriter{err: fmt.Errorf("writer error")},
	}

	err := cmd.Run(buildTestContext(t), []string{"foo", completionCommandName, shellName})
	assert.ErrorContains(t, err, "writer error")
}

func TestCompletionEscapesColonsInNames(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		expected string
	}{
		{
			name:     "command names with colons",
			args:     []string{"app", "remote", completionFlag},
			expected: "host\\:port:connect\ndb\\:migrate\na\\:b\\:c:run: fast\n",
		},
		{
			name:     "flag names with colons",
			args:     []string{"app", "remote", "--", completionFlag},
			expected: "--foo\\:bar:sets foo:bar\n--baz\\:qux\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out := &bytes.Buffer{}
			cmd := &Command{
				EnableShellCompletion: true,
				Writer:                out,
				Commands: []*Command{
					{
						Name:     "remote",
						HideHelp: true,
						Flags: []Flag{
							&StringFlag{Name: "foo:bar", Usage: "sets foo:bar"},
							&BoolFlag{Name: "baz:qux"},
						},
						Commands: []*Command{
							{Name: "host:port", Usage: "connect"},
							{Name: "db:migrate"},
							{Name: "a:b:c", Usage: "run: fast"},
						},
					},
				},
			}

			r := require.New(t)
			r.NoError(cmd.Run(buildTestContext(t), test.args))
			r.Equal(test.expected, out.String())
		})
	}
}

func TestCompletionBashHandlesColonInName(t *testing.T) {
	r := require.New(t)

	script, err := shellCompletions["bash"](&Command{}, "app")
	r.NoError(err)
	r.NotContains(script, "%!", "bash completion output should not contain fmt.Sprintf errors")

	if runtime.GOOS == "windows" {
		t.Skip("bash completion is not tested on Windows")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}

	cmd := exec.Command(bash, "-c", `
app() {
	printf '%s\n' 'host\:port:connect' 'db\:migrate' 'a\:b\:c:run: fast' 'help:Show help'
}
_comp_initialize() { cur=${COMP_WORDS[COMP_CWORD]}; words=("${COMP_WORDS[@]}"); cword=$COMP_CWORD; }
eval "$1"
COMP_WORDS=(app remote '') COMP_CWORD=2 COMP_TYPE=9
__app_bash_autocomplete
printf 'T9:%s\n' "${COMPREPLY[@]}"
COMP_WORDS=(app remote 'host:') COMP_CWORD=2 COMP_TYPE=9
__app_bash_autocomplete
printf 'PRE:%s\n' "${COMPREPLY[@]}"
COMP_WORDS=(app remote '') COMP_CWORD=2 COMP_TYPE=63
__app_bash_autocomplete
printf 'T63:%s\n' "${COMPREPLY[@]}"
`, "bash", script)

	out, err := cmd.Output()
	r.NoError(err)
	r.Equal(
		"T9:host:port\nT9:db:migrate\nT9:a:b:c\nT9:help\n"+
			"PRE:port\n"+
			"T63:host:port   -- connect\nT63:db:migrate\nT63:a:b:c       -- run: fast\nT63:help        -- Show help\n",
		string(out),
	)
}

func TestCompletionBashRebuildsNamespacedCommandAtCursor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("bash completion is not tested on Windows")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}

	// A hyphen is valid in a bash function name but not in a variable name.
	for _, appName := range []string{"app", "my-app"} {
		t.Run(appName, func(t *testing.T) {
			script, err := shellCompletions["bash"](&Command{}, appName)
			require.NoError(t, err)

			// Bash 4 and newer split COMP_WORDS at the characters in COMP_WORDBREAKS. The
			// completion script has to rebuild a current word that contains a colon before
			// it filters candidates, while still returning only the text readline can insert.
			cmd := exec.Command(bash, "--noprofile", "--norc", "-c", `
candidates() {
	# db is a command too: the pieces of db:m must not reach the app as arguments.
	if [[ "$1" == db* ]]; then return; fi
	printf '%s\n' 'db\:migrate' 'db\:seed' 'plain' 'port' 'mode=test' '--foo\:bar'
}
eval "$1"
app="$2"
eval "${app}() { candidates \"\$@\"; }"

run_completion() {
	label="$1"
	COMP_LINE="${app} $2"
	COMP_CWORD="$3"
	COMP_TYPE="$4"
	COMP_POINT=${#COMP_LINE}
	shift 4
	COMP_WORDS=("${app}" "$@")
	"__${app}_bash_autocomplete"
	printf '%s:' "$label"
	printf '<%s>' "${COMPREPLY[@]}"
	printf '\n'
}

run_completion nocolon 'pl' 1 9 pl
run_completion colonprefix 'db:m' 3 9 db : m
run_completion bash3unsplit 'db:m' 1 '' db:m
run_completion coloninsert 'db:' 2 9 db :
run_completion colonlist 'db:' 2 63 db :
run_completion colonflag '--foo:b' 3 9 --foo : b
run_completion colonvalue '--format=db:m' 5 9 --format = db : m
run_completion equals '--format=po' 3 9 --format = po
run_completion equalsempty '--format=' 2 9 --format =
run_completion keyvalue 'mode=t' 3 9 mode = t
`, "bash", script, appName)

			out, err := cmd.CombinedOutput()
			require.NoError(t, err, string(out))
			require.Equal(t,
				"nocolon:<plain>\n"+
					"colonprefix:<migrate>\n"+
					"bash3unsplit:<migrate>\n"+
					"coloninsert:<migrate><seed>\n"+
					"colonlist:<db:migrate><db:seed>\n"+
					"colonflag:<bar>\n"+
					"colonvalue:<migrate>\n"+
					"equals:<port>\n"+
					// No candidates, so bash falls back to file names.
					"equalsempty:<>\n"+
					"keyvalue:<>\n",
				string(out),
			)
		})
	}
}

func TestCompletion_HiddenCommand_SubcommandsOmitted(t *testing.T) {
	cmd := &Command{
		Name:                  "foo",
		EnableShellCompletion: true,
		Commands: []*Command{
			{
				Name: "public",
				Action: func(context.Context, *Command) error {
					return nil
				},
			},
			{
				Name:   "secret",
				Hidden: true,
				Commands: []*Command{
					{
						Name:  "subsecret",
						Usage: "classified operation",
						Action: func(context.Context, *Command) error {
							return nil
						},
						Commands: []*Command{
							{
								Name:  "deepsecret",
								Usage: "deep operation",
								Action: func(context.Context, *Command) error {
									return nil
								},
							},
						},
					},
				},
			},
		},
	}

	t.Run("root completion omits hidden command", func(t *testing.T) {
		origArgs := os.Args
		defer func() { os.Args = origArgs }()
		os.Args = []string{"foo", completionFlag}

		out := &bytes.Buffer{}
		cmd.Writer = out

		err := cmd.Run(buildTestContext(t), []string{"foo", completionFlag})
		require.NoError(t, err)

		assert.Contains(t, out.String(), "public")
		assert.NotContains(t, out.String(), "secret")
		assert.NotContains(t, out.String(), "subsecret")
	})

	t.Run("hidden subcommand completion omits its subcommands", func(t *testing.T) {
		out := &bytes.Buffer{}
		cmd.Writer = out

		err := cmd.Run(buildTestContext(t), []string{"foo", "secret", completionFlag})
		require.NoError(t, err)

		assert.NotContains(t, out.String(), "subsecret")
		assert.NotContains(t, out.String(), "deepsecret")
	})

	t.Run("built-in completion command omits subcommands when hidden", func(t *testing.T) {
		out := &bytes.Buffer{}
		cmd.Writer = out

		err := cmd.Run(buildTestContext(t), []string{"foo", completionCommandName, completionFlag})
		require.NoError(t, err)

		for _, shell := range completionShells {
			assert.NotContains(t, out.String(), shell)
		}
	})

	t.Run("built-in completion command suggests subcommands when unhidden", func(t *testing.T) {
		out := &bytes.Buffer{}
		unhiddenCmd := &Command{
			Name:                  "foo",
			EnableShellCompletion: true,
			Writer:                out,
			ConfigureShellCompletionCommand: func(c *Command) {
				c.Hidden = false
			},
		}

		err := unhiddenCmd.Run(buildTestContext(t), []string{"foo", completionCommandName, completionFlag})
		require.NoError(t, err)

		for _, shell := range completionShells {
			assert.Contains(t, out.String(), shell)
		}
	})

	t.Run("built-in completion command help omits subcommands when hidden", func(t *testing.T) {
		out := &bytes.Buffer{}
		cmd.Writer = out

		err := cmd.Run(buildTestContext(t), []string{"foo", completionCommandName, "--help"})
		require.NoError(t, err)

		assert.NotContains(t, out.String(), "COMMANDS:")
		for _, shell := range completionShells {
			assert.NotContains(t, out.String(), fmt.Sprintf("Output %s completion script", shell))
		}
	})

	t.Run("built-in completion command help includes subcommands when unhidden", func(t *testing.T) {
		out := &bytes.Buffer{}
		unhiddenCmd := &Command{
			Name:                  "foo",
			EnableShellCompletion: true,
			Writer:                out,
			ConfigureShellCompletionCommand: func(c *Command) {
				c.Hidden = false
			},
		}

		err := unhiddenCmd.Run(buildTestContext(t), []string{"foo", completionCommandName, "--help"})
		require.NoError(t, err)

		assert.Contains(t, out.String(), "COMMANDS:")
		for _, shell := range completionShells {
			assert.Contains(t, out.String(), shell)
			assert.Contains(t, out.String(), fmt.Sprintf("Output %s completion script", shell))
		}
	})
}

func TestCompletion_DynamicHiddenInheritance(t *testing.T) {
	compCmd := buildCompletionCommand("myapp", completionCommandName)
	assert.True(t, compCmd.Hidden)
	assert.True(t, compCmd.isHidden())

	// Subcommands are visible by default, but isHidden() inherits true from parent
	for _, sub := range compCmd.Commands {
		assert.False(t, sub.Hidden, "shell subcommand should not be individually hidden")
		assert.True(t, sub.isHidden(), "shell subcommand should inherit hidden status from parent")
	}
	assert.Empty(t, compCmd.VisibleCommands())

	// Making completion command public dynamically reveals all subcommands
	compCmd.Hidden = false
	assert.False(t, compCmd.isHidden())
	for _, sub := range compCmd.Commands {
		assert.False(t, sub.Hidden)
		assert.False(t, sub.isHidden())
	}
	visible := compCmd.VisibleCommands()
	assert.Len(t, visible, len(completionShells))
}
