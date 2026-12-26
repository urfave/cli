package cli

import "reflect"

type GenericFlag = FlagBase[Value, NoConfig, genericValue]

// -- Value Value
type genericValue struct {
	val Value
}

func genericTarget(v Value) Value {
	if rv := reflect.ValueOf(v); rv.Kind() == reflect.Pointer && rv.IsNil() {
		return nil
	}
	return v
}

// Below functions are to satisfy the ValueCreator interface

func (f genericValue) Create(val Value, p *Value, c NoConfig) Value {
	// Preserve an existing destination when no default was provided: unlike
	// concrete values, the nil interface cannot be used to parse input.
	if val = genericTarget(val); val != nil {
		*p = val
	}
	return &genericValue{
		val: genericTarget(*p),
	}
}

func (f genericValue) ToString(b Value) string {
	f.val = genericTarget(b)
	return f.String()
}

// Below functions are to satisfy the flag.Value interface

func (f *genericValue) Set(s string) error {
	if f.val == nil {
		return nil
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

func (f *genericValue) Get() any {
	if f.val != nil {
		return f.val.Get()
	}
	return nil
}

func (f *genericValue) String() string {
	if f.val != nil {
		return f.val.String()
	}
	return ""
}

func (f *genericValue) IsBoolFlag() bool {
	if f.val == nil {
		return false
	}
	bf, ok := f.val.(boolFlag)
	return ok && bf.IsBoolFlag()
}

// Generic looks up the value of a local GenericFlag, returns
// nil if not found
func (cmd *Command) Generic(name string) Value {
	if fl := cmd.lookupFlag(name); fl != nil {
		if v, ok := fl.Get().(Value); ok {
			tracef("generic available for flag name %[1]q with value=%[2]v (cmd=%[3]q)", name, v, cmd.Name)
			return v
		}
		if fl, ok := fl.(*GenericFlag); ok {
			if value, ok := fl.value.(*genericValue); ok {
				return value.val
			}
		}
	}

	tracef("generic NOT available for flag name %[1]q (cmd=%[2]q)", name, cmd.Name)
	return nil
}
