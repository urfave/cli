package cli

import (
	"fmt"
	"io"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFloatSliceSerializeNonFinite(t *testing.T) {
	src := NewFloat64Slice(1.25, math.NaN(), math.Inf(1), math.Inf(-1))
	dst := NewFloat64Slice()
	require.NoError(t, dst.Set(src.Serialize()))
	got := dst.Value()
	require.Len(t, got, 4)
	assert.Equal(t, 1.25, got[0])
	assert.True(t, math.IsNaN(got[1]))
	assert.True(t, math.IsInf(got[2], 1))
	assert.True(t, math.IsInf(got[3], -1))

	f32 := NewFloat32Slice(0.1, float32(math.Inf(1)))
	out := NewFloat32Slice()
	require.NoError(t, out.Set(f32.Serialize()))
	assert.Equal(t, f32.Value(), out.Value())
}

// celsius is a float type whose String output its own parser rejects.
type celsius float64

func (c celsius) String() string { return fmt.Sprintf("%gC", float64(c)) }

type celsiusValue struct{ floatValue[float64] }

func (celsiusValue) Create(val celsius, p *celsius, _ NoConfig) Value {
	*p = val
	return &celsiusValue{floatValue[float64]{val: (*float64)(p)}}
}

func (celsiusValue) ToString(c celsius) string { return c.String() }

func (v *celsiusValue) Get() any { return celsius(*v.val) }

func TestFloatSliceSerializeNonFinite_CustomType(t *testing.T) {
	src := NewSliceBase[celsius, NoConfig, celsiusValue](20.5, celsius(math.Inf(1)))
	dst := NewSliceBase[celsius, NoConfig, celsiusValue]()
	require.NoError(t, dst.Set(src.Serialize()))
	assert.Equal(t, src.Value(), dst.Value())
}

func TestCommand_FloatSlice(t *testing.T) {
	tests := []struct {
		name      string
		flag      Flag
		arguments []string
		expect    []float64
		expectErr bool
	}{
		{
			flag: &FloatSliceFlag{
				Name: "numbers",
			},
			arguments: []string{"--numbers", "1,2,3,4"},
			expect:    []float64{1, 2, 3, 4},
		},
		{
			flag: &FloatSliceFlag{
				Name: "numbers",
			},
			arguments: []string{"--numbers", "1,2", "--numbers", "3,4"},
			expect:    []float64{1, 2, 3, 4},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{
				Name:      "mock",
				Flags:     []Flag{tt.flag},
				Writer:    io.Discard,
				ErrWriter: io.Discard,
			}

			err := cmd.Run(buildTestContext(t), append([]string{"mock"}, tt.arguments...))

			if tt.expectErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)

			for _, name := range tt.flag.Names() {
				assert.Equalf(t, tt.expect, cmd.FloatSlice(name), "FloatSlice(%v)", name)
			}
		})
	}
}

func TestCommand_Float32Slice(t *testing.T) {
	tests := []struct {
		name      string
		flag      Flag
		arguments []string
		expect    []float32
		expectErr bool
	}{
		{
			flag: &Float32SliceFlag{
				Name: "numbers",
			},
			arguments: []string{"--numbers", "1,2,3,4"},
			expect:    []float32{1, 2, 3, 4},
		},
		{
			flag: &Float32SliceFlag{
				Name: "numbers",
			},
			arguments: []string{"--numbers", "1,2", "--numbers", "3,4"},
			expect:    []float32{1, 2, 3, 4},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{
				Name:      "mock",
				Flags:     []Flag{tt.flag},
				Writer:    io.Discard,
				ErrWriter: io.Discard,
			}

			err := cmd.Run(buildTestContext(t), append([]string{"mock"}, tt.arguments...))

			if tt.expectErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)

			for _, name := range tt.flag.Names() {
				assert.Equalf(t, tt.expect, cmd.Float32Slice(name), "Float32Slice(%v)", name)
			}
		})
	}
}

func TestCommand_Float64Slice(t *testing.T) {
	tests := []struct {
		name      string
		flag      Flag
		arguments []string
		expect    []float64
		expectErr bool
	}{
		{
			flag: &Float64SliceFlag{
				Name: "numbers",
			},
			arguments: []string{"--numbers", "1,2,3,4"},
			expect:    []float64{1, 2, 3, 4},
		},
		{
			flag: &Float64SliceFlag{
				Name: "numbers",
			},
			arguments: []string{"--numbers", "1,2", "--numbers", "3,4"},
			expect:    []float64{1, 2, 3, 4},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &Command{
				Name:      "mock",
				Flags:     []Flag{tt.flag},
				Writer:    io.Discard,
				ErrWriter: io.Discard,
			}

			err := cmd.Run(buildTestContext(t), append([]string{"mock"}, tt.arguments...))

			if tt.expectErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)

			for _, name := range tt.flag.Names() {
				assert.Equalf(t, tt.expect, cmd.Float64Slice(name), "Float64Slice(%v)", name)
			}
		})
	}
}
