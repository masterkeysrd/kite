package engine

import (
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	shared "github.com/masterkeysrd/kite/internal/engine"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

func (e *Engine) hitTestScrollbar(x, y float32) (shared.ScrollbarHit, bool) {
	e.view.EnsureFreshLayout()

	viewport := e.painter.Scene.Viewport()
	if viewport.Width <= 0 || viewport.Height <= 0 {
		return shared.ScrollbarHit{}, false
	}
	activeClip := geom.Rect{Size: viewport}
	pt := geom.Point{X: x, Y: y}
	if !activeClip.Contains(pt) {
		return shared.ScrollbarHit{}, false
	}

	overlays := e.tree.Overlays()
	for _, ov := range slices.Backward(overlays) {
		ovOrigin := geom.Point{
			X: port.UnitToPx(ov.Offset().X),
			Y: port.UnitToPx(ov.Offset().Y),
		}
		hit, covered := e.hitTestScrollbarFragment(ov.Fragment(), ovOrigin, activeClip, pt, viewport)
		if hit.Part != shared.ScrollbarPartNone {
			return hit, true
		}
		if covered {
			return shared.ScrollbarHit{}, false
		}
	}

	hit, _ := e.hitTestScrollbarFragment(e.tree.Fragment(), geom.Point{}, activeClip, pt, viewport)
	if hit.Part != shared.ScrollbarPartNone {
		return hit, true
	}
	return shared.ScrollbarHit{}, false
}

func (e *Engine) hitTestScrollbarFragment(
	f *layout.Fragment,
	o geom.Point,
	activeClip geom.Rect,
	pt geom.Point,
	viewport geom.Size,
) (shared.ScrollbarHit, bool) {
	if f == nil || len(f.Text) > 0 {
		return shared.ScrollbarHit{}, false
	}

	ro, _ := f.Node.(render.Object)
	var c *style.Computed
	if ro != nil && !f.IsLineBox {
		c, _ = ro.Computed().(*style.Computed)
	}

	bounds := geom.Rect{
		Origin: o,
		Size: geom.Size{
			Width:  port.UnitToPx(f.Size.Width),
			Height: port.UnitToPx(f.Size.Height),
		},
	}
	childOrigin := o
	childClip := activeClip
	skipChildren := false

	if c != nil {
		if !c.Transform.IsZero() {
			tx := port.ResolveTransformAxis(c.Transform.TranslateX, bounds.Size.Width)
			ty := port.ResolveTransformAxis(c.Transform.TranslateY, bounds.Size.Height)
			childOrigin.X += tx
			childOrigin.Y += ty
			bounds.Origin.X += tx
			bounds.Origin.Y += ty
		}

		if c.OverflowX != style.OverflowVisible || c.OverflowY != style.OverflowVisible {
			el, _ := ro.LogicalNode().(dom.Element)
			sx, sy, maxX, maxY := port.ResolveScrollOffset(ro, el, c)

			if el != nil && (c.ScrollbarX || c.ScrollbarY) && (maxX > 0 || maxY > 0) && activeClip.Overlaps(bounds) {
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
			}

			_, clip, _ := port.ChildClipRect(f, c, bounds, viewport)
			childClip = activeClip.Intersect(clip)
			if childClip.Size.Width <= 0 || childClip.Size.Height <= 0 || !childClip.Contains(pt) {
				skipChildren = true
			}
			childOrigin.X -= sx
			childOrigin.Y -= sy
		}
	}

	if !skipChildren {
		for _, child := range slices.Backward(f.Children) {
			pos := geom.Point{
				X: childOrigin.X + port.UnitToPx(child.Offset.X),
				Y: childOrigin.Y + port.UnitToPx(child.Offset.Y),
			}
			if hit, covered := e.hitTestScrollbarFragment(child.Fragment, pos, childClip, pt, viewport); covered {
				return hit, true
			}
		}
	}

	if ro != nil && ro != e.tree && c != nil && bounds.Intersect(activeClip).Contains(pt) {
		return shared.ScrollbarHit{}, true
	}
	return shared.ScrollbarHit{}, false
}
