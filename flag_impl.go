package cli

import (
	"context"
	"flag"
	"fmt"
	"math"
	"reflect"
	"strconv"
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

type multiValueParsingConfig struct {
	// SliceFlagSeparator is used to customize the separator for SliceFlag, the default is ","
	SliceFlagSeparator string
	// DisableSliceFlagSeparator is used to disable SliceFlagSeparator, the default is false
	DisableSliceFlagSeparator bool
	// MapFlagKeyValueSeparator is used to customize the separator for MapFlag, the default is "="
	MapFlagKeyValueSeparator string
}

// mapKeyValueSeparator returns the separator between a map flag's keys and values
func (c multiValueParsingConfig) mapKeyValueSeparator() string {
	if c.MapFlagKeyValueSeparator == "" {
		return defaultMapFlagKeyValueSeparator
	}
	return c.MapFlagKeyValueSeparator
}

type multiValueParsingConfigSetter interface {
	// configuration of parsing
	setMultiValueParsingConfig(c multiValueParsingConfig)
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
	hasBeenSet bool           // whether the flag has been set from env or file
	fromSource bool           // whether the current value came from Sources
	applied    bool           // whether the flag has been applied to a flag set already
	creator    VC             // value creator for this flag type
	value      Value          // value representing this flag's value
	stringer   FlagStringFunc // optional per-flag override of FlagStringer

	multiValueConfig *multiValueParsingConfig // last parsing config passed to value

	// text of the default Value of an interface type, as of a TextFlag or
	// GenericFlag, which parsing changes in place
	savedDefault    string
	hasSavedDefault bool
}

// GetValue returns the flags value as string representation and an empty
// string if the flag takes no value at all.
func (f *FlagBase[T, C, V]) GetValue() string {
	if f.hasSavedDefault {
		return f.savedDefault
	}
	var v V
	// Format through a value created with the flag's Config, so that e.g.
	// IntegerConfig.Base is honored, and given its parsing config, so that a
	// map flag's default shows the command's key-value separator
	cv := v.Create(f.Value, new(T), f.Config)
	if cs, ok := cv.(multiValueParsingConfigSetter); ok && f.multiValueConfig != nil {
		cs.setMultiValueParsingConfig(*f.multiValueConfig)
	}
	if tv, ok := cv.(interface{ ToString(T) string }); ok {
		return tv.ToString(f.Value)
	}
	return v.ToString(f.Value)
}

// TypeName returns the type of the flag.
func (f *FlagBase[T, C, V]) TypeName() string {
	ty := reflect.TypeOf(f.Value)
	if ty == nil {
		return ""
	}
	// convert the typename to generic type
	convertToGenericType := func(name string) string {
		switch name {
		case "float32", "float64":
			return "float"
		case "int8", "int16", "int32", "int64":
			return "int"
		case "uint8", "uint16", "uint32", "uint64", "uintptr":
			return "uint"
		}
		return strings.ToLower(name)
	}

	switch ty.Kind() {
	// if it is a Slice, then return the slice's inner type. Will nested slices be used in the future?
	case reflect.Slice:
		elemType := ty.Elem()
		return convertToGenericType(elemType.Name())
	// if it is a Map, then return the map's key and value types.
	case reflect.Map:
		keyType := ty.Key()
		valueType := ty.Elem()
		var mvc multiValueParsingConfig
		if f.multiValueConfig != nil {
			mvc = *f.multiValueConfig
		}
		return convertToGenericType(keyType.Name()) + mvc.mapKeyValueSeparator() + convertToGenericType(valueType.Name())
	default:
		return convertToGenericType(ty.Name())
	}
}

// integerSourceText renders a typed integer value in the flag's
// configured input base, so that parsing it back yields the value
// itself. A number carried by a typed source (for example a map
// source) is a value, not digits written in IntegerConfig.Base:
// re-reading its decimal text in that base would silently change
// it, and an out-of-range value could shrink until it fits
// (decimal 1000 read in base 2 becomes 8). Text sources such as
// environment variables hold digits the user wrote in that base,
// so they keep the ordinary text path: they carry no typed value,
// so raw is nil for them.
//
// The rendering uses the value's numeric value, never its String()
// method: a named integer type whose String() returns something
// else still stands for its number. That holds for every base,
// including base 10, where the flattened text of such a value
// would be its String() output and would not parse at all, while
// other bases silently succeeded. ok is false when the flag's
// config, the flag's kind, or the value is not of the affected
// kind.
func integerSourceText(raw any, config any, kind reflect.Kind) (string, bool) {
	cfg, ok := config.(IntegerConfig)
	if !ok || cfg.Base < 2 || cfg.Base > 36 {
		return "", false
	}
	if kind < reflect.Int || kind > reflect.Uintptr {
		return "", false
	}
	if raw == nil {
		return "", false
	}

	rv := reflect.ValueOf(raw)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(rv.Int(), cfg.Base), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(rv.Uint(), cfg.Base), true
	case reflect.Float32, reflect.Float64:
		// Numbers decoded from JSON or YAML arrive as float64. Only
		// an integral value in range stands for an integer; anything
		// else keeps the text path, which rejects it as before.
		fl := rv.Float()
		// The Trunc comparison also rejects NaN (NaN != NaN), and
		// the range checks below reject both infinities, so no
		// separate NaN/Inf checks are needed.
		if fl != math.Trunc(fl) {
			return "", false
		}
		if kind >= reflect.Uint && kind <= reflect.Uintptr {
			if fl < 0 || fl >= 1<<64 {
				return "", false
			}
			return strconv.FormatUint(uint64(fl), cfg.Base), true
		}
		if fl < -(1<<63) || fl >= 1<<63 {
			return "", false
		}
		return strconv.FormatInt(int64(fl), cfg.Base), true
	}

	return "", false
}

