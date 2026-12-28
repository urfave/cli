package cli

import (
	"flag"
	"fmt"
	"log/slog"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestFlagString(t *testing.T) {
	when := time.Date(2020, time.April, 10, 1, 1, 1, 1, time.UTC)
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	fs.Int("flag", 5, "")

	tests := []struct {
		name string
		flag Flag
		want string
	}{
		// A bool flag takes no value, so its default is not shown.
		{"bool", &BoolFlag{Name: "flag", Value: true}, "--flag\t"},
		{"bool with inverse", &BoolWithInverseFlag{Name: "flag"}, "--[no-]flag\t(default: false)"},

		{"string", &StringFlag{Name: "flag", Value: "a b"}, "--flag string\t(default: \"a b\")"},
		{"empty string", &StringFlag{Name: "flag"}, "--flag string\t"},
		{"int", &IntFlag{Name: "flag"}, "--flag int\t(default: 0)"},
		{"int8", &Int8Flag{Name: "flag", Value: -8}, "--flag int\t(default: -8)"},
		{"int16", &Int16Flag{Name: "flag", Value: -16}, "--flag int\t(default: -16)"},
		{"int32", &Int32Flag{Name: "flag", Value: -32}, "--flag int\t(default: -32)"},
		{"int64", &Int64Flag{Name: "flag", Value: -8589934582}, "--flag int\t(default: -8589934582)"},
		{"uint", &UintFlag{Name: "flag"}, "--flag uint\t(default: 0)"},
		{"uint8", &Uint8Flag{Name: "flag", Value: 8}, "--flag uint\t(default: 8)"},
		{"uint16", &Uint16Flag{Name: "flag", Value: 16}, "--flag uint\t(default: 16)"},
		{"uint32", &Uint32Flag{Name: "flag", Value: 32}, "--flag uint\t(default: 32)"},
		{"uint64", &Uint64Flag{Name: "flag", Value: 8589934582}, "--flag uint\t(default: 8589934582)"},
		{"float", &FloatFlag{Name: "flag"}, "--flag float\t(default: 0)"},
		{"float32", &Float32Flag{Name: "flag", Value: 0.1}, "--flag float\t(default: 0.1)"},
		{"float64", &Float64Flag{Name: "flag", Value: 100}, "--flag float\t(default: 100)"},
		{"duration", &DurationFlag{Name: "flag", Value: time.Second}, "--flag duration\t(default: 1s)"},
		{"zero duration", &DurationFlag{Name: "flag"}, "--flag duration\t(default: 0s)"},
		{"timestamp", &TimestampFlag{Name: "flag", Value: when}, "--flag time\t(default: 2020-04-10 01:01:01.000000001 +0000 UTC)"},
		{"zero timestamp", &TimestampFlag{Name: "flag"}, "--flag time\t"},
		{"generic", &GenericFlag{Name: "flag", Value: &genericStub{text: "a,b"}}, "--flag value\t(default: a,b)"},
		{"generic without a value", &GenericFlag{Name: "flag"}, "--flag value\t"},
		{"text", &TextFlag{Name: "flag", Value: &when}, "--flag value\t(default: 2020-04-10T01:01:01.000000001Z)"},
		{"text without a value", &TextFlag{Name: "flag"}, "--flag value\t"},

		{"string slice", &StringSliceFlag{Name: "flag", Value: []string{"a", "b"}}, "--flag string [ --flag string ]\t(default: \"a\", \"b\")"},
		{"int slice", &Int64SliceFlag{Name: "flag", Value: []int64{1, 2}}, "--flag int [ --flag int ]\t(default: 1, 2)"},
		{"uint slice", &Uint64SliceFlag{Name: "flag", Value: []uint64{1, 2}}, "--flag uint [ --flag uint ]\t(default: 1, 2)"},
		{"float slice", &FloatSliceFlag{Name: "flag", Value: []float64{1.1, 2.2}}, "--flag float [ --flag float ]\t(default: 1.1, 2.2)"},
		{"float32 slice", &Float32SliceFlag{Name: "flag", Value: []float32{1.1, 2.2}}, "--flag float [ --flag float ]\t(default: 1.1, 2.2)"},
		{"empty slice", &StringSliceFlag{Name: "flag"}, "--flag string [ --flag string ]\t"},
		{"string map", &StringMapFlag{Name: "flag", Value: map[string]string{"a": "1"}}, "--flag string=string [ --flag string=string ]\t(default: a=\"1\")"},

		{"standard library flag", &extFlag{f: fs.Lookup("flag")}, "--flag int\t(default: 5)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.flag.String())
		})
	}
}

