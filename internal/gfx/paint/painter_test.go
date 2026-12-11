package paint

import (
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/text"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

var frameLists sync.Map

func paintFrame(p *Painter, view *render.RenderView) {
	var list *backend.DisplayList
	if v, ok := frameLists.Load(p); ok {
		list = v.(*backend.DisplayList)
	} else {
		list = backend.NewDisplayList()
		frameLists.Store(p, list)
	}
	list.Reset()
	list.SetViewport(p.Scene.Viewport(), p.Scene.ScaleFactor())
	p.Scene.Begin(list)
	p.Paint(view, nil)
	p.Scene.End()
}

func lastFrame(p *Painter) gputest.FrameSnapshot {
	v, ok := frameLists.Load(p)
	if !ok {
		return gputest.FrameSnapshot{}
	}
	return gputest.Snapshot(v.(*backend.DisplayList))
}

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
	paintFrame(painter, view)
	return painter, view
}

func TestPainterOffscreenCulling(t *testing.T) {
	painter, view := buildBenchPaintTree(t, 20, true, true)
	paintFrame(painter, view)
	frame := lastFrame(painter)
	if n := len(frame.Rects); n != 0 {
		t.Fatalf("expected 0 quads for offscreen cards, got %d", n)
	}
	if n := len(frame.Glyphs); n != 0 {
		t.Fatalf("expected 0 glyphs for offscreen cards, got %d", n)
	}
}

func BenchmarkPainter_VisibleCards(b *testing.B) {
	painter, view := buildBenchPaintTree(b, 16, false, false)
	b.ReportAllocs()
	for b.Loop() {
		paintFrame(painter, view)
	}
}

func BenchmarkPainter_ClippedCards(b *testing.B) {
	painter, view := buildBenchPaintTree(b, 16, true, false)
	b.ReportAllocs()
	for b.Loop() {
		paintFrame(painter, view)
	}
}

