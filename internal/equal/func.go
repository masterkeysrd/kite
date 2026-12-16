package equal

import "unsafe"

// Func reports whether two functions of the same type are the same value,
// including typed nils. A function value points to its entry point and its
// captured state; comparing entry points alone would keep stale closures.
func Func(a, b any) bool {
	type words struct {
		typ, data unsafe.Pointer
	}
	return (*words)(unsafe.Pointer(&a)).data == (*words)(unsafe.Pointer(&b)).data
}
