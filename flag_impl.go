package cli

import (
	"context"
	"flag"
	"fmt"
	"strings"
	"time"
)

// Value represents a value as used by cli.
// For now it implements the golang flag.Value interface
type Value interface {
	flag.Value
	flag.Getter
}

type boolFlag interface {
	IsBoolFlag() bool
}

// ValueCreator is responsible for creating a flag.Value emulation
// as well as custom formatting
//
//	T specifies the type
//	C specifies the config for the type
type ValueCreator[T any, C any] interface {
	Create(T, *T, C) Value
	ToString(T) string
}

// NoConfig is for flags which dont need a custom configuration
type NoConfig struct{}

// FlagBase [T,C,VC] is a generic flag base which can be used
// as a boilerplate to implement the most common interfaces
// used by urfave/cli.
//
//	T specifies the type
//	C specifies the configuration required(if any for that flag type)
//	VC specifies the value creator which creates the flag.Value emulation
type FlagBase[T any, C any, VC ValueCreator[T, C]] struct {
	Name             string                                   `json:"name"`             // name of the flag
	Category         string                                   `json:"category"`         // category of the flag, if any
	DefaultText      string                                   `json:"defaultText"`      // default text of the flag for usage purposes
	HideDefault      bool                                     `json:"hideDefault"`      // whether to hide the default value in output
	Usage            string                                   `json:"usage"`            // usage string for help output
	Sources          ValueSourceChain                         `json:"-"`                // sources to load flag value from
	Required         bool                                     `json:"required"`         // whether the flag is required or not
	Hidden           bool                                     `json:"hidden"`           // whether to hide the flag in help output
	Deprecated       string                                   `json:"deprecated"`       // deprecation message, if set a warning is printed when the flag is set
	Local            bool                                     `json:"local"`            // whether the flag is only for this command and not accepted by subcommands
	Value            T                                        `json:"defaultValue"`     // default value for this flag if not set by from any source
	Destination      *T                                       `json:"-"`                // destination pointer for value when set
	Aliases          []string                                 `json:"aliases"`          // Aliases that are allowed for this flag
	TakesFile        bool                                     `json:"takesFileArg"`     // whether this flag takes a file argument, mainly for shell completion purposes
	Action           func(context.Context, *Command, T) error `json:"-"`                // Action callback to be called when flag is set
	Config           C                                        `json:"config"`           // Additional/Custom configuration associated with this flag type
	OnlyOnce         bool                                     `json:"onlyOnce"`         // whether this flag can be duplicated on the command line
	Validator        func(T) error                            `json:"-"`                // custom function to validate this flag value
	ValidateDefaults bool                                     `json:"validateDefaults"` // whether to validate defaults or not

	// unexported fields for internal use
	count      int            // number of times the flag has been set
	hasBeenSet bool           // whether the flag has been set, by the command line or from Sources
	fromSource bool           // whether the current value came from Sources
	applied    bool           // whether PreParse has succeeded
	value      Value          // value representing this flag's value
	stringer   FlagStringFunc // optional per-flag override of FlagStringer

	multiValueConfig multiValueParsingConfig // how the command wants value to be parsed

	// text of the default Value of an interface type, as of a TextFlag or
	// GenericFlag, which parsing changes in place; nil if not saved
	savedDefault *string
}

// GetValue returns the flags value as string representation and an empty
// string if the flag takes no value at all.
func (f *FlagBase[T, C, V]) GetValue() string {
	if f.savedDefault != nil {
		return *f.savedDefault
	}
	var v V
	// Format through a value created with the flag's Config, so that e.g.
	// IntegerConfig.Base is honored, and given its parsing config, so that a
	// map flag's default shows the command's key-value separator
	if tv, ok := f.newValue(nil).(interface{ ToString(T) string }); ok {
		return tv.ToString(f.Value)
	}
	return v.ToString(f.Value)
}

// TypeName returns the type of the flag.
func (f *FlagBase[T, C, V]) TypeName() string {
	name, key := typeName(f.Value)
	if k, _ := kindOf(f.Value); k != kindMap {
		return name
	}
	return key + f.multiValueConfig.mapKeyValueSeparator() + name
}

