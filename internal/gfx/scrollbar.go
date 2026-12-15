package gfx

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

// ScrollbarAxis identifies which axis a scrollbar controls.
type ScrollbarAxis = engine.ScrollbarAxis

const (
	ScrollbarAxisX = engine.ScrollbarAxisX
	ScrollbarAxisY = engine.ScrollbarAxisY
)

// ScrollbarPart identifies which interactive part of a scrollbar was hit.
type ScrollbarPart = engine.ScrollbarPart

const (
	ScrollbarPartNone  = engine.ScrollbarPartNone
	ScrollbarPartTrack = engine.ScrollbarPartTrack
	ScrollbarPartThumb = engine.ScrollbarPartThumb
)

// ScrollbarAxisGeometry describes the exact painted and hit-testable geometry
// for a single scrollbar axis in logical pixels.
type ScrollbarAxisGeometry struct {
	Lane        geom.Rect // Interactive lane flush inside the border-box.
	Track       geom.Rect // Visual track rect (inset across by Scrollbar.Inset).
	Thumb       geom.Rect // Visual thumb rect.
	TrackBorder float32   // Track border stroke width (0 or 1).
	TrackRadius float32   // Track corner radius.
	ThumbRadius float32   // Thumb corner radius.
	TrackLength float32   // Span along the scroll axis.
	ThumbLength float32   // Thumb length along the scroll axis.
	MaxOffset   float32   // TrackLength - ThumbLength.
	MaxScroll   float32   // Maximum scroll offset in logical pixels.
	PageSize    float32   // Scroll viewport extent along the axis in logical pixels.
}

// ScrollbarsGeometry holds the computed geometry for a fragment's visible scrollbars.
type ScrollbarsGeometry struct {
	HasX, HasY bool
	X, Y       ScrollbarAxisGeometry
}

// ResolveTransformAxis resolves a paint-time translation dimension against the
// element's border-box extent along that axis.
func ResolveTransformAxis(d style.Dimension, extent float32) float32 {
	switch d.Kind() {
	case style.KindPx:
		return d.PxValue()
	case style.KindPercent:
		return extent * d.PercentValue() / 100
	default:
		return 0
	}
}

// ResolveScrollOffset returns the clamped scroll offset and maximum scroll
// extents for el in logical pixels. Both painting and hit-testing use this
// helper so caret-owning text controls and scroll containers clamp identically.
func ResolveScrollOffset(ro render.Object, el dom.Element, c *style.Computed) (sx, sy, maxX, maxY float32) {
	if ro == nil || el == nil || c == nil {
		return 0, 0, 0, 0
	}
	sx, sy = el.Scroll()
	canScrollX := c.OverflowX == style.OverflowAuto || c.OverflowX == style.OverflowScroll
	canScrollY := c.OverflowY == style.OverflowAuto || c.OverflowY == style.OverflowScroll
	if sx == 0 && sy == 0 && (!canScrollX || !c.ScrollbarX) && (!canScrollY || !c.ScrollbarY) {
		return 0, 0, 0, 0
	}
	mx, my := ro.MaxScroll()
	maxX, maxY = UnitToPx(mx), UnitToPx(my)
	if !canScrollX {
		if _, isCaret := el.(dom.CaretOwner); !isCaret {
			sx = 0
		}
	}
	if !canScrollY {
		sy = 0
	}
	sx = min(max(0, sx), maxX)
	sy = min(max(0, sy), maxY)
	return sx, sy, maxX, maxY
}

// PaddingBox returns the inner border edge before any scrollbar gutters.
func PaddingBox(bounds geom.Rect, b style.Edges) geom.Rect {
	bounds.Origin.X += b.Left
	bounds.Origin.Y += b.Top
	bounds.Size.Width = max(0, bounds.Size.Width-b.Left-b.Right)
	bounds.Size.Height = max(0, bounds.Size.Height-b.Top-b.Bottom)
	return bounds
}

// InsetRadii returns the radii at the inside of the given edges.
func InsetRadii(radii backend.CornerRadii, e style.Edges) backend.CornerRadii {
	return backend.CornerRadii{
		TopLeft:     max(0, radii.TopLeft-max(e.Left, e.Top)),
		TopRight:    max(0, radii.TopRight-max(e.Right, e.Top)),
		BottomLeft:  max(0, radii.BottomLeft-max(e.Left, e.Bottom)),
		BottomRight: max(0, radii.BottomRight-max(e.Right, e.Bottom)),
	}
}

