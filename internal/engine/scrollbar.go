package engine

import (
	"math"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/render"
)

// ScrollbarAxis identifies which axis a scrollbar controls.
type ScrollbarAxis uint8

const (
	ScrollbarAxisX ScrollbarAxis = iota
	ScrollbarAxisY
)

// ScrollbarPart identifies which interactive part of a scrollbar was hit.
type ScrollbarPart uint8

const (
	ScrollbarPartNone ScrollbarPart = iota
	ScrollbarPartTrack
	ScrollbarPartThumb
)

// ScrollbarTarget identifies the scrollbar part currently hovered or dragged.
type ScrollbarTarget struct {
	Object render.Object
	Axis   ScrollbarAxis
	Part   ScrollbarPart
}

// ScrollbarHit describes the port-neutral result of hit-testing a scrollbar at
// a pointer coordinate.
type ScrollbarHit struct {
	Element     dom.Element
	Object      render.Object
	Axis        ScrollbarAxis
	Part        ScrollbarPart
	ThumbStart  float32 // Leading edge of the thumb along Axis in viewport coordinates.
	ThumbEnd    float32 // Trailing edge of the thumb along Axis in viewport coordinates.
	TrackLength float32 // Span of the track along Axis.
	MaxOffset   float32 // TrackLength - ThumbLength.
	MaxScroll   float32 // Maximum scroll offset along Axis.
	PageSize    float32 // Viewport extent along Axis used for click-to-page.
}

// ScrollbarThumbMetrics computes thumb length, thumb offset, and maximum travel
// along a scrollbar track of length trackLength for scroll in [0, maxScroll].
func ScrollbarThumbMetrics(trackLength, scroll, maxScroll, minThumb float32) (thumbLen, offset, maxOffset float32) {
	if trackLength <= 0 {
		return 0, 0, 0
	}
	if minThumb > trackLength {
		minThumb = trackLength
	}
	if maxScroll <= 0 {
		return trackLength, 0, 0
	}
	thumbLen = max(minThumb, trackLength*(trackLength/(trackLength+maxScroll)))
	if thumbLen > trackLength {
		thumbLen = trackLength
	}
	maxOffset = max(0, trackLength-thumbLen)
	if maxOffset > 0 {
		clamped := min(max(0, scroll), maxScroll)
		offset = maxOffset * (clamped / maxScroll)
	}
	return thumbLen, offset, maxOffset
}

type scrollbarHover struct {
	el   dom.Element
	axis ScrollbarAxis
	part ScrollbarPart
}

type scrollbarDrag struct {
	el           dom.Element
	axis         ScrollbarAxis
	startPointer float32
	startScroll  float32
	maxOffset    float32
	maxScroll    float32
}

// ScrollbarController manages port-neutral pointer hover, thumb drag capture,
// and track click-to-page state for scrollbars.
type ScrollbarController struct {
	// SnapScroll rounds scroll offsets to integer units when true (used by the
	// cell-grid terminal port).
	SnapScroll bool

	hover scrollbarHover
	drag  *scrollbarDrag
}

// IsActive reports whether a scrollbar is currently hovered or being dragged.
func (c *ScrollbarController) IsActive() bool {
	return c.drag != nil || c.hover.el != nil
}

// IsDragging reports whether a scrollbar thumb drag is in progress.
func (c *ScrollbarController) IsDragging() bool {
	return c.drag != nil
}

// IsHovered reports whether a scrollbar is currently hovered.
func (c *ScrollbarController) IsHovered() bool {
	return c.hover.el != nil
}

// HoveredTarget resolves the currently hovered scrollbar target for painting.
func (c *ScrollbarController) HoveredTarget(lookup func(dom.Node) render.Object) ScrollbarTarget {
	if c.hover.el == nil || lookup == nil {
		return ScrollbarTarget{}
	}
	return ScrollbarTarget{
		Object: lookup(c.hover.el),
		Axis:   c.hover.axis,
		Part:   c.hover.part,
	}
}