func TestFlagStringOptions(t *testing.T) {
	// Without PSHOME, Windows shows environment variables as %NAME%.
	t.Setenv("PSHOME", "powershell")

	tests := []struct {
		name string
		flag Flag
		want string
	}{
		{"one letter name", &StringFlag{Name: "f"}, "-f string\t"},
		{"aliases", &StringFlag{Name: "flag", Aliases: []string{"f", "alias"}}, "--flag string, -f string, --alias string\t"},
		{"empty aliases", &StringFlag{Name: "flag", Aliases: []string{"", "f", ""}}, "--flag string, -f string\t"},
		{"aliases of a slice", &IntSliceFlag{Name: "f", Aliases: []string{"flag"}}, "-f int, --flag int [ -f int, --flag int ]\t"},
		{"slice that is given once", &IntSliceFlag{Name: "flag", OnlyOnce: true}, "--flag int\t"},
		{"map that is given once", &StringMapFlag{Name: "flag", OnlyOnce: true}, "--flag string=string\t"},

		{"usage", &StringFlag{Name: "flag", Usage: "load a file"}, "--flag string\tload a file"},
		{"usage and default", &StringFlag{Name: "flag", Usage: "load a file", Value: "a"}, "--flag string\tload a file (default: \"a\")"},
		{"placeholder", &StringFlag{Name: "flag", Aliases: []string{"f"}, Usage: "load `FILE`"}, "--flag FILE, -f FILE\tload FILE"},
		{"placeholder inside the usage", &StringFlag{Name: "flag", Usage: "the total `foo 1` wanted"}, "--flag foo 1\tthe total foo 1 wanted"},
		{"quoted word in the usage of a bool", &BoolFlag{Name: "flag", Usage: "show `debug` messages"}, "--flag\tshow debug messages"},
		{"placeholder without an end", &StringFlag{Name: "flag", Usage: "load `FILE"}, "--flag string\tload `FILE"},

		{"default text", &StringFlag{Name: "flag", Value: "a", DefaultText: "all of it"}, "--flag string\t(default: all of it)"},
		{"default text of a bool", &BoolFlag{Name: "flag", DefaultText: "auto"}, "--flag\t(default: auto)"},
		{"default text of a bool with inverse", &BoolWithInverseFlag{Name: "flag", DefaultText: "auto"}, "--[no-]flag\t(default: auto)"},
		{"default text of a slice", &IntSliceFlag{Name: "flag", DefaultText: "none"}, "--flag int [ --flag int ]\t(default: none)"},
		{"hidden default", &StringFlag{Name: "flag", Value: "a", HideDefault: true}, "--flag string\t"},
		{"hidden default text", &StringFlag{Name: "flag", DefaultText: "a", HideDefault: true}, "--flag string\t"},
		{"required", &StringFlag{Name: "flag", Value: "a", Required: true}, "--flag string\t"},

		{"environment", &StringFlag{Name: "flag", Usage: "load a file", Value: "a", Sources: EnvVars("APP_FLAG")}, "--flag string\tload a file (default: \"a\") [$APP_FLAG]"},
		// The hint starts the usage column, so no space comes before it.
		{"environment without usage", &StringFlag{Name: "flag", Sources: EnvVars("APP_FLAG")}, "--flag string\t[$APP_FLAG]"},
		{"two environment variables", &BoolFlag{Name: "flag", Sources: EnvVars("APP_FLAG", "OLD_FLAG")}, "--flag\t[$APP_FLAG, $OLD_FLAG]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.flag.String())
		})
	}
}

func TestFlagStringEnvironmentOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("needs Windows")
	}
	t.Setenv("PSHOME", "")

	f := &StringFlag{Name: "flag", Usage: "load a file", Sources: EnvVars("APP_FLAG", "OLD_FLAG")}
	assert.Equal(t, "--flag string\tload a file [%APP_FLAG%, %OLD_FLAG%]", f.String())
}

// The help shows the default even when it is printed after the flag was set.
func TestFlagStringAfterParsing(t *testing.T) {
	src := EnvVars("APP_FLAG")
	when := time.Date(2005, time.January, 2, 15, 4, 5, 0, time.UTC)
	layouts := TimestampConfig{Layouts: []string{time.RFC3339}}

	tests := []struct {
		name string
		flag Flag
		env  string
		args []string
		want any
	}{
		{"bool", &BoolFlag{Name: "flag", Value: true, Sources: src}, "true", []string{"--flag=false"}, false},
		{"bool with inverse", &BoolWithInverseFlag{Name: "flag", Value: true, Sources: src}, "false", nil, false},
		{"string", &StringFlag{Name: "flag", Value: "a", Sources: src}, "b", []string{"--flag", "c"}, "c"},
		{"int", &IntFlag{Name: "flag", Value: 1, Sources: src}, "10", []string{"--flag", "42"}, 42},
		{"uint", &UintFlag{Name: "flag", Value: 1, Sources: src}, "10", []string{"--flag", "42"}, uint(42)},
		{"duration", &DurationFlag{Name: "flag", Value: time.Second, Sources: src}, "2h4m10s", []string{"--flag", "2m"}, 2 * time.Minute},
		{"timestamp", &TimestampFlag{Name: "flag", Value: when, Config: layouts, Sources: src}, "2010-01-02T15:04:05Z", []string{"--flag", "2006-01-02T15:04:05Z"}, when.AddDate(1, 0, 0)},
		{"string slice", &StringSliceFlag{Name: "flag", Value: []string{"a", "b"}, Sources: src}, "c", []string{"--flag", "d,e", "--flag", "f"}, []string{"d", "e", "f"}},
		{"int slice", &Int64SliceFlag{Name: "flag", Value: []int64{1, 2}, Sources: src}, "3", []string{"--flag", "4,5", "--flag", "6"}, []int64{4, 5, 6}},
		{"uint slice", &Uint64SliceFlag{Name: "flag", Value: []uint64{1, 2}, Sources: src}, "3", []string{"--flag", "4,5", "--flag", "6"}, []uint64{4, 5, 6}},
		{"float slice", &FloatSliceFlag{Name: "flag", Value: []float64{1.1, 2.2}, Sources: src}, "3.3", []string{"--flag", "4.4,5.5", "--flag", "6.6"}, []float64{4.4, 5.5, 6.6}},
		{"string map", &StringMapFlag{Name: "flag", Value: map[string]string{"a": "1"}, Sources: src}, "b=2", []string{"--flag", "c=3", "--flag", "d="}, map[string]string{"c": "3", "d": ""}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_FLAG", tt.env)
			before := tt.flag.String()

			cmd := &Command{Flags: []Flag{tt.flag}, Action: noop}
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, cmd.Value("flag"))
			assert.Equal(t, before, tt.flag.String())
		})
	}
}

