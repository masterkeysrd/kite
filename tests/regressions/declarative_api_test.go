package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestDeclarative_NestedSlices(t *testing.T) {
	e := termtest.New(t, termtest.Config{Width: 10, Height: 5})

	// Nested variadic slices: Box([]any{Box("a"), []any{Box("b"), Box("c")}})
	tree := element.Box(
		[]any{
			element.Box("a"),
			[]any{
				element.Box("b"),
				element.Box("c"),
			},
		},
	)

	e.Mount(tree)
	e.RenderFrame()

	// Assertions
	domtest.Expect(t, tree).
		ToHaveChildCount(3).
		ToHaveChildrenText([]string{"a", "b", "c"})
}
