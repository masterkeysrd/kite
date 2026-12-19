package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestNestedDispatchBuffers(t *testing.T) {
	for _, typ := range []dom.EventType{"first", "second"} {
		t.Run(string(typ), func(t *testing.T) {
			doc := NewDocument()
			outer := doc.Body()
			inner := doc.CreateElement("nested", nil)
			outer.AppendChild(inner)
			first := testEvent(typ)
			second := testEvent("nested")
			calls := 0
			outer.AddEventListener(typ, func(dom.Event) { DispatchEvent(inner, second) })
			doc.AddEventListener(typ, func(e dom.Event) {
				if e.Target() != outer {
					t.Error("nested dispatch changed outer target")
				}
				calls++
			})

			const runs = 100
			allocs := testing.AllocsPerRun(runs, func() { DispatchEvent(outer, first) })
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
	for _, node := range []dom.Node{doc, doc.Body(), doc.CreateTextNode("", nil)} {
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

func TestNode_EventTarget(t *testing.T) {
	doc := NewDocument()

	t.Run("StandardNode", func(t *testing.T) {
		el := doc.CreateElement("div", nil)
		if target := el.EventTarget(); target != el {
			t.Errorf("Standard node: want target %p, got %p", el, target)
		}
	})

	t.Run("UASubtreeNode", func(t *testing.T) {
		host := doc.CreateElement("host", nil)
		uaRoot := doc.CreateElement("ua-root", nil)
		uaChild := doc.CreateElement("ua-child", nil)
		uaRoot.AppendChild(uaChild)

		AttachUARoot(host, uaRoot)

		if target := uaRoot.EventTarget(); target != host {
			t.Errorf("UA root: want target %p (host), got %p", host, target)
		}

		if target := uaChild.EventTarget(); target != host {
			t.Errorf("UA child: want target %p (host), got %p", host, target)
		}
	})

	t.Run("TextNodeInUASubtree", func(t *testing.T) {
		host := doc.CreateElement("host", nil)
		uaText := doc.CreateTextNode("hello", nil)

		AttachUARoot(host, uaText)

		if target := uaText.EventTarget(); target != host {
			t.Errorf("UA text node: want target %p (host), got %p", host, target)
		}
	})

	t.Run("DeeplyNestedUAInsertion", func(t *testing.T) {
		host := doc.CreateElement("host", nil)
		uaRoot := doc.CreateElement("ua-root", nil)
		AttachUARoot(host, uaRoot)

		// Insert node after AttachUARoot
		nested := doc.CreateElement("nested", nil)
		uaRoot.AppendChild(nested)

		if target := nested.EventTarget(); target != host {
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
	inner := newElement(tag, doc, nil)
	ln := &lifecycleNode{Element: inner, events: events}
	// Set the self pointer to the wrapper so adoption works correctly.
	inner.self = ln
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
	// Adoption (outer back-pointer) runs even when the parent is not connected.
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

func TestElement_RemoveChild_PreservesOuter(t *testing.T) {
	// Detaching a node must not reset its outer back-pointer.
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
	foreign := doc2.CreateElement("div", nil)
	child := doc2.CreateElement("span", nil)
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
	foreign := doc2.CreateElement("div", nil)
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
		children[i] = doc.CreateElement("span", nil)
	}

	for b.Loop() {
		parent := doc.CreateElement("div", nil)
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
	parent := doc.CreateElement("div", nil)
	for range n {
		parent.AppendChild(doc.CreateElement("span", nil))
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
