package kitex_test

import (
	"sync"
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

func TestUseStateFuncBoundary(t *testing.T) {
	for _, tc := range []struct {
		name string
		init func() int
		want string
	}{{"nil", nil, "UseStateFunc requires a non-nil initializer"}, {"panic", func() int { panic("not ready") }, "not ready"}} {
		t.Run(tc.name, func(t *testing.T) {
			root := kitextest.NewImmediateRoot()
			defer root.Unmount()
			var failed func(int) (any, bool)
			app := kitex.FC("Lazy", func(kitex.NoProps) kitex.Node {
				failed = kitex.InspectHookReader()
				get, _ := kitex.UseStateFunc(tc.init)
				return kitex.Textf("%d", get())
			})
			var caught any
			root.Render(kitex.ErrorBoundary(kitex.ErrorBoundaryProps{Fallback: func(err any, _ func()) kitex.Node { caught = err; return kitex.Text("fallback") }}, app()))
			if caught != tc.want {
				t.Fatalf("boundary caught %v", caught)
			}
			if _, ok := failed(0); ok {
				t.Fatal("failed initializer published state")
			}
		})
	}
}

func BenchmarkDepsChange(b *testing.B) {
	dep1 := []any{1, "test", true}
	dep2 := []any{2, "test", true}

	for b.Loop() {
		_ = kitex.InspectDepsEqual(dep1, dep2)
	}
}

func BenchmarkNoDepsChange(b *testing.B) {
	dep1 := []any{1, "test", true}

	for b.Loop() {
		_ = kitex.InspectDepsEqual(dep1, dep1)
	}
}

func TestStateSetter_UnmountCleanup(t *testing.T) {
	root := kitextest.NewImmediateRoot()

	var (
		getVal func() int
		setVal kitex.StateSetter[int]
	)

	comp := kitex.FC("CleanupComp", func(_ kitex.NoProps) kitex.Node {
		g, s := kitex.UseState(5)
		getVal = g
		setVal = s
		return kitex.Textf("%d", g())
	})

	root.Render(comp())

	key := *(*uintptr)(unsafe.Pointer(&setVal))
	if _, ok := kitex.InspectSetters.Load(key); !ok {
		t.Fatalf("expected setterRegistry to contain mounted setter key %#x", key)
	}

	// Unmount triggers ComponentNode.Destroy(), which must clean up setterRegistry.
	root.Unmount()

	if _, ok := kitex.InspectSetters.Load(key); ok {
		t.Fatalf("expected setterRegistry to remove key %#x after ComponentNode.Destroy()", key)
	}

	// Subsequent calls after unmount must be safe no-ops.
	setVal(99)
	setVal.Update(func(n int) int { return n + 1 })
	if got := getVal(); got != 5 {
		t.Fatalf("expected unmounted state to remain 5, got %d", got)
	}
}

type depTestEquatable struct {
	id   int
	note string
}

func (d depTestEquatable) Equal(other any) bool {
	o, ok := other.(depTestEquatable)
	return ok && d.id == o.id
}

type depTestPtrEquatable struct {
	id int
}

func (d *depTestPtrEquatable) Equal(other any) bool {
	o, ok := other.(*depTestPtrEquatable)
	if !ok {
		return false
	}
	if d == nil || o == nil {
		return d == o
	}
	return d.id == o.id
}

func TestDepsEqual_PointerIdentityAndConcurrency(t *testing.T) {
	type guarded struct {
		mu    sync.Mutex
		value int
	}

	a := &guarded{value: 1}
	b := &guarded{value: 1}

	if !kitex.InspectDepsEqual([]any{a}, []any{a}) {
		t.Fatal("same pointer should compare equal")
	}
	if kitex.InspectDepsEqual([]any{a}, []any{b}) {
		t.Fatal("distinct pointers with equal field values must not compare equal")
	}

	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := 0; ; i++ {
			select {
			case <-done:
				return
			default:
			}
			a.mu.Lock()
			a.value = i
			a.mu.Unlock()
		}
	})

	type nonComparableWithPtr struct {
		tags []string
		ref  *guarded
	}

	for range 200 {
		if kitex.InspectDepsEqual([]any{a}, []any{b}) {
			t.Fatal("distinct guarded pointers must remain unequal")
		}
		if kitex.InspectDepsEqual([]any{[]*guarded{a}}, []any{[]*guarded{b}}) {
			t.Fatal("slices containing distinct guarded pointers must remain unequal")
		}
		if kitex.InspectDepsEqual(
			[]any{nonComparableWithPtr{tags: []string{"x"}, ref: a}},
			[]any{nonComparableWithPtr{tags: []string{"x"}, ref: b}},
		) {
			t.Fatal("non-comparable structs containing distinct guarded pointers must remain unequal")
		}
	}

	close(done)
	wg.Wait()
}

