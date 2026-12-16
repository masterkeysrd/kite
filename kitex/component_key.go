package kitex

import (
	"reflect"
	"unsafe"
)

var (
	valueEqualerType   = reflect.TypeFor[valueEqualer]()
	equatablePropsType = reflect.TypeFor[EquatableProps]()
)

func isSafelyComparable(t reflect.Type) bool {
	if t == nil || !t.Comparable() ||
		t.Implements(valueEqualerType) || t.Implements(equatablePropsType) {
		return false
	}

	switch t.Kind() {
	case reflect.Interface:
		return false
	case reflect.Array:
		return isSafelyComparable(t.Elem())
	case reflect.Struct:
		for i := range t.NumField() { //nolint:modernize // t.Fields allocates per call.
			if !isSafelyComparable(t.Field(i).Type) {
				return false
			}
		}
	}

	return true
}

func fieldOffset(t reflect.Type, index []int, kind reflect.Kind) (uintptr, bool) {
	var offset uintptr
	for _, i := range index {
		if t.Kind() != reflect.Struct {
			return 0, false
		}
		f := t.Field(i)
		offset += f.Offset
		t = f.Type
	}

	return offset, t.Kind() == kind
}

func findKeyOffset(t reflect.Type) (uintptr, bool) {
	if f, ok := t.FieldByName("Key"); ok {
		if off, ok := fieldOffset(t, f.Index, reflect.String); ok {
			return off, true
		}
	}

	if ep, ok := t.FieldByName("ElementProps"); ok && ep.Type.Kind() == reflect.Struct {
		if off, ok := fieldOffset(t, ep.Index, reflect.Struct); ok {
			if k, ok := ep.Type.FieldByName("Key"); ok {
				if key, ok := fieldOffset(ep.Type, k.Index, reflect.String); ok {
					return off + key, true
				}
			}
		}
	}
	return 0, false
}

func buildKeyFn[P any]() func(*P) string {
	t := reflect.TypeFor[P]()
	ptr := t.Kind() == reflect.Pointer
	if ptr {
		t = t.Elem()
	}

	if t.Kind() != reflect.Struct {
		return nil
	}

	offset, ok := findKeyOffset(t)
	if !ok {
		return nil
	}

	return func(p *P) string {
		if p == nil {
			return ""
		}
		base := unsafe.Pointer(p)
		if ptr {
			base = *(*unsafe.Pointer)(base)
			if base == nil {
				return ""
			}
		}
		return *(*string)(unsafe.Add(base, offset))
	}
}
