package kitextest

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/kitex"
)

// MemoryNode stores host output for headless tests.
type MemoryNode struct {
	Tag      string
	NodeID   string
	Value    string
	Parent   *MemoryNode
	Children []*MemoryNode
}

// ID returns the node's inspection identifier.
func (n *MemoryNode) ID() string { return n.NodeID }

// First returns the first child, or nil if the node has no children.
func (n *MemoryNode) First() *MemoryNode {
	if len(n.Children) > 0 {
		return n.Children[0]
	}
	return nil
}

// Text concatenates the subtree's text leaves in document order.
func (n *MemoryNode) Text() string {
	if n.Tag == "" && len(n.Children) == 0 {
		return n.Value
	}
	var b strings.Builder
	for _, c := range n.Children {
		b.WriteString(c.Text())
	}
	return b.String()
}

// Find returns the first node with id in this subtree, or nil if absent.
func (n *MemoryNode) Find(id string) *MemoryNode {
	if n.ID() == id {
		return n
	}
	for _, child := range n.Children {
		if found := child.Find(id); found != nil {
			return found
		}
	}
	return nil
}

// MemoryHost queues work until the test calls Flush.
type MemoryHost struct {
	mu    sync.Mutex
	tasks []func()
}

var _ kitex.Host = (*MemoryHost)(nil)

// AppendChild moves a node to the end of its parent's children.
func (h *MemoryHost) AppendChild(parent, child kitex.HostNode) {
	h.InsertBefore(parent, child, nil)
}

// InsertBefore places a node before a sibling, or last for nil.
func (h *MemoryHost) InsertBefore(parent, child, before kitex.HostNode) {
	p, n := parent.(*MemoryNode), child.(*MemoryNode)
	if child == before {
		return
	}

	if n.Parent != nil {
		h.RemoveChild(n.Parent, n)
	}

	idx := len(p.Children)
	if before != nil {
		idx = slices.Index(p.Children, before.(*MemoryNode))
	}

	p.Children = slices.Insert(p.Children, idx, n)
	n.Parent = p
}

// RemoveChild detaches a child from its parent.
func (*MemoryHost) RemoveChild(parent, child kitex.HostNode) {
	p, n := parent.(*MemoryNode), child.(*MemoryNode)
	idx := slices.Index(p.Children, n)
	p.Children = slices.Delete(p.Children, idx, idx+1)
	n.Parent = nil
}

// ParentOf returns the parent or nil for detached output.
func (*MemoryHost) ParentOf(node kitex.HostNode) kitex.HostNode {
	if p := node.(*MemoryNode).Parent; p != nil {
		return p
	}
	return nil
}

// NextSiblingOf returns the following child or nil.
func (*MemoryHost) NextSiblingOf(node kitex.HostNode) kitex.HostNode {
	n := node.(*MemoryNode)
	if n.Parent != nil {
		children := n.Parent.Children
		next := slices.Index(children, n) + 1
		if next < len(children) {
			return children[next]
		}
	}
	return nil
}

// Schedule queues work from any goroutine.
func (h *MemoryHost) Schedule(fn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.tasks = append(h.tasks, fn)
}

// Flush drains scheduled work, including callbacks queued by that work.
func (h *MemoryHost) Flush() {
	for {
		h.mu.Lock()
		if len(h.tasks) == 0 {
			h.mu.Unlock()
			return
		}
		batch := h.tasks
		h.tasks = nil
		h.mu.Unlock()

		for _, task := range batch {
			task()
		}
		clear(batch)
		h.mu.Lock()
		if len(h.tasks) == 0 {
			h.tasks = batch[:0]
			h.mu.Unlock()
			return
		}
		h.mu.Unlock()
	}
}

// HostHarness pairs a mounted root with its in-memory container.
type HostHarness struct {
	*MemoryHost
	Root      *kitex.Root
	Container *MemoryNode
}

