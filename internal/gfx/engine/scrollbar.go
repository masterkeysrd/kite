package engine

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	shared "github.com/masterkeysrd/kite/internal/engine"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

func (e *Engine) hitTestScrollbar(x, y float32) (shared.ScrollbarHit, bool) {
	return e.view.HitTestScrollbar(x, y)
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

func scrollbarHitTest(q shared.ScrollbarQuery) (shared.ScrollbarHit, bool) {
	ro, el, f := q.Object, q.Element, q.Fragment
	bounds, activeClip, pt := q.Bounds, q.Clip, q.Point
	sx, sy, maxX, maxY := q.Offset.X, q.Offset.Y, q.Max.X, q.Max.Y
	c, _ := ro.Computed().(*style.Computed)
	if c == nil || (!c.ScrollbarX && !c.ScrollbarY) {
		return shared.ScrollbarHit{}, false
	}
	bars := port.ComputeScrollbars(f, c, bounds, sx, sy, maxX, maxY)
	if bars.HasY && bars.Y.Lane.Intersect(activeClip).Contains(pt) {
		part := shared.ScrollbarPartTrack
		thumbStart := bars.Y.Thumb.Origin.Y
		thumbEnd := thumbStart + bars.Y.Thumb.Size.Height
		if pt.Y >= thumbStart && pt.Y < thumbEnd {
			part = shared.ScrollbarPartThumb
		}
		return shared.ScrollbarHit{
			Element:     el,
			Object:      ro,
			Axis:        shared.ScrollbarAxisY,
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
		part := shared.ScrollbarPartTrack
		thumbStart := bars.X.Thumb.Origin.X
		thumbEnd := thumbStart + bars.X.Thumb.Size.Width
		if pt.X >= thumbStart && pt.X < thumbEnd {
			part = shared.ScrollbarPartThumb
		}
		return shared.ScrollbarHit{
			Element:     el,
			Object:      ro,
			Axis:        shared.ScrollbarAxisX,
			Part:        part,
			ThumbStart:  thumbStart,
			ThumbEnd:    thumbEnd,
			TrackLength: bars.X.TrackLength,
			MaxOffset:   bars.X.MaxOffset,
			MaxScroll:   bars.X.MaxScroll,
			PageSize:    bars.X.PageSize,
		}, true
	}
	return shared.ScrollbarHit{}, false
}
