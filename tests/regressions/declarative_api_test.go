package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/tuitest"
)

func TestDeclarative_NestedSlices(t *testing.T) {
	e := tuitest.New(t, 10, 5)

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
	tuitest.Expect(t, tree).
		ToHaveChildCount(3).
		ToHaveChildrenText([]string{"a", "b", "c"})
}
