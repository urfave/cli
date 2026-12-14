package cli

import (
	"cmp"
	"errors"
	"fmt"
	"time"
)

type TimestampFlag = FlagBase[time.Time, TimestampConfig, timestampValue]

// TimestampConfig defines the config for timestamp flags
type TimestampConfig struct {
	Timezone *time.Location
	// Available layouts for flag value.
	//
	// Note that value for formats with missing year/date will be interpreted as current year/date respectively.
	//
	// Read more about time layouts: https://pkg.go.dev/time#pkg-constants
	Layouts []string
}

// timestampValue wrap to satisfy golang's flag interface.
type timestampValue struct {
	timestamp  *time.Time
	hasBeenSet bool
	layouts    []string
	location   *time.Location
}

var _ ValueCreator[time.Time, TimestampConfig] = timestampValue{}

// Below functions are to satisfy the ValueCreator interface

func (t timestampValue) Create(val time.Time, p *time.Time, c TimestampConfig) Value {
	*p = val
	return &timestampValue{
		timestamp: p,
		layouts:   c.Layouts,
		location:  c.Timezone,
	}
}

func (t timestampValue) ToString(b time.Time) string {
	if b.IsZero() {
		return ""
	}
	t.timestamp = &b
	return t.String()
}

// Below functions are to satisfy the Value interface

// Parses the string value to timestamp
func (t *timestampValue) Set(value string) error {
	var timestamp time.Time
	var err error

	if t.location == nil {
		t.location = time.UTC
	}

	if len(t.layouts) == 0 {
		return errors.New("got nil/empty layouts slice")
	}

	for _, layout := range t.layouts {
		var locErr error

		timestamp, locErr = t.parse(layout, value)
		if locErr != nil {
			if err == nil {
				err = locErr
				continue
			}

			err = newMultiError(err, locErr)
			continue
		}

		err = nil
		break
	}

	if err != nil {
		return err
	}

	if t.timestamp != nil {
		*t.timestamp = timestamp
	}
	t.hasBeenSet = true
	return nil
}

func (t *timestampValue) parse(layout, value string) (time.Time, error) {
	ts, err := time.ParseInLocation(layout, value, t.location)
	// When the layout omits the year, resolving a zone abbreviation can move
	// the parsed time across the boundary of year zero.
	if err != nil || ts.Year() > 1 {
		return ts, err
	}

	hasYear, hasDate := layoutFields(layout)
	if hasYear {
		return ts, nil // Preserve the explicitly supplied year.
	}

	// Supply the missing calendar fields before resolving the clock and zone.
	// Year zero can have different zone offsets and leap days from today.
	prefix := "2006-"
	if !hasDate {
		prefix = time.DateOnly + " "
	}
	now := time.Now().In(ts.Location())
	return time.ParseInLocation(prefix+layout, now.Format(prefix)+value, t.location)
}

// layoutFields reports whether layout carries a year and month/day components,
// probed by round-tripping a reference date that is not January 1 of year 0.
func layoutFields(layout string) (hasYear, hasDate bool) {
	ref := time.Date(2, time.March, 4, 5, 6, 7, 0, time.UTC)
	if p, err := time.Parse(layout, ref.Format(layout)); err == nil {
		hasYear = p.Year() != 0
		hasDate = p.Month() != time.January || p.Day() != 1
	}
	return hasYear, hasDate
}

// String returns a readable representation of this value (for usage defaults)
func (t *timestampValue) String() string {
	// Format with the first layout, in the location Set parses in, so that
	// the text can be passed back to the flag
	if t.timestamp != nil && len(t.layouts) > 0 {
		location := cmp.Or(t.location, time.UTC)
		return t.timestamp.In(location).Format(t.layouts[0])
	}
	return fmt.Sprintf("%v", t.timestamp)
}

// Get returns the flag structure
func (t *timestampValue) Get() any {
	return *t.timestamp
}

// Timestamp gets the timestamp from a flag name
func (cmd *Command) Timestamp(name string) time.Time {
	if v, ok := cmd.Value(name).(time.Time); ok {
		tracef("time.Time available for flag name %[1]q with value=%[2]v (cmd=%[3]q)", name, v, cmd.Name)
		return v
	}

	tracef("time.Time NOT available for flag name %[1]q (cmd=%[2]q)", name, cmd.Name)
	return time.Time{}
}