func BenchmarkPainter_OffscreenCulled(b *testing.B) {
	painter, view := buildBenchPaintTree(b, 64, true, true)
	b.ReportAllocs()
	for b.Loop() {
		paintFrame(painter, view)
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
	paintFrame(painter, view)
	quads := lastFrame(painter).Rects
	if got := quads[len(quads)-1].Background; got != backend.RGBA8(thumb.R, thumb.G, thumb.B, thumb.A) {
		t.Fatalf("resting thumb = %+v, want %+v", got, thumb)
	}

	// Hovered state.
	painter.HoveredScrollbar = ScrollbarTarget{Object: ro, Axis: port.ScrollbarAxisY, Part: port.ScrollbarPartThumb}
	paintFrame(painter, view)
	quads = lastFrame(painter).Rects
	if got := quads[len(quads)-1].Background; got != backend.RGBA8(hover.R, hover.G, hover.B, hover.A) {
		t.Fatalf("hovered thumb = %+v, want %+v", got, hover)
	}

	// Active state overrides hover.
	painter.ActiveScrollbar = ScrollbarTarget{Object: ro, Axis: port.ScrollbarAxisY, Part: port.ScrollbarPartThumb}
	paintFrame(painter, view)
	quads = lastFrame(painter).Rects
	if got := quads[len(quads)-1].Background; got != backend.RGBA8(active.R, active.G, active.B, active.A) {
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
		paintFrame(painter, view)
	}
}

func TestPainterSuppressedBorders(t *testing.T) {
	doc := internaldom.NewDocument()
	fonts := text.NewFontRegistry()
	painter := New(fonts)
	painter.Scene.SetViewport(geom.Size{Width: 200, Height: 120}, 1)

	view := render.NewRenderView()
	view.SetViewportSize(geom.Size{Width: 200, Height: 120})

	cellStyle := style.S().
		Background(style.White).
		Border(style.Border{
			Widths: style.EdgesTRBL(2, 1, 1, 1),
			Color:  style.RGBA(20, 40, 60, 128),
		}).
		Apply(style.DefaultStyle())

	el := doc.CreateElement("td", nil)
	ro := render.NewBox(el, el)
	ro.SetComputed(&cellStyle)

	cellFrag := &layout.Fragment{
		Node:              ro,
		Metrics:           port.DefaultLayoutMetrics(),
		Size:              layout.Size{Width: port.PxToUnit(80), Height: port.PxToUnit(40)},
		SuppressedBorders: layout.EdgeTop | layout.EdgeLeft,
	}
	ro.SetCachedLayout(layout.ConstraintSpace{}, cellFrag)
	rootFrag := &layout.Fragment{
		Node:     view,
		Size:     layout.Size{Width: port.PxToUnit(200), Height: port.PxToUnit(120)},
		Children: []layout.FragmentLink{{Offset: layout.Pt(port.PxToUnit(10), port.PxToUnit(10)), Fragment: cellFrag}},
	}
	view.SetCachedLayout(layout.ConstraintSpace{}, rootFrag)

	paintFrame(painter, view)
	quads := lastFrame(painter).Rects
	if len(quads) != 1 {
		t.Fatalf("expected 1 quad, got %d", len(quads))
	}
	q := quads[0]
	// Top suppressed by 2px, Left suppressed by 1px -> Bounds inset from (10,10,80,40) to (11,12,79,38).
	wantBounds := geom.Rect{Origin: geom.Point{X: 11, Y: 12}, Size: geom.Size{Width: 79, Height: 38}}
	if q.Bounds != wantBounds {
		t.Errorf("quad Bounds = %+v, want %+v", q.Bounds, wantBounds)
	}
	wantWidths := backend.BorderWidths{Top: 0, Right: 1, Bottom: 1, Left: 0}
	if q.BorderWidths != wantWidths {
		t.Errorf("quad BorderWidths = %+v, want %+v", q.BorderWidths, wantWidths)
	}
}

func BenchmarkPainter_CollapsedTable(b *testing.B) {
	doc := internaldom.NewDocument()
	fonts := text.NewFontRegistry()
	painter := New(fonts)
	painter.Scene.SetViewport(geom.Size{Width: 800, Height: 600}, 1)

	view := render.NewRenderView()
	view.SetViewportSize(geom.Size{Width: 800, Height: 600})

	cellStyle := style.S().
		Background(style.White).
		Border(style.BorderAll(1, style.Hex("#cbd5e1"))).
		Apply(style.DefaultStyle())

	const cols, rows = 6, 12
	var tableChildren []layout.FragmentLink
	for r := range rows {
		for c := range cols {
			el := doc.CreateElement("td", nil)
			ro := render.NewBox(el, el)
			ro.SetComputed(&cellStyle)
			var mask layout.EdgeMask
			if r > 0 {
				mask |= layout.EdgeTop
			}
			if c > 0 {
				mask |= layout.EdgeLeft
			}
			frag := &layout.Fragment{
				Node:              ro,
				Metrics:           port.DefaultLayoutMetrics(),
				Size:              layout.Size{Width: port.PxToUnit(100), Height: port.PxToUnit(32)},
				SuppressedBorders: mask,
			}
			tableChildren = append(tableChildren, layout.FragmentLink{
				Offset:   layout.Pt(port.PxToUnit(float32(c*99)), port.PxToUnit(float32(r*31))),
				Fragment: frag,
			})
		}
	}

	rootFrag := &layout.Fragment{
		Node:     view,
		Size:     layout.Size{Width: port.PxToUnit(800), Height: port.PxToUnit(600)},
		Children: tableChildren,
	}
	view.SetCachedLayout(layout.ConstraintSpace{}, rootFrag)

	b.ReportAllocs()
	for b.Loop() {
		paintFrame(painter, view)
	}
}

func TestPainterBackdropFilterAndMixBlendMode(t *testing.T) {
	doc := internaldom.NewDocument()
	fonts := text.NewFontRegistry()
	painter := New(fonts)
	painter.Scene.SetViewport(geom.Size{Width: 200, Height: 200}, 1)

	view := render.NewRenderView()
	view.SetViewportSize(geom.Size{Width: 200, Height: 200})

	bf := style.BackdropBlur(8).Brightness(1.1)
	s1 := style.S().
		Background(style.RGBA(255, 255, 255, 128)).
		Border(style.BorderRounded(0, style.Transparent, 6)).
		BackdropFilter(bf).
		MixBlendMode(style.BlendMultiply).
		Apply(style.DefaultStyle())

	el1 := doc.CreateElement("panel", nil)
	ro1 := render.NewBox(el1, el1)
	ro1.SetComputed(&s1)

	childEl := doc.CreateElement("child", nil)
	childRO := render.NewBox(childEl, childEl)
	childStyle := style.S().Background(style.Hex("#ff0000")).Apply(style.DefaultStyle())
	childRO.SetComputed(&childStyle)

	childFrag := &layout.Fragment{
		Node: childRO,
		Size: layout.Size{Width: port.PxToUnit(40), Height: port.PxToUnit(20)},
	}
	frag1 := &layout.Fragment{
		Node:     ro1,
		Size:     layout.Size{Width: port.PxToUnit(100), Height: port.PxToUnit(80)},
		Children: []layout.FragmentLink{{Offset: layout.Pt(port.PxToUnit(10), port.PxToUnit(10)), Fragment: childFrag}},
	}

	s2 := style.S().
		OverflowX(style.OverflowClip).
		OverflowY(style.OverflowClip).
		Background(style.Hex("#00ff00")).
		Border(style.BorderAll(1, style.Black)).
		MixBlendMode(style.BlendScreen).
		Apply(style.DefaultStyle())
	el2 := doc.CreateElement("clipped", nil)
	ro2 := render.NewBox(el2, el2)
	ro2.SetComputed(&s2)
	frag2 := &layout.Fragment{
		Node: ro2,
		Size: layout.Size{Width: port.PxToUnit(20), Height: port.PxToUnit(1)},
	}

	rootFrag := &layout.Fragment{
		Node: view,
		Size: layout.Size{Width: port.PxToUnit(200), Height: port.PxToUnit(200)},
		Children: []layout.FragmentLink{
			{Offset: layout.Pt(port.PxToUnit(10), port.PxToUnit(20)), Fragment: frag1},
			{Offset: layout.Pt(port.PxToUnit(120), port.PxToUnit(20)), Fragment: frag2},
		},
	}
	view.SetCachedLayout(layout.ConstraintSpace{}, rootFrag)

	paintFrame(painter, view)

	frame := lastFrame(painter)
	cmds := frame.Commands
	wantKinds := []gputest.CommandKind{
		gputest.CmdBackdropFilter,
		gputest.CmdPushBlend,
		gputest.CmdRect,
		gputest.CmdRect,
		gputest.CmdPopBlend,
		gputest.CmdPushBlend,
		gputest.CmdRect,
		gputest.CmdPopBlend,
	}
	if len(cmds) != len(wantKinds) {
		t.Fatalf("commands = %+v, want %d commands", cmds, len(wantKinds))
	}
	for i, k := range wantKinds {
		if cmds[i].Kind != k {
			t.Errorf("cmd[%d].Kind = %v, want %v", i, cmds[i].Kind, k)
		}
	}
	bfs := frame.BackdropFilters
	if len(bfs) != 1 || bfs[0].BlurRadius != 8 || !bfs[0].HasMatrix || bfs[0].Matrix != bf.Matrix() {
		t.Fatalf("BackdropFilters = %+v", bfs)
	}
	if got := frame.Blends; len(got) != 2 || got[0] != backend.BlendMultiply || got[1] != backend.BlendScreen {
		t.Fatalf("Blends = %v, want [multiply screen]", got)
	}
}

func TestMixBlendModeMatchesGPUBlendMode(t *testing.T) {
	tests := []struct {
		name  string
		style style.MixBlendMode
		gpu   backend.BlendMode
	}{
		{"normal", style.BlendNormal, backend.BlendNormal},
		{"multiply", style.BlendMultiply, backend.BlendMultiply},
		{"screen", style.BlendScreen, backend.BlendScreen},
		{"overlay", style.BlendOverlay, backend.BlendOverlay},
		{"darken", style.BlendDarken, backend.BlendDarken},
		{"lighten", style.BlendLighten, backend.BlendLighten},
		{"color-dodge", style.BlendColorDodge, backend.BlendColorDodge},
		{"color-burn", style.BlendColorBurn, backend.BlendColorBurn},
		{"hard-light", style.BlendHardLight, backend.BlendHardLight},
		{"soft-light", style.BlendSoftLight, backend.BlendSoftLight},
		{"difference", style.BlendDifference, backend.BlendDifference},
		{"exclusion", style.BlendExclusion, backend.BlendExclusion},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := backend.BlendMode(tc.style); got != tc.gpu {
				t.Errorf("backend.BlendMode(style %d) = %d, want %d", tc.style, got, tc.gpu)
			}
		})
	}
}

