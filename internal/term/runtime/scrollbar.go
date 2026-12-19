package runtime

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	port "github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/term/style"
)

func (e *Terminal) hitTestScrollbar(x, y float32) (engine.ScrollbarHit, bool) {
	return e.layout.HitTestScrollbar(x, y)
}

func (e *Terminal) termTransformOffset(ro render.Object, size geom.Size) geom.Point {
	if ro == nil {
		return geom.Point{}
	}
	c, _ := ro.Computed().(*style.Computed)
	if c == nil {
		return geom.Point{}
	}
	tr := e.paintEngine.EffectiveTransform(ro, c)
	if tr.IsZero() {
		return geom.Point{}
	}
	dx, dy := tr.Resolve(int(size.Width), int(size.Height))
	return geom.Point{X: float32(dx), Y: float32(dy)}
}

func termScrollOffset(
	ro render.Object, el dom.Element, f *layout.Fragment,
) (sx, sy, maxX, maxY float32) {
	if ro == nil || el == nil || f == nil {
		return 0, 0, 0, 0
	}
	s, _ := ro.Computed().(*style.Computed)
	if s == nil {
		return 0, 0, 0, 0
	}
	hasBar := f.HasScrollbarY || f.HasScrollbarX
	scrollable := port.IsScrollContainer(s)
	if !hasBar && !scrollable {
		return 0, 0, 0, 0
	}
	rawX, rawY := el.Scroll()
	if !hasBar && rawX == 0 && rawY == 0 {
		return 0, 0, 0, 0
	}
	limitX, limitY := layout.MaxScroll(f)
	maxSX, maxSY := int(limitX), int(limitY)
	scrollX, scrollY := 0, 0
	if scrollable {
		scrollX = int(max(0, min(rawX, float32(maxSX))))
		scrollY = int(max(0, min(rawY, float32(maxSY))))
	}
	return float32(scrollX), float32(scrollY), float32(maxSX), float32(maxSY)
}

func termScrollbarHitTest(q engine.ScrollbarQuery) (engine.ScrollbarHit, bool) {
	ro, el, f := q.Object, q.Element, q.Fragment
	bounds, activeClip, pt := q.Bounds, q.Clip, q.Point
	sx, sy, maxX, maxY := q.Offset.X, q.Offset.Y, q.Max.X, q.Max.Y
	if !f.HasScrollbarY && !f.HasScrollbarX {
		return engine.ScrollbarHit{}, false
	}
	s, _ := ro.Computed().(*style.Computed)
	if s == nil {
		return engine.ScrollbarHit{}, false
	}
	origin := geom.CellPoint{X: int(bounds.Origin.X), Y: int(bounds.Origin.Y)}
	size := geom.CellSize{Width: int(bounds.Size.Width), Height: int(bounds.Size.Height)}
	clip := geom.CellRect{
		Origin: geom.CellPoint{X: int(activeClip.Origin.X), Y: int(activeClip.Origin.Y)},
		Size:   geom.CellSize{Width: int(activeClip.Size.Width), Height: int(activeClip.Size.Height)},
	}
	cellPt := geom.CellPoint{X: int(pt.X), Y: int(pt.Y)}
	bars := port.ComputeScrollbars(f, s, origin, size, int(sx), int(sy), int(maxX), int(maxY))
	if bars.HasY && bars.Y.Track.Intersect(clip).Contains(cellPt) {
		part := engine.ScrollbarPartTrack
		thumbStart := bars.Y.Thumb.Origin.Y
		thumbEnd := thumbStart + bars.Y.Thumb.Size.Height
		if cellPt.Y >= thumbStart && cellPt.Y < thumbEnd {
			part = engine.ScrollbarPartThumb
		}

		return engine.ScrollbarHit{
			Element:     el,
			Object:      ro,
			Axis:        engine.ScrollbarAxisY,
			Part:        part,
			ThumbStart:  float32(thumbStart),
			ThumbEnd:    float32(thumbEnd),
			TrackLength: float32(bars.Y.TrackLength),
			MaxOffset:   float32(bars.Y.MaxOffset),
			MaxScroll:   float32(bars.Y.MaxScroll),
			PageSize:    float32(bars.Y.PageSize),
		}, true
	}
	if bars.HasX && bars.X.Track.Intersect(clip).Contains(cellPt) {
		part := engine.ScrollbarPartTrack
		thumbStart := bars.X.Thumb.Origin.X
		thumbEnd := thumbStart + bars.X.Thumb.Size.Width
		if cellPt.X >= thumbStart && cellPt.X < thumbEnd {
			part = engine.ScrollbarPartThumb
		}

		return engine.ScrollbarHit{
			Element:     el,
			Object:      ro,
			Axis:        engine.ScrollbarAxisX,
			Part:        part,
			ThumbStart:  float32(thumbStart),
			ThumbEnd:    float32(thumbEnd),
			TrackLength: float32(bars.X.TrackLength),
			MaxOffset:   float32(bars.X.MaxOffset),
			MaxScroll:   float32(bars.X.MaxScroll),
			PageSize:    float32(bars.X.PageSize),
		}, true
	}

	return engine.ScrollbarHit{}, false
}
