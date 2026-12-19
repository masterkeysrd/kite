package runtime

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/engine"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

func (e *Window) hitTestScrollbar(x, y float32) (engine.ScrollbarHit, bool) {
	return e.layout.HitTestScrollbar(x, y)
}

func transformOffset(ro render.Object, size geom.Size) geom.Point {
	c, _ := ro.Computed().(*style.Computed)
	if c == nil || c.Transform.IsZero() {
		return geom.Point{}
	}
	return geom.Point{
		X: port.ResolveTransformAxis(c.Transform.TranslateX, size.Width),
		Y: port.ResolveTransformAxis(c.Transform.TranslateY, size.Height),
	}
}

func scrollOffset(
	ro render.Object, el dom.Element, _ *layout.Fragment,
) (sx, sy, maxX, maxY float32) {
	c, _ := ro.Computed().(*style.Computed)
	return port.ResolveScrollOffset(ro, el, c)
}

func scrollbarHitTest(q engine.ScrollbarQuery) (engine.ScrollbarHit, bool) {
	ro, el, f := q.Object, q.Element, q.Fragment
	bounds, activeClip, pt := q.Bounds, q.Clip, q.Point
	sx, sy, maxX, maxY := q.Offset.X, q.Offset.Y, q.Max.X, q.Max.Y
	c, _ := ro.Computed().(*style.Computed)
	if c == nil || (!c.ScrollbarX && !c.ScrollbarY) {
		return engine.ScrollbarHit{}, false
	}
	bars := port.ComputeScrollbars(f, c, bounds, sx, sy, maxX, maxY)
	if bars.HasY && bars.Y.Lane.Intersect(activeClip).Contains(pt) {
		part := engine.ScrollbarPartTrack
		thumbStart := bars.Y.Thumb.Origin.Y
		thumbEnd := thumbStart + bars.Y.Thumb.Size.Height
		if pt.Y >= thumbStart && pt.Y < thumbEnd {
			part = engine.ScrollbarPartThumb
		}

		return engine.ScrollbarHit{
			Element:     el,
			Object:      ro,
			Axis:        engine.ScrollbarAxisY,
			Part:        part,
			ThumbStart:  thumbStart,
			ThumbEnd:    thumbEnd,
			TrackLength: bars.Y.TrackLength,
			MaxOffset:   bars.Y.MaxOffset,
			MaxScroll:   bars.Y.MaxScroll,
			PageSize:    bars.Y.PageSize,
		}, true
	}
	if bars.HasX && bars.X.Lane.Intersect(activeClip).Contains(pt) {
		part := engine.ScrollbarPartTrack
		thumbStart := bars.X.Thumb.Origin.X
		thumbEnd := thumbStart + bars.X.Thumb.Size.Width
		if pt.X >= thumbStart && pt.X < thumbEnd {
			part = engine.ScrollbarPartThumb
		}

		return engine.ScrollbarHit{
			Element:     el,
			Object:      ro,
			Axis:        engine.ScrollbarAxisX,
			Part:        part,
			ThumbStart:  thumbStart,
			ThumbEnd:    thumbEnd,
			TrackLength: bars.X.TrackLength,
			MaxOffset:   bars.X.MaxOffset,
			MaxScroll:   bars.X.MaxScroll,
			PageSize:    bars.X.PageSize,
		}, true
	}

	return engine.ScrollbarHit{}, false
}
