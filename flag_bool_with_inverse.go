package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

var DefaultInverseBoolPrefix = "no-"

type BoolWithInverseFlag struct {
	Name             string                                      `json:"name"`             // name of the flag
	Category         string                                      `json:"category"`         // category of the flag, if any
	DefaultText      string                                      `json:"defaultText"`      // default text of the flag for usage purposes
	HideDefault      bool                                        `json:"hideDefault"`      // whether to hide the default value in output
	Usage            string                                      `json:"usage"`            // usage string for help output
	Sources          ValueSourceChain                            `json:"-"`                // sources to load flag value from
	Required         bool                                        `json:"required"`         // whether the flag is required or not
	Hidden           bool                                        `json:"hidden"`           // whether to hide the flag in help output
	Deprecated       string                                      `json:"deprecated"`       // deprecation message, if set a warning is printed when the flag is set
	Local            bool                                        `json:"local"`            // whether the flag is only for this command and not accepted by subcommands
	Value            bool                                        `json:"defaultValue"`     // default value for this flag if not set by from any source
	Destination      *bool                                       `json:"-"`                // destination pointer for value when set
	Aliases          []string                                    `json:"aliases"`          // Aliases that are allowed for this flag
	TakesFile        bool                                        `json:"takesFileArg"`     // whether this flag takes a file argument, mainly for shell completion purposes
	Action           func(context.Context, *Command, bool) error `json:"-"`                // Action callback to be called when flag is set
	OnlyOnce         bool                                        `json:"onlyOnce"`         // whether this flag can be duplicated on the command line
	Validator        func(bool) error                            `json:"-"`                // custom function to validate this flag value
	ValidateDefaults bool                                        `json:"validateDefaults"` // whether to validate defaults or not
	Config           BoolConfig                                  `json:"config"`           // Additional/Custom configuration associated with this flag type
	InversePrefix    string                                      `json:"invPrefix"`        // The prefix used to indicate a negative value. Default: `env` becomes `no-env`

	// unexported fields for internal use
	flag     BoolFlag       // parses and holds the value, see value
	inverted bool           // whether the inverse name set the value
	stringer FlagStringFunc // optional per-flag override of FlagStringer
}

// value returns the flag that holds the value of bif and does everything that
// is the same for a flag without an inverse. The caller can change the fields
// of bif at any time, as with any other flag, so it gets them again.
func (bif *BoolWithInverseFlag) value() *BoolFlag {
	f := &bif.flag
	f.Name = bif.Name
	f.Sources = bif.Sources
	f.Value = bif.Value
	f.Destination = bif.Destination
	f.Config = bif.Config
	f.OnlyOnce = bif.OnlyOnce
	f.Validator = bif.Validator
	f.ValidateDefaults = bif.ValidateDefaults
	return f
}

// SetStringer overrides the [FlagStringFunc] used by this flag's String
// method. Passing nil restores the default behavior of using the
// package-level [FlagStringer]. This is used e.g. by
// [MutuallyExclusiveFlags.Stringer].
//
// Note: unlike [FlagBase], BoolWithInverseFlag.String only honors the
// stringer partially. The names segment (the part before the first tab,
// e.g. "--[no-]env, -e") is always recomputed from Name/Aliases/InversePrefix
// and cannot be overridden; only the tab-delimited details after it come
// from the stringer's output.
func (bif *BoolWithInverseFlag) SetStringer(s FlagStringFunc) {
	bif.stringer = s
}

func (bif *BoolWithInverseFlag) IsSet() bool {
	return bif.flag.IsSet()
}

func (bif *BoolWithInverseFlag) isFromSource() bool {
	return bif.flag.isFromSource()
}

func (bif *BoolWithInverseFlag) resetSource() (bool, error) {
	return bif.value().resetSource()
}

func (bif *BoolWithInverseFlag) Get() any {
	// This must not write to bif, as value does, because an action can read a
	// flag from several goroutines.
	if v := bif.flag.value; v != nil {
		return v.Get()
	}
	return bif.Value
}

func (bif *BoolWithInverseFlag) RunAction(ctx context.Context, cmd *Command) error {
	if bif.Action != nil {
		return bif.Action(ctx, cmd, bif.Get().(bool))
	}

	return nil
}

func (bif *BoolWithInverseFlag) IsLocal() bool {
	return bif.Local
}

func (bif *BoolWithInverseFlag) inversePrefix() string {
	return cmp.Or(bif.InversePrefix, DefaultInverseBoolPrefix)
}

func (bif *BoolWithInverseFlag) PreParse() error {
	bif.inverted = false
	return bif.value().PreParse()
}

func (bif *BoolWithInverseFlag) PostParse() error {
	return bif.value().PostParse()
}

