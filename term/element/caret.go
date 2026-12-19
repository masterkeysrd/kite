package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/text"
)

type cachedOffsetInfo struct {
	pos        geom.Point
	textNode   dom.Node
	textOffset int
}

// CaretController tracks cursor state and detects transitions across element boundaries.
type CaretController struct {
	Element dom.Element
	Offset  int

	// lastKnownCX/Y preserve column alignment during vertical movements
	lastKnownCX float32
	lastKnownCY float32

	// Cache visual coordinates and resolved DOM references to achieve zero-allocation lookup
	cachedVersion uint64
	cachedInfos   []cachedOffsetInfo
}

// Move moves the caret inside the element in the given direction.
// Returns (newOffset, boundaryReached).
func (c *CaretController) Move(dir dom.Direction, geometry dom.Layout) (int, bool) {
	layout := text.CaretLayoutOf(geometry)
	if layout == nil || c.Element == nil {
		return c.Offset, false
	}

	textLen := len(c.Element.TextContent())

	switch dir {
	case dom.DirectionLeft:
		if c.Offset <= 0 {
			return 0, true // Boundary reached: left edge
		}
		curPos, curOk := c.getParentRelativeCaretPosition(c.Offset, layout)
		c.Offset--
		// Skip collapsed characters that share the same visual position
		for c.Offset > 0 {
			pos, ok := c.getParentRelativeCaretPosition(c.Offset, layout)
			if ok && curOk && pos == curPos {
				c.Offset--
			} else {
				break
			}
		}
		// Update virtual column tracking
		if pos, ok := c.getParentRelativeCaretPosition(c.Offset, layout); ok {
			c.lastKnownCX = pos.X
			c.lastKnownCY = pos.Y
		}
		return c.Offset, false

	case dom.DirectionRight:
		if c.Offset >= textLen {
			return textLen, true // Boundary reached: right edge
		}
		curPos, curOk := c.getParentRelativeCaretPosition(c.Offset, layout)
		c.Offset++
		// Skip collapsed characters that share the same visual position
		for c.Offset < textLen {
			pos, ok := c.getParentRelativeCaretPosition(c.Offset, layout)
			if ok && curOk && pos == curPos {
				c.Offset++
			} else {
				break
			}
		}
		if pos, ok := c.getParentRelativeCaretPosition(c.Offset, layout); ok {
			c.lastKnownCX = pos.X
			c.lastKnownCY = pos.Y
		}
		return c.Offset, false

	case dom.DirectionUp:
		pos := geom.Point{X: c.lastKnownCX, Y: c.lastKnownCY}
		newOffset := layout.MoveCursorVertically(c.Element, c.Offset, -1, pos)
		if newOffset == c.Offset {
			return c.Offset, true // Boundary reached: top edge of text
		}
		c.Offset = newOffset
		return c.Offset, false

	case dom.DirectionDown:
		pos := geom.Point{X: c.lastKnownCX, Y: c.lastKnownCY}
		newOffset := layout.MoveCursorVertically(c.Element, c.Offset, 1, pos)
		if newOffset == c.Offset {
			return c.Offset, true // Boundary reached: bottom edge of text
		}
		c.Offset = newOffset
		return c.Offset, false
	}

	return c.Offset, false
}

