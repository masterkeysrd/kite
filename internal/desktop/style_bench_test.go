package desktop

import (
	"testing"

	"github.com/masterkeysrd/kite/desktop/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
)

func BenchmarkStyleResolution(b *testing.B) {
	box := &styledBox{author: style.S().Padding(style.EdgesAll(7.5)).FontSize(16)}
	box.Element = internaldom.NewElement(nil, "box", box)
	ro := render.NewBox(box, box)
	resolver := styler.NewResolver(NewStyleSpec(nil))
	parent := style.DefaultStyle()
	b.ReportAllocs()
	for b.Loop() {
		resolver.Resolve(ro, &parent)
	}
}
