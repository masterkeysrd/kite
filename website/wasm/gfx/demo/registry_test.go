package demo

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
)

func node() kitex.Node { return kitex.Text("demo") }

func TestRegisterValidatesSpecs(t *testing.T) {
	tests := []struct {
		name string
		spec Spec
	}{
		{"empty name", Spec{Node: node}},
		{"neither element nor node", Spec{Name: "none"}},
		{"both element and node", Spec{
			Name:    "both",
			Node:    node,
			Element: func() dom.Element { return nil },
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("register did not panic")
				}
			}()
			newRegistry().register(tc.spec)
		})
	}
}

func TestRegisterRejectsDuplicates(t *testing.T) {
	r := newRegistry()
	r.register(Spec{Name: "card", Node: node})
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate registration did not panic")
		}
	}()
	r.register(Spec{Name: "card", Node: node})
}

func TestRegisterAppliesDefaultSize(t *testing.T) {
	r := newRegistry()
	r.register(Spec{Name: "default", Node: node})
	r.register(Spec{Name: "sized", Node: node, Width: 640, Height: 420})

	got, ok := r.lookup("default")
	if !ok || got.Width != DefaultWidth || got.Height != DefaultHeight {
		t.Fatalf("default spec = %+v, ok=%v", got, ok)
	}
	got, ok = r.lookup("sized")
	if !ok || got.Width != 640 || got.Height != 420 {
		t.Fatalf("sized spec = %+v, ok=%v", got, ok)
	}
	if _, ok := r.lookup("missing"); ok {
		t.Fatal("lookup found an unregistered name")
	}
}

func TestListIsSorted(t *testing.T) {
	r := newRegistry()
	for _, name := range []string{"rendering", "components", "layout"} {
		r.register(Spec{Name: name, Node: node})
	}
	want := []string{"components", "layout", "rendering"}
	if got := r.list(); !slices.Equal(got, want) {
		t.Fatalf("list = %v, want %v", got, want)
	}
}
