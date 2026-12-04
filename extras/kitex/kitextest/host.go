package kitextest

import (
	"slices"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/extras/kitex"
)

type MemoryNode struct {
	Value    string
	Parent   *MemoryNode
	Children []*MemoryNode
}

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
		batch := h.tasks
		h.tasks = nil
		h.mu.Unlock()

		if len(batch) == 0 {
			return
		}

		for _, task := range batch {
			task()
		}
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
