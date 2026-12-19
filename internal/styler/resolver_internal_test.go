package styler

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/render"
)

func TestResolverFlushCacheSizes(t *testing.T) {
	for _, name := range []string{"empty", "live"} {
		t.Run(name, func(t *testing.T) {
			doc := internaldom.NewDocument()
			r := NewResolver(Spec[int, int]{
				ResolveNode: func(_ render.Object, _ dom.Node, base int) int {
					return base + 1
				},
			})
			if name == "live" {
				r.Resolve(render.NewBox(doc.CreateElement("live", nil), nil), nil)
			}
			baseline := len(r.cache)
			flush := func(count int) {
				for range count {
					node := doc.CreateElement("row", nil)
					r.Resolve(render.NewBox(node, nil), nil)
					if len(r.cache) != baseline+1 {
						t.Fatal("expected one temporary cache entry")
					}
					r.Invalidate(node)
				}
			}
			flush(200)
			cached, styles := len(r.cache), r.InternedCount()
			flush(2000)
			t.Logf("node cache %d -> %d, interned %d -> %d",
				cached, len(r.cache), styles, r.InternedCount())
			if cached != baseline || len(r.cache) != cached || r.InternedCount() != styles {
				t.Error("resolver caches did not return to warm-up sizes")
			}
		})
	}
}
