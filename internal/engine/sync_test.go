package engine

import (
	"runtime"
	"testing"
	"weak"

	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestSyncReleasesRemovedNode(t *testing.T) {
	for _, name := range []string{"leaf", "subtree", "siblings", "standalone"} {
		t.Run(name, func(t *testing.T) {
			p, root, _ := newBenchPipeline(0, 0)
			n, ok := p.Document.CreateElement("child", nil).(*internaldom.Element)
			if !ok {
				t.Fatal("unexpected element type")
			}
			ptr := weak.Make(n)
			if name == "standalone" {
				child := p.Document.CreateElement("child", nil)
				child.AppendChild(p.Document.CreateTextNode("row", nil))
				n.AppendChild(child)
				ro := p.CreateSubtree(n)
				if p.renderMap[n] != ro {
					t.Fatal("standalone subtree not mapped")
				}
				p.ForgetSubtree(ro)
			} else {
				if name == "siblings" {
					root.AppendChild(p.Document.CreateElement("sibling", nil))
				}
				root.AppendChild(n)
				p.EnsureFreshLayout()
				if p.renderMap[n] == nil {
					t.Fatal("child not mapped")
				}
				if name == "subtree" {
					n.AppendChild(p.Document.CreateElement("leaf", nil))
					p.EnsureFreshLayout()
				}
				root.RemoveChild(n)
				p.EnsureFreshLayout()
			}
			if _, found := p.renderMap[n]; found {
				t.Fatal("removed child still in renderMap")
			}
			for range 5 {
				runtime.GC()
			}
			if ptr.Value() != nil {
				t.Error("removed child retained outside renderMap")
			}
			runtime.KeepAlive(p)
		})
	}
}
