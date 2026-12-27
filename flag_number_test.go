package cli

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNumberFlagRange(t *testing.T) {
	tests := []struct {
		name       string
		flag       Flag
		valid      []string
		outOfRange []string
		badSyntax  []string
	}{
		{"int", &IntFlag{Name: "n"}, []string{strconv.Itoa(math.MinInt), strconv.Itoa(math.MaxInt)}, []string{"-9223372036854775809", "9223372036854775808"}, []string{"gopher", "1.5"}},
		{"int8", &Int8Flag{Name: "n"}, []string{"-128", "127"}, []string{"-129", "128"}, []string{"gopher", "1.5"}},
		{"int16", &Int16Flag{Name: "n"}, []string{"-32768", "32767"}, []string{"-32769", "32768"}, []string{"gopher", "1.5"}},
		{"int32", &Int32Flag{Name: "n"}, []string{"-2147483648", "2147483647"}, []string{"-2147483649", "2147483648"}, []string{"gopher", "1.5"}},
		{"int64", &Int64Flag{Name: "n"}, []string{"-9223372036854775808", "9223372036854775807"}, []string{"-9223372036854775809", "9223372036854775808"}, []string{"gopher", "1.5"}},
		{"uint", &UintFlag{Name: "n"}, []string{"0", strconv.FormatUint(math.MaxUint, 10)}, []string{"18446744073709551616"}, []string{"gopher", "1.5", "-1"}},
		{"uint8", &Uint8Flag{Name: "n"}, []string{"0", "255"}, []string{"256"}, []string{"gopher", "1.5", "-1"}},
		{"uint16", &Uint16Flag{Name: "n"}, []string{"0", "65535"}, []string{"65536"}, []string{"gopher", "1.5", "-1"}},
		{"uint32", &Uint32Flag{Name: "n"}, []string{"0", "4294967295"}, []string{"4294967296"}, []string{"gopher", "1.5", "-1"}},
		{"uint64", &Uint64Flag{Name: "n"}, []string{"0", "18446744073709551615"}, []string{"18446744073709551616"}, []string{"gopher", "1.5", "-1"}},
		{"float", &FloatFlag{Name: "n"}, []string{"-234567", "1.7e+308"}, []string{"1.8e+308"}, []string{"gopher"}},
		{"float32", &Float32Flag{Name: "n"}, []string{"-234567", "3.4e+38"}, []string{"3.5e+38"}, []string{"gopher"}},
		{"float64", &Float64Flag{Name: "n"}, []string{"-234567", "1.7e+308"}, []string{"1.8e+308"}, []string{"gopher"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{Flags: []Flag{tt.flag}}
			for _, text := range tt.valid {
				require.NoError(t, cmd.Set("n", text))
				assert.Equal(t, text, fmt.Sprint(cmd.Value("n")))
			}
			for _, text := range tt.outOfRange {
				assert.ErrorIs(t, cmd.Set("n", text), strconv.ErrRange, text)
			}
			for _, text := range tt.badSyntax {
				assert.ErrorIs(t, cmd.Set("n", text), strconv.ErrSyntax, text)
			}
		})
	}
}

func TestIntegerFlagDefaultInBase(t *testing.T) {
	tests := []struct {
		name string
		flag interface {
			Flag
			DocGenerationFlag
		}
		want string
	}{
		{"int", &Int64Flag{Name: "n", Value: 255, Config: IntegerConfig{Base: 16}}, "ff"},
		{"uint", &Uint64Flag{Name: "n", Value: 5, Config: IntegerConfig{Base: 2}}, "101"},
		{"int in the largest base", &Int64Flag{Name: "n", Value: 35, Config: IntegerConfig{Base: 36}}, "z"},
		{"int slice", &Int64SliceFlag{Name: "n", Value: []int64{255, 16}, Config: IntegerConfig{Base: 16}}, "ff, 10"},
		{"uint slice", &Uint64SliceFlag{Name: "n", Value: []uint64{255}, Config: IntegerConfig{Base: 16}}, "ff"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.flag.GetValue())

			// The help shows this text, so passing it to the flag must work.
			cmd := &Command{Flags: []Flag{tt.flag}, Action: noop}
			value := cmd.Value("n")
			mustRun(t, cmd, "--n", tt.want)
			assert.Equal(t, value, cmd.Value("n"))
		})
	}
}

// Parsing reports a base that strconv doesn't know. The help has to work with
// it, and shows the default in decimal.
func TestIntegerFlagInvalidBase(t *testing.T) {
	for _, base := range []int{-1, 1, 37} {
		t.Run(strconv.Itoa(base), func(t *testing.T) {
			config := IntegerConfig{Base: base}
			for _, f := range []Flag{
				&Int64Flag{Name: "n", Value: 255, Config: config},
				&Uint64Flag{Name: "n", Value: 255, Config: config},
				&Int64SliceFlag{Name: "n", Value: []int64{255}, Config: config},
			} {
				assert.Contains(t, f.String(), "(default: 255)")
				assert.ErrorContains(t, f.Set("n", "255"), "invalid base")
			}
		})
	}
}

// The values behind the integer flags work in a flag set of the standard
// library, and with its flags added to a command.
func TestIntegerValueInStandardFlagSet(t *testing.T) {
	for _, base := range []int{0, 10, 16} {
		t.Run(fmt.Sprintf("base %d", base), func(t *testing.T) {
			config := IntegerConfig{Base: base}
			fs := flag.NewFlagSet("", flag.ContinueOnError)
			fs.Var(intValue[int]{}.Create(0, new(int), config), "int", "")
			fs.Var(uintValue[uint]{}.Create(0, new(uint), config), "uint", "")

			for _, name := range []string{"int", "uint"} {
				f := &extFlag{f: fs.Lookup(name), set: fs.Set}
				cmd := &Command{Flags: []Flag{f}, Action: noop}

				mustRun(t, cmd, "--"+name, "39447")
				assert.Equal(t, "39447", f.GetValue())

				_, err := run(t, cmd, "--"+name, "gopher")
				assert.ErrorContains(t, err, "invalid syntax")
			}
		})
	}
}
