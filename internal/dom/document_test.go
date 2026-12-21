package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestDocumentAdoption(t *testing.T) {
	source, target := NewDocument(), NewDocument()
	host := source.CreateElement("host")
	leaf := source.CreateTextNode("child")
	host.Append(leaf)
	root := source.CreateElement("private")
	secret := source.CreateElement("secret")
	root.Append(secret)
	AttachUARoot(host, root)
	source.Body().Append(host)

	if secret.GetRootNode() != root || host.Contains(secret) || secret.Matches("*") {
		t.Error("closed tree boundary crossed")
	}
	found := root.QuerySelector("*") != nil || secret.Closest("*") != nil
	if found || secret.CloneNode(true) != nil {
		t.Error("private element escaped through public APIs")
	}
	if target.AdoptNode(host) != host || host.Parent() != nil || host.IsConnected() {
		t.Fatal("adoption did not detach in place")
	}
	for _, n := range []dom.Node{host, leaf, root, secret} {
		if n.OwnerDocument() != target {
			t.Errorf("wrong owner for %s", n.NodeName())
		}
	}
	if target.AdoptNode(secret) != nil || target.AdoptNode(source) != nil {
		t.Error("adopted a private node or document")
	}
	target.Prepend(host)
	if target.DocumentElement() != host || leaf.Parent() != host || target.HasFocus() {
		t.Fatal("wrong document state after adoption")
	}
}

func TestDocumentBody(t *testing.T) {
	doc := NewDocument()
	body := doc.Body()
	if body == nil || body.OwnerDocument() != doc || !body.IsConnected() {
		t.Fatal("missing connected document body")
	}
	doc.InsertBefore(doc.CreateElement("other"), body)
	if doc.Body() != body || body.Parent() != doc || body.TagName() != "body" {
		t.Error("document body changed when a sibling was inserted")
	}
}

func TestDocument_Overlays_Sorting(t *testing.T) {
	doc := NewDocument()
	a := doc.CreateElement("a")
	b := doc.CreateElement("b")
	c := doc.CreateElement("c")
	d := doc.CreateElement("d")

	// Add in non-sorted order.
	AddTopLayer(doc, b, 10)
	AddTopLayer(doc, a, 5)
	AddTopLayer(doc, d, 10)
	AddTopLayer(doc, c, 0)

	// Expected order (by z-index, then insertion):
	// c (0), a (5), b (10, first), d (10, second)
	expected := []dom.Element{c, a, b, d}
	i := 0
	for el := range TopLayer(doc) {
		if i >= len(expected) {
			t.Errorf("too many overlays, got more than %d", len(expected))
			break
		}
		if el != expected[i] {
			t.Errorf("at index %d: got %s, want %s", i, el.TagName(), expected[i].TagName())
		}
		i++
	}
	if i != len(expected) {
		t.Errorf("too few overlays, got %d, want %d", i, len(expected))
	}
}

func TestDocument_HideOverlay(t *testing.T) {
	doc := NewDocument()
	a := doc.CreateElement("a")
	b := doc.CreateElement("b")

	AddTopLayer(doc, a, 1)
	AddTopLayer(doc, b, 2)

	RemoveTopLayer(doc, a)

	count := 0
	for el := range TopLayer(doc) {
		if el != b {
			t.Errorf("got %s, want b", el.TagName())
		}
		count++
	}
	if count != 1 {
		t.Errorf("got %d overlays, want 1", count)
	}
}

func TestDocument_UpdateOverlayZIndex(t *testing.T) {
	doc := NewDocument()
	a := doc.CreateElement("a")
	b := doc.CreateElement("b")

	AddTopLayer(doc, a, 1)
	AddTopLayer(doc, b, 2)

	// Update a to be above b.
	AddTopLayer(doc, a, 3)

	expected := []dom.Element{b, a}
	i := 0
	for el := range TopLayer(doc) {
		if el != expected[i] {
			t.Errorf("at index %d: got %s, want %s", i, el.TagName(), expected[i].TagName())
		}
		i++
	}
}

func TestBindHost(t *testing.T) {
	doc := NewDocument()
	host := &testHost{doc: doc}
	BindHost(doc, host)
	BindHost(doc, host)
	if doc.Host() != host || host.Document() != doc {
		t.Fatal("repeated binding changed the host or its document")
	}

	for _, tc := range []struct {
		name string
		next Runtime
	}{
		{name: "replace", next: &testHost{doc: doc}},
		{name: "clear"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("expected a conflicting binding to panic")
				}
				if doc.Host() != host {
					t.Error("conflicting binding changed the host")
				}
			}()
			BindHost(doc, tc.next)
		})
	}
}

func TestDocumentHost(t *testing.T) {
	doc := NewDocument()
	if doc.Host() != nil {
		t.Fatal("empty document reported a host")
	}
	host := &testHost{doc: doc}
	BindHost(doc, host)
	if doc.Host() != host {
		t.Fatal("lookup did not return the attached host")
	}
}

// --- connection predicate ---------------------------------------------------

func TestDocument_IsConnected(t *testing.T) {
	doc := NewDocument()
	if !doc.IsConnected() {
		t.Error("document must always be connected")
	}
}