func TestPainterSharedAtlasReusesGlyphs(t *testing.T) {
	doc := internaldom.NewDocument()
	fonts := text.NewFontRegistry()
	shaper := text.NewShaper(fonts)
	sharedAtlas := gpu.NewAtlas(atlasPageSize)

	cardStyle := style.DefaultStyle()
	cardStyle.Color = style.Hex("#14262e")
	sample := "Shared atlas text with spaces"
	line := shaper.ShapeGlyphs(sample, &cardStyle)

	el := doc.CreateElement("box", nil)
	box := render.NewBox(el, el)
	box.SetComputed(&cardStyle)
	txt := doc.CreateTextNode(sample, nil)
	txtRO := render.NewText(txt, nil)
	txtFrag := &layout.Fragment{
		Node:       txtRO,
		ParentNode: box,
		Size:       layout.Size{Width: port.PxToUnit(240), Height: port.PxToUnit(20)},
		Text:       []layout.ShapedCluster{{Bytes: []byte(sample), Advance: port.PxToUnit(240)}},
		TextShape:  &line,
	}
	boxFrag := &layout.Fragment{
		Node:     box,
		Size:     layout.Size{Width: port.PxToUnit(300), Height: port.PxToUnit(32)},
		Children: []layout.FragmentLink{{Fragment: txtFrag}},
	}
	view := render.NewRenderView()
	view.SetViewportSize(geom.Size{Width: 400, Height: 200})
	rootFrag := &layout.Fragment{
		Node:     view,
		Size:     layout.Size{Width: port.PxToUnit(400), Height: port.PxToUnit(200)},
		Children: []layout.FragmentLink{{Fragment: boxFrag}},
	}
	view.SetCachedLayout(layout.ConstraintSpace{}, rootFrag)

	p1 := New(fonts, sharedAtlas)
	p1.Scene.SetViewport(geom.Size{Width: 400, Height: 200}, 1)
	paintFrame(p1, view)
	uploads1 := sharedAtlas.DrainUploads()
	if len(uploads1) == 0 {
		t.Fatal("expected first painter to upload glyphs into shared atlas")
	}
	glyphs1 := append([]backend.Glyph(nil), lastFrame(p1).Glyphs...)
	if len(glyphs1) == 0 {
		t.Fatal("expected glyphs painted on first painter")
	}

	p2 := New(fonts, sharedAtlas)
	p2.Scene.SetViewport(geom.Size{Width: 400, Height: 200}, 1)
	paintFrame(p2, view)
	if uploads2 := sharedAtlas.PendingUploads(); len(uploads2) != 0 {
		t.Fatalf("expected 0 extra uploads on second painter sharing atlas, got %d", len(uploads2))
	}
	glyphs2 := lastFrame(p2).Glyphs
	if len(glyphs2) != len(glyphs1) {
		t.Fatalf("second painter glyphs = %d, want %d", len(glyphs2), len(glyphs1))
	}
	for i := range glyphs1 {
		if glyphs2[i] != glyphs1[i] {
			t.Fatalf("glyph[%d] mismatch: got %+v, want %+v", i, glyphs2[i], glyphs1[i])
		}
	}
}