// ActiveTarget resolves the currently dragged scrollbar target for painting.
func (c *ScrollbarController) ActiveTarget(lookup func(dom.Node) render.Object) ScrollbarTarget {
	if c.drag == nil || lookup == nil {
		return ScrollbarTarget{}
	}
	return ScrollbarTarget{
		Object: lookup(c.drag.el),
		Axis:   c.drag.axis,
		Part:   ScrollbarPartThumb,
	}
}

// SetHover updates the hovered scrollbar part and marks affected render objects
// DirtyPaint only when the target changes.
func (c *ScrollbarController) SetHover(hit ScrollbarHit, ok bool, lookup func(dom.Node) render.Object) bool {
	var next scrollbarHover
	if ok && hit.MaxScroll > 0 && hit.Element != nil && hit.Part != ScrollbarPartNone {
		next = scrollbarHover{
			el:   hit.Element,
			axis: hit.Axis,
			part: hit.Part,
		}
	}
	if next == c.hover {
		return false
	}
	if lookup != nil {
		if c.hover.el != nil {
			if ro := lookup(c.hover.el); ro != nil {
				ro.MarkDirty(render.DirtyPaint)
			}
		}
		if next.el != nil {
			if ro := lookup(next.el); ro != nil {
				ro.MarkDirty(render.DirtyPaint)
			}
		}
	}
	c.hover = next
	return true
}

// RefreshHover re-evaluates scrollbar hover at (x, y) when a scrollbar is
// currently hovered (for example, after a wheel scroll moves the thumb under
// a stationary pointer).
func (c *ScrollbarController) RefreshHover(
	x, y float32,
	hitTest func(float32, float32) (ScrollbarHit, bool),
	lookup func(dom.Node) render.Object,
) bool {
	if c.hover.el == nil || hitTest == nil {
		return false
	}
	hit, ok := hitTest(x, y)
	return c.SetHover(hit, ok, lookup)
}

// HandleMouse intercepts pointer interactions over scrollbars and manages active
// thumb drag capture. It returns consumed=true when the mouse event was handled
// by scrollbar interaction and normal DOM synthesis should be skipped, and
// needsFrame=true when visual or scroll state changed.
func (c *ScrollbarController) HandleMouse(
	m *input.RawMouse,
	hitTest func(float32, float32) (ScrollbarHit, bool),
	lookup func(dom.Node) render.Object,
) (consumed bool, needsFrame bool) {
	if m == nil || hitTest == nil {
		return false, false
	}
	if consumed, needsFrame, handled := c.handleActiveDrag(m, hitTest, lookup); handled {
		return consumed, needsFrame
	}
	if m.Action == event.MouseWheel {
		return false, false
	}
	hit, ok := hitTest(m.X, m.Y)
	return c.handleHit(m, hit, ok, hitTest, lookup)
}

// HandleMouseWithHit processes a mouse event using a precomputed scrollbar hit
// from a unified DocumentLayout.HitTestPoint walk, avoiding a second tree walk.
// When an active thumb drag is in progress on a Move event, HandleDragMove
// should be checked beforehand (or pass rehit for mouse-up / track-click hover
// refresh).
func (c *ScrollbarController) HandleMouseWithHit(
	m *input.RawMouse,
	hit ScrollbarHit,
	ok bool,
	rehit func(float32, float32) (ScrollbarHit, bool),
	lookup func(dom.Node) render.Object,
) (consumed bool, needsFrame bool) {
	if m == nil {
		return false, false
	}
	if consumed, needsFrame, handled := c.handleActiveDrag(m, rehit, lookup); handled {
		return consumed, needsFrame
	}
	if m.Action == event.MouseWheel {
		return false, false
	}
	return c.handleHit(m, hit, ok, rehit, lookup)
}

// HandleActiveDrag fast-paths mouse events while a thumb drag capture is
// active so drag-move events skip hit-testing completely.
func (c *ScrollbarController) HandleActiveDrag(
	m *input.RawMouse,
	rehit func(float32, float32) (ScrollbarHit, bool),
	lookup func(dom.Node) render.Object,
) (consumed bool, needsFrame bool) {
	if m == nil || c.drag == nil {
		return false, false
	}
	consumed, needsFrame, _ = c.handleActiveDrag(m, rehit, lookup)
	return consumed, needsFrame
}

