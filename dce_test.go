package cli

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// linkerDeps builds examples/example-cli with the given tags, and returns
// the symbol dependencies of the binary, as reported by the linker.
func linkerDeps(t *testing.T, tags string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "example-cli")
	cmd := exec.Command("go", "build", "-tags", tags, "-ldflags=-dumpdep", "-o", out, "./examples/example-cli")
	deps, err := cmd.CombinedOutput()
	require.NoError(t, err, string(deps))
	return string(deps)
}

// reflectMethodSymbols builds examples/example-cli with the given tags,
// and returns the number of reachable symbols using reflect.Method or
// reflect.MethodByName with a non-constant argument. If there are any,
// the linker's dead code elimination of exported methods is disabled.
func reflectMethodSymbols(t *testing.T, tags string) int {
	t.Helper()
	return strings.Count(linkerDeps(t, tags), "<ReflectMethod>")
}

// Using text/template (or anything else calling reflect.Method or
// reflect.MethodByName with a non-constant argument) disables linker's
// dead code elimination of exported methods. Make sure this does not
// happen with urfave_cli_no_template tag.
func TestNoTemplateTagDCE(t *testing.T) {
	// Sanity check: without the tag, DCE is disabled by text/template.
	assert.NotZero(t, reflectMethodSymbols(t, ""))

	assert.Zero(t, reflectMethodSymbols(t, "urfave_cli_no_template"))
}

// Make sure the shell completion code is not linked in when built with
// urfave_cli_no_completion tag.
func TestNoCompletionTagDCE(t *testing.T) {
	syms := []string{
		"github.com/urfave/cli/v3.DefaultCompleteWithFlags",
		"github.com/urfave/cli/v3.buildCompletionCommand",
	}

	// Sanity check: without the tag, the code is linked in.
	deps := linkerDeps(t, "")
	for _, sym := range syms {
		assert.Contains(t, deps, sym)
	}

	deps = linkerDeps(t, "urfave_cli_no_completion")
	for _, sym := range syms {
		assert.NotContains(t, deps, sym)
	}
}
