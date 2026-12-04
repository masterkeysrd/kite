package kitex

import (
	"reflect"
	"unsafe"
)

type eface struct {
	_type unsafe.Pointer
	data  unsafe.Pointer
}

func funcEquals(f1, f2 any) bool {
	n1 := isNilFunc(f1)
	n2 := isNilFunc(f2)
	if n1 || n2 {
		return n1 == n2
	}

	// Two functions are only equal if both their code (entry point) and
	// closure context (captured variables data pointer) are identical.
	// Since reflect.ValueOf(f).Pointer() returns the entry point of the function,
	// and the eface data pointer points to the closure block containing captured
	// values, we must compare both to detect stale/updated closures.
	d1 := (*eface)(unsafe.Pointer(&f1)).data
	d2 := (*eface)(unsafe.Pointer(&f2)).data
	if d1 != d2 {
		return false
	}

	return reflect.ValueOf(f1).Pointer() == reflect.ValueOf(f2).Pointer()
}

func isNilFunc(f any) bool {
	if f == nil {
		return true
	}
	v := reflect.ValueOf(f)
	return v.Kind() == reflect.Func && v.IsNil()
}
