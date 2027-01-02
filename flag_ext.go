package cli

import (
	"flag"
)

type extFlag struct {
	f *flag.Flag
	// Set of the FlagSet f is in, so that its Visit sees f as set. Not the
	// *flag.FlagSet itself: text/template's method lookup would then keep
	// all its methods, such as Parse, adding ~40 KB to every binary.
	set      func(name, value string) error
	category string
	// whether this run set the flag, and its values before and after
	hasBeenSet bool
	orig       string
	last       string
}

func (e *extFlag) PreParse() error {
	e.restoreValue()
	return nil
}

func (e *extFlag) restoreValue() {
	// A Go flag belongs to another package, so only undo what the previous
	// run set, and keep a value the program set itself, e.g. with flag.Set.
	// Restoring sets the old text again, so a value that rejects it, such
	// as klog's -log_backtrace_at (":0"), keeps the value that run set.
	if e.hasBeenSet {
		e.hasBeenSet = false
		if e.f.Value.String() == e.last {
			e.restore(e.orig)
		}
	}
}

func (e *extFlag) restore(orig string) {
	// Func and BoolFunc always stringify to "". Calling Set to restore
	// that same value would run the callback a second time.
	if e.f.Value.String() != orig {
		_ = e.f.Value.Set(orig)
	}
}

func (e *extFlag) PostParse() error {
	return nil
}

func (e *extFlag) Set(_ string, val string) error {
	orig := e.f.Value.String()
	err := e.set(e.f.Name, val)
	if err != nil {
		// flag.Int and other Go flags can write a value even on error.
		e.restore(orig)
	} else if !e.hasBeenSet {
		e.hasBeenSet = true
		e.orig = orig
	}
	e.last = e.f.Value.String()
	return err
}

func (e *extFlag) Get() any {
	// a Value without Get, such as flag.Func's, is returned as is
	if g, ok := e.f.Value.(flag.Getter); ok {
		return g.Get()
	}
	return e.f.Value
}

func (e *extFlag) Names() []string {
	return []string{e.f.Name}
}

func (e *extFlag) IsSet() bool {
	return e.hasBeenSet
}

func (e *extFlag) String() string {
	return FlagStringer(e)
}

func (e *extFlag) IsVisible() bool {
	return true
}

func (e *extFlag) TakesValue() bool {
	return !e.IsBoolFlag()
}

func (e *extFlag) IsBoolFlag() bool {
	return isBoolFlag(e.f.Value)
}

func (e *extFlag) IsDefaultVisible() bool {
	return e.f.DefValue != ""
}

func (e *extFlag) TypeName() string {
	name, _ := flag.UnquoteUsage(e.f)
	return name
}

func (e *extFlag) IsLocal() bool {
	return false
}

func (e *extFlag) GetCategory() string {
	return e.category
}

func (e *extFlag) SetCategory(c string) {
	e.category = c
}

func (e *extFlag) GetUsage() string {
	return e.f.Usage
}

func (e *extFlag) GetValue() string {
	return e.f.Value.String()
}

func (e *extFlag) GetDefaultText() string {
	return e.f.DefValue
}

func (e *extFlag) GetEnvVars() []string {
	return nil
}

func (e *extFlag) SchemaType() string {
	return scalarSchemaType(e.Get())
}

func (e *extFlag) SchemaItemsType() string {
	return ""
}
