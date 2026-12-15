package kitex_test

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

type testProps struct{ Key, ID string }

func testElement(tag string) func(testProps, ...kitex.Node) kitex.Node {
	return kitex.NewHostElement(tag,
		func(kitex.Host) kitex.HostNode { return &kitextest.MemoryNode{Tag: tag} },
		func(n kitex.HostNode, _, p *testProps) { n.(*kitextest.MemoryNode).NodeID = p.ID },
	)
}

var boxWith = testElement("box")
var testSpan = testElement("span")

func testBox(children ...kitex.Node) kitex.Node { return boxWith(testProps{}, children...) }

type testHost struct {
	kitextest.MemoryHost
	loop scheduler.Scheduler
}

func (*testHost) Schedule(f func())                { f() }
func (h *testHost) Scheduler() scheduler.Scheduler { return h.loop }

var _ kitex.Host = (*testHost)(nil)

type testRoot struct {
	*kitex.Root
	host      *testHost
	container *kitextest.MemoryNode
}

func newTestRoot(t testing.TB) *testRoot {
	t.Helper()
	host := new(testHost)
	container := new(kitextest.MemoryNode)
	root := kitex.CreateRoot(host, container)
	t.Cleanup(root.Unmount)
	return &testRoot{root, host, container}
}

func renderAndFlush(root *kitex.Root, host *kitextest.MemoryHost, n kitex.Node) {
	root.Render(n)
	host.Flush()
}

func first(n *kitextest.MemoryNode) *kitextest.MemoryNode {
	if len(n.Children) > 0 {
		return n.Children[0]
	}
	return nil
}

func nodeText(n *kitextest.MemoryNode) string {
	if n.Tag == "" && len(n.Children) == 0 {
		return n.Value
	}
	var b strings.Builder
	for _, c := range n.Children {
		b.WriteString(nodeText(c))
	}
	return b.String()
}

func expectText(t *testing.T, h *kitextest.HostHarness, want string) {
	t.Helper()
	h.Flush()
	if got := nodeText(h.Container); got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func findNode(n *kitextest.MemoryNode, id string) *kitextest.MemoryNode {
	if n.ID() == id {
		return n
	}
	for _, child := range n.Children {
		if found := findNode(child, id); found != nil {
			return found
		}
	}
	return nil
}
