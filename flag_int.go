package cli

import (
	"strconv"
	"strings"
	"unsafe"
)

type (
	IntFlag   = FlagBase[int, IntegerConfig, intValue[int]]
	Int8Flag  = FlagBase[int8, IntegerConfig, intValue[int8]]
	Int16Flag = FlagBase[int16, IntegerConfig, intValue[int16]]
	Int32Flag = FlagBase[int32, IntegerConfig, intValue[int32]]
	Int64Flag = FlagBase[int64, IntegerConfig, intValue[int64]]
)

// IntegerConfig is the configuration for all integer type flags
type IntegerConfig struct {
	Base int
}

// -- int Value
type intValue[T int | int8 | int16 | int32 | int64] struct {
	val  *T
	base int
}

// Below functions are to satisfy the ValueCreator interface

func (i intValue[T]) Create(val T, p *T, c IntegerConfig) Value {
	*p = val

	return &intValue[T]{
		val:  p,
		base: c.Base,
	}
}

func (i intValue[T]) ToString(b T) string {
	i.val = &b
	return i.String()
}

// Below functions are to satisfy the flag.Value interface

func (i *intValue[T]) Set(s string) error {
	// A serialized bare number is a value from a typed source, not digits
	// written in IntegerConfig.Base. Decimal 10 with Base 2 is 10, not 2.
	if text, ok := strings.CutPrefix(s, slPfx()); ok {
		var parsed T
		if err := decodeScalar(strings.TrimSpace(text), &parsed); err != nil {
			return err
		}
		*i.val = parsed
		return nil
	}
	v, err := strconv.ParseInt(s, i.base, int(unsafe.Sizeof(T(0))*8))
	if err != nil {
		return err
	}
	*i.val = T(v)
	return err
}

func (i *intValue[T]) Get() any { return *i.val }

func (i *intValue[T]) String() string {
	base := i.base
	// Set rejects a base outside [2, 36] (0 means prefix detection), so
	// formatting must not panic on one either: help output calls String
	// for a flag whose value was never parsed.
	if base < 2 || base > 36 {
		base = 10
	}

	return strconv.FormatInt(int64(*i.val), base)
}

// Int looks up the value of a local Int64Flag, returns
// 0 if not found
func (cmd *Command) Int(name string) int {
	return valueAs[int](cmd.Value(name))
}

// Int8 looks up the value of a local Int8Flag, returns
// 0 if not found
func (cmd *Command) Int8(name string) int8 {
	return valueAs[int8](cmd.Value(name))
}

// Int16 looks up the value of a local Int16Flag, returns
// 0 if not found
func (cmd *Command) Int16(name string) int16 {
	return valueAs[int16](cmd.Value(name))
}

// Int32 looks up the value of a local Int32Flag, returns
// 0 if not found
func (cmd *Command) Int32(name string) int32 {
	return valueAs[int32](cmd.Value(name))
}

// Int64 looks up the value of a local Int64Flag, returns
// 0 if not found
func (cmd *Command) Int64(name string) int64 {
	return valueAs[int64](cmd.Value(name))
}
