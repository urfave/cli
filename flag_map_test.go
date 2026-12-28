package cli

import (
	"maps"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapFlag(t *testing.T) {
	tests := []struct {
		name    string
		value   map[string]string
		env     string
		args    []string
		want    map[string]string
		wantErr string
	}{
		{name: "not set", want: map[string]string{}},
		{name: "default", value: map[string]string{"a": "1"}, want: map[string]string{"a": "1"}},
		{
			name: "repeated under all names",
			args: []string{"--labels", "a=1,b=2", "-l", "c=", "--tags", "b=3"},
			want: map[string]string{"a": "1", "b": "3", "c": ""},
		},
		{
			name:  "arguments replace the default",
			value: map[string]string{"a": "1"},
			args:  []string{"-l", "b=2", "-l", "b=3,c=4"},
			want:  map[string]string{"b": "3", "c": "4"},
		},
		{name: "env", env: "two words=a value", want: map[string]string{"two words": "a value"}},
		{name: "env replaces the default", value: map[string]string{"a": "1"}, env: "b=2", want: map[string]string{"b": "2"}},
		{
			name:    "error keeps the default",
			value:   map[string]string{"a": "1"},
			args:    []string{"-l", "b=2,malformed"},
			want:    map[string]string{"a": "1"},
			wantErr: `invalid value "b=2,malformed" for flag -l: item "malformed" is missing separator "="`,
		},
		{
			name:    "error keeps the previous entries",
			value:   map[string]string{"a": "1"},
			args:    []string{"-l", "b=2", "-l", "b=3,c=4,malformed"},
			want:    map[string]string{"b": "2"},
			wantErr: `invalid value "b=3,c=4,malformed" for flag -l: item "malformed" is missing separator "="`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// An empty variable is skipped.
			t.Setenv("APP_LABELS", tt.env)
			value, destination := maps.Clone(tt.value), map[string]string{"old": ""}
			cmd := &Command{Flags: []Flag{&StringMapFlag{
				Name:        "labels",
				Aliases:     []string{"l", "tags"},
				Value:       value,
				Destination: &destination,
				Sources:     EnvVars("APP_LABELS"),
			}}}

			_, err := run(t, cmd, tt.args...)
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.want, cmd.StringMap("labels"))
			assert.Equal(t, tt.want, destination)
			assert.Equal(t, tt.value, value)
		})
	}
}

func TestMapFlagCommandSet(t *testing.T) {
	cmd := &Command{Flags: []Flag{&StringMapFlag{Name: "labels"}}}
	mustRun(t, cmd)
	require.NoError(t, cmd.Set("labels", "a=b"))
	require.NoError(t, cmd.Set("labels", "c="))
	assert.Equal(t, map[string]string{"a": "b", "c": ""}, cmd.StringMap("labels"))
	assert.Nil(t, cmd.StringMap("missing"))
}

func TestMapFlagTrimSpace(t *testing.T) {
	cmd := &Command{Flags: []Flag{
		&StringMapFlag{Name: "keep"},
		&StringMapFlag{Name: "trim", Config: StringConfig{TrimSpace: true}},
	}}
	mustRun(t, cmd, "--keep", "a=1, b= 2 ", "--trim", "a=1, b= 2 ")
	assert.Equal(t, map[string]string{"a": "1", " b": " 2 "}, cmd.StringMap("keep"))
	assert.Equal(t, map[string]string{"a": "1", "b": "2"}, cmd.StringMap("trim"))
}

// Like slice flags, a map flag with non-string values trims the spaces
// around each pair, so "a=1, b= 2" does not create a " b" key or fail
// to parse the second value.
func TestMapFlagTrimsNonStringPairs(t *testing.T) {
	type intMap = MapBase[int, IntegerConfig, intValue[int]]
	cmd := &Command{Flags: []Flag{
		&FlagBase[map[string]int, IntegerConfig, intMap]{Name: "limits"},
	}}
	mustRun(t, cmd, "--limits", "a=1, b= 2")
	assert.Equal(t, map[string]int{"a": 1, "b": 2}, cmd.Value("limits"))
}

