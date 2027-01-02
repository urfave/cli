package cli

import "reflect"

type GenericFlag = FlagBase[Value, NoConfig, genericValue]

// -- Value Value
type genericValue struct {
	val Value
}

// Below functions are to satisfy the ValueCreator interface

func (f genericValue) Create(val Value, p *Value, c NoConfig) Value {
	// Preserve an existing destination when no default was provided: unlike
	// concrete values, the nil interface cannot be used to parse input. A nil
	// pointer is no default either, but it is kept if there is no destination,
	// because its Set may work without one.
	if !isNil(val) || *p == nil {
		*p = val
	}
	return &genericValue{
		val: *p,
	}
}

func (f genericValue) ToString(b Value) string {
	f.val = b
	return f.String()
}

// Below functions are to satisfy the flag.Value interface

func (f *genericValue) Set(s string) error {
	if f.val == nil {
		return nil
	}
	if isNil(f.val) {
		return f.val.Set(s)
	}
	orig := f.val.String()
	err := f.val.Set(s)
	// flag.Int's Value and others can write a value even on error. An
	// unchanged one is left alone, because Set may append to a list.
	if err != nil && f.val.String() != orig {
		_ = f.val.Set(orig)
	}
	return err
}

// snapshot copies what the pointer points to, if the copy is complete. Setting
// the old text again, as for a TextFlag, would append to a list.
func (f *genericValue) snapshot() func() {
	if isNil(f.val) || reflect.TypeOf(f.val).Kind() != reflect.Pointer {
		return nil
	}
	target := reflect.ValueOf(f.val).Elem()
	if sharesMemory(target) {
		return nil
	}
	saved := reflect.New(target.Type()).Elem()
	saved.Set(target)
	return func() { target.Set(saved) }
}

func (f *genericValue) Get() any {
	if f.val != nil {
		return f.val.Get()
	}
	return nil
}

func (f *genericValue) String() string {
	if !isNil(f.val) {
		return f.val.String()
	}
	return ""
}

func (f *genericValue) IsBoolFlag() bool {
	return isBoolFlag(f.val)
}

// Generic looks up the value of a local GenericFlag, returns
// nil if not found
func (cmd *Command) Generic(name string) Value {
	if fl := cmd.lookupFlag(name); fl != nil {
		if v, ok := fl.Get().(Value); ok {
			return v
		}
		if fl, ok := fl.(*GenericFlag); ok {
			if value, ok := fl.value.(*genericValue); ok {
				return value.val
			}
		}
	}

	return nil
}
