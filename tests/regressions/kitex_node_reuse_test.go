// Regression tests for Kitex — covers reused sibling nodes surviving removal.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
)

func TestKitexNodeReuseTerm(t *testing.T) {
	for _, tc := range []struct {
		name string
		node kitex.Node
	}{
		{"text", kitex.Text("x")},
		{"element", ui.Span(ui.SpanProps{}, kitex.Text("x"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 20, Height: 4})
			defer env.Close()
			container := element.Box()
			env.Mount(container)
			root := ui.CreateRoot(container)
			root.Render(ui.Box(ui.BoxProps{}, tc.node, tc.node))
			env.Flush()
			domtest.Expect(t, container).ToHaveExactTextContent("xx")
			root.Render(ui.Box(ui.BoxProps{}))
			env.Flush()
			domtest.Expect(t, container).ToHaveExactTextContent("")
			root.Unmount()
			env.Flush()
			domtest.Expect(t, container).ToHaveExactTextContent("")
		})
	}
}
