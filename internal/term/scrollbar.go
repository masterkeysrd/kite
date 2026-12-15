package term

import (
	"math"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/term/style"
)

// ScrollbarAxisGeometry describes a single terminal scrollbar axis in cell coordinates.
type ScrollbarAxisGeometry struct {
	Track       geom.CellRect // 1-cell-thick track rect flush inside the border-box.
	Thumb       geom.CellRect // 1-cell-thick thumb rect inside Track.
	TrackLength int           // Number of track cells along the scroll axis.
	ThumbLength int           // Number of thumb cells, zero for a disabled track.
	ThumbPos    int           // Offset of thumb from track start in cells.
	MaxOffset   int           // TrackLength - ThumbLength.
	MaxScroll   int           // Maximum scroll offset in cells.
	PageSize    int           // Viewport extent along the scroll axis in cells.
}

// ScrollbarsGeometry holds computed cell geometry for a fragment's visible scrollbars.
type ScrollbarsGeometry struct {
	HasX, HasY bool
	X, Y       ScrollbarAxisGeometry
}

// IsScrollOverflow reports whether an overflow mode creates a clipping boundary
// that supports scroll offsets (including programmatic pan on OverflowClip/Hidden).
func IsScrollOverflow(o style.Overflow) bool {
	return o == style.OverflowScroll || o == style.OverflowAuto || o == style.OverflowHidden || o == style.OverflowClip
}

// IsScrollContainer reports whether s supports scrolling on either axis.
func IsScrollContainer(s *style.Computed) bool {
	return s != nil && (IsScrollOverflow(s.OverflowX) || IsScrollOverflow(s.OverflowY))
}

// ChildClipRect computes the child clipping rectangle for frag intersected with
// parentClip. It returns clips=false when neither overflow axis clips descendants.
func ChildClipRect(frag *layout.Fragment, origin geom.CellPoint, size geom.CellSize, parentClip geom.CellRect) (geom.CellRect, bool) {
	if frag == nil || frag.Node == nil {
		return parentClip, false
	}
	ls := frag.Node.LayoutStyle()
	if ls == nil {
		return parentClip, false
	}
	clipX := ls.OverflowX != layout.OverflowVisible
	clipY := ls.OverflowY != layout.OverflowVisible
	if !clipX && !clipY {
		return parentClip, false
	}

	bw := ls.BorderWidth
	scrollbars := frag.ScrollbarSize()
	insetLeft, insetTop := int(bw.Left), int(bw.Top)
	insetRight := int(bw.Right + scrollbars.Width)
	insetBottom := int(bw.Bottom + scrollbars.Height)

	var clipRect geom.CellRect
	if clipX {
		clipRect.Origin.X = origin.X + insetLeft
		clipRect.Size.Width = max(0, size.Width-insetLeft-insetRight)
	} else {
		clipRect.Origin.X = parentClip.Origin.X
		clipRect.Size.Width = parentClip.Size.Width
	}
	if clipY {
		clipRect.Origin.Y = origin.Y + insetTop
		clipRect.Size.Height = max(0, size.Height-insetTop-insetBottom)
	} else {
		clipRect.Origin.Y = parentClip.Origin.Y
		clipRect.Size.Height = parentClip.Size.Height
	}
	return parentClip.Intersect(clipRect), true
}

