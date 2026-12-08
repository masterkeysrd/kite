package paint

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/text"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

func buildBenchPaintTree(t testing.TB, count int, clipped bool, offscreen bool) (*Painter, *render.RenderView) {
	t.Helper()
	doc := internaldom.NewDocument()
	fonts := text.NewFontRegistry()
	shaper := text.NewShaper(fonts)
	painter := New(fonts)
	painter.Scene.SetViewport(geom.Size{Width: 800, Height: 600}, 1)

	view := render.NewRenderView()
	view.SetViewportSize(geom.Size{Width: 800, Height: 600})

	cardStyle := style.DefaultStyle()
	cardStyle.Background = style.Hex("#ffffff")
	cardStyle.Border = style.BorderRounded(1, style.Hex("#cddbe0"), 8)
	cardStyle.Color = style.Hex("#14262e")
	if clipped {
		cardStyle.OverflowX = style.OverflowClip
		cardStyle.OverflowY = style.OverflowClip
	}

	rootFrag := &layout.Fragment{
		Node:     view,
		Size:     layout.Size{Width: port.PxToUnit(800), Height: port.PxToUnit(600)},
		Children: make([]layout.FragmentLink, 0, count),
	}

	sample := "Kite GFX steady-state paint benchmark"
	line := shaper.ShapeGlyphs(sample, &cardStyle)
	clusters := []layout.ShapedCluster{{Bytes: []byte(sample), Advance: port.PxToUnit(240)}}

	for i := range count {
		el := doc.CreateElement("card", nil)
		box := render.NewBox(el, el)
		box.SetComputed(&cardStyle)

		txt := doc.CreateTextNode(sample, nil)
		txtRO := render.NewText(txt, nil)
		txtFrag := &layout.Fragment{
			Node:       txtRO,
			ParentNode: box,
			Size:       layout.Size{Width: port.PxToUnit(240), Height: port.PxToUnit(20)},
			Text:       clusters,
			TextShape:  line,
		}
		yPx := float32(i * 36)
		if offscreen {
			yPx = 1200 + float32(i*36)
		}
		cardFrag := &layout.Fragment{
			Node: box,
			Size: layout.Size{Width: port.PxToUnit(300), Height: port.PxToUnit(32)},
			Children: []layout.FragmentLink{{
				Offset:   layout.Pt(port.PxToUnit(12), port.PxToUnit(6)),
				Fragment: txtFrag,
			}},
		}
		rootFrag.Children = append(rootFrag.Children, layout.FragmentLink{
			Offset:   layout.Pt(port.PxToUnit(20), port.PxToUnit(yPx)),
			Fragment: cardFrag,
		})
	}
	view.SetCachedLayout(layout.ConstraintSpace{}, rootFrag)

	// Warm glyph atlas once.
	painter.Paint(view, nil)
	return painter, view
}

func TestPainterOffscreenCulling(t *testing.T) {
	painter, view := buildBenchPaintTree(t, 20, true, true)
	painter.Paint(view, nil)
	if n := len(painter.Scene.Quads()); n != 0 {
		t.Fatalf("expected 0 quads for offscreen cards, got %d", n)
	}
	if n := len(painter.Scene.Glyphs()); n != 0 {
		t.Fatalf("expected 0 glyphs for offscreen cards, got %d", n)
	}
}

func BenchmarkPainter_VisibleCards(b *testing.B) {
	painter, view := buildBenchPaintTree(b, 16, false, false)
	b.ReportAllocs()
	for b.Loop() {
		painter.Paint(view, nil)
	}
}

func BenchmarkPainter_ClippedCards(b *testing.B) {
	painter, view := buildBenchPaintTree(b, 16, true, false)
	b.ReportAllocs()
	for b.Loop() {
		painter.Paint(view, nil)
	}
}

func BenchmarkPainter_OffscreenCulled(b *testing.B) {
	painter, view := buildBenchPaintTree(b, 64, true, true)
	b.ReportAllocs()
	for b.Loop() {
		painter.Paint(view, nil)
	}
}

