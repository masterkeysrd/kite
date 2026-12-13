package engine

import (
	"runtime"
	"testing"
	"weak"

	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestFlushSubtreeCacheSizes(t *testing.T) {
	for _, name := range []string{"detached", "mounted"} {
		t.Run(name, func(t *testing.T) {
			p, root, live := newBenchPipeline(1, 1)
			baseline := len(p.renderMap)
			liveObject := p.renderMap[live[0]]
			flush := func(count int) {
				for range count {
					row := p.Document.CreateElement("row", nil)
					span := p.Document.CreateElement("span", nil)
					span.AppendChild(p.Document.CreateTextNode("log", nil))
					row.AppendChild(span)
					if name == "mounted" {
						root.AppendChild(row)
						p.EnsureFreshLayout()
					}
					ro := p.CreateSubtree(row)
					p.Resolver.ResolveTree(ro, nil, false)
					if p.renderMap[row] != ro || ro.Computed() == nil {
						t.Fatal("flush did not register and resolve row")
					}
					p.ForgetSubtree(ro)
					if name == "mounted" {
						root.RemoveChild(row)
						p.EnsureFreshLayout()
					}
				}
			}
			flush(200)
			mapped, styles := len(p.renderMap), p.Resolver.InternedCount()
			flush(2000)
			t.Logf("render map %d -> %d, interned %d -> %d",
				mapped, len(p.renderMap), styles, p.Resolver.InternedCount())
			if mapped != baseline || len(p.renderMap) != mapped {
				t.Errorf("render map did not return to baseline %d", baseline)
			}
			if p.Resolver.InternedCount() != styles {
				t.Error("interned style count changed after warm-up")
			}
			if liveObject == nil || p.renderMap[live[0]] != liveObject {
				t.Error("live sibling lost its render object")
			}
		})
	}
}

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