// PostParse populates the flag given the flag set and environment
func (f *FlagBase[T, C, V]) PostParse() error {
	tracef("postparse (flag=%[1]q)", f.Name)
	if f.hasBeenSet {
		return nil
	}

	k, elem := kindOf(f.Value)

	// An empty value is a value only for a string, and reads as false for a
	// bool. Any other kind has nothing to parse from it, so an empty source is
	// skipped: it neither marks the flag as set nor hides a later source in
	// the chain.
	emptyIsValue := k == kindString || k == kindBool

	// No bool, number, duration or timestamp can contain surrounding
	// whitespace, such as the newline a file usually ends in, so it is dropped
	// from a source's value for those and for slices of them. Strings keep it
	// unless StringConfig.TrimSpace is set. For maps see trimMapText. A custom
	// flag that doesn't parse its slice or map with SliceBase or MapBase gets
	// the value unchanged.
	_, isTime := any(f.Value).(time.Time)
	_, isMultiValue := f.value.(multiValueParsingConfigSetter)
	trimSpace := k.isNumberOrBool() || isTime || isMultiValue && k == kindSlice && elem != kindString
	isMap := isMultiValue && k == kindMap

	for _, source := range f.Sources.Chain {
		val, found := source.Lookup()
		if k != kindSlice && k != kindArray {
			val = scalarSourceText(val)
		}
		if trimSpace {
			val = strings.TrimSpace(val)
		} else if isMap {
			val = f.multiValueConfig.trimMapText(val)
		}
		if !found || val == "" && !emptyIsValue {
			continue
		}

		if val == "" && k == kindBool {
			val = "false"
		}
		if err := f.Set(f.Name, val); err != nil {
			return fmt.Errorf(
				"could not parse %[1]q as %[2]T value from %[3]s for flag %[4]s: %[5]w",
				scalarSourceText(val), f.Value, source, f.Name, err,
			)
		}
		f.fromSource = true
		return nil
	}
	return nil
}

// pass configuration of parsing to value
func (f *FlagBase[T, C, V]) setMultiValueParsingConfig(c multiValueParsingConfig) {
	f.multiValueConfig = c
	if cf, ok := f.value.(multiValueParsingConfigSetter); ok {
		cf.setMultiValueParsingConfig(c)
	}
}

// newValue creates a value that holds the default Value and stores what it
// parses in dest, unless that is nil.
func (f *FlagBase[T, C, V]) newValue(dest *T) Value {
	if dest == nil {
		dest = new(T)
	}
	var vc V
	value := vc.Create(f.Value, dest, f.Config)
	// Command.Set can supply the separators before the first value exists.
	if cf, ok := value.(multiValueParsingConfigSetter); ok {
		cf.setMultiValueParsingConfig(f.multiValueConfig)
	}
	return value
}

func (f *FlagBase[T, C, V]) getTypedValue() T {
	return typedValueOf[T](f.value)
}

func typedValueOf[T any](v Value) T {
	value := v.Get()
	if typed, ok := value.(T); ok {
		return typed
	}
	// A GenericFlag's Getter may expose a payload rather than a cli.Value.
	if generic, ok := v.(*genericValue); ok {
		value = generic.val
	}
	return typedValue[T](value)
}

// typedValue returns v, which the Get method of a [Value] returned, as a T. If T
// is an interface type, v can be nil, as for a GenericFlag or TextFlag without a
// value. It has no dynamic type for the assertion then.
func typedValue[T any](v any) T {
	if v == nil && isInterface[T]() {
		var zero T
		return zero
	}
	return v.(T)
}

func (f *FlagBase[T, C, V]) PreParse() error {
	f.value = f.newValue(f.Destination)
	// flag state is per-run: a Command that is run again (tests, REPL,
	// embedded use) must not carry one run's flags into the next
	f.count = 0
	f.hasBeenSet = false
	f.fromSource = false
	f.savedDefault = nil

	// Set validates every other value, including one from Sources.
	if f.ValidateDefaults {
		if err := f.validate(); err != nil {
			return err
		}
	}
	f.applied = true
	return nil
}

// Set applies given value from string
func (f *FlagBase[T, C, V]) Set(_ string, val string) error {
	// A flag can be set without a command that runs PreParse.
	if !f.applied {
		if err := f.PreParse(); err != nil {
			return err
		}
	}
	if err := f.checkOnlyOnce(); err != nil {
		return err
	}
	return f.setValidated(val)
}

// setValidated parses val, validates the result, and only then records the
// flag as set. A value the Validator rejects changes nothing, just like a
// value that does not parse: the destination, IsSet, and Count keep their
// previous state.
func (f *FlagBase[T, C, V]) setValidated(val string) error {
	if f.Validator == nil {
		return f.setValue(val)
	}

	if isInterface[T]() {
		// A GenericFlag or TextFlag value is an object that parsing changes
		// in place, so it cannot be parsed into a scratch candidate the way
		// a concrete value can. Commit, validate, and roll back on
		// rejection, restoring the object from its previous text form the
		// same way its Set restores it after a parse error.
		count, hasBeenSet, fromSource := f.count, f.hasBeenSet, f.fromSource
		value, savedDefault := f.value, f.savedDefault
		var dest T
		if f.Destination != nil {
			dest = *f.Destination
		}
		orig := f.value.String()
		if err := f.setValue(val); err != nil {
			return err
		}
		if err := f.validate(); err != nil {
			f.count, f.hasBeenSet, f.fromSource = count, hasBeenSet, fromSource
			f.value, f.savedDefault = value, savedDefault
			if f.Destination != nil {
				*f.Destination = dest
			}
			if f.value.String() != orig {
				_ = f.value.Set(orig)
			}
			return err
		}
		return nil
	}

	candidate, err := f.parseCandidate(val)
	if err != nil {
		return err
	}
	if err := f.Validator(candidate); err != nil {
		return err
	}
	return f.setValue(val)
}