// PostParse populates the flag given the flag set and environment
func (f *FlagBase[T, C, V]) PostParse() error {
	tracef("postparse (flag=%[1]q)", f.Name)

	if !f.hasBeenSet {
		// reflect.TypeOf yields nil when T is an interface type (e.g.
		// GenericFlag) and the value is nil, so the kind has to be
		// derived defensively.
		kind := reflect.Invalid
		if ty := reflect.TypeOf(f.Value); ty != nil {
			kind = ty.Kind()
		}

		// An empty value is a value only for a string, and reads as false
		// for a bool. Any other kind has nothing to parse from it, so an
		// empty source is skipped: it neither marks the flag as set nor
		// hides a later source in the chain.
		emptyIsValue := kind == reflect.String || kind == reflect.Bool

		// No bool, number, duration or timestamp can contain surrounding
		// whitespace, such as the newline a file usually ends in, so it is
		// dropped from a source's value for those. Strings keep it unless
		// StringConfig.TrimSpace is set, and slices already trim each
		// non-string element.
		_, isTime := any(f.Value).(time.Time)
		trimSpace := (kind >= reflect.Bool && kind <= reflect.Float64) || isTime

		for _, source := range f.Sources.Chain {
			// A source that carries typed values is looked up
			// exactly once, and both the text form and the typed
			// value come from that single lookup.
			var val string
			var raw any
			var found bool
			if rs, ok := source.(textAndRawValueSource); ok {
				val, raw, found = rs.lookupTextAndRaw()
			} else {
				val, found = source.Lookup()
			}
			if kind != reflect.Slice && kind != reflect.Array {
				val = scalarSourceText(val)
			}
			if trimSpace {
				val = strings.TrimSpace(val)
			}
			if !found || (val == "" && !emptyIsValue) {
				continue
			}

			// A typed number from a source is a value, not text
			// input, so it is rendered in the flag's input base
			// instead of having its decimal text re-read in it.
			if s, ok := integerSourceText(raw, f.Config, kind); ok {
				val = s
			}

			if val == "" && kind == reflect.Bool {
				val = "false"
			}
			if err := f.Set(f.Name, val); err != nil {
				return fmt.Errorf(
					"could not parse %[1]q as %[2]T value from %[3]s for flag %[4]s: %[5]s",
					val, f.Value, source, f.Name, err,
				)
			}

			f.hasBeenSet = true
			f.fromSource = true
			break
		}
	}

	return nil
}

// pass configuration of parsing to value
func (f *FlagBase[T, C, V]) setMultiValueParsingConfig(c multiValueParsingConfig) {
	tracef("setMultiValueParsingConfig %T, %+v", f.value, f.value)
	f.multiValueConfig = &c
	if cf, ok := f.value.(multiValueParsingConfigSetter); ok {
		cf.setMultiValueParsingConfig(c)
	}
}

// newValue creates the flag's value holding the default Value.
func (f *FlagBase[T, C, V]) newValue() Value {
	dest := f.Destination
	if dest == nil {
		dest = new(T)
	}
	value := f.creator.Create(f.Value, dest, f.Config)
	// Command.Set can supply the separators before the first value exists.
	if cf, ok := value.(multiValueParsingConfigSetter); ok && f.multiValueConfig != nil {
		cf.setMultiValueParsingConfig(*f.multiValueConfig)
	}
	return value
}

