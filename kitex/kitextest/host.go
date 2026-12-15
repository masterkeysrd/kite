package kitextest

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/kitex"
)

type MemoryNode struct {
	Tag      string
	NodeID   string
	Value    string
	Parent   *MemoryNode
	Children []*MemoryNode
}

func (n *MemoryNode) ID() string { return n.NodeID }

type MemoryHost struct {
	mu    sync.Mutex
	tasks []func()
}

var _ kitex.Host = (*MemoryHost)(nil)

func (h *MemoryHost) AppendChild(parent, child kitex.HostNode) {
	h.InsertBefore(parent, child, nil)
}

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

func (*MemoryHost) RemoveChild(parent, child kitex.HostNode) {
	p, n := parent.(*MemoryNode), child.(*MemoryNode)
	idx := slices.Index(p.Children, n)
	p.Children = slices.Delete(p.Children, idx, idx+1)
	n.Parent = nil
}

func (*MemoryHost) ParentOf(node kitex.HostNode) kitex.HostNode {
	if p := node.(*MemoryNode).Parent; p != nil {
		return p
	}
	return nil
}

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

func (h *MemoryHost) Schedule(fn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.tasks = append(h.tasks, fn)
}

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

type HostHarness struct {
	*MemoryHost
	Root      *kitex.Root
	Container *MemoryNode
}

func RenderWithHost(t testing.TB, node kitex.Node) *HostHarness {
	host := new(MemoryHost)
	container := new(MemoryNode)
	root := kitex.CreateHostRoot(host, container)
	t.Cleanup(root.Unmount)

	root.Render(node)
	host.Flush()

	return &HostHarness{host, root, container}
}

func (*MemoryHost) NewText(s string) kitex.HostNode       { return &MemoryNode{Value: s} }
func (*MemoryHost) SetText(node kitex.HostNode, s string) { node.(*MemoryNode).Value = s }
func Render(t testing.TB, n kitex.Node) *HostHarness      { return RenderWithHost(t, n) }

type Props struct {
	Key   string
	Value string
}

var Group = kitex.NewHostElement("group", func(kitex.Host) kitex.HostNode { return new(MemoryNode) }, func(node kitex.HostNode, _, next *Props) { node.(*MemoryNode).Value = next.Value })

type immediateHost struct{ MemoryHost }

var _ kitex.Host = (*immediateHost)(nil)

func (*immediateHost) Schedule(task func())           { task() }
func (*immediateHost) Scheduler() scheduler.Scheduler { return nil }

func NewImmediateRoot() *kitex.Root {
	return kitex.CreateRoot(new(immediateHost), new(MemoryNode))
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
func (*memoryLoop) IsStopped() bool            { return false }
func (*memoryLoop) Spawn(fn func(context.Context)) bool {
	go fn(context.Background())
	return true
}
func (s *memoryLoop) RunBackground(fn func(context.Context)) bool { return s.Spawn(fn) }

// IsStopped reports whether the harness rejects jobs.
func (*Scheduler) IsStopped() bool { return false }
