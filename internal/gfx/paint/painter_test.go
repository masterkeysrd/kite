package paint

import (
	"image"
	"strings"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/text"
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

// emptyRootLink is a root element without a background or content. Trees that
// list several boxes side by side put it first so none of them is the root
// whose background spreads over the canvas.
func emptyRootLink(doc *internaldom.Document) layout.FragmentLink {
	el := doc.CreateElement("root")
	ro := render.NewBox(el, el)
	c := style.S().Apply(style.DefaultStyle())
	ro.SetComputed(&c)
	return layout.FragmentLink{Fragment: &layout.Fragment{Node: ro}}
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
		Children: append(make([]layout.FragmentLink, 0, count+1), emptyRootLink(doc)),
	}

	sample := "Kite GFX steady-state paint benchmark"
	line := shaper.ShapeGlyphs(sample, &cardStyle)
	clusters := []layout.ShapedCluster{{Bytes: []byte(sample), Advance: port.PxToUnit(240)}}

	for i := range count {
		el := doc.CreateElement("card")
		box := render.NewBox(el, el)
		box.SetComputed(&cardStyle)

		txt := doc.CreateTextNode(sample)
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

func BenchmarkPainter_RootBackground(b *testing.B) {
	for _, tc := range []struct {
		name   string
		canvas backend.Color
		root   style.Computed
	}{
		{"spread", backend.RGBA8(237, 243, 245, 255), filled("#112233")},
		{"tracked", backend.RGBA8(237, 243, 245, 255), filled("#112233")},
		{"theme canvas", backend.RGBA8(237, 243, 245, 255), unfilled()},
		{"see-through", backend.Color{}, unfilled()},
	} {
		b.Run(tc.name, func(b *testing.B) {
			doc := internaldom.NewDocument()
			painter := New(text.NewFontRegistry())
			if tc.name == "tracked" {
				painter.TrackBackgrounds()
			}
			painter.SetCanvasColor(tc.canvas)
			painter.Scene.SetViewport(geom.Size{Width: 800, Height: 600}, 1)
			view := render.NewRenderView()
			view.SetViewportSize(geom.Size{Width: 800, Height: 600})
			rootFrag := &layout.Fragment{
				Node: view,
				Size: layout.Size{Width: port.PxToUnit(800), Height: port.PxToUnit(600)},
			}
			rootFrag.Children = append(rootFrag.Children, layout.FragmentLink{
				Fragment: paintBox{style: tc.root, size: sized(400, 300)}.fragment(doc),
			})
			view.SetCachedLayout(layout.ConstraintSpace{}, rootFrag)
			b.ReportAllocs()
			for b.Loop() {
				paintFrame(painter, view)
			}
		})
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

	el := doc.CreateElement("box")
	ro := render.NewBox(el, el)
	ro.SetComputed(&boxStyle)
	childEl := doc.CreateElement("child")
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

	el := doc.CreateElement("box")
	ro := render.NewBox(el, el)
	ro.SetComputed(&boxStyle)
	childEl := doc.CreateElement("child")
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

	for _, tc := range []struct {
		name   string
		extent float32
	}{
		{"fitting", 100},
		{"overflow", 800},
	} {
		b.Run(tc.name, func(b *testing.B) {
			size := port.PxToUnit(tc.extent)
			childFrag.Size = layout.Sz(size, size)
			b.ReportAllocs()
			for b.Loop() {
				paintFrame(painter, view)
			}
		})
	}
}

func TestPainterBackgroundClip(t *testing.T) {
	outer := rect(0, 0, 60, 40)
	widths := style.EdgesTRBL(2, 3, 4, 1)
	radii := backend.CornerRadii{TopLeft: 8, TopRight: 10, BottomLeft: 5, BottomRight: 12}
	for _, tc := range []struct {
		clip   style.BackgroundClip
		bounds geom.Rect
		radii  backend.CornerRadii
		quads  int
	}{
		{style.BackgroundClipBorderBox, outer, radii, 1},
		{style.BackgroundClipPaddingBox, rect(1, 2, 56, 34), backend.CornerRadii{
			TopLeft: 6, TopRight: 7, BottomLeft: 1, BottomRight: 8,
		}, 2},
		{style.BackgroundClipContentBox, rect(5, 4, 48, 30), backend.CornerRadii{
			TopLeft: 3, TopRight: 3, BottomLeft: 0, BottomRight: 5,
		}, 2},
	} {
		t.Run(tc.clip.String(), func(t *testing.T) {
			c := style.S().Background(style.White).BackgroundClip(tc.clip).Padding(2, 4).
				Border(style.Border{
					Widths: widths, Radius: style.CornerRadii(radii), Color: style.Black,
				}).Apply(style.DefaultStyle())
			box := paintBox{style: c, size: outer.Size}
			root := paintBox{
				style: style.DefaultStyle(), size: outer.Size, children: []paintBox{box},
			}
			qs := paintTree(t, New(text.NewFontRegistry()), outer.Size, root).Rects
			if len(qs) != tc.quads {
				t.Fatalf("got %d quads, want %d", len(qs), tc.quads)
			}
			if q := qs[0]; q.Bounds != tc.bounds || q.CornerRadii != tc.radii ||
				q.Background != color(style.White) {
				t.Errorf("fill = %+v, want %v with radii %v", q, tc.bounds, tc.radii)
			}
			border := qs[len(qs)-1]
			if border.Bounds != outer || border.CornerRadii != radii ||
				border.BorderWidths != backend.BorderWidths(widths) {
				t.Errorf("clip changed border: %+v", border)
			}
			if tc.quads == 2 && border.Background.A != 0 {
				t.Error("border repainted the background")
			}
		})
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

	el := doc.CreateElement("td")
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
		Node: view,
		Size: layout.Size{Width: port.PxToUnit(200), Height: port.PxToUnit(120)},
		Children: []layout.FragmentLink{
			emptyRootLink(doc),
			{Offset: layout.Pt(port.PxToUnit(10), port.PxToUnit(10)), Fragment: cellFrag},
		},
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

func TestPainterCollapsedBackgroundClip(t *testing.T) {
	for _, tc := range []struct {
		clip style.BackgroundClip
		want geom.Rect
	}{
		{style.BackgroundClipBorderBox, rect(2, 1, 38, 19)},
		{style.BackgroundClipPaddingBox, rect(2, 2, 36, 16)},
		{style.BackgroundClipContentBox, rect(5, 5, 30, 10)},
	} {
		t.Run(tc.clip.String(), func(t *testing.T) {
			doc := internaldom.NewDocument()
			size := sized(40, 20)
			c := style.S().Display(style.DisplayTableCell).BorderCollapse(style.BorderCollapse).
				Background(style.White).BackgroundClip(tc.clip).Padding(3).
				Border(style.BorderAll(2, style.Black)).Apply(style.DefaultStyle())
			cell := paintBox{style: c, size: size}.fragment(doc)
			cell.SuppressedBorders = layout.EdgeLeft
			cell.TablePerimeter = layout.EdgeTop
			view := render.NewRenderView()
			view.SetViewportSize(size)
			view.SetCachedLayout(layout.ConstraintSpace{}, &layout.Fragment{
				Node: view, Size: cell.Size,
				Children: []layout.FragmentLink{emptyRootLink(doc), {Fragment: cell}},
			})
			p := New(text.NewFontRegistry())
			p.Scene.SetViewport(size, 1)
			paintFrame(p, view)
			qs := lastFrame(p).Rects
			if len(qs) != 2 || qs[0].Bounds != tc.want || qs[0].Background != color(style.White) ||
				qs[1].Background.A != 0 || qs[1].BorderWidths.Left != 0 {
				t.Errorf("quads = %+v, want fill %v and no left border", qs, tc.want)
			}
		})
	}
}

func TestGroupedCellBackground(t *testing.T) {
	for _, tc := range []struct {
		outer layout.EdgeMask
		want  geom.Rect
	}{
		{layout.EdgeTop | layout.EdgeLeft, rect(1, 0.5, 19, 9.5)},
		{layout.EdgeRight | layout.EdgeBottom, rect(0, 0, 19, 9.5)},
		{0, rect(0, 0, 20, 10)},
	} {
		widths := backend.BorderWidths{Top: 1, Bottom: 1, Left: 2, Right: 2}
		got := tableBackground(rect(0, 0, 20, 10), widths, tc.outer)
		if got != tc.want {
			t.Errorf("edges %d: got %v, want %v", tc.outer, got, tc.want)
		}
	}
}

func groupedTable(mode style.BorderCollapseMode, clip style.BackgroundClip) paintBox {
	part := func(display style.Display, size geom.Size) paintBox {
		c := style.S().Display(display).BorderCollapse(mode).Background(style.White).
			Border(style.BorderAll(1, style.Black)).Apply(style.DefaultStyle())
		return paintBox{style: c, size: size}
	}
	table := part(style.DisplayTable, sized(600, 384))
	group := part(style.DisplayTableRowGroup, table.size)
	for r := range 12 {
		row := part(style.DisplayTableRow, sized(600, 32))
		row.at.Y = float32(r * 32)
		for col := range 6 {
			cell := part(style.DisplayTableCell, sized(100, 32))
			cell.at.X = float32(col * 100)
			cell.style.BackgroundClip = clip
			cell.style.Padding = style.EdgesTRBL(3, 3, 3, 3)
			row.children = append(row.children, cell)
		}
		group.children = append(group.children, row)
	}
	table.children = []paintBox{group}
	return table
}

func TestPainterTablePasses(t *testing.T) {
	for _, tc := range []struct {
		clip style.BackgroundClip
		want geom.Rect
	}{
		{style.BackgroundClipBorderBox, rect(0, 0, 100, 32)},
		{style.BackgroundClipPaddingBox, rect(1, 1, 98, 30)},
		{style.BackgroundClipContentBox, rect(4, 4, 92, 24)},
	} {
		t.Run(tc.clip.String(), func(t *testing.T) {
			table := groupedTable(style.BorderCollapse, tc.clip)
			table.children[0].children[0].style.Opacity = 0.5
			p := New(text.NewFontRegistry())
			root := paintBox{style: style.DefaultStyle(), size: table.size}
			qs := paintTree(t, p, table.size, root, table).Rects
			const parts = 2 + 12*(1+6)
			if len(qs) != 2*parts {
				t.Fatalf("got %d quads, want %d fills and %d borders", len(qs), parts, parts)
			}
			if qs[3].Bounds != tc.want {
				t.Errorf("first cell fill = %v, want %v", qs[3].Bounds, tc.want)
			}
			for i, fill := range qs[:parts] {
				stroke := qs[parts+i]
				filled := fill.Background == color(style.White) &&
					fill.BorderWidths == (backend.BorderWidths{})
				bordered := stroke.Background.A == 0 &&
					stroke.BorderWidths == backend.UniformBorder(1)
				if !filled || !bordered {
					t.Fatalf("part %d: fill %+v, border %+v", i, fill, stroke)
				}
			}
		})
	}
}

func BenchmarkPainter_GroupedTable(b *testing.B) {
	for _, tc := range []struct {
		name string
		mode style.BorderCollapseMode
	}{
		{"collapse", style.BorderCollapse},
		{"separate", style.BorderSeparate},
	} {
		b.Run(tc.name, func(b *testing.B) {
			doc := internaldom.NewDocument()
			table := groupedTable(tc.mode, style.BackgroundClipBorderBox)
			frag := table.fragment(doc)
			view := render.NewRenderView()
			view.SetViewportSize(table.size)
			view.SetCachedLayout(layout.ConstraintSpace{}, &layout.Fragment{
				Node: view, Size: frag.Size,
				Children: []layout.FragmentLink{emptyRootLink(doc), {Fragment: frag}},
			})
			p := New(text.NewFontRegistry())
			p.Scene.SetViewport(table.size, 1)
			b.ReportAllocs()
			for b.Loop() {
				paintFrame(p, view)
			}
		})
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
			el := doc.CreateElement("td")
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

	el1 := doc.CreateElement("panel")
	ro1 := render.NewBox(el1, el1)
	ro1.SetComputed(&s1)

	childEl := doc.CreateElement("child")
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
	el2 := doc.CreateElement("clipped")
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
			emptyRootLink(doc),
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
		gputest.CmdRect,
		gputest.CmdRect,
		gputest.CmdRect,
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
	blendOf := func(c gputest.Command) backend.BlendMode {
		return frame.Layers[c.Layer].Options.Blend
	}
	if cmds[0].Layer != backend.NoLayer {
		t.Errorf("the backdrop filter is drawn inside layer %v", cmds[0].Layer)
	}
	if cmds[1].Layer == backend.NoLayer || cmds[1].Layer != cmds[2].Layer ||
		blendOf(cmds[1]) != backend.BlendMultiply {
		t.Errorf("panel and child layers = %v, %v (%v)", cmds[1].Layer, cmds[2].Layer, blendOf(cmds[1]))
	}
	if cmds[3].Layer == cmds[1].Layer || blendOf(cmds[3]) != backend.BlendScreen {
		t.Errorf("clipped box layer = %v (%v)", cmds[3].Layer, blendOf(cmds[3]))
	}
}

type paintBox struct {
	style    style.Computed
	size     geom.Size
	at       geom.Point
	children []paintBox
}

func (b paintBox) fragment(doc *internaldom.Document) *layout.Fragment {
	el := doc.CreateElement("box")
	ro := render.NewBox(el, el)
	computed := b.style
	ro.SetComputed(&computed)
	frag := &layout.Fragment{
		Node: ro,
		Size: layout.Size{Width: port.PxToUnit(b.size.Width), Height: port.PxToUnit(b.size.Height)},
	}
	for _, child := range b.children {
		frag.Children = append(frag.Children, layout.FragmentLink{
			Offset:   layout.Pt(port.PxToUnit(child.at.X), port.PxToUnit(child.at.Y)),
			Fragment: child.fragment(doc),
		})
	}
	return frag
}

func paintTree(t *testing.T, p *Painter, size geom.Size, children ...paintBox) gputest.FrameSnapshot {
	t.Helper()
	doc := internaldom.NewDocument()
	view := render.NewRenderView()
	view.SetViewportSize(size)
	root := &layout.Fragment{
		Node: view,
		Size: layout.Size{Width: port.PxToUnit(size.Width), Height: port.PxToUnit(size.Height)},
	}
	for _, child := range children {
		root.Children = append(root.Children, layout.FragmentLink{
			Offset:   layout.Pt(port.PxToUnit(child.at.X), port.PxToUnit(child.at.Y)),
			Fragment: child.fragment(doc),
		})
	}
	view.SetCachedLayout(layout.ConstraintSpace{}, root)
	p.Scene.SetViewport(size, 1)
	paintFrame(p, view)
	return lastFrame(p)
}

func sized(w, h float32) geom.Size { return geom.Size{Width: w, Height: h} }

func filled(hex string, opts ...func(*style.Style)) style.Computed {
	s := style.S().Background(style.Hex(hex))
	for _, opt := range opts {
		opt(&s)
	}
	return s.Apply(style.DefaultStyle())
}

func TestPainterGroupOpacityIsOneLayer(t *testing.T) {
	faded := filled("#ffffff", func(s *style.Style) { *s = s.Opacity(0.25) })
	frame := paintTree(t, New(text.NewFontRegistry()), sized(200, 100), paintBox{style: unfilled()}, paintBox{
		style: faded, size: sized(100, 60), at: geom.Point{X: 10, Y: 10},
		children: []paintBox{
			{style: filled("#ff0000"), size: sized(60, 40), at: geom.Point{X: 5, Y: 5}},
			{style: filled("#0000ff"), size: sized(60, 40), at: geom.Point{X: 30, Y: 10}},
		},
	}, paintBox{style: filled("#00ff00"), size: sized(20, 20), at: geom.Point{X: 150, Y: 10}})

	if len(frame.Rects) != 4 {
		t.Fatalf("rects = %d, want 4", len(frame.Rects))
	}
	layer := frame.Commands[0].Layer
	if layer == backend.NoLayer {
		t.Fatal("a box with opacity < 1 must draw through a layer")
	}
	for i, c := range frame.Commands[:3] {
		if c.Layer != layer {
			t.Errorf("command %d is in layer %v, want %v", i, c.Layer, layer)
		}
		if got := frame.RectFor(c).Background.A; got != 1 {
			t.Errorf("command %d alpha = %v: opacity must not be multiplied per item", i, got)
		}
	}
	if opts := frame.Layers[layer].Options; opts.Transparency != 0.75 || opts.Blend != backend.BlendNormal {
		t.Errorf("layer options = %+v, want transparency 0.75", opts)
	}
	if frame.Commands[3].Layer != backend.NoLayer {
		t.Errorf("a sibling is drawn in layer %v", frame.Commands[3].Layer)
	}
	if got := len(frame.Layers); got != 1 {
		t.Errorf("layers = %d, want exactly one", got)
	}
}

func unfilled() style.Computed {
	return style.S().Apply(style.DefaultStyle())
}

func TestPainterCanvas(t *testing.T) {
	themeCanvas := backend.RGBA8(237, 243, 245, 255)
	seeThrough := backend.Color{}
	viewport := sized(200, 100)
	rootBox := sized(100, 50)
	opaqueRoot := backend.RGBA8(17, 34, 51, 255)
	for _, tc := range []struct {
		name   string
		canvas backend.Color
		root   style.Computed
		want   []backend.Color
	}{
		{
			"opaque root background covers an opaque window",
			themeCanvas, filled("#112233"), []backend.Color{opaqueRoot},
		},
		{
			"opaque root background covers a see-through window",
			seeThrough, filled("#112233"), []backend.Color{opaqueRoot},
		},
		{
			"no root background paints the theme canvas on an opaque window",
			themeCanvas, unfilled(), []backend.Color{themeCanvas},
		},
		{
			"no root background paints nothing on a see-through window",
			seeThrough, unfilled(), nil,
		},
		{
			"translucent root background sits over the theme canvas",
			themeCanvas, filled("#11223380"),
			[]backend.Color{themeCanvas, backend.RGBA8(17, 34, 51, 128)},
		},
		{
			"translucent root background alone on a see-through window",
			seeThrough, filled("#11223380"), []backend.Color{backend.RGBA8(17, 34, 51, 128)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := New(text.NewFontRegistry())
			p.SetCanvasColor(tc.canvas)
			frame := paintTree(t, p, viewport, paintBox{style: tc.root, size: rootBox})
			if len(frame.Rects) != len(tc.want) {
				t.Fatalf("rects = %d (%+v), want %d", len(frame.Rects), frame.Rects, len(tc.want))
			}
			for i, r := range frame.Rects {
				want := tc.want[i]

				if r.Background != want {
					t.Errorf("rect %d background = %+v, want %+v", i, r.Background, want)
				}
				if r.Bounds != (geom.Rect{Size: viewport}) {
					t.Errorf("rect %d bounds = %+v, want the whole viewport", i, r.Bounds)
				}
			}
		})
	}
}

func TestPainterRootBackgroundSpreadsBeyondItsBox(t *testing.T) {
	viewport := sized(200, 100)
	p := New(text.NewFontRegistry())
	p.SetCanvasColor(backend.RGBA8(237, 243, 245, 255))
	root := paintBox{
		style: filled("#112233", func(s *style.Style) { *s = s.Border(style.BorderRounded(2, style.White, 0)) }),
		size:  sized(100, 50),
	}
	frame := paintTree(t, p, viewport, root)
	if len(frame.Rects) != 2 {
		t.Fatalf("rects = %d, want the spread background and the root's border", len(frame.Rects))
	}
	if got := frame.RectFor(frame.Commands[0]); got.Bounds != (geom.Rect{Size: viewport}) ||
		got.Background != backend.RGBA8(17, 34, 51, 255) {
		t.Errorf("spread rect = %+v, want the root background over the viewport", got)
	}
	if got := frame.RectFor(frame.Commands[1]); got.Bounds != (geom.Rect{Size: sized(100, 50)}) ||
		got.Background.A != 0 || got.BorderWidths.Top != 2 {
		t.Errorf("root box rect = %+v, want its border without a second background", got)
	}
}

func TestPainterOnlyTheRootBackgroundSpreads(t *testing.T) {
	viewport := sized(200, 100)
	p := New(text.NewFontRegistry())
	frame := paintTree(t, p, viewport, paintBox{
		style: unfilled(),
		size:  viewport,
		children: []paintBox{
			{style: filled("#112233"), size: sized(40, 40)},
		},
	})
	if len(frame.Rects) != 1 ||
		frame.RectFor(frame.Commands[0]).Bounds != (geom.Rect{Size: sized(40, 40)}) {
		t.Fatalf("rects = %+v, want only the child's own box", frame.Rects)
	}
}

func TestPainterSceneTransparencyIsARootLayer(t *testing.T) {
	p := New(text.NewFontRegistry())
	p.SetCanvasColor(backend.RGBA8(255, 255, 255, 255))
	p.SetSceneTransparency(0.5)
	frame := paintTree(t, p, sized(100, 50), paintBox{style: unfilled()},
		paintBox{style: filled("#ff0000"), size: sized(40, 40)})
	if len(frame.Commands) != 2 {
		t.Fatalf("commands = %d, want canvas and box", len(frame.Commands))
	}
	layer := frame.Commands[0].Layer
	if layer == backend.NoLayer || frame.Commands[1].Layer != layer {
		t.Fatalf("canvas and content layers = %v, %v, want one shared layer", layer, frame.Commands[1].Layer)
	}
	if got := frame.Layers[layer].Options.Transparency; got != 0.5 {
		t.Errorf("root layer transparency = %v, want 0.5", got)
	}
	for _, r := range frame.Rects {
		if r.Background.A != 1 {
			t.Errorf("rect %+v was faded per item", r)
		}
	}
}

func TestPainterPaddingClip(t *testing.T) {
	for _, tc := range []struct {
		y    style.Overflow
		want geom.Rect
	}{
		{style.OverflowVisible, rect(10, 0, 50, 100)},
		{style.OverflowAuto, rect(10, 10, 50, 50)},
	} {
		box := filled("#ffffff", func(s *style.Style) {
			*s = s.Padding(8).OverflowX(style.OverflowHidden).OverflowY(tc.y)
		})
		frame := paintTree(t, New(text.NewFontRegistry()), sized(100, 100), paintBox{
			style: box, size: sized(50, 50), at: geom.Point{X: 10, Y: 10},
			children: []paintBox{{style: filled("#ff0000"), size: sized(80, 80)}},
		})
		if len(frame.Commands) != 2 || frame.Commands[0].Clip != backend.NoClip {
			t.Fatalf("unexpected parent or child draws: %+v", frame.Commands)
		}
		idx := frame.Commands[1].Clip
		if _, ok := frame.Clips[idx]; !ok {
			t.Fatalf("missing child clip %d", idx)
		}
		_, root := frame.Clips[backend.NoClip]
		if !root || len(frame.Clips) != 2 || idx == backend.NoClip ||
			len(frame.Clips[idx].Rounded) != 0 {
			t.Errorf("square box should emit one square clip: %v", frame.Clips)
		}
		if got := frame.Clips[idx].Bounds; got != tc.want {
			t.Errorf("overflow-y %v: clip %v, want %v", tc.y, got, tc.want)
		}
	}
}

func TestPainterNestedOverflowClips(t *testing.T) {
	clipped := func(s *style.Style) {
		*s = s.OverflowX(style.OverflowClip).OverflowY(style.OverflowClip)
	}
	frame := paintTree(t, New(text.NewFontRegistry()), sized(200, 200), paintBox{
		style: filled("#ffffff", clipped), size: sized(100, 100), at: geom.Point{X: 10, Y: 10},
		children: []paintBox{{
			style: filled("#eeeeee", clipped), size: sized(80, 80), at: geom.Point{X: 40, Y: 40},
			children: []paintBox{{
				style: filled("#ff0000"), size: sized(200, 200), at: geom.Point{X: -50, Y: -50},
			}},
		}},
	})

	if len(frame.Commands) != 3 {
		t.Fatalf("commands = %d, want 3 backgrounds", len(frame.Commands))
	}
	if got := frame.Commands[0].Clip; got != backend.NoClip {
		t.Errorf("a clipping box's own background is clipped by %v", got)
	}
	outer := frame.Clips[frame.Commands[1].Clip].Bounds
	if want := (geom.Rect{Origin: geom.Point{X: 10, Y: 10}, Size: sized(100, 100)}); outer != want {
		t.Errorf("outer clip = %+v, want %+v", outer, want)
	}
	inner := frame.Clips[frame.Commands[2].Clip].Bounds
	if want := (geom.Rect{Origin: geom.Point{X: 50, Y: 50}, Size: sized(60, 60)}); inner != want {
		t.Errorf("inner clip = %+v, want the intersection %+v", inner, want)
	}
}

func TestPainterOutlineStaysInItsLayerAndClip(t *testing.T) {
	outlined := func(s *style.Style) {
		*s = s.Opacity(0.5).Outline(style.Outline{Width: 2, Color: style.Hex("#0000ff")})
	}
	clipped := func(s *style.Style) {
		*s = s.OverflowX(style.OverflowClip).OverflowY(style.OverflowClip)
	}
	frame := paintTree(t, New(text.NewFontRegistry()), sized(200, 200), paintBox{
		style: filled("#ffffff", clipped), size: sized(100, 100), at: geom.Point{X: 10, Y: 10},
		children: []paintBox{
			{style: filled("#eeeeee", outlined), size: sized(40, 40), at: geom.Point{X: 5, Y: 5}},
			{style: filled("#ff0000"), size: sized(40, 40), at: geom.Point{X: 20, Y: 20}},
		},
	})
	var outline *gputest.Command
	for i := range frame.Commands {
		if frame.RectFor(frame.Commands[i]).BorderColor == backend.RGBA8(0, 0, 255, 255) {
			outline = &frame.Commands[i]
		}
	}
	if outline == nil {
		t.Fatalf("outline ring was not painted: %+v", frame.Rects)
	}
	if outline.Layer == backend.NoLayer {
		t.Error("the outline of a faded box must fade with it")
	}
	if outline.Clip == backend.NoClip {
		t.Error("the outline escaped its ancestor's clip")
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
	cache := new(RasterCache)

	cardStyle := style.DefaultStyle()
	cardStyle.Color = style.Hex("#14262e")
	sample := "Shared atlas text with spaces"
	line := shaper.ShapeGlyphs(sample, &cardStyle)

	el := doc.CreateElement("box")
	box := render.NewBox(el, el)
	box.SetComputed(&cardStyle)
	txt := doc.CreateTextNode(sample)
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

	p1 := NewShared(fonts, cache)
	p1.Scene.SetViewport(geom.Size{Width: 400, Height: 200}, 1)
	paintFrame(p1, view)
	entries := len(cache.entries)
	if len(p1.defined) == 0 {
		t.Fatal("first painter did not define glyphs")
	}
	glyphs1 := append([]backend.Glyph(nil), lastFrame(p1).Glyphs...)
	if len(glyphs1) == 0 {
		t.Fatal("expected glyphs painted on first painter")
	}

	p2 := NewShared(fonts, cache)
	p2.Scene.SetViewport(geom.Size{Width: 400, Height: 200}, 1)
	paintFrame(p2, view)
	if len(cache.entries) != entries {
		t.Fatal("second painter added duplicate rasters")
	}
	for _, p := range []*Painter{p1, p2} {
		v, _ := frameLists.Load(p)
		list, ok := v.(*backend.DisplayList)
		if !ok {
			t.Fatal("no list")
		}
		seen := make(map[backend.TextureID]bool)
		for id, data := range list.Defines() {
			if seen[id] || len(data.Pixels) == 0 {
				t.Fatal("duplicate or empty definition")
			}
			seen[id] = true
		}
		for _, g := range glyphs1 {
			if !seen[g.Texture] {
				t.Fatal("window did not define glyph")
			}
		}
		paintFrame(p, view)
		for range list.Defines() {
			t.Fatal("second frame repeated a definition")
		}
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

type orderProbe struct {
	backend.Surface
	id    backend.TextureID
	calls string
}

var _ backend.Surface = (*orderProbe)(nil)

func (p *orderProbe) DefineTexture(id backend.TextureID, data backend.TextureData) {
	if id == p.id && data.Width == 1 && data.Height == 1 && len(data.Pixels) == 4 {
		p.calls += "define "
	}
}

func (p *orderProbe) DrawImage(img backend.Image) {
	if img.Texture == p.id {
		p.calls += "draw "
	}
}

func TestPainterDefinesBeforeDraw(t *testing.T) {
	var cache RasterCache
	for _, name := range []string{"first window", "second window"} {
		t.Run(name, func(t *testing.T) {
			p := NewShared(nil, &cache)
			probe := &orderProbe{Surface: backend.NewDisplayList(), id: backend.ImageTextureID(42)}
			p.surf = probe
			src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
			for range 2 {
				p.image(42, src, rect(0, 0, 1, 1), backend.CornerRadii{})
			}
			if probe.calls != "define draw draw " {
				t.Fatalf("calls = %q, want one definition before both draws", probe.calls)
			}
		})
	}
}

func BenchmarkPainter_SharedAtlas(b *testing.B) {
	benchmarkText(b, 1)
}

func BenchmarkPainterTextHeavy(b *testing.B) {
	benchmarkText(b, 100)
}

func benchmarkText(b *testing.B, repeats int) {
	doc := internaldom.NewDocument()
	fonts := text.NewFontRegistry()
	shaper := text.NewShaper(fonts)
	cache := new(RasterCache)

	cardStyle := style.DefaultStyle()
	cardStyle.Color = style.Hex("#14262e")
	sample := strings.Repeat("Kite GFX shared atlas benchmark", repeats)
	line := shaper.ShapeGlyphs(sample, &cardStyle)

	el := doc.CreateElement("box")
	box := render.NewBox(el, el)
	box.SetComputed(&cardStyle)
	txt := doc.CreateTextNode(sample)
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

	b.Cleanup(frameLists.Clear)
	warmup := NewShared(fonts, cache)
	warmup.Scene.SetViewport(geom.Size{Width: 400, Height: 200}, 1)
	paintFrame(warmup, view)
	b.ReportAllocs()
	if repeats > 1 {
		for b.Loop() {
			paintFrame(warmup, view)
		}
		return
	}
	for b.Loop() {
		p := NewShared(fonts, cache)
		p.Scene.SetViewport(geom.Size{Width: 400, Height: 200}, 1)
		paintFrame(p, view)
	}
}

// ghostScene paints a tree holding one red box at (10, 10) with the drag
// ghost placed at ghostAt, and returns the frame and the box.
func ghostScene(
	t testing.TB,
	p *Painter,
	ghostAt geom.Point,
) (gputest.FrameSnapshot, *render.RenderView) {
	t.Helper()

	doc := internaldom.NewDocument()
	size := sized(200, 100)
	view := render.NewRenderView()
	view.SetViewportSize(size)

	root := &layout.Fragment{
		Node: view,
		Size: layout.Size{Width: port.PxToUnit(size.Width), Height: port.PxToUnit(size.Height)},
	}
	card := paintBox{
		style: filled("#ff0000"),
		size:  sized(40, 20),
		at:    geom.Point{X: 10, Y: 10},
	}.fragment(doc)
	root.Children = append(
		root.Children,
		emptyRootLink(doc),
		layout.FragmentLink{
			Offset:   layout.Pt(port.PxToUnit(10), port.PxToUnit(10)),
			Fragment: card,
		},
	)
	view.SetCachedLayout(layout.ConstraintSpace{}, root)

	ro, _ := card.Node.(render.Object)
	ro.SetCachedLayout(layout.ConstraintSpace{}, card)
	origin := layout.Pt(port.PxToUnit(ghostAt.X), port.PxToUnit(ghostAt.Y))
	view.SetDragGhost(ro, origin, 0.65)

	p.Scene.SetViewport(size, 1)
	paintFrame(p, view)

	return lastFrame(p), view
}

func TestPainterDragGhostPaintsAtOriginInTranslucentLayer(t *testing.T) {
	frame, view := ghostScene(t, New(text.NewFontRegistry()), geom.Point{X: 120, Y: 60})

	if len(frame.Rects) != 2 {
		t.Fatalf("rects = %d, want the card and its ghost", len(frame.Rects))
	}

	card, ghost := frame.Commands[0], frame.Commands[1]
	if got := frame.RectFor(card).Bounds.Origin; got != (geom.Point{X: 10, Y: 10}) {
		t.Errorf("card origin = %v, want it untouched", got)
	}

	if got := frame.RectFor(ghost).Bounds.Origin; got != (geom.Point{X: 120, Y: 60}) {
		t.Errorf("ghost origin = %v, want the ghost origin outside the original bounds", got)
	}

	if card.Layer != backend.NoLayer {
		t.Errorf("the card is drawn in layer %v, want the plain surface", card.Layer)
	}

	if ghost.Layer == backend.NoLayer {
		t.Fatal("the ghost must draw through an opacity layer")
	}

	got := frame.Layers[ghost.Layer].Options.Transparency
	if want := float32(1) - 0.65; got != want {
		t.Errorf("ghost transparency = %v, want %v", got, want)
	}

	if len(view.TopLayer()) != 0 {
		t.Error("painting the ghost added an overlay")
	}
}

func TestPainterDragGhostClearedPaintsNothingExtra(t *testing.T) {
	p := New(text.NewFontRegistry())
	_, view := ghostScene(t, p, geom.Point{X: 120, Y: 60})

	view.ClearDragGhost()
	paintFrame(p, view)

	if got := len(lastFrame(p).Rects); got != 1 {
		t.Errorf("rects = %d after clearing the ghost, want only the card", got)
	}
}

func BenchmarkPainter_DragGhost(b *testing.B) {
	p := New(text.NewFontRegistry())
	_, view := ghostScene(b, p, geom.Point{X: 120, Y: 60})
	ro, _, opacity, _ := view.DragGhost()

	b.ReportAllocs()

	for i := 0; b.Loop(); i++ {
		offset := layout.Unit(i % 64)
		view.SetDragGhost(ro, layout.Pt(port.PxToUnit(120)+offset, port.PxToUnit(60)), opacity)
		paintFrame(p, view)
	}
}