// parseCandidate parses val into a scratch value seeded the way setValue
// would commit it, without touching the flag's own value or destination:
// from scratch for a first set or an override of a value from Sources (so a
// slice or map replaces the default or source value), and seeded with the
// current value for a repeat set (so a slice appends and a map merges, and
// the Validator sees the accumulated result, as it did before).
func (f *FlagBase[T, C, V]) parseCandidate(val string) (T, error) {
	var dest T
	var value Value
	if f.fromSource || !f.hasBeenSet {
		value = f.newCandidateValue(f.Value, &dest)
	} else {
		value = f.newCandidateValue(f.getTypedValue(), &dest)
		if v, ok := value.(interface{ markHasBeenSet() }); ok {
			v.markHasBeenSet()
		}
	}
	if err := value.Set(val); err != nil {
		var zero T
		return zero, err
	}
	return typedValueOf[T](value), nil
}

// newCandidateValue is newValue for a scratch candidate: it seeds dest with
// seed instead of the default, and a bool flag's Config.Count counts into a
// scratch counter so that parsing a candidate neither counts a rejected
// value nor counts an accepted one twice.
func (f *FlagBase[T, C, V]) newCandidateValue(seed T, dest *T) Value {
	config := f.Config
	if bc, ok := any(config).(BoolConfig); ok {
		scratch := 0
		if bc.Count != nil {
			scratch = *bc.Count
		}
		bc.Count = &scratch
		config = any(bc).(C)
	}
	var vc V
	value := vc.Create(seed, dest, config)
	if cf, ok := value.(multiValueParsingConfigSetter); ok {
		cf.setMultiValueParsingConfig(f.multiValueConfig)
	}
	return value
}

func (f *FlagBase[T, C, V]) checkOnlyOnce() error {
	// The command line can override a value from Sources.
	if f.OnlyOnce && f.count > 0 && !f.fromSource {
		return fmt.Errorf("can't duplicate this flag")
	}
	return nil
}

func (f *FlagBase[T, C, V]) validate() error {
	if f.Validator == nil {
		return nil
	}
	return f.Validator(f.getTypedValue())
}

// setValue parses val and records that the flag is set. If val does not parse,
// nothing changes.
func (f *FlagBase[T, C, V]) setValue(val string) error {
	// save the text of the default before the first value changes it; on
	// later calls GetValue returns the saved text
	if isInterface[T]() {
		text := f.GetValue()
		f.savedDefault = &text
	}

	// A successful override replaces the source value, even for OnlyOnce
	// flags. Parse it from scratch so slices and maps don't accumulate.
	if f.fromSource {
		// newValue also writes the default to the caller's destination.
		var saved T
		if f.Destination != nil {
			saved = *f.Destination
		}
		value := f.newValue(f.Destination)
		if err := value.Set(val); err != nil {
			if f.Destination != nil {
				*f.Destination = saved
			}
			return err
		}
		f.value = value
		f.fromSource = false
		// the value from Sources was counted in Config as well, e.g. in
		// BoolConfig.Count, so it is taken back out of there too
		if u, ok := any(&f.Config).(interface{ uncount(int) }); ok {
			u.uncount(f.count)
		}
		f.count = 0
	} else if err := f.value.Set(val); err != nil {
		return err
	}
	f.count++
	f.hasBeenSet = true
	return nil
}

func (f *FlagBase[T, C, V]) Get() any {
	if f.value != nil {
		return f.value.Get()
	}
	return f.Value
}

// IsDefaultVisible returns true if the flag is not hidden, otherwise false
func (f *FlagBase[T, C, V]) IsDefaultVisible() bool {
	return !f.HideDefault
}

// String returns a readable representation of this value (for usage defaults)
func (f *FlagBase[T, C, V]) String() string {
	if f.stringer != nil {
		return f.stringer(f)
	}
	return FlagStringer(f)
}