func BenchmarkPainter_SharedAtlas(b *testing.B) {
	doc := internaldom.NewDocument()
	fonts := text.NewFontRegistry()
	shaper := text.NewShaper(fonts)
	sharedAtlas := gpu.NewAtlas(atlasPageSize)

	cardStyle := style.DefaultStyle()
	cardStyle.Color = style.Hex("#14262e")
	sample := "Kite GFX shared atlas benchmark"
	line := shaper.ShapeGlyphs(sample, &cardStyle)

	el := doc.CreateElement("box", nil)
	box := render.NewBox(el, el)
	box.SetComputed(&cardStyle)
	txt := doc.CreateTextNode(sample, nil)
	txtRO := render.NewText(txt, nil)
	txtFrag := &layout.Fragment{
		Node:       txtRO,
		ParentNode: box,
		Size:       layout.Size{Width: port.PxToUnit(240), Height: port.PxToUnit(20)},
		Text:       []layout.ShapedCluster{{Bytes: []byte(sample), Advance: port.PxToUnit(240)}},
		TextShape:  &line,
	}
	view := render.NewRenderView()
	view.SetViewportSize(geom.Size{Width: 400, Height: 200})
	rootFrag := &layout.Fragment{
		Node:     view,
		Size:     layout.Size{Width: port.PxToUnit(400), Height: port.PxToUnit(200)},
		Children: []layout.FragmentLink{{Fragment: txtFrag}},
	}
	view.SetCachedLayout(layout.ConstraintSpace{}, rootFrag)

	warmup := New(fonts, sharedAtlas)
	warmup.Scene.SetViewport(geom.Size{Width: 400, Height: 200}, 1)
	paintFrame(warmup, view)
	sharedAtlas.DrainUploads()

	b.ReportAllocs()
	for b.Loop() {
		p := New(fonts, sharedAtlas)
		p.Scene.SetViewport(geom.Size{Width: 400, Height: 200}, 1)
		paintFrame(p, view)
	}
}
