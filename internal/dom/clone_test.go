package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestCloneAndImport(t *testing.T) {
	source, target := NewDocument(), NewDocument()
	group := source.CreateDocumentFragment()
	el := source.CreateElement("item")
	el.SetID("entry")
	el.SetClass("first second")
	el.SetAttribute("data-name", "name")
	el.SetTabIndex(-1)
	el.Append(source.CreateTextNode("label"))
	group.Append(el)

	if group.CloneNode(false).HasChildNodes() || el.CloneNode(false).HasChildNodes() {
		t.Fatal("shallow clone included children")
	}
	copyGroup, ok := target.ImportNode(group, true).(dom.DocumentFragment)
	if !ok || copyGroup.OwnerDocument() != target || group.FirstChild() != el {
		t.Fatal("import changed original or lost fragment")
	}
	copyEl := copyGroup.GetElementByID("entry")
	if copyEl == nil || copyEl == el || copyEl.Class() != el.Class() || !copyEl.IsFocusable() {
		t.Fatal("element identity or author state was not cloned correctly")
	}
	if copyEl.TextContent() != "label" || copyEl.FirstChild().OwnerDocument() != target {
		t.Error("text data or ownership lost")
	}
	copyEl.RemoveAttribute("data-name")
	if !el.HasAttribute("data-name") {
		t.Error("shared attribute storage")
	}

	source.Body().Append(group)
	AddTopLayer(source, el, 1)
	copyDoc, ok := source.CloneNode(true).(dom.Document)
	if !ok || copyDoc.Body() == source.Body() || copyDoc.DocumentElement() != copyDoc.Body() {
		t.Fatal("document body was not cloned independently")
	}
	if copyDoc.GetElementByID("entry") == nil || copyDoc.HasFocus() || copyDoc.Host() != nil {
		t.Error("wrong cloned document state")
	}
	for range TopLayer(copyDoc) {
		t.Error("copied an active overlay")
	}
	if source.CloneNode(false).HasChildNodes() || target.ImportNode(source, true) != nil {
		t.Error("wrong shallow clone or document import")
	}
}
