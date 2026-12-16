package term_test

import (
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
)

func TestLabelReconcilesAssociation(t *testing.T) {
	tree := func(id string) kitex.Node {
		return ui.Box(ui.BoxProps{},
			ui.Label(ui.LabelProps{ID: "label", For: id}, kitex.Text("Toggle")),
			ui.Checkbox(ui.CheckboxProps{ID: "a"}),
			ui.Checkbox(ui.CheckboxProps{ID: "b"}),
		)
	}
	h := termtest.Render(t, tree("a"))
	lbl := h.GetNodeByID("label").(*element.LabelElement)
	h.Env.Click(1, 0)
	h.Flush()
	termtest.Expect(t, h.GetNodeByID("a")).ToBeChecked(true)
	h.Rerender(tree("b"))
	if h.GetNodeByID("label") != lbl || lbl.ForID() != "b" {
		t.Fatal("label association not updated in place")
	}
	h.Env.Click(1, 0)
	h.Flush()
	termtest.Expect(t, h.GetNodeByID("b")).ToBeChecked(true)
	termtest.Expect(t, h.GetNodeByID("a")).ToBeChecked(true)
}
