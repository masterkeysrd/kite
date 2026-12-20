package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestInsertNode(t *testing.T) {
	d := NewDocument()
	text := d.CreateTextNode("字b")
	d.Body().AppendChild(text)
	r := d.CreateRange()
	if err := r.InsertNode(d.CreateTextNode("bad")); err != dom.HierarchyRequestError {
		t.Fatalf("document text: %v", err)
	}
	checkRange(t, r, text, 1, text, 1)
	if err := r.InsertNode(d.Body()); err != dom.HierarchyRequestError {
		t.Fatalf("ancestor: %v", err)
	}
	if err := r.InsertNode(nil); err != dom.InvalidNodeTypeError {
		t.Fatalf("nil: %v", err)
	}
	if err := r.InsertNode(NewDocument().Body()); err != dom.WrongDocumentError {
		t.Fatalf("foreign: %v", err)
	}
	if text.Data() != "字b" {
		t.Fatal("failed insertion split text")
	}

	fragment := d.CreateDocumentFragment()
	fragment.Append(d.CreateTextNode("x"), d.CreateTextNode("y"))
	if err := r.InsertNode(fragment); err != nil {
		t.Fatal(err)
	}
	if fragment.HasChildNodes() || r.String() != "xy" || d.Body().TextContent() != "字xyb" {
		t.Fatal("fragment did not expand at split")
	}
	if r.StartContainer() != text || r.EndContainer() != d.Body() || r.EndOffset() != 3 {
		t.Fatal("wrong range after insertion")
	}
}

func TestSurroundContents(t *testing.T) {
	d := NewDocument()
	text := d.CreateTextNode("abc")
	d.Body().AppendChild(text)
	wrapper := d.CreateElement("b")
	wrapper.AppendChild(d.CreateTextNode("old"))
	r := d.CreateRange()
	checkRange(t, r, text, 1, text, 2)
	for _, invalid := range []dom.Node{nil, d, d.CreateDocumentFragment()} {
		if err := r.SurroundContents(invalid); err != dom.InvalidNodeTypeError {
			t.Fatalf("invalid wrapper: %v", err)
		}
	}
	if err := r.SurroundContents(wrapper); err != nil {
		t.Fatal(err)
	}
	if wrapper.TextContent() != "b" || r.String() != "b" || text.NextSibling() != wrapper {
		t.Fatal("wrong wrapped text")
	}
	if r.StartContainer() != d.Body() || r.StartOffset() != 1 || r.EndOffset() != 2 {
		t.Fatal("wrapper not selected")
	}
	checkRange(t, r, text, 0, wrapper, 1)
	if err := r.SurroundContents(d.CreateElement("i")); err != dom.InvalidStateError {
		t.Fatalf("partially contained element: %v", err)
	}
}

func TestRangeContents(t *testing.T) {
	for _, operation := range []string{"clone", "extract", "delete"} {
		t.Run(operation, func(t *testing.T) {
			d := NewDocument()
			root := d.CreateDocumentFragment()
			first := d.CreateTextNode("aé")
			last := d.CreateTextNode("字b")
			left := d.CreateElement("strong")
			inner := d.CreateElement("i")
			inner.AppendChild(first)
			left.AppendChild(inner)
			middle := d.CreateElement("em")
			middle.AppendChild(d.CreateTextNode("X"))
			right := d.CreateElement("span")
			right.AppendChild(last)
			root.Append(left, middle, right)
			r := d.CreateRange()
			checkRange(t, r, first, 1, last, 1)
			if r.CommonAncestorContainer() != root || r.String() != "éX字" {
				t.Fatal("wrong interval in detached tree")
			}

			var fragment dom.DocumentFragment
			var err error
			switch operation {
			case "clone":
				fragment, err = r.CloneContents()
			case "extract":
				fragment, err = r.ExtractContents()
			case "delete":
				err = r.DeleteContents()
			}
			if err != nil {
				t.Fatal(err)
			}
			if operation != "delete" {
				checkFragment(t, fragment, middle, operation == "extract")
			}
			if operation == "clone" {
				if root.TextContent() != "aéX字b" || r.String() != "éX字" {
					t.Fatal("clone changed source")
				}

				return
			}
			if root.TextContent() != "ab" || root.ChildElementCount() != 2 {
				t.Fatal("wrong remaining tree")
			}
			if !r.IsCollapsed() || r.StartContainer() != root || r.StartOffset() != 1 {
				t.Fatal("range did not collapse after first partial branch")
			}
		})
	}
}

func checkFragment(t *testing.T, f dom.DocumentFragment, middle dom.Node, moved bool) {
	t.Helper()
	if f == nil || f.IsConnected() || f.TextContent() != "éX字" || f.ChildElementCount() != 3 {
		t.Fatal("unexpected fragment contents")
	}
	if f.QuerySelector("strong") == nil || f.QuerySelector("span") == nil {
		t.Fatal("missing partial ancestors")
	}
	if inner := f.QuerySelector("i"); inner == nil || inner.TextContent() != "é" {
		t.Fatal("missing nested partial ancestor")
	}
	if (f.QuerySelector("em") == middle) != moved {
		t.Fatal("wrong identity for wholly contained element")
	}
}

func TestRangePrivateContents(t *testing.T) {
	d := NewDocument()
	host := d.CreateElement("input")
	root := d.CreateElement("private")
	text := d.CreateTextNode("secret")
	root.AppendChild(text)
	AttachUARoot(host, root)
	d.Body().AppendChild(host)
	r := d.CreateRange()
	for _, node := range []dom.Node{host, text} {
		if err := r.SelectNodeContents(node); err != nil {
			t.Fatal(err)
		}
		fragment, err := r.CloneContents()
		if err != nil || fragment == nil || fragment.HasChildNodes() {
			t.Fatalf("unexpected private fragment: %v", err)
		}
		if r.StartContainer() != host || r.CommonAncestorContainer() != host {
			t.Fatal("exposed private node")
		}
	}
}