// SetStringer overrides the [FlagStringFunc] used by this flag's String
// method. Passing nil restores the default behavior of using the
// package-level [FlagStringer]. This is used e.g. by
// [MutuallyExclusiveFlags.Stringer].
func (f *FlagBase[T, C, V]) SetStringer(s FlagStringFunc) {
	f.stringer = s
}

// IsSet returns whether or not the flag has been set through env or file
func (f *FlagBase[T, C, V]) IsSet() bool {
	return f.hasBeenSet
}

// isFromSource returns true if the flag's current value came from Sources
func (f *FlagBase[T, C, V]) isFromSource() bool {
	return f.fromSource
}

// Names returns the names of the flag
func (f *FlagBase[T, C, V]) Names() []string {
	return FlagNames(f.Name, f.Aliases)
}

// IsRequired returns whether or not the flag is required
func (f *FlagBase[T, C, V]) IsRequired() bool {
	return f.Required
}

// IsVisible returns true if the flag is not hidden, otherwise false
func (f *FlagBase[T, C, V]) IsVisible() bool {
	return !f.Hidden
}

// GetDeprecated returns the deprecation message of the flag
func (f *FlagBase[T, C, V]) GetDeprecated() string {
	return f.Deprecated
}

// GetCategory returns the category of the flag
func (f *FlagBase[T, C, V]) GetCategory() string {
	return f.Category
}

func (f *FlagBase[T, C, V]) SetCategory(c string) {
	f.Category = c
}

// GetUsage returns the usage string for the flag
func (f *FlagBase[T, C, V]) GetUsage() string {
	return f.Usage
}

// GetEnvVars returns the env vars for this flag
func (f *FlagBase[T, C, V]) GetEnvVars() []string {
	return f.Sources.EnvKeys()
}

// TakesValue returns true if the flag takes a value, otherwise false
func (f *FlagBase[T, C, V]) TakesValue() bool {
	// ask a value created like the parser's, so that help and parsing agree;
	// Create may write to the destination, so give it a copy
	p := new(T)
	if f.Destination != nil {
		*p = *f.Destination
	}
	var vc V
	return !isBoolFlag(vc.Create(f.Value, p, f.Config))
}

// takesFile returns true if the flag's value is a file path, for shell completion
func (f *FlagBase[T, C, V]) takesFile() bool {
	return f.TakesFile && f.TakesValue()
}

// GetDefaultText returns the default text for this flag
func (f *FlagBase[T, C, V]) GetDefaultText() string {
	return f.DefaultText
}

// RunAction executes flag action if set
func (f *FlagBase[T, C, V]) RunAction(ctx context.Context, cmd *Command) error {
	if f.Action != nil {
		return f.Action(ctx, cmd, f.getTypedValue())
	}

	return nil
}

// SchemaType returns the JSON Schema type for the flag's value type.
func (f *FlagBase[T, C, V]) SchemaType() string {
	var zero T
	switch any(zero).(type) {
	case []string, []int, []int8, []int16, []int32, []int64,
		[]uint, []uint8, []uint16, []uint32, []uint64,
		[]float32, []float64:
		return "array"
	case map[string]string:
		return "object"
	}
	return scalarSchemaType(zero)
}

// scalarSchemaType returns the JSON Schema type of a value that is neither a
// slice nor a map, or "" if it is none of the types of this package's flags.
func scalarSchemaType(v any) string {
	switch v.(type) {
	case bool:
		return "boolean"
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return "integer"
	case float32, float64:
		return "number"
	case string:
		return "string"
	case time.Duration:
		return "duration"
	case time.Time:
		return "date-time"
	}
	return ""
}

// SchemaItemsType returns the JSON Schema element type for slice flags.
func (f *FlagBase[T, C, V]) SchemaItemsType() string {
	var zero T
	k, elem := kindOf(zero)
	if k != kindSlice {
		return ""
	}
	switch elem {
	case kindInteger:
		return "integer"
	case kindFloat:
		return "number"
	case kindString:
		return "string"
	}
	return ""
}

// IsMultiValueFlag returns true if the value type T can take multiple
// values from cmd line. This is true for slice and map type flags
func (f *FlagBase[T, C, VC]) IsMultiValueFlag() bool {
	k, _ := kindOf(f.Value)
	return k == kindSlice || k == kindMap
}

// IsLocal returns false if flag needs to be persistent across subcommands
func (f *FlagBase[T, C, VC]) IsLocal() bool {
	return f.Local
}

// IsBoolFlag returns whether the flag doesn't need to accept args
func (f *FlagBase[T, C, VC]) IsBoolFlag() bool {
	if f.value == nil {
		return !f.TakesValue()
	}
	return isBoolFlag(f.value)
}

// Count returns the number of times this flag has been invoked
func (f *FlagBase[T, C, VC]) Count() int {
	return f.count
}
