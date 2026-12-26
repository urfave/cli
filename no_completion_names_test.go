package cli

import (
	"bytes"
	"testing"
)

type unnamedCompletionFlag struct{ Flag }

func (unnamedCompletionFlag) Names() []string { return nil }

func TestCompletionWithoutNames(t *testing.T) {
	flags := []Flag{unnamedCompletionFlag{}, &StringFlag{Name: "config"}}
	var out bytes.Buffer
	printFlagSuggestions("--con", flags, &out)
	if got := out.String(); got != "--config\n" {
		t.Fatalf("unexpected suggestions: %q", got)
	}
}
