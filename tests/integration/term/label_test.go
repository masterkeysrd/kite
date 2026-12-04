package term_test

import (
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestLabelReconcilesAssociation(t *testing.T) {
	tree := func(id string) kitex.Node {
		return term.Box(term.BoxProps{},
			term.Label(term.LabelProps{ID: "label", For: id}, kitex.Text("Toggle")),
			term.Checkbox(term.CheckboxProps{ID: "a"}),
			term.Checkbox(term.CheckboxProps{ID: "b"}),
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
