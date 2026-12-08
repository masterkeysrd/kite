package gfx

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
)

func BenchmarkStyleResolution(b *testing.B) {
	box := &styledBox{author: style.S().Padding(7.5).FontSize(16)}
	box.Element = internaldom.NewElement(nil, "box", box)
	ro := render.NewBox(box, box)
	resolver := styler.NewResolver(NewStyleSpec(nil))
	parent := style.DefaultStyle()
	b.ReportAllocs()
	for b.Loop() {
		ro.MarkDirty(render.DirtyStyle)
		resolver.Resolve(ro, &parent)
	}
}

func BenchmarkStyleResolution_WithMedia(b *testing.B) {
	box := &styledBox{
		author: style.S().
			FlexDirection(style.FlexColumn).
			Padding(8).
			Media(style.Q().MinWidth(640), style.S().FlexDirection(style.FlexRow).Padding(16)).
			Media(style.Q().Dark(), style.S().Background(style.Hex("#0f172a"))),
	}
	box.Element = internaldom.NewElement(nil, "box", box)
	ro := render.NewBox(box, box)
	state := mediaInteraction{
		media: style.MediaContext{
			Viewport:    geom.Size{Width: 960, Height: 680},
			ColorScheme: style.ColorSchemeDark,
		},
	}
	resolver := styler.NewResolver(NewStyleSpec(state))
	parent := style.DefaultStyle()
	b.ReportAllocs()
	for b.Loop() {
		ro.MarkDirty(render.DirtyStyle)
		resolver.Resolve(ro, &parent)
	}
}
