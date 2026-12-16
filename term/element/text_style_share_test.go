package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTextNodeSharesParentComputedStyle(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 5})
	text := element.NewText(env.Document(), "hello")
	box := element.Box(text)
	env.Mount(box)

	// Sharing is a pointer property, so ask the layout provider for the shared pointer
	// rather than the copy style.GetComputedStyle returns.
	provider, ok := box.OwnerDocument().Layout().(interface {
		GetComputedStyle(dom.Node) *style.Computed
	})
	if !ok {
		t.Fatal("document layout does not resolve computed styles")
	}
	parent := provider.GetComputedStyle(box)
	child := provider.GetComputedStyle(text)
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

	parent = provider.GetComputedStyle(box)
	child = provider.GetComputedStyle(text)
	if !parent.Bold || child != parent {
		t.Fatalf("restyling parent did not reach text: parent.Bold=%v shared=%v",
			parent.Bold, child == parent)
	}
}

func TestGetComputedStyleReturnsCopy(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 5})
	a := element.Box(element.Text("a"))
	b := element.Box(element.Text("b"))
	env.Mount(element.Box(a, b))

	layout := env.Document().Layout()
	got, ok := style.GetComputedStyle(layout, a)
	if !ok {
		t.Fatal("GetComputedStyle(a) found no computed style")
	}
	got.Bold = true

	for name, n := range map[string]dom.Node{"a": a, "b": b} {
		again, ok := style.GetComputedStyle(layout, n)
		if !ok || again.Bold {
			t.Fatalf("changing the returned copy leaked into %s: ok=%v bold=%v",
				name, ok, again.Bold)
		}
	}
}
