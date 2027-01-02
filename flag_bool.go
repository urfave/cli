package cli

import (
	"errors"
	"slices"
	"strconv"
)

type BoolFlag = FlagBase[bool, BoolConfig, boolValue]

// BoolConfig defines the configuration for bool flags
type BoolConfig struct {
	// Count, if not nil, is increased by one each time the flag is set. Each
	// Run starts from the number that the last one started from, unless you
	// have changed it since then.
	Count *int
}

// counter returns Count
func (c *BoolConfig) counter() *int {
	// c is nil for a config type that embeds a nil *BoolConfig
	if c == nil {
		return nil
	}
	return c.Count
}

// countingFlag is implemented by flags that can count in a BoolConfig.Count.
type countingFlag interface {
	// counter returns BoolConfig.Count, or nil if the flag has none.
	counter() *int
}

// runCounter is a BoolConfig.Count with its number before and after a run.
type runCounter struct {
	count         *int
	before, after int
}

// runState is the state of one call of Run.
type runState struct {
	args     []string
	outer    *runState // the call whose action made this one, or nil
	counters []runCounter
}

// startCounters takes what the last Run of cmd counted back out of each
// BoolConfig.Count in its graph. Flags of several commands can share one, so this
// happens before any command parses its arguments.
func (r *runState) startCounters(cmd *Command) {
	_ = cmd.Walk(func(sub *Command) error {
		for _, f := range sub.allFlags() {
			cf, ok := f.(countingFlag)
			if !ok {
				continue
			}
			count := cf.counter()
			if count == nil || r.hasCounter(count) {
				continue
			}
			if cmd.lastRun != nil {
				for _, last := range cmd.lastRun.counters {
					if last.count == count && last.after == *count {
						*count = last.before
					}
				}
			}
			r.counters = append(r.counters, runCounter{count: count, before: *count})
		}
		return nil
	})
}

// hasCounter reports whether this run or an outer one, which is not over yet,
// has started the counter.
func (r *runState) hasCounter(count *int) bool {
	for ; r != nil; r = r.outer {
		if slices.ContainsFunc(r.counters, func(c runCounter) bool { return c.count == count }) {
			return true
		}
	}
	return false
}

// stopCounters records the numbers that the caller gets from this run.
func (r *runState) stopCounters(cmd *Command) {
	for i, c := range r.counters {
		r.counters[i].after = *c.count
	}
	cmd.lastRun = r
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
