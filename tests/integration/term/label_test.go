package term_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

func TestLabelReconcilesAssociation(t *testing.T) {
	tree := func(id string) kitex.Node {
		return ui.Box(ui.BoxProps{},
			ui.Label(ui.LabelProps{ID: "label", For: id}, kitex.Text("Toggle")),
			ui.Checkbox(ui.CheckboxProps{ID: "a"}),
			ui.Checkbox(ui.CheckboxProps{ID: "b"}),
		)
	}
	h := uitest.Render(t, tree("a"), termtest.Config{})
	lbl := h.GetNodeByID("label").(*element.LabelElement)
	h.Env.Click(1, 0)
	h.Flush()
	domtest.Expect(t, h.GetNodeByID("a")).ToBeChecked(true)
	h.Rerender(tree("b"))
	if h.GetNodeByID("label") != lbl || lbl.ForID() != "b" {
		t.Fatal("label association not updated in place")
	}
	h.Env.Click(1, 0)
	h.Flush()
	domtest.Expect(t, h.GetNodeByID("b")).ToBeChecked(true)
	domtest.Expect(t, h.GetNodeByID("a")).ToBeChecked(true)
}
