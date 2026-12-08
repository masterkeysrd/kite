package engine

import (
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	shared "github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	port "github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/term/style"
)

func (e *Engine) hitTestScrollbar(x, y float32) (shared.ScrollbarHit, bool) {
	e.EnsureFreshLayout()

	root := e.renderView
	if root == nil {
		return shared.ScrollbarHit{}, false
	}

	vpSize := geom.SizeAs[int](root.ViewportSize())
	if vpSize.Width <= 0 || vpSize.Height <= 0 {
		vpSize = e.frameBuffer.Bounds().Size
	}
	if vpSize.Width <= 0 || vpSize.Height <= 0 {
		return shared.ScrollbarHit{}, false
	}
	activeClip := geom.CellRect{Size: vpSize}
	pt := geom.CellPoint{X: int(x), Y: int(y)}
	if !activeClip.Contains(pt) {
		return shared.ScrollbarHit{}, false
	}

	overlays := root.Overlays()
	for _, ov := range slices.Backward(overlays) {
		ovOrigin := geom.CellPoint{X: int(ov.Offset().X), Y: int(ov.Offset().Y)}
		hit, covered := e.hitTestScrollbarFragment(ov.Fragment(), ovOrigin, activeClip, pt)
		if hit.Part != shared.ScrollbarPartNone {
			return hit, true
		}
		if covered {
			return shared.ScrollbarHit{}, false
		}
	}

	rootOff := e.inlineRootOffset()
	rootOrigin := geom.CellPoint{X: int(rootOff.X), Y: int(rootOff.Y)}
	hit, _ := e.hitTestScrollbarFragment(root.Fragment(), rootOrigin, activeClip, pt)
	if hit.Part != shared.ScrollbarPartNone {
		return hit, true
	}
	return shared.ScrollbarHit{}, false
}

func (e *Engine) hitTestScrollbarFragment(
	f *layout.Fragment,
	origin geom.CellPoint,
	activeClip geom.CellRect,
	pt geom.CellPoint,
) (shared.ScrollbarHit, bool) {
	if f == nil || len(f.Text) > 0 {
		return shared.ScrollbarHit{}, false
	}

	ro, _ := f.Node.(render.Object)
	var s *style.Computed
	if ro != nil && !f.IsLineBox {
		s, _ = ro.Computed().(*style.Computed)
	}

	size := geom.CellSize{Width: int(f.Size.Width), Height: int(f.Size.Height)}
	bounds := geom.CellRect{Origin: origin, Size: size}
	childOrigin := origin
	childClip := activeClip
	skipChildren := false

	if s != nil {
		hasBar := f.HasScrollbarY || f.HasScrollbarX
		scrollable := port.IsScrollContainer(s)
		scrollX, scrollY := 0, 0

		if hasBar || scrollable {
			el, _ := ro.LogicalNode().(dom.Element)
			maxSX, maxSY := 0, 0
			if el != nil {
				rawX, rawY := el.Scroll()
				limitX, limitY := layout.MaxScroll(f)
				maxSX, maxSY = int(limitX), int(limitY)
				if scrollable {
					scrollX = int(max(0, min(rawX, float32(maxSX))))
					scrollY = int(max(0, min(rawY, float32(maxSY))))
				}
			}

			if el != nil && hasBar && (maxSX > 0 || maxSY > 0) && activeClip.Overlaps(bounds) {
				bars := port.ComputeScrollbars(f, s, origin, size, scrollX, scrollY, maxSX, maxSY)
				if bars.HasY && bars.Y.Track.Intersect(activeClip).Contains(pt) {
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
						ThumbStart:  float32(thumbStart),
						ThumbEnd:    float32(thumbEnd),
						TrackLength: float32(bars.Y.TrackLength),
						MaxOffset:   float32(bars.Y.MaxOffset),
						MaxScroll:   float32(bars.Y.MaxScroll),
						PageSize:    float32(bars.Y.PageSize),
					}, true
				}
				if bars.HasX && bars.X.Track.Intersect(activeClip).Contains(pt) {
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
						ThumbStart:  float32(thumbStart),
						ThumbEnd:    float32(thumbEnd),
						TrackLength: float32(bars.X.TrackLength),
						MaxOffset:   float32(bars.X.MaxOffset),
						MaxScroll:   float32(bars.X.MaxScroll),
						PageSize:    float32(bars.X.PageSize),
					}, true
				}
			}
		}

		if clip, clips := port.ChildClipRect(f, origin, size, activeClip); clips {
			childClip = clip
			if childClip.Size.Width <= 0 || childClip.Size.Height <= 0 || !childClip.Contains(pt) {
				skipChildren = true
			}
		}
		childOrigin.X -= scrollX
		childOrigin.Y -= scrollY
	}

	if !skipChildren {
		for _, child := range slices.Backward(f.Children) {
			pos := geom.CellPoint{
				X: childOrigin.X + int(child.Offset.X),
				Y: childOrigin.Y + int(child.Offset.Y),
			}
			if hit, covered := e.hitTestScrollbarFragment(child.Fragment, pos, childClip, pt); covered {
				return hit, true
			}
		}
	}

	if ro != nil && ro != e.renderView && s != nil && bounds.Intersect(activeClip).Contains(pt) {
		return shared.ScrollbarHit{}, true
	}
	return shared.ScrollbarHit{}, false
}