// ComputeScrollbars calculates the shared cell-grid track and thumb rectangles
// for both painting and pointer hit-testing in the terminal port.
func ComputeScrollbars(
	frag *layout.Fragment,
	s *style.Computed,
	origin geom.CellPoint,
	size geom.CellSize,
	scrollX, scrollY, maxSX, maxSY int,
) ScrollbarsGeometry {
	if frag == nil || s == nil || (!frag.HasScrollbarY && !frag.HasScrollbarX) {
		return ScrollbarsGeometry{}
	}

	bw := s.Border.Widths()
	sbSize := frag.ScrollbarSize()
	scrollX = max(0, min(scrollX, maxSX))
	scrollY = max(0, min(scrollY, maxSY))

	var pageX, pageY int
	if frag.Node != nil && frag.Node.LayoutStyle() != nil {
		decor := frag.Metrics.ResolveDecorations(frag.Node, frag.HasScrollbarX, frag.HasScrollbarY)
		vp := decor.ViewportSize(frag.Size)
		pageX = int(vp.Width)
		pageY = int(vp.Height)
	}

	var out ScrollbarsGeometry

	if frag.HasScrollbarY && (maxSY > 0 || s.OverflowY == style.OverflowScroll) {
		trackX := origin.X + size.Width - bw.Right - 1
		trackYStart := origin.Y + bw.Top
		viewHeight := max(0, size.Height-bw.Top-bw.Bottom-int(sbSize.Height))
		if viewHeight > 0 {
			thumbLenF, _, _ := engine.ScrollbarThumbMetrics(float32(viewHeight), float32(scrollY), float32(maxSY), 1)
			thumbHeight := max(1, min(viewHeight, int(thumbLenF)))
			maxOffset := max(0, viewHeight-thumbHeight)
			thumbPos := 0
			if maxOffset > 0 {
				thumbPos = int(math.Round(float64(scrollY) * float64(maxOffset) / float64(maxSY)))
			}
			page := pageY
			if page <= 0 {
				page = viewHeight
			}
			out.HasY = true
			out.Y = ScrollbarAxisGeometry{
				Track:       geom.CellRect{Origin: geom.CellPoint{X: trackX, Y: trackYStart}, Size: geom.CellSize{Width: 1, Height: viewHeight}},
				Thumb:       geom.CellRect{Origin: geom.CellPoint{X: trackX, Y: trackYStart + thumbPos}, Size: geom.CellSize{Width: 1, Height: thumbHeight}},
				TrackLength: viewHeight,
				ThumbLength: thumbHeight,
				ThumbPos:    thumbPos,
				MaxOffset:   maxOffset,
				MaxScroll:   maxSY,
				PageSize:    page,
			}
		}
	}

	if frag.HasScrollbarX && (maxSX > 0 || s.OverflowX == style.OverflowScroll) {
		trackY := origin.Y + size.Height - bw.Bottom - 1
		trackXStart := origin.X + bw.Left
		viewWidth := max(0, size.Width-bw.Left-bw.Right-int(sbSize.Width))
		if viewWidth > 0 {
			thumbLenF, _, _ := engine.ScrollbarThumbMetrics(float32(viewWidth), float32(scrollX), float32(maxSX), 1)
			thumbWidth := max(1, min(viewWidth, int(thumbLenF)))
			maxOffset := max(0, viewWidth-thumbWidth)
			thumbPos := 0
			if maxOffset > 0 {
				thumbPos = int(math.Round(float64(scrollX) * float64(maxOffset) / float64(maxSX)))
			}
			page := pageX
			if page <= 0 {
				page = viewWidth
			}
			out.HasX = true
			out.X = ScrollbarAxisGeometry{
				Track:       geom.CellRect{Origin: geom.CellPoint{X: trackXStart, Y: trackY}, Size: geom.CellSize{Width: viewWidth, Height: 1}},
				Thumb:       geom.CellRect{Origin: geom.CellPoint{X: trackXStart + thumbPos, Y: trackY}, Size: geom.CellSize{Width: thumbWidth, Height: 1}},
				TrackLength: viewWidth,
				ThumbLength: thumbWidth,
				ThumbPos:    thumbPos,
				MaxOffset:   maxOffset,
				MaxScroll:   maxSX,
				PageSize:    page,
			}
		}
	}

	if maxSX <= 0 {
		out.X.Thumb = geom.CellRect{}
		out.X.ThumbLength = 0
	}
	if maxSY <= 0 {
		out.Y.Thumb = geom.CellRect{}
		out.Y.ThumbLength = 0
	}
	return out
}
