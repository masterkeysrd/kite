package kitex_test

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

func TestZeroReflectionKeyExtraction(t *testing.T) {
	type ElementProps struct{ Key string }
	t.Run("Direct Key field", func(t *testing.T) {
		type P struct {
			Pad int
			Key string
		}
		comp := kitex.FC("DirectKey", func(p P) kitex.Node { return kitex.Text(p.Key) })
		if got := comp.Props(P{Pad: 1, Key: "k-direct"}).Key(); got != "k-direct" {
			t.Fatalf("Key() = %q, want %q", got, "k-direct")
		}
	})

	t.Run("Embedded ElementProps Key", func(t *testing.T) {
		type P struct {
			Pad int
			ElementProps
		}
		comp := kitex.FC("EmbeddedKey", func(p P) kitex.Node { return kitex.Text(p.Key) })
		if got := comp.Props(P{Pad: 1, ElementProps: ElementProps{Key: "k-embed"}}).Key(); got != "k-embed" {
			t.Fatalf("Key() = %q, want %q", got, "k-embed")
		}
	})

	t.Run("Nested ElementProps field", func(t *testing.T) {
		type P struct {
			Pad          int
			ElementProps ElementProps
		}
		comp := kitex.FC("NestedKey", func(p P) kitex.Node { return kitex.Text(p.ElementProps.Key) })
		if got := comp.Props(P{Pad: 1, ElementProps: ElementProps{Key: "k-nested"}}).Key(); got != "k-nested" {
			t.Fatalf("Key() = %q, want %q", got, "k-nested")
		}
	})

	t.Run("Pointer struct props", func(t *testing.T) {
		type P struct {
			Key string
		}
		comp := kitex.FC("PtrKey", func(p *P) kitex.Node { return testBox() })
		if got := comp.Props(nil).Key(); got != "" {
			t.Fatalf("nil ptr Key() = %q, want empty", got)
		}
		if got := comp.Props(&P{Key: "k-ptr"}).Key(); got != "k-ptr" {
			t.Fatalf("ptr Key() = %q, want %q", got, "k-ptr")
		}
	})

	t.Run("No Key field", func(t *testing.T) {
		comp := kitex.FC("NoKey", func(_ kitex.NoProps) kitex.Node { return testBox() })
		if got := comp().Key(); got != "" {
			t.Fatalf("NoProps Key() = %q, want empty", got)
		}
	})
}

func TestIsSafelyComparable_AndMemoSafety(t *testing.T) {
	type SafeNested struct {
		A int
		B [2]string
	}
	type SafeProps struct {
		N SafeNested
		S string
	}
	type InterfaceFieldProps struct {
		Data any
	}
	type NestedInterfaceProps struct {
		Inner struct {
			Items [1]any
		}
	}
	type StyleFieldProps struct {
		Style equalValue
	}
	type NonComparableProps struct {
		Items []int
	}

	if !kitex.InspectComparable(reflect.TypeFor[kitex.NoProps]()) {
		t.Error("expected NoProps to be safely comparable")
	}
	if !kitex.InspectComparable(reflect.TypeFor[SafeProps]()) {
		t.Error("expected SafeProps to be safely comparable")
	}
	if kitex.InspectComparable(reflect.TypeFor[InterfaceFieldProps]()) {
		t.Error("expected struct with interface field NOT to be safely comparable")
	}
	if kitex.InspectComparable(reflect.TypeFor[NestedInterfaceProps]()) {
		t.Error("expected struct with nested array of interface NOT to be safely comparable")
	}
	if kitex.InspectComparable(reflect.TypeFor[StyleFieldProps]()) {
		t.Error("expected struct with equalValue field NOT to be safely comparable")
	}
	if kitex.InspectComparable(reflect.TypeFor[NonComparableProps]()) {
		t.Error("expected struct with slice field NOT to be safely comparable")
	}
	if kitex.InspectComparable(reflect.TypeFor[customEquatableProps]()) {
		t.Error("expected EquatableProps implementor NOT to bypass Equal()")
	}

	// Verify an interface holding an uncomparable slice never panics during memoized Update.
	root := kitextest.NewImmediateRoot()
	comp := kitex.FC("IfaceMemo", func(p InterfaceFieldProps) kitex.Node {
		return testBox(
			kitex.Text("1"), kitex.Text("2"), kitex.Text("3"),
			kitex.Text("4"), kitex.Text("5"), kitex.Text("6"),
		)
	})

	root.Render(comp.Props(InterfaceFieldProps{Data: []int{1, 2}}))
	root.Render(comp.Props(InterfaceFieldProps{Data: []int{1, 2}}))
}