// ChildClipRect computes the element's content box (excluding border, padding,
// and reserved scrollbar gutter) and, when either overflow axis is non-visible,
// the child clipping rectangle spanning the full viewport on any visible axis.
func ChildClipRect(
	f *layout.Fragment, c *style.Computed, bounds geom.Rect, viewport geom.Size,
) (content, clip geom.Rect, clips bool) {
	bars := f.ScrollbarSize()
	clip = PaddingBox(bounds, c.Border.Widths)
	clip.Size.Width = max(0, clip.Size.Width-UnitToPx(bars.Width))
	clip.Size.Height = max(0, clip.Size.Height-UnitToPx(bars.Height))
	pad := c.Padding
	content = clip
	content.Origin.X += pad.Left
	content.Origin.Y += pad.Top
	content.Size.Width = max(0, clip.Size.Width-pad.Left-pad.Right)
	content.Size.Height = max(0, clip.Size.Height-pad.Top-pad.Bottom)
	if c.OverflowX == style.OverflowVisible && c.OverflowY == style.OverflowVisible {
		return content, geom.Rect{}, false
	}
	if c.OverflowX == style.OverflowVisible {
		clip.Origin.X = 0
		clip.Size.Width = viewport.Width
	}
	if c.OverflowY == style.OverflowVisible {
		clip.Origin.Y = 0
		clip.Size.Height = viewport.Height
	}
	return content, clip, true
}

// ScrollbarAxesVisible reports which tracks are painted and hit-tested.
// Only axes with a positive scroll range have a thumb.
func ScrollbarAxesVisible(f *layout.Fragment, c *style.Computed, maxX, maxY float32) (visX, visY bool) {
	if f == nil || c == nil {
		return false, false
	}
	sb := c.ScrollbarStyle()
	if sb.Width <= 0 {
		return false, false
	}
	visible := func(mode style.Overflow, limit float32) bool {
		if limit <= 0 {
			return sb.Mode == style.ScrollbarClassic && mode == style.OverflowScroll
		}
		return mode == style.OverflowScroll || mode == style.OverflowAuto
	}
	canX := c.ScrollbarX && visible(c.OverflowX, maxX)
	canY := c.ScrollbarY && visible(c.OverflowY, maxY)
	if sb.Mode == style.ScrollbarClassic {
		canX = canX && f.HasScrollbarX
		canY = canY && f.HasScrollbarY
	}
	return canX, canY
}

// ComputeScrollbars calculates the shared track, lane, and thumb rectangles for
// both painting and pointer hit-testing. Tracks start and end outside the
// inner corner curves and reserve the opposite lane at the shared corner.
func ComputeScrollbars(
	f *layout.Fragment,
	c *style.Computed,
	bounds geom.Rect,
	scrollX, scrollY, maxX, maxY float32,
) ScrollbarsGeometry {
	visX, visY := ScrollbarAxesVisible(f, c, maxX, maxY)
	if !visX && !visY {
		return ScrollbarsGeometry{}
	}

	paddingBox := PaddingBox(bounds, c.Border.Widths)
	inner := InsetRadii(backend.CornerRadii(c.Border.Radius), c.Border.Widths)
	r := backend.NewClip(paddingBox, inner).Radii

	var pageX, pageY float32
	if f.Node != nil && f.Node.LayoutStyle() != nil {
		decor := f.Metrics.ResolveDecorations(f.Node, f.HasScrollbarX, f.HasScrollbarY)
		vp := decor.ViewportSize(f.Size)
		pageX = UnitToPx(vp.Width)
		pageY = UnitToPx(vp.Height)
	}

	sb := c.ScrollbarStyle()
	paddingBox.Origin.X += r.BottomLeft
	paddingBox.Size.Width -= r.BottomLeft
	paddingBox.Origin.Y += r.TopRight
	paddingBox.Size.Height -= r.TopRight

	corner := max(sb.Width, r.BottomRight)
	if visX && visY {
		if paddingBox.Size.Height <= corner {
			visY = false
		} else if paddingBox.Size.Width <= corner {
			visX = false
		}
	}
	end := r.BottomRight
	if visX && visY {
		end = corner
	}
	var out ScrollbarsGeometry
	if visY {
		axis := scrollbarAxis{ScrollbarAxisY, scrollY, maxY, pageY}
		out.Y, out.HasY = computeScrollbarAxis(paddingBox, sb, axis, end)
	}
	if visX {
		axis := scrollbarAxis{ScrollbarAxisX, scrollX, maxX, pageX}
		out.X, out.HasX = computeScrollbarAxis(paddingBox, sb, axis, end)
	}
	return out
}

