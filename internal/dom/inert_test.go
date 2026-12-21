package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestInertReflectsAttribute(t *testing.T) {
	doc := NewDocument()
	el := doc.CreateElement("div")

	if el.Inert() {
		t.Fatal("new element is inert")
	}

	el.SetInert(true)
	if !el.Inert() || !el.HasAttribute("inert") {
		t.Fatal("SetInert(true) did not set the attribute")
	}

	if value, _ := el.Attribute("inert"); value != "" {
		t.Errorf("inert value = %q, want empty", value)
	}

	el.RemoveAttribute("inert")
	if el.Inert() {
		t.Error("RemoveAttribute left the element inert")
	}

	el.SetAttribute("inert", "")
	el.SetInert(false)
	if el.HasAttribute("inert") {
		t.Error("SetInert(false) kept the attribute")
	}
}

func TestInertSurvivesCloneNode(t *testing.T) {
	doc := NewDocument()
	el := doc.CreateElement("div")
	el.SetInert(true)

	clone, ok := el.CloneNode(true).(dom.Element)
	if !ok || !clone.Inert() {
		t.Error("clone lost the inert attribute")
	}
}

func TestIsInertInheritsFromAncestors(t *testing.T) {
	doc := NewDocument()
	outer := doc.CreateElement("div")
	inner := doc.CreateElement("span")
	text := doc.CreateTextNode("x")
	doc.Body().AppendChild(outer)
	outer.AppendChild(inner)
	inner.AppendChild(text)

	if IsInert(inner) || IsInert(text) {
		t.Fatal("nodes inert before inert was set")
	}

	outer.SetInert(true)
	if !IsInert(outer) || !IsInert(inner) || !IsInert(text) {
		t.Error("inert did not reach descendants")
	}

	if IsInert(doc.Body()) {
		t.Error("inert leaked to an ancestor")
	}

	if IsInert(nil) {
		t.Error("nil node reported inert")
	}
}

func TestModalStack(t *testing.T) {
	doc := NewDocument()
	first := doc.CreateElement("dialog")
	second := doc.CreateElement("dialog")
	detached := doc.CreateElement("dialog")
	doc.Body().AppendChild(first)
	doc.Body().AppendChild(second)

	if TopModal(doc) != nil {
		t.Fatal("empty stack has a modal")
	}

	PushModal(doc, first)
	PushModal(doc, second)
	PushModal(doc, detached)

	if TopModal(doc) != second {
		t.Error("detached modal became the top")
	}

	PopModal(doc, second)
	if TopModal(doc) != first {
		t.Error("PopModal did not expose the previous modal")
	}

	PushModal(doc, first)
	PopModal(doc, first)
	if TopModal(doc) != nil {
		t.Error("duplicate push left a stale modal")
	}
}

func TestIsInertWithModal(t *testing.T) {
	doc := NewDocument()
	outside := doc.CreateElement("div")
	modal := doc.CreateElement("dialog")
	inside := doc.CreateElement("button")
	popover := doc.CreateElement("div")
	popoverChild := doc.CreateElement("button")
	below := doc.CreateElement("div")
	detached := doc.CreateElement("div")
	doc.Body().AppendChild(outside)
	doc.Body().AppendChild(modal)
	modal.AppendChild(inside)
	doc.Body().AppendChild(popover)
	popover.AppendChild(popoverChild)
	doc.Body().AppendChild(below)

	AddTopLayer(doc, below, 0)
	AddTopLayer(doc, modal, 5)
	AddTopLayer(doc, popover, 10)
	PushModal(doc, modal)

	tests := []struct {
		name string
		node dom.Node
		want bool
	}{
		{name: "outside", node: outside, want: true},
		{name: "body is inert but not prunable", node: doc.Body(), want: true},
		{name: "modal", node: modal, want: false},
		{name: "inside", node: inside, want: false},
		{name: "overlay above", node: popover, want: false},
		{name: "overlay above child", node: popoverChild, want: false},
		{name: "overlay below", node: below, want: true},
		{name: "detached", node: detached, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsInert(tc.node); got != tc.want {
				t.Errorf("IsInert = %v, want %v", got, tc.want)
			}
		})
	}

	if _, prune := InertState(doc.Body()); prune {
		t.Error("body holds the modal, so it must not be prunable")
	}

	if inert, prune := InertState(outside); !inert || !prune {
		t.Errorf("outside state = (%v, %v), want (true, true)", inert, prune)
	}

	inside.SetInert(true)
	if !IsInert(inside) {
		t.Error("inert attribute inside the modal was ignored")
	}
}

func TestSetInertBlursFocusedDescendant(t *testing.T) {
	doc := NewDocument()
	leaving := 0
	host := &testHost{doc: doc, record: func(dom.Element) { leaving++ }}
	BindHost(doc, host)

	wrapper := doc.CreateElement("div")
	inner := doc.CreateElement("button")
	doc.Body().AppendChild(wrapper)
	wrapper.AppendChild(inner)
	doc.recordActive(inner)

	wrapper.SetInert(true)

	if leaving == 0 {
		t.Fatal("host was not told focus is leaving")
	}
}
