package kitex_test

import (
	"testing"

	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitextest"
	"github.com/masterkeysrd/kite/testenv"
)

func TestLabelReconcilesAssociation(t *testing.T) {
	tree := func(id string) kitex.Node {
		return kitex.Box(kitex.BoxProps{},
			kitex.Label(kitex.LabelProps{ID: "label", For: id}, kitex.Text("Toggle")),
			kitex.Checkbox(kitex.CheckboxProps{ID: "a"}),
			kitex.Checkbox(kitex.CheckboxProps{ID: "b"}),
		)
	}
	h := kitextest.Render(t, tree("a"))
	lbl := h.GetNodeByID("label").(*element.LabelElement)
	h.Env.Click(1, 0)
	h.Flush()
	testenv.Expect(t, h.GetNodeByID("a")).ToBeChecked(true)
	h.Rerender(tree("b"))
	if h.GetNodeByID("label") != lbl || lbl.ForID() != "b" {
		t.Fatal("label association not updated in place")
	}
	h.Env.Click(1, 0)
	h.Flush()
	testenv.Expect(t, h.GetNodeByID("b")).ToBeChecked(true)
	testenv.Expect(t, h.GetNodeByID("a")).ToBeChecked(true)
}
