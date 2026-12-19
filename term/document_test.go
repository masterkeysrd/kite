package term_test

import (
	"testing"

	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
)

func TestNewDocument(t *testing.T) {
	doc := term.NewDocument()
	body, ok := doc.Body().(*element.BoxElement)
	if !ok || body.OwnerDocument() != doc || !body.IsConnected() {
		t.Fatalf("missing connected terminal body: %T", doc.Body())
	}
	if doc.Host() != nil || term.NewDocument().Body() == body {
		t.Fatal("expected an independent document without a host")
	}
	doc.InsertBefore(doc.CreateElement("other", nil), body)
	if doc.Body() != body || body.Parent() != doc || body.TagName() != "body" {
		t.Error("document body changed when a sibling was inserted")
	}

	child := element.Box().WithID("entry")
	body.AppendChild(child)
	if doc.GetElementByID("entry") != child || doc.QuerySelector("#entry") != child {
		t.Error("document queries did not find the appended element")
	}
}