func (bif *BoolWithInverseFlag) Set(name, val string) error {
	f := bif.value()
	if !f.applied {
		if err := bif.PreParse(); err != nil {
			return err
		}
	}
	if err := f.checkOnlyOnce(); err != nil {
		return err
	}

	inverted := name != bif.Name && !slices.Contains(bif.Aliases, name)
	if f.hasBeenSet && !f.fromSource && inverted != bif.inverted {
		return bif.errBothSet()
	}

	if inverted {
		// the inverse name sets the opposite of its value, so
		// --no-env=false is the same as --env=true
		v, err := strconv.ParseBool(val)
		if err != nil {
			return errors.New("parse error")
		}
		val = strconv.FormatBool(!v)
	}

	if err := f.setValue(val); err != nil {
		return err
	}
	bif.inverted = inverted
	return nil
}

// errBothSet reports that both the flag and its inverse were set, with the
// same `-` or `--` prefix the help output uses.
func (bif *BoolWithInverseFlag) errBothSet() error {
	inverse := bif.inversePrefix() + bif.Name
	return fmt.Errorf("cannot set both flags `%s%s` and `%s%s`", prefixFor(bif.Name), bif.Name, prefixFor(inverse), inverse)
}

func (bif *BoolWithInverseFlag) Names() []string {
	names := append([]string{bif.Name}, bif.Aliases...)

	for _, name := range names {
		names = append(names, bif.inversePrefix()+name)
	}

	return names
}

func (bif *BoolWithInverseFlag) IsRequired() bool {
	return bif.Required
}

func (bif *BoolWithInverseFlag) IsVisible() bool {
	return !bif.Hidden
}

// String implements the standard Stringer interface.
//
// Example for BoolFlag{Name: "env"}
// --[no-]env	(default: false)
//
// Example for BoolFlag{Name: "env", Aliases: []string{"e"}}
// --[no-]env, -e	(default: false)
func (bif *BoolWithInverseFlag) String() string {
	fs := FlagStringer
	if bif.stringer != nil {
		fs = bif.stringer
	}
	out := fs(bif)

	shown := shownNames(bif)
	names := []string{prefixFor(bif.Name) + bif.Name}
	if slices.Contains(shown, bif.inversePrefix()+bif.Name) {
		names[0] = prefixFor(bif.Name) + "[" + bif.inversePrefix() + "]" + bif.Name
	}
	for _, alias := range bif.Aliases {
		if slices.Contains(shown, alias) {
			names = append(names, prefixFor(alias)+alias)
		}
	}

	// These names replace the ones before the tab. A custom FlagStringer can
	// return text without a tab, which then all follows the names.
	return strings.Join(names, ", ") + out[max(0, strings.Index(out, "\t")):]
}

func (bif *BoolWithInverseFlag) useSeparatorsOf(cmd *Command) { bif.flag.useSeparatorsOf(cmd) }

func (bif *BoolWithInverseFlag) helpCommand() *Command { return bif.flag.command }

// IsBoolFlag returns whether the flag doesn't need to accept args
func (bif *BoolWithInverseFlag) IsBoolFlag() bool {
	return true
}

func (bif *BoolWithInverseFlag) counter() *int {
	return bif.Config.counter()
}

// Count returns the number of times this flag has been invoked
func (bif *BoolWithInverseFlag) Count() int {
	return bif.flag.Count()
}

// GetDefaultText returns the default text for this flag
func (bif *BoolWithInverseFlag) GetDefaultText() string {
	if bif.DefaultText != "" {
		return bif.DefaultText
	}
	return boolValue{}.ToString(bif.Value)
}

// GetDeprecated returns the deprecation message of the flag
func (bif *BoolWithInverseFlag) GetDeprecated() string {
	return bif.Deprecated
}

// GetCategory returns the category of the flag
func (bif *BoolWithInverseFlag) GetCategory() string {
	return bif.Category
}

func (bif *BoolWithInverseFlag) SetCategory(c string) {
	bif.Category = c
}

// GetUsage returns the usage string for the flag
func (bif *BoolWithInverseFlag) GetUsage() string {
	return bif.Usage
}

// GetEnvVars returns the env vars for this flag
func (bif *BoolWithInverseFlag) GetEnvVars() []string {
	return bif.Sources.EnvKeys()
}

// GetValue returns the flags value as string representation and an empty
// string if the flag takes no value at all.
func (bif *BoolWithInverseFlag) GetValue() string {
	return ""
}

func (bif *BoolWithInverseFlag) TakesValue() bool {
	return false
}

// IsDefaultVisible returns true if the flag is not hidden, otherwise false
func (bif *BoolWithInverseFlag) IsDefaultVisible() bool {
	return !bif.HideDefault
}

// TypeName is used for stringify/docs. For bool its a no-op
func (bif *BoolWithInverseFlag) TypeName() string {
	return "bool"
}

func (bif *BoolWithInverseFlag) SchemaType() string {
	return "boolean"
}

func (bif *BoolWithInverseFlag) SchemaItemsType() string {
	return ""
}