// getParentRelativeCaretPosition returns coordinates in the parent's content box.
func (c *CaretController) getParentRelativeCaretPosition(
	offset int,
	layout text.CaretLayout,
) (geom.Point, bool) {
	if c == nil || c.Element == nil {
		return geom.Point{}, false
	}

	doc := c.Element.OwnerDocument()
	if doc == nil {
		return geom.Point{}, false
	}

	// Check if we can reuse the cached coordinates for the current layout version
	version := layout.LayoutVersion()
	if c.cachedVersion == version && c.cachedVersion > 0 {
		if offset >= 0 && offset < len(c.cachedInfos) {
			return c.cachedInfos[offset].pos, true
		}
	}

	// Cache miss: pre-calculate visual coordinates and resolve text nodes for all byte offsets
	textLen := len(c.Element.TextContent())
	infos := make([]cachedOffsetInfo, textLen+1)

	for i := 0; i <= textLen; i++ {
		textNode, textOffset := internaldom.FindNodeAtByteOffset(c.Element, i)
		pos, ok := layout.GetCaretPosition(c.Element, i)
		if ok {
			infos[i] = cachedOffsetInfo{
				pos:        pos,
				textNode:   textNode,
				textOffset: textOffset,
			}
		} else if i > 0 {
			infos[i] = cachedOffsetInfo{
				pos:        infos[i-1].pos,
				textNode:   textNode,
				textOffset: textOffset,
			}
		}
	}

	c.cachedVersion = version
	c.cachedInfos = infos

	if offset >= 0 && offset < len(c.cachedInfos) {
		return c.cachedInfos[offset].pos, true
	}
	return geom.Point{}, false
}

// --- elementBase integration ------------------------------------------------

// CursorNavigable enables character-level caret navigation and text selection on this element.
func (b *elementBase[Self]) CursorNavigable(v bool) *Self {
	b.assertMutable()
	b.cursorNavigable = v
	if v && b.caret == nil {
		b.caret = &CaretController{Element: any(b.self).(dom.Element)}
	}
	return b.self
}

// IsCursorNavigable reports whether the element is cursor-navigable.
func (b *elementBase[Self]) IsCursorNavigable() bool {
	return b.cursorNavigable
}

// SetCursorNavigable sets whether the element is cursor-navigable.
func (b *elementBase[Self]) SetCursorNavigable(v bool) {
	b.CursorNavigable(v)
}

// MoveCaret satisfies the dom.SpatialCaret interface.
func (b *elementBase[Self]) MoveCaret(dir dom.Direction) (boundaryReached bool) {
	b.assertMutable()
	if !b.cursorNavigable || b.caret == nil {
		return true // Default: boundary reached immediately (jump focus)
	}
	layout := dom.LayoutOf(any(b.self).(dom.Element))
	_, boundaryReached = b.caret.Move(dir, layout)
	if !boundaryReached {
		b.updateSelection()
	}
	return boundaryReached
}

// ResetCaret satisfies the dom.SpatialCaret interface.
func (b *elementBase[Self]) ResetCaret(dir dom.Direction) {
	b.assertMutable()
	if !b.cursorNavigable || b.caret == nil {
		return
	}
	textLen := len(b.TextContent())
	if dir == dom.DirectionDown || dir == dom.DirectionRight {
		b.caret.Offset = 0 // Entered from top/left -> cursor at start
	} else {
		b.caret.Offset = textLen // Entered from bottom/right -> cursor at end
	}
	b.updateSelection()
}

// updateSelection updates the document selection to match b.caret.Offset
func (b *elementBase[Self]) updateSelection() {
	doc := b.OwnerDocument()
	if doc == nil || b.caret == nil {
		return
	}
	layout := text.CaretLayoutOf(dom.LayoutOf(doc))
	if layout == nil {
		return
	}

	// Ensure cache is populated
	if _, ok := b.caret.getParentRelativeCaretPosition(b.caret.Offset, layout); !ok {
		return
	}

	info := b.caret.cachedInfos[b.caret.Offset]
	if info.textNode == nil {
		return
	}

	sel := doc.Selection()
	if sel.RangeCount() > 0 {
		r := sel.GetRangeAt(0)
		r.SetStart(info.textNode, info.textOffset)
		r.SetEnd(info.textNode, info.textOffset)
		return
	}
	r := doc.CreateRange()
	r.SetStart(info.textNode, info.textOffset)
	r.SetEnd(info.textNode, info.textOffset)
	sel.RemoveAllRanges()
	sel.AddRange(r)
}
