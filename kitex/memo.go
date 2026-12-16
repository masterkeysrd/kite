package kitex

import (
	"reflect"
	"unsafe"
)

// --- Memoization Helpers ------------------------------------------------------

// memoComplexityThreshold is the minimum subtree node count required for
// ComponentNode to activate automatic memoization. Components whose rendered
// tree is cheap to re-render (score ≤ threshold) skip the reflection overhead.
const memoComplexityThreshold = 5

// computeComplexity returns the complexity of a Node, dispatching through the
// nodeInternal interface when available. Falls back to 1 for ComponentNodes
// (which wrap their rendered complexity in complexityScore).
func computeComplexity(n Node) int {
	if n == nil {
		return 0
	}
	if ni, ok := n.(nodeInternal); ok {
		return ni.complexity()
	}
	return 1
}

// buildElementInfo computes the score and provider-presence for an elementNode
// from its children slice and is called by every element factory.
func buildElementInfo(children []Node) (int, bool, bool) {
	s := 1
	hasP := false
	hasDirectP := false
	for _, c := range children {
		if c != nil {
			s += computeComplexity(c)
			if ni, ok := c.(nodeInternal); ok {
				isP := ni.isProvider()
				if isP {
					hasDirectP = true
					hasP = true
				} else if !hasP && ni.containsProvider() {
					hasP = true
				}
			}
		}
	}
	return s, hasP, hasDirectP
}

type valueEqualer interface{ EqualValue(other any) bool }

// EquatableProps allows prop structures to bypass reflection-based comparisons
// by implementing a custom, direct equality method.
type EquatableProps interface {
	Equal(other any) bool
}

// deepEqualProps performs a depth-limited recursive equality check between two
// arbitrary prop values using reflection. It returns true only when the values
// are provably equal at every level up to maxDepth.
//
// Special cases:
//   - reflect.Func values are compared via the existing funcEquals helper so
//     that stable closures with the same pointer compare as equal.
//   - When depth == 0 the function conservatively returns false to avoid
//     unbounded recursion on large nested structures.
func deepEqualProps(oldProps, newProps any, maxDepth int) bool {
	if maxDepth <= 0 {
		return false
	}
	return equalReflectValues(reflect.ValueOf(oldProps), reflect.ValueOf(newProps), maxDepth, false)
}

func equalReflectValues(a, b reflect.Value, remainingDepth int, fallbackOnLimit bool) bool {
	if !a.IsValid() || !b.IsValid() {
		return a.IsValid() == b.IsValid()
	}
	if a.Type() != b.Type() {
		return false
	}
	if remainingDepth <= 0 {
		switch a.Kind() {
		case reflect.Pointer, reflect.Struct, reflect.Slice, reflect.Array, reflect.Map, reflect.Interface:
			return fallbackOnLimit && a.CanInterface() && b.CanInterface() && reflect.DeepEqual(a.Interface(), b.Interface())
		}
	}
	switch a.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
	}
	if a.Kind() == reflect.Interface {
		return equalReflectValues(a.Elem(), b.Elem(), remainingDepth-1, fallbackOnLimit)
	}
	if a.CanInterface() && b.CanInterface() {
		switch v := a.Interface().(type) {
		case EquatableProps:
			return v.Equal(b.Interface())
		case valueEqualer:
			return v.EqualValue(b.Interface())
		}
		if a.Kind() == reflect.Func {
			return funcEquals(a.Interface(), b.Interface())
		}
	}
	switch a.Kind() {
	case reflect.Pointer:
		if a.Pointer() == b.Pointer() {
			return true
		}
		return equalReflectValues(a.Elem(), b.Elem(), remainingDepth-1, fallbackOnLimit)
	case reflect.Struct:
		for i := range a.NumField() {
			if !equalReflectValues(a.Field(i), b.Field(i), remainingDepth-1, fallbackOnLimit) {
				return false
			}
		}
	case reflect.Slice, reflect.Array:
		if a.Len() != b.Len() {
			return false
		}
		if a.Kind() == reflect.Slice && a.Pointer() == b.Pointer() {
			return true
		}
		for i := range a.Len() {
			if !equalReflectValues(a.Index(i), b.Index(i), remainingDepth-1, fallbackOnLimit) {
				return false
			}
		}
	case reflect.Map:
		if a.Pointer() == b.Pointer() {
			return true
		}
		if a.Len() != b.Len() {
			return false
		}
		for it := a.MapRange(); it.Next(); {
			if !equalReflectValues(it.Value(), b.MapIndex(it.Key()), remainingDepth-1, fallbackOnLimit) {
				return false
			}
		}
	case reflect.Func:
		return false
	default:
		return a.Equal(b)
	}
	return true
}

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