// SameNode compares memory node identities.
func (*MemoryHost) SameNode(a, b kitex.HostNode) bool { return a == b }

// ReleaseNode leaves detached nodes to the garbage collector.
func (*MemoryHost) ReleaseNode(kitex.HostNode) {}

// IsClosed reports that the memory host accepts work.
func (*MemoryHost) IsClosed() bool { return false }

// NodeID returns the memory node's public ID.
func (*MemoryHost) NodeID(n kitex.HostNode) string { return n.(*MemoryNode).ID() }

// Render mounts a tree and drains its host queue.
func Render(t testing.TB, node kitex.Node) *HostHarness {
	host := new(MemoryHost)
	container := new(MemoryNode)
	root := kitex.CreateRoot(host, container)
	t.Cleanup(root.Unmount)

	root.Render(node)
	host.Flush()

	return &HostHarness{host, root, container}
}

// NewText creates a detached text leaf.
func (*MemoryHost) NewText(s string) kitex.HostNode { return &MemoryNode{Value: s} }

// SetText replaces a leaf's text.
func (*MemoryHost) SetText(node kitex.HostNode, s string) { node.(*MemoryNode).Value = s }

// Props identifies a test group and its displayed value.
type Props struct {
	Key   string
	Value string
}

// Group describes a memory node that can contain children.
var Group = kitex.NewHostElement(
	"group",
	func(kitex.Host) kitex.HostNode { return new(MemoryNode) },
	func(node kitex.HostNode, _, next *Props) { node.(*MemoryNode).Value = next.Value },
)

// ImmediateHost runs scheduled renders inline on the calling goroutine.
type ImmediateHost struct {
	MemoryHost
	// Loop optionally schedules background work and passive effects.
	Loop scheduler.Scheduler
}

var _ kitex.Host = (*ImmediateHost)(nil)

// Schedule runs task before returning to the caller.
func (*ImmediateHost) Schedule(task func()) { task() }

// Scheduler returns the configured loop, or nil for synchronous tests.
func (h *ImmediateHost) Scheduler() scheduler.Scheduler { return h.Loop }

// NewImmediateRoot creates a root that runs scheduled work inline.
func NewImmediateRoot() *kitex.Root {
	return kitex.CreateRoot(new(ImmediateHost), new(MemoryNode))
}

// Scheduler runs background jobs and queues callbacks for manual flushing.
type Scheduler struct{ MemoryHost }

var _ scheduler.Scheduler = (*Scheduler)(nil)

// RunBackground submits work to the harness.
func (*Scheduler) RunBackground(task func(context.Context)) bool {
	go task(context.Background())
	return true
}

// Spawn starts a harness worker.
func (s *Scheduler) Spawn(task func(context.Context)) bool { return s.RunBackground(task) }

// QueueMicrotask queues a callback for Flush.
func (s *Scheduler) QueueMicrotask(task func()) { s.Schedule(task) }

// QueueMacrotask queues a task for Flush.
func (s *Scheduler) QueueMacrotask(task func()) { s.Schedule(task) }

// Scheduler returns a queue tied to the memory host.
func (h *MemoryHost) Scheduler() scheduler.Scheduler { return (*memoryLoop)(h) }

type memoryLoop MemoryHost

var _ scheduler.Scheduler = (*memoryLoop)(nil)

func (s *memoryLoop) QueueMacrotask(fn func()) { (*MemoryHost)(s).Schedule(fn) }

func (s *memoryLoop) QueueMicrotask(fn func()) { (*MemoryHost)(s).Schedule(fn) }

func (*memoryLoop) IsStopped() bool { return false }

func (*memoryLoop) Spawn(fn func(context.Context)) bool {
	go fn(context.Background())
	return true
}

func (s *memoryLoop) RunBackground(fn func(context.Context)) bool { return s.Spawn(fn) }

// IsStopped reports whether the harness rejects jobs.
func (*Scheduler) IsStopped() bool { return false }