func (f *FlagBase[T, C, V]) getTypedValue() T {
	value := f.value.Get()
	if typed, ok := value.(T); ok {
		return typed
	}
	// A GenericFlag's Getter may expose a payload rather than a cli.Value.
	if generic, ok := f.value.(*genericValue); ok {
		var typed T
		if generic.val != nil {
			typed = any(generic.val).(T)
		}
		return typed
	}
	return value.(T)
}

func (f *FlagBase[T, C, V]) PreParse() error {
	f.value = f.newValue()
	// flag state is per-run: a Command that is run again (tests, REPL,
	// embedded use) must not carry one run's flags into the next
	f.count = 0
	f.hasBeenSet = false
	f.fromSource = false
	f.hasSavedDefault = false

	// Validate the given default or values set from external sources as well
	if f.Validator != nil && f.ValidateDefaults {
		if err := f.Validator(f.getTypedValue()); err != nil {
			return err
		}
	}
	f.applied = true
	return nil
}

// Set applies given value from string
func (f *FlagBase[T, C, V]) Set(_ string, val string) error {
	tracef("apply (flag=%[1]q)", f.Name)

	// TODO move this phase into a separate flag initialization function
	// if flag has been applied previously then it would have already been set
	// from env or file. So no need to apply the env set again. However
	// lots of units tests prior to persistent flags assumed that the
	// flag can be applied to different flag sets multiple times while still
	// keeping the env set.
	if !f.applied {
		if err := f.PreParse(); err != nil {
			return err
		}
		f.applied = true
	}

	// save the text of the default before the first value changes it; on
	// later calls GetValue returns the saved text
	if reflect.TypeFor[T]().Kind() == reflect.Interface {
		f.savedDefault = f.GetValue()
		f.hasSavedDefault = true
	}

	// A successful override replaces the source value, even for OnlyOnce
	// flags. Parse it from scratch so slices and maps don't accumulate.
	if f.fromSource {
		// newValue also writes the default to the caller's destination.
		var saved T
		if f.Destination != nil {
			saved = *f.Destination
		}
		value := f.newValue()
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
	} else {
		if f.count == 1 && f.OnlyOnce {
			return fmt.Errorf("can't duplicate this flag")
		}
		if err := f.value.Set(val); err != nil {
			return err
		}
	}
	f.count++
	f.hasBeenSet = true
	if f.Validator != nil {
		if err := f.Validator(f.getTypedValue()); err != nil {
			return err
		}
	}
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
	bf, ok := f.creator.Create(f.Value, p, f.Config).(boolFlag)
	return !ok || !bf.IsBoolFlag()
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
	case []string, []int, []int8, []int16, []int32, []int64,
		[]uint, []uint8, []uint16, []uint32, []uint64,
		[]float32, []float64:
		return "array"
	case map[string]string:
		return "object"
	default:
		return ""
	}
}

// SchemaItemsType returns the JSON Schema element type for slice flags.
func (f *FlagBase[T, C, V]) SchemaItemsType() string {
	var zero T
	// reflect.TypeOf yields nil when T is an interface type (e.g. GenericFlag),
	// in which case there are no slice elements to describe.
	t := reflect.TypeOf(zero)
	if t != nil && t.Kind() == reflect.Slice {
		switch t.Elem().Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			return "integer"
		case reflect.Float32, reflect.Float64:
			return "number"
		case reflect.String:
			return "string"
		}
	}
	return ""
}

// IsMultiValueFlag returns true if the value type T can take multiple
// values from cmd line. This is true for slice and map type flags
func (f *FlagBase[T, C, VC]) IsMultiValueFlag() bool {
	// TBD how to specify
	if reflect.TypeOf(f.Value) == nil {
		return false
	}
	kind := reflect.TypeOf(f.Value).Kind()
	return kind == reflect.Slice || kind == reflect.Map
}

// IsLocal returns false if flag needs to be persistent across subcommands
func (f *FlagBase[T, C, VC]) IsLocal() bool {
	return f.Local
}

// IsBoolFlag returns whether the flag doesn't need to accept args
func (f *FlagBase[T, C, VC]) IsBoolFlag() bool {
	bf, ok := f.value.(boolFlag)
	return ok && bf.IsBoolFlag()
}

// Count returns the number of times this flag has been invoked
func (f *FlagBase[T, C, VC]) Count() int {
	return f.count
}
