package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestViableSibling(t *testing.T) {
	doc := NewDocument()
	body := doc.Body()
	a, b := doc.CreateTextNode("a"), doc.CreateTextNode("b")
	c, d := doc.CreateTextNode("c"), doc.CreateTextNode("d")
	body.Append(c, d)
	body.Prepend(a, b)
	b.Before(b, a)
	if body.TextContent() != "bacd" {
		t.Fatal(body.TextContent())
	}
	a.After(c, a)
	if body.TextContent() != "bcad" {
		t.Fatal(body.TextContent())
	}
	c.ReplaceWith(a, c, a)
	if body.TextContent() != "bcad" {
		t.Fatal(body.TextContent())
	}
	b.ReplaceWith(c)
	d.Remove()
	if body.TextContent() != "ca" || d.Parent() != nil || b.Parent() != nil {
		t.Fatal(body.TextContent())
	}
	group := doc.CreateDocumentFragment()
	group.Append(d, b)
	body.ReplaceChildren(group)
	if body.TextContent() != "db" || group.HasChildNodes() || a.Parent() != nil {
		t.Fatal(body.TextContent())
	}
}

func TestHierarchyValidation(t *testing.T) {
	doc := NewDocument()
	group := doc.CreateDocumentFragment()
	el := doc.CreateElement("child")
	text := doc.CreateTextNode("data")
	group.Append(el)
	el.Append(text)
	for name, mutate := range map[string]func(){
		"self":      func() { group.Append(group) },
		"ancestor":  func() { el.ReplaceChildren(group) },
		"document":  func() { text.ReplaceWith(doc) },
		"text":      func() { text.AppendChild(doc.CreateElement("invalid")) },
		"cycle":     func() { el.ReplaceChild(el, text) },
		"preflight": func() { group.Append(text, doc) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if got := recover(); got != dom.HierarchyRequestError {
					t.Errorf("panic = %v", got)
				}
				if group.FirstChild() != el || el.FirstChild() != text {
					t.Error("invalid request changed tree")
				}
			}()
			mutate()
		})
	}
}
