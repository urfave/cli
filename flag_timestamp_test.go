package cli

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTimestampFlagLayouts(t *testing.T) {
	west := time.FixedZone("UTC-7", -7*60*60)

	tests := []struct {
		name   string
		config TimestampConfig
		text   string
		want   time.Time
	}{
		{"one layout", TimestampConfig{Layouts: []string{time.RFC3339}}, "2006-01-02T15:04:05Z", time.Date(2006, time.January, 2, 15, 4, 5, 0, time.UTC)},
		{"first layout", TimestampConfig{Layouts: []string{time.DateTime, time.RFC1123}}, "2006-01-02 15:04:05", time.Date(2006, time.January, 2, 15, 4, 5, 0, time.UTC)},
		{"last layout", TimestampConfig{Layouts: []string{"foo", time.RFC3339, "bar", time.DateTime}}, "2006-01-02 15:04:05", time.Date(2006, time.January, 2, 15, 4, 5, 0, time.UTC)},
		{"timezone", TimestampConfig{Layouts: []string{time.ANSIC}, Timezone: west}, "Mon Jan 2 08:04:05 2006", time.Date(2006, time.January, 2, 8, 4, 5, 0, west)},

		// Year zero in the text is not a missing year.
		{"year zero", TimestampConfig{Layouts: []string{time.RFC3339}}, "0000-02-29T12:34:56Z", time.Date(0, time.February, 29, 12, 34, 56, 0, time.UTC)},
		{"first day of year zero", TimestampConfig{Layouts: []string{time.DateOnly}}, "0000-01-01", time.Date(0, time.January, 1, 0, 0, 0, 0, time.UTC)},
		{"year zero without a date", TimestampConfig{Layouts: []string{"2006 15:04"}}, "0000 12:34", time.Date(0, time.January, 1, 12, 34, 0, 0, time.UTC)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{&TimestampFlag{Name: "time", Config: tt.config}}, Action: noop}
			mustRun(t, cmd, "--time", tt.text)
			assert.Equal(t, tt.want, cmd.Timestamp("time"))
		})
	}
}

