package cli

import "slices"

type numberType interface {
	int | int8 | int16 | int32 | int64 | float32 | float64
}

func getNumberSlice[T numberType](cmd *Command, name string) []T {
	if v, ok := cmd.Value(name).([]T); ok {
		tracef("%[1]T slice available for flag name %[2]q with value=%[3]v (cmd=%[4]q)", *new(T), name, v, cmd.Name)
		return slices.Clone(v)
	}

	tracef("%[1]T slice NOT available for flag name %[2]q (cmd=%[3]q)", *new(T), name, cmd.Name)
	return nil
}