func (c *ScrollbarController) handleActiveDrag(
	m *input.RawMouse,
	rehit func(float32, float32) (ScrollbarHit, bool),
	lookup func(dom.Node) render.Object,
) (consumed bool, needsFrame bool, handled bool) {
	if c.drag == nil {
		return false, false, false
	}
	if !c.drag.el.IsConnected() {
		c.drag = nil
		return false, false, false
	}
	if m.Action == event.MouseUp && m.Button == event.ButtonLeft {
		dragEl := c.drag.el
		c.drag = nil
		if lookup != nil {
			if ro := lookup(dragEl); ro != nil {
				ro.MarkDirty(render.DirtyPaint)
			}
		}
		if rehit != nil {
			hit, ok := rehit(m.X, m.Y)
			c.SetHover(hit, ok, lookup)
		}
		return true, true, true
	}
	if m.Action == event.MouseMove {
		pointer := m.X
		if c.drag.axis == ScrollbarAxisY {
			pointer = m.Y
		}
		delta := pointer - c.drag.startPointer
		scrolled := false
		if c.drag.maxOffset > 0 && c.drag.maxScroll > 0 {
			target := c.drag.startScroll + delta*(c.drag.maxScroll/c.drag.maxOffset)
			if c.SnapScroll {
				target = float32(math.Round(float64(target)))
			}
			target = min(max(0, target), c.drag.maxScroll)
			sx, sy := c.drag.el.Scroll()
			if c.drag.axis == ScrollbarAxisY {
				if sy != target {
					c.drag.el.ScrollTo(sx, target)
					scrolled = true
				}
			} else {
				if sx != target {
					c.drag.el.ScrollTo(target, sy)
					scrolled = true
				}
			}
		}
		return true, scrolled, true
	}
	return false, false, false
}

func (c *ScrollbarController) handleHit(
	m *input.RawMouse,
	hit ScrollbarHit,
	ok bool,
	rehit func(float32, float32) (ScrollbarHit, bool),
	lookup func(dom.Node) render.Object,
) (consumed bool, needsFrame bool) {
	hoverChanged := c.SetHover(hit, ok, lookup)

	if m.Action == event.MouseDown && m.Button == event.ButtonLeft && ok {
		if hit.MaxScroll <= 0 {
			return true, hoverChanged
		}
		sx, sy := hit.Element.Scroll()
		if hit.Part == ScrollbarPartThumb {
			startScroll := sx
			startPtr := m.X
			if hit.Axis == ScrollbarAxisY {
				startScroll = sy
				startPtr = m.Y
			}
			c.drag = &scrollbarDrag{
				el:           hit.Element,
				axis:         hit.Axis,
				startPointer: startPtr,
				startScroll:  startScroll,
				maxOffset:    hit.MaxOffset,
				maxScroll:    hit.MaxScroll,
			}
			if hit.Object != nil {
				hit.Object.MarkDirty(render.DirtyPaint)
			}
			return true, true
		}

		if hit.Part == ScrollbarPartTrack {
			page := hit.PageSize
			if page <= 0 {
				page = hit.TrackLength
			}
			if hit.Axis == ScrollbarAxisY {
				nextY := sy
				if m.Y < hit.ThumbStart {
					nextY = max(0, sy-page)
				} else if m.Y >= hit.ThumbEnd {
					nextY = min(hit.MaxScroll, sy+page)
				}
				if c.SnapScroll {
					nextY = float32(math.Round(float64(nextY)))
				}
				if nextY != sy {
					hit.Element.ScrollTo(sx, nextY)
				}
			} else {
				nextX := sx
				if m.X < hit.ThumbStart {
					nextX = max(0, sx-page)
				} else if m.X >= hit.ThumbEnd {
					nextX = min(hit.MaxScroll, sx+page)
				}
				if c.SnapScroll {
					nextX = float32(math.Round(float64(nextX)))
				}
				if nextX != sx {
					hit.Element.ScrollTo(nextX, sy)
				}
			}
			if hit.Object != nil {
				hit.Object.MarkDirty(render.DirtyPaint)
			}
			if rehit != nil {
				afterHit, afterOK := rehit(m.X, m.Y)
				c.SetHover(afterHit, afterOK, lookup)
			}
			return true, true
		}
	}

	return false, hoverChanged
}
