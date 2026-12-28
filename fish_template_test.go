//go:build !urfave_cli_no_template

package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFishCompletionTemplateError(t *testing.T) {
	for template, wantErr := range map[string]string{
		"{{something":      `function "something" not defined`,
		"{{.Command.Age}}": "can't evaluate field Age",
	} {
		swap(t, &FishCompletionTemplate, template)

		script, err := (&Command{Name: "greet"}).ToFishCompletion()
		assert.ErrorContains(t, err, wantErr)
		assert.Empty(t, script)
	}
}
