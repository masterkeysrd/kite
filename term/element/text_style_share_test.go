package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTextNodeSharesParentComputedStyle(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 5})
	text := element.NewText(env.Document(), "hello")
	box := element.Box(text)
	env.Mount(element.Box(box))

	host := term.TerminalFrom(env.Document())
	if host == nil {
		t.Fatal("missing terminal host")
	}

	for _, tc := range []struct {
		name      string
		edit      func()
		connected bool
		bold      bool
	}{
		{name: "initial", connected: true},
		{name: "restyled", connected: true, bold: true, edit: func() {
			box.SetStyle(style.S().Bold(true))
		}},
		{name: "detached", edit: func() {
			env.Document().Body().RemoveChild(box)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.edit != nil {
				tc.edit()
			}

			parent, parentOK := host.GetComputedStyle(box)
			child, childOK := host.GetComputedStyle(text)
			if parentOK != tc.connected || childOK != tc.connected || parent != child {
				t.Fatalf("parent ok=%v, child ok=%v, equal=%v", parentOK, childOK, parent == child)
			}
			if parent.Bold != tc.bold {
				t.Fatalf("parent bold = %v, want %v", parent.Bold, tc.bold)
			}
		})
	}
}

func TestGetComputedStyleReturnsCopy(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 5})
	a := element.Box(element.Text("a"))
	b := element.Box(element.Text("b"))
	env.Mount(element.Box(a, b))

	got, ok := env.GetComputedStyle(a)
	if !ok {
		t.Fatal("GetComputedStyle(a) found no computed style")
	}
	got.Bold = true

	for name, n := range map[string]dom.Node{"a": a, "b": b} {
		again, ok := env.GetComputedStyle(n)
		if !ok || again.Bold {
			t.Fatalf("changing the returned copy leaked into %s: ok=%v bold=%v",
				name, ok, again.Bold)
		}
	}
}