// Parsing changes the default of a text or generic flag itself, and not a copy.
func TestFlagStringAfterParsingInPlace(t *testing.T) {
	tests := []struct {
		name     string
		flag     Flag
		args     []string
		want     string
		wantNext string // after a run without the flag, which keeps the value
	}{
		{
			name:     "text",
			flag:     &TextFlag{Name: "flag", Value: new(slog.LevelVar)},
			args:     []string{"--flag", "ERROR", "--flag", "WARN"},
			want:     "--flag value\t(default: INFO)",
			wantNext: "--flag value\t(default: WARN)",
		},
		{
			name:     "generic",
			flag:     &GenericFlag{Name: "flag", Value: &genericStub{text: "a"}},
			args:     []string{"--flag", "b"},
			want:     "--flag value\t(default: a)",
			wantNext: "--flag value\t(default: b)",
		},
		{
			name:     "generic without a default",
			flag:     &GenericFlag{Name: "flag", Value: &genericStub{}},
			args:     []string{"--flag", "b"},
			want:     "--flag value\t",
			wantNext: "--flag value\t(default: b)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tt.flag}, Action: noop}
			mustRun(t, cmd, tt.args...)
			assert.Equal(t, tt.want, tt.flag.String())
			mustRun(t, cmd)
			assert.Equal(t, tt.wantNext, tt.flag.String())
		})
	}
}

func TestFlagGetValue(t *testing.T) {
	assert.Equal(t, "true", (&BoolFlag{Value: true}).GetValue())
	assert.Equal(t, "false", (&BoolFlag{}).GetValue())
	assert.Equal(t, `"a"`, (&StringFlag{Value: "a"}).GetValue())
	assert.Empty(t, (&BoolWithInverseFlag{Value: true}).GetValue())
}

func TestFlagStringer(t *testing.T) {
	f := &StringFlag{Name: "flag"}

	swap(t, &FlagStringer, func(f Flag) string { return "package " + f.Names()[0] })
	assert.Equal(t, "package flag", f.String())

	f.SetStringer(func(f Flag) string { return "own " + f.Names()[0] })
	assert.Equal(t, "own flag", f.String())

	f.SetStringer(nil)
	assert.Equal(t, "package flag", f.String())
}

func TestFlagStringerDefault(t *testing.T) {
	// The String method of this flag shortens the names to --[no-]flag.
	assert.Equal(t, "--flag, --no-flag\t(default: false)", FlagStringer(&BoolWithInverseFlag{Name: "flag"}))
	// Not a DocGenerationFlag.
	assert.Empty(t, FlagStringer(&stubFlag{name: "flag"}))
}

func TestFlagNamePrefixer(t *testing.T) {
	swap(t, &FlagNamePrefixer, func(names []string, placeholder string) string {
		return fmt.Sprintf("names: %s, placeholder: %s", names, placeholder)
	})

	f := &StringFlag{Name: "flag", Aliases: []string{"f"}, Usage: "use `FILE`"}
	assert.Equal(t, "names: [flag f], placeholder: FILE\tuse FILE", f.String())
}

func TestFlagEnvHinter(t *testing.T) {
	swap(t, &FlagEnvHinter, func(envVars []string, str string) string {
		return fmt.Sprintf("env: %s, str: %s", envVars, str)
	})

	f := &StringFlag{Name: "flag"}
	assert.Equal(t, "env: [], str: --flag string\t", f.String())

	f.Sources = EnvVars("APP_FLAG", "OLD_FLAG")
	assert.Equal(t, "env: [APP_FLAG OLD_FLAG], str: --flag string\t", f.String())
}

func TestEnvHint(t *testing.T) {
	vars := []string{"APP_A", "APP_B"}
	assert.Equal(t, " [$APP_A, $APP_B]", envHint(vars, "linux", ""))
	assert.Equal(t, " [%APP_A%, %APP_B%]", envHint(vars, "windows", ""))
	assert.Equal(t, " [$APP_A, $APP_B]", envHint(vars, "windows", `C:\Program Files\PowerShell\7`), "PowerShell")
	assert.Empty(t, envHint(nil, "windows", ""))
}