type scrollbarAxis struct {
	axis                ScrollbarAxis
	scroll, limit, page float32
}

func computeScrollbarAxis(
	paddingBox geom.Rect, sb style.ScrollbarStyle, axis scrollbarAxis, end float32,
) (ScrollbarAxisGeometry, bool) {
	vertical := axis.axis == ScrollbarAxisY
	scroll, maxScroll, pageSize := axis.scroll, axis.limit, axis.page
	laneWidth := sb.Width
	length := paddingBox.Size.Width - end
	if vertical {
		length = paddingBox.Size.Height - end
	}
	if length <= 0 || laneWidth <= 0 {
		return ScrollbarAxisGeometry{}, false
	}

	inset := max(0, sb.Inset)
	if laneWidth-2*inset < 1 {
		inset = max(0, (laneWidth-1)/2)
	}
	trackThickness := laneWidth - 2*inset
	if trackThickness <= 0 {
		return ScrollbarAxisGeometry{}, false
	}

	var trackBorder float32
	if !sb.TrackBorderColor.IsTransparent() && trackThickness >= 4 {
		trackBorder = 1
	}
	thumbThickness := trackThickness - 2*trackBorder
	if thumbThickness <= 0 {
		return ScrollbarAxisGeometry{}, false
	}

	trackRadius := max(0, sb.Radius)
	thumbRadius := max(0, trackRadius-trackBorder)

	thumbLength, offset, maxOffset := engine.ScrollbarThumbMetrics(length, scroll, maxScroll, 20)

	var lane, track, thumb geom.Rect
	if vertical {
		lane = geom.Rect{
			Origin: geom.Point{
				X: paddingBox.Origin.X + paddingBox.Size.Width - laneWidth,
				Y: paddingBox.Origin.Y,
			},
			Size: geom.Size{Width: laneWidth, Height: length},
		}
		track = geom.Rect{
			Origin: geom.Point{
				X: lane.Origin.X + inset,
				Y: lane.Origin.Y,
			},
			Size: geom.Size{Width: trackThickness, Height: length},
		}
		thumb = geom.Rect{
			Origin: geom.Point{
				X: track.Origin.X + trackBorder,
				Y: track.Origin.Y + offset,
			},
			Size: geom.Size{Width: thumbThickness, Height: thumbLength},
		}
	} else {
		lane = geom.Rect{
			Origin: geom.Point{
				X: paddingBox.Origin.X,
				Y: paddingBox.Origin.Y + paddingBox.Size.Height - laneWidth,
			},
			Size: geom.Size{Width: length, Height: laneWidth},
		}
		track = geom.Rect{
			Origin: geom.Point{
				X: lane.Origin.X,
				Y: lane.Origin.Y + inset,
			},
			Size: geom.Size{Width: length, Height: trackThickness},
		}
		thumb = geom.Rect{
			Origin: geom.Point{
				X: track.Origin.X + offset,
				Y: track.Origin.Y + trackBorder,
			},
			Size: geom.Size{Width: thumbLength, Height: thumbThickness},
		}
	}
	if maxScroll <= 0 {
		thumb = geom.Rect{}
		thumbLength = 0
	}
	if pageSize <= 0 {
		pageSize = length
	}
	return ScrollbarAxisGeometry{
		Lane:        lane,
		Track:       track,
		Thumb:       thumb,
		TrackBorder: trackBorder,
		TrackRadius: trackRadius,
		ThumbRadius: thumbRadius,
		TrackLength: length,
		ThumbLength: thumbLength,
		MaxOffset:   maxOffset,
		MaxScroll:   maxScroll,
		PageSize:    pageSize,
	}, true
}
