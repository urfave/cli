package cli

import (
	"errors"
	"strconv"
)

type BoolFlag = FlagBase[bool, BoolConfig, boolValue]

// BoolConfig defines the configuration for bool flags
type BoolConfig struct {
	// Count, if not nil, is increased by one each time the flag is set. Run
	// does not reset it, so set it back before running the command again, or
	// use [Command.Count], which counts the current run.
	Count *int
}

// uncount takes n back out of Count
func (c *BoolConfig) uncount(n int) {
	// c is nil for a config type that embeds a nil *BoolConfig
	if c != nil && c.Count != nil {
		*c.Count -= n
	}
}

// rollback returns a function that puts Count back to what it is now. A Value
// of a user's own type doesn't have to count, so uncount can't undo a Set.
func (c *BoolConfig) rollback() func() {
	// c is nil for a config type that embeds a nil *BoolConfig
	if c == nil || c.Count == nil {
		return func() {}
	}
	count := *c.Count
	return func() { *c.Count = count }
}

// boolValue needs to implement the boolFlag internal interface in flag
// to be able to capture bool fields and values
//
//	type boolFlag interface {
//		  Value
//		  IsBoolFlag() bool
//	}
type boolValue struct {
	destination *bool
	count       *int
}

func (cmd *Command) Bool(name string) bool {
	return valueAs[bool](cmd.Value(name))
}

// Below functions are to satisfy the ValueCreator interface

// Create creates the bool value
func (b boolValue) Create(val bool, p *bool, c BoolConfig) Value {
	*p = val
	if c.Count == nil {
		c.Count = new(int)
	}
	return &boolValue{
		destination: p,
		count:       c.Count,
	}
}

// ToString formats the bool value
func (b boolValue) ToString(value bool) string {
	b.destination = &value
	return b.String()
}

// Below functions are to satisfy the flag.Value interface

func (b *boolValue) Set(s string) error {
	v, err := strconv.ParseBool(s)
	if err != nil {
		err = errors.New("parse error")
		return err
	}
	*b.destination = v
	if b.count != nil {
		*b.count = *b.count + 1
	}
	return err
}

func (b *boolValue) Get() any { return *b.destination }

func (b *boolValue) String() string {
	return strconv.FormatBool(*b.destination)
}

func (b *boolValue) IsBoolFlag() bool { return true }
