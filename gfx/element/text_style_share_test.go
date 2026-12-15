package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

type computedProvider interface {
	GetComputedStyle(dom.Node) *style.Computed
}

func TestTextNodeSharesParentComputedStyle(t *testing.T) {
	env := gfxtest.New(t, 200, 100)
	text := element.NewTextNode(env.Window.Document(), "hello")
	view := element.View(text)
	env.Window.Body().AppendChild(view)
	env.Flush()

	provider, ok := view.OwnerDocument().DefaultView().(computedProvider)
	if !ok {
		t.Fatal("default view does not expose computed styles")
	}
	parent := provider.GetComputedStyle(view)
	child := provider.GetComputedStyle(text)
	if parent == nil || child == nil {
		t.Fatalf("missing computed style: parent=%v child=%v", parent, child)
	}
	if parent != child {
		t.Fatal("text node allocated its own computed style")
	}

	want := style.RGB(200, 10, 10)
	view.SetStyle(style.S().Color(want))
	env.Flush()

	parent = provider.GetComputedStyle(view)
	child = provider.GetComputedStyle(text)
	if parent.Color != want || child != parent {
		t.Fatalf("restyling parent did not reach text: parent=%v shared=%v",
			parent.Color, child == parent)
	}
}
