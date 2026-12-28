package cli

import "slices"

type numberType interface {
	int | int8 | int16 | int32 | int64 | float32 | float64
}

func getNumberSlice[T numberType](cmd *Command, name string) []T {
	if v, ok := cmd.Value(name).([]T); ok {
		return slices.Clone(v)
	}

	return nil
}