// A layout without a year or a date takes it from the current time.
func TestTimestampFlagPartialLayouts(t *testing.T) {
	west := time.FixedZone("UTC-5", -5*60*60)
	east := time.FixedZone("UTC+2", 2*60*60)
	paris, err := time.LoadLocation("Europe/Paris")
	require.NoError(t, err)
	newYork, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	inLeapYear := time.Date(2000, time.June, 7, 12, 0, 0, 0, time.UTC)
	inCommonYear := time.Date(2001, time.June, 7, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		now    time.Time
		config TimestampConfig
		text   string
		want   time.Time
	}{
		{"Kitchen", inCommonYear, TimestampConfig{Layouts: []string{time.Kitchen}}, "3:04PM", time.Date(2001, time.June, 7, 15, 4, 0, 0, time.UTC)},
		{"TimeOnly", inCommonYear, TimestampConfig{Layouts: []string{time.TimeOnly}}, "15:04:05", time.Date(2001, time.June, 7, 15, 4, 5, 0, time.UTC)},
		{"Stamp", inCommonYear, TimestampConfig{Layouts: []string{time.Stamp}}, "Jun  7 15:04:05", time.Date(2001, time.June, 7, 15, 4, 5, 0, time.UTC)},
		{"StampMilli", inCommonYear, TimestampConfig{Layouts: []string{time.StampMilli}}, "Jun  7 15:04:05.123", time.Date(2001, time.June, 7, 15, 4, 5, 123_000_000, time.UTC)},
		{"StampMicro", inCommonYear, TimestampConfig{Layouts: []string{time.StampMicro}}, "Jun  7 15:04:05.123456", time.Date(2001, time.June, 7, 15, 4, 5, 123_456_000, time.UTC)},
		{"StampNano", inCommonYear, TimestampConfig{Layouts: []string{time.StampNano}}, "Jun  7 15:04:05.123456789", time.Date(2001, time.June, 7, 15, 4, 5, 123_456_789, time.UTC)},

		{"month and day", inCommonYear, TimestampConfig{Layouts: []string{"01-02"}}, "03-04", time.Date(2001, time.March, 4, 0, 0, 0, 0, time.UTC)},
		{"January 1", inCommonYear, TimestampConfig{Layouts: []string{"01-02"}}, "01-01", time.Date(2001, time.January, 1, 0, 0, 0, 0, time.UTC)},
		{"January 1 with a time", inCommonYear, TimestampConfig{Layouts: []string{"Jan _2 15:04:05"}}, "Jan  1 06:07:08", time.Date(2001, time.January, 1, 6, 7, 8, 0, time.UTC)},
		{"February 29", inLeapYear, TimestampConfig{Layouts: []string{"01-02"}}, "02-29", time.Date(2000, time.February, 29, 0, 0, 0, 0, time.UTC)},
		{"day of a leap year", inLeapYear, TimestampConfig{Layouts: []string{"002"}}, "061", time.Date(2000, time.March, 1, 0, 0, 0, 0, time.UTC)},
		{"day of a common year", inCommonYear, TimestampConfig{Layouts: []string{"002"}}, "061", time.Date(2001, time.March, 2, 0, 0, 0, 0, time.UTC)},
		{"day of the year with a time", inCommonYear, TimestampConfig{Layouts: []string{"__2 15:04"}}, "365 12:34", time.Date(2001, time.December, 31, 12, 34, 0, 0, time.UTC)},
		// The first layout reads February 29, which 2001 doesn't have.
		{"second layout for a missing day", inCommonYear, TimestampConfig{Layouts: []string{"01-02", "15-04"}}, "02-29", time.Date(2001, time.June, 7, 2, 29, 0, 0, time.UTC)},

		// The current date is the one in the timezone, not the one in UTC.
		{"time while UTC is a day ahead", time.Date(2001, time.March, 2, 1, 0, 0, 0, time.UTC), TimestampConfig{Layouts: []string{"15:04"}, Timezone: west}, "12:00", time.Date(2001, time.March, 1, 12, 0, 0, 0, west)},
		{"time while UTC is a day behind", time.Date(2001, time.March, 1, 23, 0, 0, 0, time.UTC), TimestampConfig{Layouts: []string{"15:04"}, Timezone: east}, "12:00", time.Date(2001, time.March, 2, 12, 0, 0, 0, east)},
		{"time on the next day in UTC", inCommonYear, TimestampConfig{Layouts: []string{"15:04"}, Timezone: west}, "20:00", time.Date(2001, time.June, 7, 20, 0, 0, 0, west)},
		{"time on the previous day in UTC", inCommonYear, TimestampConfig{Layouts: []string{"15:04"}, Timezone: east}, "01:00", time.Date(2001, time.June, 7, 1, 0, 0, 0, east)},
		{"time with an offset", inCommonYear, TimestampConfig{Layouts: []string{"15:04 -0700"}}, "20:00 -0500", time.Date(2001, time.June, 7, 20, 0, 0, 0, time.FixedZone("", -5*60*60))},

		// An abbreviation is resolved on the resulting date, not in year zero.
		{"time with a winter abbreviation", time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC), TimestampConfig{Layouts: []string{"15:04 MST"}, Timezone: paris}, "00:01 CET", time.Date(2000, time.January, 1, 0, 1, 0, 0, paris)},
		{"time with a summer abbreviation", inLeapYear, TimestampConfig{Layouts: []string{"15:04 MST"}, Timezone: paris}, "15:04 CEST", time.Date(2000, time.June, 7, 15, 4, 0, 0, paris)},
		{"date with an abbreviation", inLeapYear, TimestampConfig{Layouts: []string{"01-02 15:04 MST"}, Timezone: newYork}, "12-31 23:58 EST", time.Date(2000, time.December, 31, 23, 58, 0, 0, newYork)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// The clock in the bubble starts at the beginning of 2000, and
				// this moves it without waiting.
				time.Sleep(time.Until(tt.now))

				cmd := &Command{Flags: []Flag{&TimestampFlag{Name: "time", Config: tt.config}}, Action: noop}
				mustRun(t, cmd, "--time", tt.text)
				assert.Equal(t, tt.want, cmd.Timestamp("time"))
			})
		})
	}
}