func TestMapFlagString(t *testing.T) {
	type (
		intMap  = MapBase[int, IntegerConfig, intValue[int]]
		timeMap = MapBase[time.Time, TimestampConfig, timestampValue]
	)

	tests := []struct {
		name string
		flag Flag
		want string
	}{
		{"no default", &StringMapFlag{Name: "foo"}, "--foo string=string [ --foo string=string ]\t"},
		{
			"default without a value", &StringMapFlag{Name: "f", Value: map[string]string{"Lipstick": ""}},
			"-f string=string [ -f string=string ]\t" + `(default: Lipstick="")`,
		},
		{
			"sorted default", &StringMapFlag{Name: "dee", Aliases: []string{"d"}, Value: map[string]string{"dooo": "", "Inka": "Dinka"}},
			"--dee string=string, -d string=string [ --dee string=string, -d string=string ]\t" + `(default: Inka="Dinka", dooo="")`,
		},
		{
			"env", &StringMapFlag{Name: "f", Value: map[string]string{"a": ""}, Sources: EnvVars("APP_LABELS")},
			withEnvHint([]string{"APP_LABELS"}, "-f string=string [ -f string=string ]\t"+`(default: a="")`),
		},
		{
			"env without a default", &StringMapFlag{Name: "f", Sources: EnvVars("APP_LABELS")},
			withEnvHint([]string{"APP_LABELS"}, "-f string=string [ -f string=string ]\t"),
		},
		{
			"integer base",
			&FlagBase[map[string]int, IntegerConfig, intMap]{
				Name: "f", Value: map[string]int{"a": 255, "b": 16}, Config: IntegerConfig{Base: 16},
			},
			"-f string=int [ -f string=int ]\t(default: a=ff, b=10)",
		},
		{
			"timestamp layout",
			&FlagBase[map[string]time.Time, TimestampConfig, timeMap]{
				Name:   "f",
				Value:  map[string]time.Time{"start": time.Date(2026, time.December, 18, 0, 0, 0, 0, time.UTC)},
				Config: TimestampConfig{Layouts: []string{time.DateOnly}},
			},
			"-f string=time [ -f string=time ]\t(default: start=2026-12-18)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.flag.String())
		})
	}
}

func TestMapFlagValueString(t *testing.T) {
	type intMap = MapBase[int, IntegerConfig, intValue[int]]

	tests := []struct {
		name  string
		value Value
		want  string
	}{
		{"string", NewStringMap(map[string]string{"a": "b"}), "map[a:b]"},
		{"interface type", NewMapBase[any, NoConfig, anyValue](map[string]any{"a": 42}), "map[string]interface {}{a=42}"},
		{
			"integer base",
			intMap{}.Create(map[string]int{"a": 255, "b": 16}, new(map[string]int), IntegerConfig{Base: 16}),
			"map[string]int{a=ff, b=10}",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.value.String())
		})
	}
}

func TestMapFlagZeroValue(t *testing.T) {
	value := new(MapBase[float64, NoConfig, floatValue[float64]])
	assert.Equal(t, map[string]float64{}, value.Value())
	assert.Equal(t, map[string]float64{}, value.Get())
	assert.Equal(t, "map[string]float64{}", value.String())

	require.Error(t, value.Set("a=value"))
	assert.Equal(t, map[string]float64{}, value.Get())
	require.NoError(t, value.Set("a=1.5"))
	assert.Equal(t, map[string]float64{"a": 1.5}, value.Get())
}

func TestMapFlagElementError(t *testing.T) {
	value := NewMapBase[float64, NoConfig, floatValue[float64]](nil)
	require.ErrorContains(t, value.Set("a=1.5,b=value"), "strconv.ParseFloat")
	assert.Empty(t, value.Value())
}

func TestMapFlagSerialized(t *testing.T) {
	t.Run("replaces the entries", func(t *testing.T) {
		var destination map[string]string
		value := StringMap{}.Create(map[string]string{"old": "0"}, &destination, StringConfig{})
		for _, want := range []map[string]string{{"a": "1"}, {"b": "2", "c": "="}, {}, nil} {
			require.NoError(t, value.Set(NewStringMap(want).Serialize()))
			assert.Equal(t, want, value.Get())
			assert.Equal(t, want, destination)
		}

		require.NoError(t, value.Set("new=3"))
		assert.Equal(t, map[string]string{"new": "3"}, destination)
	})

	for name, serialized := range map[string]string{
		"malformed":             "{not json",
		"value of another type": `{"bad":42}`,
	} {
		t.Run(name, func(t *testing.T) {
			value := NewStringMap(map[string]string{"old": "0"})
			require.ErrorContains(t, value.Set(slPfx()+serialized), "could not parse serialized map value")
			assert.Equal(t, map[string]string{"old": "0"}, value.Value())

			// The failed value doesn't count: the next one replaces the default.
			require.NoError(t, value.Set("a=1"))
			require.ErrorContains(t, value.Set(slPfx()+serialized), "could not parse serialized map value")
			assert.Equal(t, map[string]string{"a": "1"}, value.Value())
		})
	}
}
