package integration_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	gfx "github.com/masterkeysrd/kite/gfx/element"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
	"github.com/masterkeysrd/kite/internal/vdom"
	term "github.com/masterkeysrd/kite/term/element"
)

func TestHostWrappedFocusScope(t *testing.T) {
	for _, tt := range []struct {
		name   string
		button func(dom.Document) dom.Element
	}{
		{"gfx", func(d dom.Document) dom.Element { return gfx.NewButton(d) }},
		{"term", func(d dom.Document) dom.Element { return term.NewButton(d) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			doc := internaldom.NewDocument()
			fixture := domtest.NewStandaloneHost(doc, nil, nil)
			fixture.BindFocus()
			outside, root, child := tt.button(doc), tt.button(doc), tt.button(doc)
			doc.Body().AppendChild(outside)
			doc.Body().AppendChild(root)
			root.AppendChild(child)
			outside.Focus()
			host := vdom.NewHost(doc.Body(), vdom.Config{})
			pop := host.PushFocusScope(root)
			if pop == nil {
				t.Fatal("missing scope cleanup")
			}
			if s := doc.ActiveScope(); s == nil || s.Root != root || s.Autofocus != root {
				t.Error("scope lost the public wrapper")
			}
			if doc.ActiveElement() != root {
				t.Error("autofocus missed the wrapped root")
			}
			for i, want := range []dom.Element{child, root} {
				if !doc.FocusNext() || doc.ActiveElement() != want {
					t.Errorf("Tab %d: wrong focus", i+1)
				}
			}
			pop()
			if doc.ActiveElement() != outside {
				t.Error("pop did not restore focus")
			}
		})
	}
}