func TestPainterScrollbarHoverAndActiveColors(t *testing.T) {
	doc := internaldom.NewDocument()
	fonts := text.NewFontRegistry()
	painter := New(fonts)
	painter.Scene.SetViewport(geom.Size{Width: 120, Height: 120}, 1)

	view := render.NewRenderView()
	view.SetViewportSize(geom.Size{Width: 120, Height: 120})

	thumb := style.Hex("#112233")
	hover := style.Hex("#445566")
	active := style.Hex("#778899")
	track := style.Hex("#eeeeee")

	boxStyle := style.S().
		OverflowY(style.OverflowScroll).
		Scrollbar(style.Scrollbar{
			ThumbColor:       style.Some(thumb),
			ThumbHoverColor:  style.Some(hover),
			ThumbActiveColor: style.Some(active),
			TrackColor:       style.Some(track),
		}).
		Apply(style.DefaultStyle())

	el := doc.CreateElement("box", nil)
	ro := render.NewBox(el, el)
	ro.SetComputed(&boxStyle)
	childEl := doc.CreateElement("child", nil)
	childRO := render.NewBox(childEl, childEl)
	childStyle := style.DefaultStyle()
	childRO.SetComputed(&childStyle)

	childFrag := &layout.Fragment{
		Node: childRO,
		Size: layout.Size{Width: port.PxToUnit(90), Height: port.PxToUnit(300)},
	}
	boxFrag := &layout.Fragment{
		Node:          ro,
		Metrics:       port.DefaultLayoutMetrics(),
		Size:          layout.Size{Width: port.PxToUnit(100), Height: port.PxToUnit(100)},
		HasScrollbarY: true,
		Children:      []layout.FragmentLink{{Fragment: childFrag}},
	}
	ro.SetCachedLayout(layout.ConstraintSpace{}, boxFrag)
	rootFrag := &layout.Fragment{
		Node:     view,
		Size:     layout.Size{Width: port.PxToUnit(120), Height: port.PxToUnit(120)},
		Children: []layout.FragmentLink{{Fragment: boxFrag}},
	}
	view.SetCachedLayout(layout.ConstraintSpace{}, rootFrag)

	// Resting state.
	painter.Paint(view, nil)
	quads := painter.Scene.Quads()
	if got := quads[len(quads)-1].Background; got != gpu.RGBA8(thumb.R, thumb.G, thumb.B, thumb.A) {
		t.Fatalf("resting thumb = %+v, want %+v", got, thumb)
	}

	// Hovered state.
	painter.HoveredScrollbar = ScrollbarTarget{Object: ro, Axis: port.ScrollbarAxisY, Part: port.ScrollbarPartThumb}
	painter.Paint(view, nil)
	quads = painter.Scene.Quads()
	if got := quads[len(quads)-1].Background; got != gpu.RGBA8(hover.R, hover.G, hover.B, hover.A) {
		t.Fatalf("hovered thumb = %+v, want %+v", got, hover)
	}

	// Active state overrides hover.
	painter.ActiveScrollbar = ScrollbarTarget{Object: ro, Axis: port.ScrollbarAxisY, Part: port.ScrollbarPartThumb}
	painter.Paint(view, nil)
	quads = painter.Scene.Quads()
	if got := quads[len(quads)-1].Background; got != gpu.RGBA8(active.R, active.G, active.B, active.A) {
		t.Fatalf("active thumb = %+v, want %+v", got, active)
	}
}

func BenchmarkPainter_Scrollbars(b *testing.B) {
	doc := internaldom.NewDocument()
	fonts := text.NewFontRegistry()
	painter := New(fonts)
	painter.Scene.SetViewport(geom.Size{Width: 400, Height: 400}, 1)

	view := render.NewRenderView()
	view.SetViewportSize(geom.Size{Width: 400, Height: 400})

	boxStyle := style.S().
		Border(style.BorderAll(1, style.Black)).
		Padding(8).
		OverflowX(style.OverflowScroll).
		OverflowY(style.OverflowScroll).
		Apply(style.DefaultStyle())

	el := doc.CreateElement("box", nil)
	ro := render.NewBox(el, el)
	ro.SetComputed(&boxStyle)
	childEl := doc.CreateElement("child", nil)
	childRO := render.NewBox(childEl, childEl)
	childStyle := style.DefaultStyle()
	childRO.SetComputed(&childStyle)

	childFrag := &layout.Fragment{
		Node: childRO,
		Size: layout.Size{Width: port.PxToUnit(800), Height: port.PxToUnit(800)},
	}
	boxFrag := &layout.Fragment{
		Node:          ro,
		Metrics:       port.DefaultLayoutMetrics(),
		Size:          layout.Size{Width: port.PxToUnit(300), Height: port.PxToUnit(300)},
		HasScrollbarX: true,
		HasScrollbarY: true,
		Children:      []layout.FragmentLink{{Fragment: childFrag}},
	}
	ro.SetCachedLayout(layout.ConstraintSpace{}, boxFrag)
	rootFrag := &layout.Fragment{
		Node:     view,
		Size:     layout.Size{Width: port.PxToUnit(400), Height: port.PxToUnit(400)},
		Children: []layout.FragmentLink{{Fragment: boxFrag}},
	}
	view.SetCachedLayout(layout.ConstraintSpace{}, rootFrag)

	b.ReportAllocs()
	for b.Loop() {
		painter.Paint(view, nil)
	}
}
