//go:build !urfave_cli_no_template

package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFishCompletionTemplateError(t *testing.T) {
	swap(t, &FishCompletionTemplate, "{{something")

	_, err := (&Command{Name: "greet"}).ToFishCompletion()
	assert.ErrorContains(t, err, `function "something" not defined`)
}
