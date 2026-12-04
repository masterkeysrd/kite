package reactive_test

import (
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/tuitest"
)

func TestLabelReconcilesAssociation(t *testing.T) {
	tree := func(id string) kitex.Node {
		return tui.Box(tui.BoxProps{},
			tui.Label(tui.LabelProps{ID: "label", For: id}, kitex.Text("Toggle")),
			tui.Checkbox(tui.CheckboxProps{ID: "a"}),
			tui.Checkbox(tui.CheckboxProps{ID: "b"}),
		)
	}
	h := tuitest.Render(t, tree("a"))
	lbl := h.GetNodeByID("label").(*element.LabelElement)
	h.Env.Click(1, 0)
	h.Flush()
	tuitest.Expect(t, h.GetNodeByID("a")).ToBeChecked(true)
	h.Rerender(tree("b"))
	if h.GetNodeByID("label") != lbl || lbl.ForID() != "b" {
		t.Fatal("label association not updated in place")
	}
	h.Env.Click(1, 0)
	h.Flush()
	tuitest.Expect(t, h.GetNodeByID("b")).ToBeChecked(true)
	tuitest.Expect(t, h.GetNodeByID("a")).ToBeChecked(true)
}
