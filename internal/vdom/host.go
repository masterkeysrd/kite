package vdom

import (
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/scheduler"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/kitex"
)

// TextFactory preserves a port's public text node identity.
type TextFactory interface {
	// NewText creates a detached node on the document loop.
	NewText(dom.Document, string) dom.TextNode
}

// Config selects the text wrapper. The default is a bare DOM text node.
type Config struct {
	// Text supplies a wrapper when the port exposes a concrete text type.
	Text TextFactory
}

// DocumentOf resolves a Kite document on its loop, or nil for other hosts.
func DocumentOf(h kitex.Host) dom.Document {
	if host, ok := h.(*domHost); ok && host.container != nil {
		return host.Document()
	}
	return nil
}

// domHost binds the reconciler to a single container across adoption.
type domHost struct {
	container dom.Element
	text      TextFactory
	loop      internaldom.Loop
}

var _ kitex.Host = (*domHost)(nil)

// CreateRoot binds a root during setup or on the document loop. Only a
// body with an owning loop has automatic teardown; callers unmount other roots.
func CreateRoot(container dom.Element, cfg Config) *kitex.Root {
	root := kitex.CreateRoot(NewHost(container, cfg), container)
	if container == nil {
		return root
	}
	doc := container.OwnerDocument()
	if doc != nil && doc.Body() == container {
		if loop := internaldom.LoopFor(doc); loop != nil {
			loop.OnStop(root.Unmount)
		}
	}
	return root
}

// NewHost binds a container during setup or on its document loop.
func NewHost(container dom.Element, cfg Config) *domHost {
	h := &domHost{container: container, text: cfg.Text}
	if container != nil {
		h.loop = internaldom.TrackLoop(container, new(loopRef))
	}
	return h
}

// loopRef caches the scheduler because even after adoption OwnerDocument is
// a guarded DOM read. A setter can run on another window's loop before the
// first local task, so adoption publishes the new queue and owner together.
type loopRef struct {
	current atomic.Pointer[loopState]
}

// loopState pairs an immutable scheduler with its live close signal.
type loopState struct {
	owner internaldom.Loop
	queue scheduler.Scheduler
}

var _ internaldom.LoopCache = (*loopRef)(nil)
var _ internaldom.Loop = (*loopRef)(nil)

// SetLoop replaces the cached queue on adoption, including into an orphan.
func (r *loopRef) SetLoop(loop internaldom.Loop) {
	if loop == nil {
		r.current.Store(nil)
		return
	}
	r.current.Store(&loopState{owner: loop, queue: loop.Scheduler()})
}

// Scheduler returns the last published queue from any goroutine.
func (r *loopRef) Scheduler() scheduler.Scheduler {
	if s := r.current.Load(); s != nil {
		return s.queue
	}
	return nil
}

// IsClosed reads the live close signal without touching the container.
func (r *loopRef) IsClosed() bool {
	s := r.current.Load()
	return s != nil && s.owner.IsClosed()
}

// OnStop binds cleanup to the owner at registration, not a later adopter.
func (r *loopRef) OnStop(fn func()) {
	if s := r.current.Load(); s != nil {
		s.owner.OnStop(fn)
	}
}

// Document returns the current owner to element factories on the document loop.
func (h *domHost) Document() dom.Document { return h.container.OwnerDocument() }

// Scheduler returns the current queue to any goroutine.
func (h *domHost) Scheduler() scheduler.Scheduler {
	if loop := h.loop; loop != nil {
		return loop.Scheduler()
	}
	return nil
}

// IsClosed reports whether the owning loop rejects further work.
func (h *domHost) IsClosed() bool {
	loop := h.loop
	return loop != nil && loop.IsClosed()
}

// Schedule queues work from any goroutine. Standalone roots run inline.
func (h *domHost) Schedule(fn func()) {
	if s := h.Scheduler(); s != nil {
		s.QueueMacrotask(fn)
		return
	}
	fn()
}

// AppendChild places child last in parent.
func (*domHost) AppendChild(parent, child kitex.HostNode) {
	parent.(dom.Node).AppendChild(child.(dom.Node))
}

// InsertBefore places child before the anchor, or last for a nil anchor.
func (*domHost) InsertBefore(parent, child, before kitex.HostNode) {
	anchor, _ := before.(dom.Node)
	parent.(dom.Node).InsertBefore(child.(dom.Node), anchor)
}

// RemoveChild detaches child from parent.
func (*domHost) RemoveChild(parent, child kitex.HostNode) {
	parent.(dom.Node).RemoveChild(child.(dom.Node))
}

// ParentOf returns the logical parent or nil.
func (*domHost) ParentOf(n kitex.HostNode) kitex.HostNode { return n.(dom.Node).Parent() }

// NextSiblingOf returns the next logical sibling or nil.
func (*domHost) NextSiblingOf(n kitex.HostNode) kitex.HostNode { return n.(dom.Node).NextSibling() }

// SameNode compares underlying identities, including nil.
func (*domHost) SameNode(a, b kitex.HostNode) bool { return base(a) == base(b) }

func base(node kitex.HostNode) dom.Node {
	n, _ := node.(dom.Node)
	for {
		u := internaldom.Unwrap(n)
		if u == nil || u == n {
			return n
		}
		n = u
	}
}

// ReleaseNode cancels subscriptions throughout a detached subtree.
func (*domHost) ReleaseNode(n kitex.HostNode) { ClearAllSubscriptions(n.(dom.Node)) }

// NewText creates detached text in the container's current document.
func (h *domHost) NewText(s string) kitex.HostNode {
	if h.text != nil {
		return h.text.NewText(h.Document(), s)
	}
	return h.Document().CreateTextNode(s, nil)
}

// SetText updates both wrapped and bare text nodes.
func (*domHost) SetText(n kitex.HostNode, s string) { n.(dom.TextNode).SetData(s) }

// NodeID returns the public element ID or an empty string for text.
func (*domHost) NodeID(n kitex.HostNode) string {
	if el, ok := n.(dom.Element); ok {
		return el.ID()
	}
	return ""
}

// PushFocusScope traps Tab navigation until the returned cleanup runs.
func (*domHost) PushFocusScope(node kitex.HostNode) func() {
	el, ok := node.(dom.Element)
	if !ok {
		return nil
	}
	doc := el.OwnerDocument()
	if doc == nil {
		return nil
	}
	// Focus compares public identities and the wrapper can override focusability.
	doc.PushScope(&dom.FocusScope{Root: el, Autofocus: el})
	return doc.PopScope
}