func TestElement_AppendChild_DetachedTree_LeavesRegistryEmpty(t *testing.T) {
	// Build a subtree off-document; the ID should not appear in the registry
	// until the subtree is attached to a connected ancestor.
	doc := NewDocument()
	root := newElement("div", doc, nil)
	child := newElement("span", doc, nil)
	child.SetID("greeting")

	root.AppendChild(child)

	if doc.GetElementByID("greeting") != nil {
		t.Error("ID registry must be empty for a detached subtree")
	}

	doc.AppendChild(root)
	if got := doc.GetElementByID("greeting"); got != child {
		t.Errorf("GetElementByID after attach = %v, want %v", got, child)
	}
}

func TestElement_RemoveChild_UnregistersSubtree(t *testing.T) {
	doc := NewDocument()
	parent := newElement("div", doc, nil)
	child := newElement("span", doc, nil)
	child.SetID("child-id")
	parent.AppendChild(child)
	doc.AppendChild(parent)

	if doc.GetElementByID("child-id") == nil {
		t.Fatal("child-id should be registered after subtree is connected")
	}
	doc.RemoveChild(parent)
	if doc.GetElementByID("child-id") != nil {
		t.Error("child-id must be unregistered when subtree is detached")
	}
}

// --- lifecycle callbacks ----------------------------------------------------

func TestElement_Lifecycle_OnConnected_FiresPreOrder(t *testing.T) {
	doc := NewDocument()
	events := &[]string{}

	// Share the events slice so we can observe all callbacks in order.
	makeLC := func(tag string) *lifecycleNode {
		ln := &lifecycleNode{events: events}
		ln.Element = newElement(tag, doc, ln)

		return ln
	}

	parent := makeLC("parent")
	child := makeLC("child")
	grandchild := makeLC("grandchild")

	parent.AppendChild(child)
	child.AppendChild(grandchild)
	doc.AppendChild(parent)

	want := []string{
		"connected:parent",
		"connected:child",
		"connected:grandchild",
	}
	checkEvents(t, *events, want)
}

func TestElement_Lifecycle_OnDisconnected_FiresPostOrder(t *testing.T) {
	doc := NewDocument()
	events := &[]string{}

	makeLC := func(tag string) *lifecycleNode {
		ln := &lifecycleNode{events: events}
		ln.Element = newElement(tag, doc, ln)

		return ln
	}

	parent := makeLC("parent")
	child := makeLC("child")
	grandchild := makeLC("grandchild")

	parent.AppendChild(child)
	child.AppendChild(grandchild)
	doc.AppendChild(parent)

	// Reset to capture only disconnect events.
	*events = (*events)[:0]
	doc.RemoveChild(parent)

	want := []string{
		"disconnected:grandchild",
		"disconnected:child",
		"disconnected:parent",
	}
	checkEvents(t, *events, want)
}

func TestElement_Lifecycle_SelfMutation_Allowed(t *testing.T) {
	// Appending a child to a connected node inside AppendChild (post-attach)
	// must connect the new child immediately.
	doc := NewDocument()
	parent := newElement("box", doc, nil)
	doc.AppendChild(parent)

	extra := newElement("extra", doc, nil)
	parent.AppendChild(extra)

	if !extra.IsConnected() {
		t.Error("child appended to a connected parent must itself be connected")
	}
}

// --- move (detach + re-attach) ----------------------------------------------

func TestElement_Move_ObservesDisconnectThenConnect(t *testing.T) {
	doc := NewDocument()
	events := &[]string{}

	srcParent := newElement("src", doc, nil)
	dstParent := newElement("dst", doc, nil)

	lc := &lifecycleNode{events: events}
	lc.Element = newElement("mover", doc, lc)

	doc.AppendChild(srcParent)
	doc.AppendChild(dstParent)
	srcParent.AppendChild(lc)

	// Reset events captured during first attach.
	*events = (*events)[:0]

	// Moving: AppendChild detects existing parent → detachWalk then attachWalk.
	dstParent.AppendChild(lc)

	want := []string{"disconnected:mover", "connected:mover"}
	checkEvents(t, *events, want)
}

// --- RegistersSubtreeIDs ---------------------------------------------------

func TestElement_AppendChild_RegistersSubtreeIDs(t *testing.T) {
	// Attaching a whole subtree at once must register all IDs in the walk.
	doc := NewDocument()
	root := newElement("div", doc, nil)
	a := newElement("a", doc, nil)
	b := newElement("b", doc, nil)
	a.SetID("node-a")
	b.SetID("node-b")
	root.AppendChild(a)
	root.AppendChild(b)

	// IDs not registered yet (detached).
	if doc.GetElementByID("node-a") != nil || doc.GetElementByID("node-b") != nil {
		t.Error("IDs must not be in registry while subtree is detached")
	}
	doc.AppendChild(root)
	if got := doc.GetElementByID("node-a"); got != a {
		t.Errorf("node-a: got %v, want %v", got, a)
	}
	if got := doc.GetElementByID("node-b"); got != b {
		t.Errorf("node-b: got %v, want %v", got, b)
	}
}

// --- helpers ----------------------------------------------------------------

func checkEvents(t *testing.T, got, want []string) {
	t.Helper()
	for i, ev := range got {
		if i >= len(want) {
			t.Errorf("extra event[%d] = %q", i, ev)
			continue
		}
		if ev != want[i] {
			t.Errorf("event[%d] = %q, want %q", i, ev, want[i])
		}
	}
	if len(got) != len(want) {
		t.Errorf("event count: got %d, want %d; full: %v", len(got), len(want), got)
	}
}
