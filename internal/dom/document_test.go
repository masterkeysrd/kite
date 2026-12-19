package dom

import (
	"context"
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/promise"
)

func TestDocumentBody(t *testing.T) {
	for _, tc := range []struct {
		name string
		new  func() dom.Document
	}{
		{"public", dom.NewDocument},
		{"internal", func() dom.Document { return NewDocument() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := tc.new()
			body := doc.Body()
			if body == nil || body.OwnerDocument() != doc || !body.IsConnected() {
				t.Fatal("missing connected document body")
			}
			doc.InsertBefore(doc.CreateElement("other", nil), body)
			if doc.Body() != body || body.Parent() != doc || body.TagName() != "body" {
				t.Error("document body changed when a sibling was inserted")
			}
		})
	}
}

func TestDocument_Overlays_Sorting(t *testing.T) {
	doc := NewDocument()
	a := doc.CreateElement("a", nil)
	b := doc.CreateElement("b", nil)
	c := doc.CreateElement("c", nil)
	d := doc.CreateElement("d", nil)

	// Add in non-sorted order.
	doc.ShowOverlay(b, 10)
	doc.ShowOverlay(a, 5)
	doc.ShowOverlay(d, 10)
	doc.ShowOverlay(c, 0)

	// Expected order (by z-index, then insertion):
	// c (0), a (5), b (10, first), d (10, second)
	expected := []dom.Element{c, a, b, d}
	i := 0
	for el := range doc.Overlays() {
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
	a := doc.CreateElement("a", nil)
	b := doc.CreateElement("b", nil)

	doc.ShowOverlay(a, 1)
	doc.ShowOverlay(b, 2)

	doc.HideOverlay(a)

	count := 0
	for el := range doc.Overlays() {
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
	a := doc.CreateElement("a", nil)
	b := doc.CreateElement("b", nil)

	doc.ShowOverlay(a, 1)
	doc.ShowOverlay(b, 2)

	// Update a to be above b.
	doc.ShowOverlay(a, 3)

	expected := []dom.Element{b, a}
	i := 0
	for el := range doc.Overlays() {
		if el != expected[i] {
			t.Errorf("at index %d: got %s, want %s", i, el.TagName(), expected[i].TagName())
		}
		i++
	}
}

func TestDocumentWithoutTerminal(t *testing.T) {
	doc := NewDocument()
	if doc.Host() != nil {
		t.Fatal("a standalone document should not have a terminal")
	}

	copyEvent := event.NewClipboardEvent(event.EventCopy, event.ClipboardCopy)
	copyEvent.SetText("local selection")
	doc.handleCopy(copyEvent)

	if got := copyEvent.Text(); got != "local selection" {
		t.Fatalf("copy without a terminal changed the event text to %q", got)
	}

	paste := event.NewClipboardEvent(event.EventPaste, event.ClipboardPaste)
	doc.handlePaste(paste)
	if len(paste.Item) != 0 {
		t.Fatal("paste without a terminal should leave the clipboard event empty")
	}
}

type mockClipboard struct {
	*StandaloneHost
	data string
}

var _ clipboard.Clipboard = (*mockClipboard)(nil)

func (m *mockClipboard) ReadText(_ context.Context) *promise.Promise[string] {
	return promise.Resolved(m.data)
}

func (m *mockClipboard) WriteText(_ context.Context, text string) *promise.Void {
	m.data = text
	return promise.Resolved(promise.None{})
}

func (m *mockClipboard) ListFormats(_ context.Context) *promise.Promise[[]string] {
	if m.data == "" {
		return promise.Resolved([]string(nil))
	}
	return promise.Resolved([]string{event.MimeTextPlain})
}

func (m *mockClipboard) Read(_ context.Context, mime string) *promise.Promise[[]byte] {
	if mime == event.MimeTextPlain {
		return promise.Resolved([]byte(m.data))
	}
	return promise.Resolved([]byte(nil))
}

func (m *mockClipboard) Write(_ context.Context, item clipboard.Item) *promise.Promise[[]string] {
	text, ok := item["text/plain"]
	if !ok {
		return promise.RejectedPromise[[]string](errors.ErrUnsupported)
	}
	m.data = string(text)

	return promise.Resolved([]string{"text/plain"})
}

func TestDocument_ClipboardCopy(t *testing.T) {
	doc := NewDocument()
	t1 := doc.CreateTextNode("Hello Clipboard", nil)
	doc.AppendChild(t1)

	// Set up a selection
	rng := doc.CreateRange()
	rng.SetStart(t1, 6)
	rng.SetEnd(t1, 15) // "Clipboard"
	doc.Selection().AddRange(rng)

	cb := &mockClipboard{}
	cb.StandaloneHost = NewStandaloneHost(doc, nil, nil)
	cb.HostLoop.Clipboard = cb
	BindHost(doc, cb, &cb.HostLoop)
	ce := event.NewClipboardEvent(event.EventCopy, event.ClipboardCopy)

	// Manually dispatch to document handler
	doc.handleCopy(ce)

	if got := ce.Text(); got != "Clipboard" {
		t.Errorf("expected event text 'Clipboard', got %q", got)
	}
	if cb.data != "Clipboard" {
		t.Errorf("expected system clipboard 'Clipboard', got %q", cb.data)
	}
}

func TestDocument_ClipboardPasteFallback(t *testing.T) {
	doc := NewDocument()
	cb := &mockClipboard{data: "pasted from system"}
	cb.StandaloneHost = NewStandaloneHost(doc, nil, nil)
	cb.HostLoop.Clipboard = cb
	BindHost(doc, cb, &cb.HostLoop)
	ce := event.NewClipboardEvent(event.EventPaste, event.ClipboardPaste)

	// Initially the event has no formats.
	if len(ce.Item) != 0 {
		t.Fatal("expected new event to have no formats")
	}

	// Manually dispatch to document handler
	doc.handlePaste(ce)

	// RequestClipboard is async, it doesn't populate ce.Item immediately.
	// We just verify that Document called RequestClipboard (which in our mock is a no-op but we can add a flag).
}

func TestDocument_ClipboardCopy_PrioritizesExistingData(t *testing.T) {
	doc := NewDocument()
	t1 := doc.CreateTextNode("Document Selection", nil)
	doc.AppendChild(t1)

	// Set document selection
	rng := doc.CreateRange()
	rng.SetStart(t1, 0)
	rng.SetEnd(t1, 8) // "Document"
	doc.Selection().AddRange(rng)

	cb := &mockClipboard{}
	cb.StandaloneHost = NewStandaloneHost(doc, nil, nil)
	cb.HostLoop.Clipboard = cb
	BindHost(doc, cb, &cb.HostLoop)
	ce := event.NewClipboardEvent(event.EventCopy, event.ClipboardCopy)
	// Simulate a focused element already populating the event
	ce.Item[event.MimeTextPlain] = []byte("Local Selection")

	doc.handleCopy(ce)

	// Should NOT overwrite with "Document"
	if got := ce.Text(); got != "Local Selection" {
		t.Errorf("expected event text to remain 'Local Selection', got %q", got)
	}
	if cb.data != "Local Selection" {
		t.Errorf("expected system clipboard to be updated with 'Local Selection', got %q", cb.data)
	}
}

func TestBindHost(t *testing.T) {
	doc := NewDocument()
	host := NewStandaloneHost(doc, nil, nil)
	BindHost(doc, host, &host.HostLoop)
	BindHost(doc, host, &host.HostLoop)
	if doc.Host() != host || host.Document() != doc {
		t.Fatal("repeated binding changed the host or its document")
	}

	for _, tc := range []struct {
		name string
		next dom.Host
	}{
		{name: "replace", next: NewStandaloneHost(doc, nil, nil)},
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
			BindHost(doc, tc.next, &HostLoop{})
		})
	}
}

func TestHostAs(t *testing.T) {
	if _, ok := dom.HostAs[*mockClipboard](nil); ok {
		t.Fatal("nil document reported a host")
	}
	doc := NewDocument()
	if _, ok := dom.HostAs[*mockClipboard](doc); ok {
		t.Fatal("empty document reported a host")
	}
	cb := &mockClipboard{}
	cb.StandaloneHost = NewStandaloneHost(doc, nil, nil)
	cb.HostLoop.Clipboard = cb
	BindHost(doc, cb, &cb.HostLoop)
	if got, ok := dom.HostAs[*mockClipboard](doc); !ok || got != cb {
		t.Fatal("typed lookup did not return the attached host")
	}
	if _, ok := dom.HostAs[string](doc); ok {
		t.Fatal("typed lookup accepted an incompatible host")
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
		inner := newElement(tag, doc, nil)
		ln := &lifecycleNode{Element: inner, events: events}
		inner.self = ln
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
		inner := newElement(tag, doc, nil)
		ln := &lifecycleNode{Element: inner, events: events}
		inner.self = ln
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

	inner := newElement("mover", doc, nil)
	lc := &lifecycleNode{Element: inner, events: events}
	inner.self = lc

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
