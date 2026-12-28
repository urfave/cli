package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// These types have no flag of their own, but a program can make one.
func TestFlagOfOtherKind(t *testing.T) {
	assert.Empty(t, (&FlagBase[[]bool, NoConfig, anyTextValue[[]bool]]{}).SchemaItemsType())
	assert.Empty(t, (&FlagBase[[]uintptr, NoConfig, anyTextValue[[]uintptr]]{}).SchemaItemsType())

	array := &FlagBase[[2]int, NoConfig, anyTextValue[[2]int]]{}
	assert.False(t, array.IsMultiValueFlag())
	assert.Empty(t, array.SchemaItemsType())
	assert.Empty(t, array.TypeName())
}
