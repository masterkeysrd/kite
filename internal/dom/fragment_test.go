package dom

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestFragmentTransfer(t *testing.T) {
	doc := NewDocument()
	group := doc.CreateDocumentFragment()
	if group.Kind() != dom.KindDocumentFragment || group.Kind().String() != "DocumentFragment" {
		t.Fatal("wrong fragment kind")
	}
	if group.NodeName() != "#document-fragment" || group.IsConnected() {
		t.Fatal("wrong fragment identity")
	}
	parent, events := newLifecycleNode(doc, "parent")
	leaf, _ := newLifecycleNode(doc, "leaf")
	sibling, _ := newLifecycleNode(doc, "sibling")
	leaf.events, sibling.events = events, events
	leaf.SetID("item")
	parent.Append(leaf)
	group.Append(parent, doc.CreateTextNode("gap"), sibling)
	if group.GetElementByID("item") != leaf || doc.GetElementByID("item") != nil {
		t.Fatal("detached ID lookup leaked into the document")
	}
	if leaf.GetRootNode() != group || len(*events) != 0 || group.ChildElementCount() != 2 {
		t.Fatal("invalid fragment subtree")
	}

	body := doc.Body()
	end := doc.CreateElement("end")
	body.Append(end)
	if body.InsertBefore(group, end) != group || group.HasChildNodes() {
		t.Fatal("insertion did not return the empty fragment")
	}
	want := []string{"connected:parent", "connected:leaf", "connected:sibling"}
	if !slices.Equal(*events, want) || doc.GetElementByID("item") != leaf {
		t.Fatalf("unexpected lifecycle or ID lookup: %v", *events)
	}
	if !slices.Equal(slices.Collect(body.Children()), []dom.Element{parent, sibling, end}) {
		t.Fatal("element order changed")
	}
	if parent.NextElementSibling() != sibling || sibling.PreviousElementSibling() != parent {
		t.Error("element siblings did not skip text")
	}
	if body.ReplaceChild(group, end) != end || end.Parent() != nil {
		t.Error("empty fragment failed to remove replaced child")
	}
	group.Append(end)
	if body.AppendChild(group) != group || body.LastElementChild() != end {
		t.Error("append did not move fragment children")
	}
}