func TestTimestampFlagErrors(t *testing.T) {
	const text = "2006-01-02T15:04:05Z"

	for _, layouts := range [][]string{
		{"foo"},
		{""},
		{"Jan 2, 2006 at 3:04pm (MST)"},
		{"foo", "", "15:04", time.DateOnly},
	} {
		t.Run(fmt.Sprintf("%q", layouts), func(t *testing.T) {
			// Every layout reports its own error, on a line each.
			var want []string
			for _, layout := range layouts {
				_, err := time.Parse(layout, text)
				require.Error(t, err)
				want = append(want, err.Error())
			}

			_, err := run(t, &Command{
				Flags:  []Flag{&TimestampFlag{Name: "time", Config: TimestampConfig{Layouts: layouts}}},
				Action: noop,
			}, "--time", text)
			assert.EqualError(t, err, `invalid value "`+text+`" for flag -time: `+strings.Join(want, "\n"))
		})
	}

	t.Run("no layouts", func(t *testing.T) {
		_, err := run(t, &Command{Flags: []Flag{&TimestampFlag{Name: "time"}}, Action: noop}, "--time", text)
		assert.EqualError(t, err, `invalid value "`+text+`" for flag -time: got nil/empty layouts slice`)
	})
}

// Run returns the error of a value that matches none of several layouts, like
// that of any other invalid value, and does not exit.
func TestTimestampErrorDoesNotExit(t *testing.T) {
	config := TimestampConfig{Layouts: []string{time.DateOnly, time.DateTime}}

	tests := []struct {
		name string
		cmd  *Command
		args []string
	}{
		{
			name: "argument",
			cmd:  &Command{Arguments: []Argument{&TimestampArg{Name: "time", Config: config}}, Action: noop},
			args: []string{"tomorrow"},
		},
		{
			name: "flag with OnUsageError",
			cmd: &Command{
				Flags:        []Flag{&TimestampFlag{Name: "time", Config: config}},
				OnUsageError: func(_ context.Context, _ *Command, err error, _ bool) error { return err },
				Action:       noop,
			},
			args: []string{"--time", "tomorrow"},
		},
		{
			name: "flag set by the action",
			cmd: &Command{
				Flags:  []Flag{&TimestampFlag{Name: "time", Config: config}},
				Action: func(_ context.Context, cmd *Command) error { return cmd.Set("time", "tomorrow") },
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			codes := captureExit(t)
			output := captureErrWriter(t)

			_, err := run(t, tt.cmd, tt.args...)

			assert.ErrorAs(t, err, new(*time.ParseError))
			assert.Empty(t, *codes)
			assert.Empty(t, output.String())
		})
	}
}

// These days exist in year zero, which the time package reads them in.
func TestTimestampFlagMissingDay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(time.Date(2001, time.June, 7, 12, 0, 0, 0, time.UTC)))

		for layout, text := range map[string]string{"01-02": "02-29", "002": "366"} {
			f := &TimestampFlag{Name: "time", Config: TimestampConfig{Layouts: []string{layout}}}
			assert.ErrorContains(t, f.Set("time", text), "out of range")
		}
	})
}

func TestTimestampFlagDefaultInLayout(t *testing.T) {
	value := time.Date(2024, time.March, 15, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		config TimestampConfig
		want   string
	}{
		{"layout", TimestampConfig{Layouts: []string{"2006-01-02 15:04"}}, "2024-03-15 12:00"},
		{"first of two layouts", TimestampConfig{Layouts: []string{time.RFC3339, time.DateOnly}}, "2024-03-15T12:00:00Z"},
		{"timezone", TimestampConfig{Layouts: []string{"2006-01-02 15:04"}, Timezone: time.FixedZone("UTC-4", -4*60*60)}, "2024-03-15 08:00"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &TimestampFlag{Name: "since", Value: value, Config: tt.config}
			assert.Equal(t, "--since time\t(default: "+tt.want+")", f.String())

			// The text shown in the help can be passed to the flag.
			cmd := &Command{Flags: []Flag{&TimestampFlag{Name: "since", Config: tt.config}}, Action: noop}
			mustRun(t, cmd, "--since", tt.want)
			assert.Equal(t, value, cmd.Timestamp("since").UTC())
		})
	}
}
