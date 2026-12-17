package demo

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/ui"
)

func TestRegistryRegisterLookupList(t *testing.T) {
	reg := newRegistry()

	reg.register(Spec{
		Name:    "zeta",
		Element: func() dom.Element { return element.Box("hi") },
	})
	reg.register(Spec{
		Name:        "alpha",
		Cols:        28,
		Rows:        7,
		CursorBlink: true,
		Node:        func() kitex.Node { return kitex.Text("hi") },
	})

	want := []string{"alpha", "zeta"}
	if got := reg.list(); !slices.Equal(got, want) {
		t.Fatalf("list() = %v, want %v", got, want)
	}

	zeta, ok := reg.lookup("zeta")
	if !ok {
		t.Fatal("lookup(zeta) = false, want true")
	}
	if zeta.Cols != DefaultCols || zeta.Rows != DefaultRows {
		t.Fatalf(
			"zeta size = (%d, %d), want (%d, %d)",
			zeta.Cols, zeta.Rows, DefaultCols, DefaultRows,
		)
	}
	if zeta.Element == nil {
		t.Fatal("zeta.Element = nil, want non-nil")
	}

	alpha, ok := reg.lookup("alpha")
	if !ok {
		t.Fatal("lookup(alpha) = false, want true")
	}
	if alpha.Cols != 28 || alpha.Rows != 7 || !alpha.CursorBlink {
		t.Fatalf("unexpected alpha spec: %+v", alpha)
	}
}

func TestRegistryValidationPanics(t *testing.T) {
	elem := func() dom.Element { return element.Box("x") }
	node := func() kitex.Node { return kitex.Text("x") }

	tests := []struct {
		name  string
		setup func(*registry)
	}{
		{
			name: "empty name",
			setup: func(r *registry) {
				r.register(Spec{Element: elem})
			},
		},
		{
			name: "neither element nor node",
			setup: func(r *registry) {
				r.register(Spec{Name: "empty"})
			},
		},
		{
			name: "both element and node",
			setup: func(r *registry) {
				r.register(Spec{
					Name:    "both",
					Element: elem,
					Node:    node,
				})
			},
		},
		{
			name: "duplicate name",
			setup: func(r *registry) {
				r.register(Spec{Name: "dup", Element: elem})
				r.register(Spec{Name: "dup", Element: elem})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := newRegistry()
			defer func() {
				if recover() == nil {
					t.Fatal("expected panic, got none")
				}
			}()
			tt.setup(reg)
		})
	}
}

func TestMountDispatch(t *testing.T) {
	t.Run("element builder", func(t *testing.T) {
		eng := term.New(headless.New(20, 5))
		defer eng.Stop()

		called := false
		Mount(Spec{
			Name: "el",
			Element: func() dom.Element {
				called = true
				return element.Box("ok")
			},
		}, eng)
		if !called {
			t.Fatal("Element callback was not invoked")
		}
		if eng.Document().Body() == nil {
			t.Fatal("Document().Body() = nil, want mounted element")
		}
	})

	t.Run("declarative node", func(t *testing.T) {
		eng := term.New(headless.New(20, 5))
		defer eng.Stop()

		called := false
		Mount(Spec{
			Name: "decl",
			Node: func() kitex.Node {
				called = true
				return ui.Box.Style(Default.Container, kitex.Text("ok"))
			},
		}, eng)
		if !called {
			t.Fatal("Node callback was not invoked")
		}
	})
}
