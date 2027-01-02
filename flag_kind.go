package cli

import (
	"reflect"
	"strings"
)

// This file has what flags ask reflect about their type. It can't be a type
// switch, because the T of FlagBase, SliceBase and MapBase can be a type of the
// user, such as "type level int", which matches no case of one.

// kind is what flags have to know about a type.
type kind int

const (
	kindOther kind = iota
	kindBool
	kindUintptr // an integer with no JSON Schema type
	kindInteger
	kindFloat
	kindString
	kindArray
	kindSlice
	kindMap
	kindStruct
	kindPointer // a pointer or an interface
)

func toKind(k reflect.Kind) kind {
	switch {
	case k == reflect.Bool:
		return kindBool
	case k == reflect.Uintptr:
		return kindUintptr
	case k >= reflect.Int && k <= reflect.Uint64:
		return kindInteger
	case k == reflect.Float32 || k == reflect.Float64:
		return kindFloat
	case k == reflect.String:
		return kindString
	case k == reflect.Array:
		return kindArray
	case k == reflect.Slice:
		return kindSlice
	case k == reflect.Map:
		return kindMap
	case k == reflect.Struct:
		return kindStruct
	case k == reflect.Pointer || k == reflect.Interface:
		return kindPointer
	}
	return kindOther
}

// isNumberOrBool reports whether white space around a value of this kind can't
// be part of it.
func (k kind) isNumberOrBool() bool {
	return k >= kindBool && k <= kindFloat
}

// kindOf returns the kind of v, and that of its elements if v is a slice or a
// map. A nil interface has the kind kindOther.
func kindOf(v any) (k, elem kind) {
	t := reflect.TypeOf(v)
	if t == nil {
		return kindOther, kindOther
	}
	k = toKind(t.Kind())
	if k == kindSlice || k == kindMap {
		elem = toKind(t.Elem().Kind())
	}
	return k, elem
}

// typeName returns the name of the type of v for help and docs, or that of its
// elements if v is a slice or a map. key is the name for the keys of a map.
func typeName(v any) (name, key string) {
	t := reflect.TypeOf(v)
	if t == nil {
		return "", ""
	}
	switch toKind(t.Kind()) {
	case kindMap:
		return genericName(t.Elem().Name()), genericName(t.Key().Name())
	case kindSlice:
		return genericName(t.Elem().Name()), ""
	}
	return genericName(t.Name()), ""
}

// genericName drops the size from the name of a number type.
func genericName(name string) string {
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

// isStringType reports whether T is string or a type like it. White space can be
// part of such a value.
func isStringType[T any]() bool {
	var zero T
	k, _ := kindOf(zero)
	return k == kindString
}

// isScalarType reports whether the values of T are strings, numbers or bools.
func isScalarType[T any]() bool {
	var zero T
	k, _ := kindOf(zero)
	return k.isNumberOrBool() || k == kindString
}

// isInterface reports whether T is an interface type, as for TextFlag and
// GenericFlag. Only then is the zero value of T not a value of any type.
func isInterface[T any]() bool {
	var zero T
	return any(zero) == nil
}

// isNil reports whether v is nil or holds a nil pointer. The pointer can be of
// any type of the user that implements Value or TextMarshalUnmarshaler.
func isNil(v any) bool {
	rv := reflect.ValueOf(v)
	return v == nil || (rv.Kind() == reflect.Pointer && rv.IsNil())
}

// sharesMemory reports whether a copy of v would share a map, a pointer's target
// or the spare capacity of a slice with v. What Set changes there is changed in
// the copy too, so putting the copy back would restore only a part of v.
func sharesMemory(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Map, reflect.Pointer, reflect.Interface:
		return !v.IsNil()
	case reflect.Slice:
		if v.Cap() > v.Len() {
			return true // an append writes to the same array
		}
		fallthrough
	case reflect.Array:
		for i := range v.Len() {
			if sharesMemory(v.Index(i)) {
				return true
			}
		}
	case reflect.Struct:
		for _, field := range v.Fields() {
			if sharesMemory(field) {
				return true
			}
		}
	}
	return false
}
