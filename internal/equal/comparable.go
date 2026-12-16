package equal

import (
	"reflect"
	"slices"
)

// Comparable reports whether == on values of t compares them by value, so a
// caller can skip deep comparison. Interfaces are rejected because == on them
// panics for incomparable dynamic types. A type that implements any of the
// custom interfaces is rejected at every nesting level, because its own
// equality method must decide instead of ==.
func Comparable(t reflect.Type, custom []reflect.Type) bool {
	if t == nil || !t.Comparable() || implementsAny(t, custom) {
		return false
	}

	switch t.Kind() {
	case reflect.Interface:
		return false
	case reflect.Array:
		return Comparable(t.Elem(), custom)
	case reflect.Struct:
		for i := range t.NumField() { //nolint:modernize // t.Fields allocates per call.
			if !Comparable(t.Field(i).Type, custom) {
				return false
			}
		}
	}

	return true
}

func implementsAny(t reflect.Type, custom []reflect.Type) bool {
	return slices.ContainsFunc(custom, t.Implements)
}
