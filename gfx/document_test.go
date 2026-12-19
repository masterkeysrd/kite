package gfx_test

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
)

func TestNewDocument(t *testing.T) {
	doc := gfx.NewDocument()
	body, ok := doc.Body().(element.Element)
	if !ok || body.OwnerDocument() != doc || !body.IsConnected() {
		t.Fatalf("missing connected graphical body: %T", doc.Body())
	}
	if doc.Host() != nil || gfx.NewDocument().Body() == body {
		t.Fatal("expected an independent document without a host")
	}
	doc.InsertBefore(doc.CreateElement("other", nil), body)
	if doc.Body() != body || body.Parent() != doc || body.TagName() != "body" {
		t.Error("document body changed when a sibling was inserted")
	}
	if !body.DefaultStyle().Equal(style.S().Width(style.Pct(100)).Height(style.Pct(100))) {
		t.Error("windowless body should fill the viewport")
	}

	child := element.Box().WithID("entry")
	body.AppendChild(child)
	if doc.GetElementByID("entry") != child || doc.QuerySelector("#entry") != child {
		t.Error("document queries did not find the appended element")
	}
}
