package kitex

import (
	"reflect"
	"unsafe"

	"github.com/masterkeysrd/kite/internal/equal"
)

var equatablePropsType = reflect.TypeFor[EquatableProps]()

// customEqualTypes are the interfaces through which props define their own
// equality, so == must not decide for them.
var customEqualTypes = []reflect.Type{
	reflect.TypeFor[valueEqualer](),
	equatablePropsType,
}

func isSafelyComparable(t reflect.Type) bool {
	return equal.Comparable(t, customEqualTypes)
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

	ep, ok := t.FieldByName("ElementProps")
	if !ok || ep.Type.Kind() != reflect.Struct {
		return 0, false
	}
	off, ok := fieldOffset(t, ep.Index, reflect.Struct)
	if !ok {
		return 0, false
	}
	if k, ok := ep.Type.FieldByName("Key"); ok {
		if key, ok := fieldOffset(ep.Type, k.Index, reflect.String); ok {
			return off + key, true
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
