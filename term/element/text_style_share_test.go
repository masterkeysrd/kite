package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTextNodeSharesParentComputedStyle(t *testing.T) {
	env := termtest.New(t, 20, 5)
	text := element.NewText(env.Document(), "hello")
	box := element.Box(text)
	env.Mount(box)

	view := box.OwnerDocument().DefaultView()
	parent := style.GetComputedStyle(view, box)
	child := style.GetComputedStyle(view, text)
	if parent == nil || child == nil {
		t.Fatalf("missing computed style: parent=%v child=%v", parent, child)
	}
	if parent != child {
		t.Fatal("text node allocated its own computed style")
	}
	if parent.Bold {
		t.Fatal("precondition: box must start non-bold")
	}

	box.SetStyle(style.S().Bold(true))
	env.Flush()

	parent = style.GetComputedStyle(view, box)
	child = style.GetComputedStyle(view, text)
	if !parent.Bold || child != parent {
		t.Fatalf("restyling parent did not reach text: parent.Bold=%v shared=%v",
			parent.Bold, child == parent)
	}

	var _ dom.Node = text
}