func TestDepsEqual_ValueAndSpecialTypes(t *testing.T) {
	var nilPtr *int
	fn1 := func() {}
	fn2 := func() {}

	s1 := equalValue{}.withValue(10)
	s2 := equalValue{}.withValue(10)
	s3 := equalValue{}.withValue(20)

	pEq1 := &depTestPtrEquatable{id: 7}
	pEq2 := &depTestPtrEquatable{id: 7}
	var nilPEq *depTestPtrEquatable

	valEqPtr1 := &depTestEquatable{id: 1, note: "a"}
	valEqPtr2 := &depTestEquatable{id: 1, note: "a"}
	type valEqPtrWrap struct{ Ptr *depTestEquatable }

	tests := []struct {
		name string
		a, b []any
		want bool
	}{
		{"nil_vs_empty", nil, []any{}, true},
		{"different_len", []any{1}, []any{1, 2}, false},
		{"nil_vs_nil_elem", []any{nil}, []any{nil}, true},
		{"nil_vs_typed_nil", []any{nil}, []any{nilPtr}, false},
		{"typed_nil_equal", []any{nilPtr}, []any{nilPtr}, true},
		{"different_types", []any{int(1)}, []any{int64(1)}, false},
		{"slices_equal", []any{[]int{1, 2}}, []any{[]int{1, 2}}, true},
		{"slices_diff", []any{[]int{1, 2}}, []any{[]int{1, 3}}, false},
		{"maps_equal", []any{map[string]int{"a": 1}}, []any{map[string]int{"a": 1}}, true},
		{"maps_diff", []any{map[string]int{"a": 1}}, []any{map[string]int{"a": 2}}, false},
		{"style_equal", []any{s1}, []any{s2}, true},
		{"style_diff", []any{s1}, []any{s3}, false},
		{"equatable_value_equal", []any{depTestEquatable{id: 1, note: "a"}}, []any{depTestEquatable{id: 1, note: "b"}}, true},
		{"equatable_value_diff", []any{depTestEquatable{id: 1}}, []any{depTestEquatable{id: 2}}, false},
		{"equatable_value_ptr_same", []any{valEqPtr1}, []any{valEqPtr1}, true},
		{"equatable_value_ptr_diff", []any{valEqPtr1}, []any{valEqPtr2}, false},
		{"equatable_value_ptr_slice_same", []any{[]*depTestEquatable{valEqPtr1}}, []any{[]*depTestEquatable{valEqPtr1}}, true},
		{"equatable_value_ptr_slice_diff", []any{[]*depTestEquatable{valEqPtr1}}, []any{[]*depTestEquatable{valEqPtr2}}, false},
		{"equatable_value_ptr_struct_same", []any{valEqPtrWrap{Ptr: valEqPtr1}}, []any{valEqPtrWrap{Ptr: valEqPtr1}}, true},
		{"equatable_value_ptr_struct_diff", []any{valEqPtrWrap{Ptr: valEqPtr1}}, []any{valEqPtrWrap{Ptr: valEqPtr2}}, false},
		{"equatable_ptr_equal", []any{pEq1}, []any{pEq2}, true},
		{"equatable_ptr_nil_vs_nonnil", []any{nilPEq}, []any{pEq1}, false},
		{"equatable_ptr_nil_vs_nil", []any{nilPEq}, []any{nilPEq}, true},
		{"funcs_non_nil_unequal", []any{fn1}, []any{fn2}, false},
		{"funcs_nil_equal", []any{(func())(nil)}, []any{(func())(nil)}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := kitex.InspectDepsEqual(tc.a, tc.b); got != tc.want {
				t.Fatalf("kitex.InspectDepsEqual(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}
