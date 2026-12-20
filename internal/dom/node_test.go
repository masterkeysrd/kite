package dom

import (
	"fmt"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestNormalizeAndEqualNode(t *testing.T) {
	d := NewDocument()
	parent := d.CreateElement("p")
	d.Body().AppendChild(parent)
	left, right := d.CreateTextNode("字"), d.CreateTextNode("éx")
	parent.Append(d.CreateTextNode(""), left, right, d.CreateTextNode(""))
	copyNode := parent.CloneNode(true)
	if !parent.IsEqualNode(copyNode) || parent.IsEqualNode(nil) {
		t.Fatal("incorrect structural equality")
	}

	r := d.CreateRange()
	checkRange(t, r, parent, 2, right, 1)
	d.Body().Normalize()
	if parent.FirstChild() != left || left.NextSibling() != nil || left.Data() != "字éx" {
		t.Fatal("text not merged")
	}
	if r.StartContainer() != left || r.StartOffset() != 1 || r.EndOffset() != 2 {
		t.Fatal("merge lost boundary positions")
	}
	if parent.IsEqualNode(copyNode) {
		t.Fatal("unmerged copy has different children")
	}
	copyNode.Normalize()
	if !parent.IsEqualNode(copyNode) {
		t.Fatal("normalized trees differ")
	}
}

type countingParent struct {
	ElementStorage
	removals int
}

var _ dom.Element = (*countingParent)(nil)

func (p *countingParent) RemoveChild(child dom.Node) dom.Node {
	p.removals++

	return p.ElementStorage.RemoveChild(child)
}

func TestRemovalBookkeeping(t *testing.T) {
	doc := NewDocument()
	parent := &countingParent{}
	parent.ElementStorage = NewElement(doc, "select", parent)
	child := doc.CreateElement("option")
	parent.AppendChild(child)
	child.ReplaceWith()
	if parent.removals != 1 || child.Parent() != nil {
		t.Fatalf("explicit removal: calls = %d, parent = %v", parent.removals, child.Parent())
	}

	parent.AppendChild(child)
	doc.Body().AppendChild(child)
	if parent.removals != 1 || child.Parent() != doc.Body() || parent.FirstChild() != nil {
		t.Fatalf("engine unlink: calls = %d, parent = %v", parent.removals, child.Parent())
	}
}

func TestRejectEmbeddedElement(t *testing.T) {
	for _, method := range []string{"AppendChild", "InsertBefore", "ReplaceChild"} {
		t.Run(method, func(t *testing.T) {
			doc := NewDocument()
			parent := doc.Body()
			child := doc.CreateElement("child")
			parent.AppendChild(child)
			foreign := &struct{ dom.Element }{Element: doc.CreateElement("foreign")}

			defer func() {
				if got := recover(); !strings.Contains(fmt.Sprint(got), "element.Custom") {
					t.Errorf("panic = %v, want element.Custom guidance", got)
				}
				intact := parent.FirstChild() == child && parent.LastChild() == child
				if !intact || child.Parent() != parent {
					t.Error("rejected insertion changed the tree")
				}
			}()

			switch method {
			case "AppendChild":
				parent.AppendChild(foreign)
			case "InsertBefore":
				parent.InsertBefore(foreign, child)
			case "ReplaceChild":
				parent.ReplaceChild(foreign, child)
			}
		})
	}
}

func TestClosedPlacement(t *testing.T) {
	doc := NewDocument()
	host := doc.Body()
	root, _ := newLifecycleNode(doc, "root")
	child, _ := newLifecycleNode(doc, "child")
	root.AppendChild(child)
	AttachUARoot(host, root)

	if child.Parent() != root || child.ParentElement() != root || Outer(child) != host {
		t.Fatal("private placement lost when attaching closed subtree")
	}

	var inside, outside bool
	root.AddEventListener("press", func(e dom.Event) {
		inside = e.Target() == child && e.CurrentTarget() == root
	})
	host.AddEventListener("press", func(e dom.Event) {
		outside = e.Target() == host && e.CurrentTarget() == host
	})
	child.DispatchEvent(testEvent("press"))
	if !inside || !outside {
		t.Errorf("press identity: inside = %v, outside = %v", inside, outside)
	}
}

func TestNestedDispatchBuffers(t *testing.T) {
	for _, typ := range []dom.EventType{"first", "second"} {
		t.Run(string(typ), func(t *testing.T) {
			doc := NewDocument()
			outer := doc.Body()
			inner := doc.CreateElement("nested")
			outer.AppendChild(inner)
			first := testEvent(typ)
			second := testEvent("nested")
			calls := 0
			outer.AddEventListener(typ, func(dom.Event) { Fire(inner, second) })
			doc.AddEventListener(typ, func(e dom.Event) {
				if e.Target() != outer {
					t.Error("nested dispatch changed outer target")
				}
				calls++
			})

			const runs = 100
			allocs := testing.AllocsPerRun(runs, func() { Fire(outer, first) })
			if allocs != 0 || calls != runs+1 {
				t.Errorf("allocations = %v, outer calls including warmup = %d", allocs, calls)
			}
		})
	}
}

func BenchmarkListenerRegistration(b *testing.B) {
	target := NewDocument().Body()
	fn := func(dom.Event) {}
	b.ReportAllocs()
	for b.Loop() {
		target.AddEventListener("sample", fn).Cancel()
	}
}

func TestListenerRegistrationAllocations(t *testing.T) {
	doc := NewDocument()
	for _, node := range []dom.Node{doc, doc.Body(), doc.CreateTextNode("")} {
		t.Run(node.NodeName(), func(t *testing.T) {
			measure := func(target dom.EventTarget) float64 {
				return testing.AllocsPerRun(100, func() {
					target.AddEventListener("sample", func(dom.Event) {}).Cancel()
				})
			}

			if got, want := measure(node), measure(new(Target)); got != want {
				t.Errorf("allocations per registration = %v, bare target = %v", got, want)
			}
		})
	}
}

func TestNode_VisibleTarget(t *testing.T) {
	doc := NewDocument()

	t.Run("StandardNode", func(t *testing.T) {
		el := doc.CreateElement("div")
		if target := Outer(el); target != el {
			t.Errorf("Standard node: want target %p, got %p", el, target)
		}
	})

	t.Run("UASubtreeNode", func(t *testing.T) {
		host := doc.CreateElement("host")
		uaRoot := doc.CreateElement("ua-root")
		uaChild := doc.CreateElement("ua-child")
		uaRoot.AppendChild(uaChild)

		AttachUARoot(host, uaRoot)

		if target := Outer(uaRoot); target != host {
			t.Errorf("UA root: want target %p (host), got %p", host, target)
		}

		if target := Outer(uaChild); target != host {
			t.Errorf("UA child: want target %p (host), got %p", host, target)
		}
	})

	t.Run("TextNodeInUASubtree", func(t *testing.T) {
		host := doc.CreateElement("host")
		uaText := doc.CreateTextNode("hello")

		AttachUARoot(host, uaText)

		if target := Outer(uaText); target != host {
			t.Errorf("UA text node: want target %p (host), got %p", host, target)
		}
	})

	t.Run("DeeplyNestedUAInsertion", func(t *testing.T) {
		host := doc.CreateElement("host")
		uaRoot := doc.CreateElement("ua-root")
		AttachUARoot(host, uaRoot)

		// Insert node after AttachUARoot
		nested := doc.CreateElement("nested")
		uaRoot.AppendChild(nested)

		if target := Outer(nested); target != host {
			t.Errorf("Newly inserted UA child: want target %p (host), got %p", host, target)
		}
	})
}

// lifecycleNode is a test-only Node that records OnConnected / OnDisconnected
// events. It embeds *element directly so the structural mutation methods are
// promoted automatically, making it insertable into the live tree.
//
// This type lives in the internal test file so it can access *element.
type lifecycleNode struct {
	*Element
	events *[]string
}

func (l *lifecycleNode) OnConnected() {
	*l.events = append(*l.events, "connected:"+l.tagName)
}

func (l *lifecycleNode) OnDisconnected() {
	*l.events = append(*l.events, "disconnected:"+l.tagName)
}

// newLifecycleNode creates a lifecycleNode with its own events slice.
func newLifecycleNode(doc dom.Document, tag string) (*lifecycleNode, *[]string) {
	events := &[]string{}
	ln := &lifecycleNode{events: events}
	ln.Element = newElement(tag, doc, ln)

	return ln, events
}

// --- adoption ---------------------------------------------------------------

func TestElement_AppendChild_AdoptsInnerToOuter(t *testing.T) {
	doc := NewDocument()
	lc, _ := newLifecycleNode(doc, "div")

	doc.AppendChild(lc)

	if !lc.IsConnected() {
		t.Error("outer wrapper must be connected after AppendChild")
	}
}

func TestElement_AppendChild_SetsConnected(t *testing.T) {
	doc := NewDocument()
	el := newElement("div", doc, nil)

	if el.IsConnected() {
		t.Error("detached element must not be connected")
	}
	doc.AppendChild(el)
	if !el.IsConnected() {
		t.Error("element must be connected after AppendChild to document")
	}
}

func TestElement_RemoveChild_ClearsConnected(t *testing.T) {
	doc := NewDocument()
	el := newElement("div", doc, nil)
	doc.AppendChild(el)
	doc.RemoveChild(el)

	if el.IsConnected() {
		t.Error("element must not be connected after RemoveChild")
	}
}

func TestElement_AppendChild_DetachedTree_StillAdopts(t *testing.T) {
	doc := NewDocument()
	root := newElement("div", doc, nil)
	lc, events := newLifecycleNode(doc, "span")

	root.AppendChild(lc)

	if root.IsConnected() {
		t.Error("root must not be connected before it is appended to the document")
	}
	if lc.IsConnected() {
		t.Error("lc must not be connected while its parent is detached")
	}
	if len(*events) != 0 {
		t.Errorf("no lifecycle events expected for detached subtree, got %v", *events)
	}
}

func TestElement_RemoveChild_PreservesIdentity(t *testing.T) {
	doc := NewDocument()
	lc, _ := newLifecycleNode(doc, "div")

	doc.AppendChild(lc)
	doc.RemoveChild(lc)

	// Re-attaching should work correctly.
	doc.AppendChild(lc)
	if !lc.IsConnected() {
		t.Error("element must be re-connected after second AppendChild")
	}
}

// --- cross-document append --------------------------------------------------

func TestElement_CrossDocumentAppend_SucceedsForDetached(t *testing.T) {
	doc1 := NewDocument()
	doc2 := NewDocument()
	foreign := doc2.CreateElement("div")
	child := doc2.CreateElement("span")
	foreign.AppendChild(child)

	if foreign.OwnerDocument() != doc2 || child.OwnerDocument() != doc2 {
		t.Fatal("nodes must initially belong to doc2")
	}

	doc1.AppendChild(foreign)

	if foreign.OwnerDocument() != doc1 {
		t.Errorf("foreign node must be adopted by doc1, got %v", foreign.OwnerDocument())
	}
	if child.OwnerDocument() != doc1 {
		t.Errorf("child node must be adopted by doc1, got %v", child.OwnerDocument())
	}
}

func TestElement_CrossDocumentAppend_PanicsForConnected(t *testing.T) {
	doc1 := NewDocument()
	doc2 := NewDocument()
	foreign := doc2.CreateElement("div")
	doc2.AppendChild(foreign)

	defer func() {
		if r := recover(); r == nil {
			t.Error("cross-document append of connected node must panic")
		}
	}()
	doc1.AppendChild(foreign)
}

// BenchmarkElement_AppendChild measures the cost of appending 1k children to
// a single parent element, catching accidental O(N) sibling rewires.
func BenchmarkElement_AppendChild(b *testing.B) {
	const n = 1000
	doc := NewDocument()
	children := make([]dom.Node, n)
	for i := range children {
		children[i] = doc.CreateElement("span")
	}

	for b.Loop() {
		parent := doc.CreateElement("div")
		for _, child := range children {
			parent.AppendChild(child)
		}
	}
}

// BenchmarkElement_RemoveChild_Middle measures the cost of removing the
// middle child from a 1k-child parent (catching accidental O(N) sibling
// rewires). The tree is built once; each iteration removes the middle node
// and re-inserts it at the same position so the next iteration starts clean.
// Remove + Insert are both O(1), so timing them together still validates the
// asymptotic cost.
func BenchmarkElement_RemoveChild_Middle(b *testing.B) {
	const n = 1000
	doc := NewDocument()
	parent := doc.CreateElement("div")
	for range n {
		parent.AppendChild(doc.CreateElement("span"))
	}

	// Collect children to find middle and its next sibling.
	children := make([]dom.Node, 0, n)
	for c := range parent.ChildNodes() {
		children = append(children, c)
	}
	middle := children[n/2]
	after := children[n/2+1] // stays in place; used to restore middle

	for b.Loop() {
		parent.RemoveChild(middle)
		parent.InsertBefore(middle, after)
	}
}
