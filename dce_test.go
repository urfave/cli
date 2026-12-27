package cli

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// linkerDeps starts a build of examples/example-cli with the given tags. The
// returned function waits for the build and returns the symbols in the binary
// and what they depend on, as the linker reports them.
func linkerDeps(t *testing.T, tags string) func() string {
	t.Helper()

	var deps bytes.Buffer
	out := filepath.Join(t.TempDir(), "example-cli")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-tags", tags, "-ldflags=-dumpdep", "-o", out, "./examples/example-cli")
	cmd.Stdout = &deps
	cmd.Stderr = &deps
	require.NoError(t, cmd.Start())

	return func() string {
		t.Helper()

		require.NoError(t, cmd.Wait(), deps.String())
		return deps.String()
	}
}

func TestBuildTagsDCE(t *testing.T) {
	// The builds run at the same time.
	noTags := linkerDeps(t, "")
	noTemplate := linkerDeps(t, "urfave_cli_no_template")
	noCompletion := linkerDeps(t, "urfave_cli_no_completion")

	tests := []struct {
		name    string
		deps    func() string
		symbols []string // in the build without tags, but not in this one
	}{
		{
			// Using text/template (or anything else calling reflect.Method or
			// reflect.MethodByName with a non-constant argument) disables the
			// linker's dead code elimination of exported methods.
			name:    "urfave_cli_no_template",
			deps:    noTemplate,
			symbols: []string{"<ReflectMethod>"},
		},
		{
			name: "urfave_cli_no_completion",
			deps: noCompletion,
			symbols: []string{
				"github.com/urfave/cli/v3.DefaultCompleteWithFlags",
				"github.com/urfave/cli/v3.buildCompletionCommand",
			},
		},
	}

	withoutTags := noTags()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deps := tt.deps()
			for _, symbol := range tt.symbols {
				assert.True(t, strings.Contains(withoutTags, symbol), "%s is not in the build without tags", symbol)
				assert.False(t, strings.Contains(deps, symbol), "%s is in the build with the tag", symbol)
			}
		})
	}
}
