package runtime

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/term/style"
)

type cursorState struct {
	active  bool
	visible bool
	pos     geom.CellPoint
	shape   style.CursorShape
}

// CursorController controls the next frame's hardware cursor on the main goroutine.
type CursorController struct {
	host *Terminal
}

var _ terminal.Cursor = (*CursorController)(nil)

func (c *CursorController) override() *cursorState {
	state := &c.host.pendingCursor
	if c.host.frameCursorLive {
		state = &c.host.cursor
	}

	state.active = true
	c.host.RequestFrame()
	return state
}

// Show overrides cursor visibility for this frame.
func (c *CursorController) Show(visible bool) {
	c.override().visible = visible
}

// Hide suppresses the hardware cursor for this frame.
func (c *CursorController) Hide() {
	c.Show(false)
}

// SetPos updates the terminal-cell position without changing visibility.
func (c *CursorController) SetPos(x, y int) {
	c.override().pos = geom.CellPoint{X: x, Y: y}
}

// SetPosition places and shows the hardware cursor for this frame.
func (c *CursorController) SetPosition(x, y int) {
	state := c.override()
	state.pos = geom.CellPoint{X: x, Y: y}
	state.visible = true
}

// SetShape selects the hardware cursor shape for this frame.
func (c *CursorController) SetShape(shape style.CursorShape) {
	c.override().shape = shape
}

func (e *Terminal) resolveCursor() cursorRecord {
	viewport := geom.CellRect{Size: geom.SizeAs[int](e.renderView.ViewportSize())}
	if override := e.cursor; override.active {
		if !override.visible || !viewport.Contains(override.pos) {
			return cursorRecord{}
		}

		return cursorRecord{Visible: true, X: override.pos.X, Y: override.pos.Y, Shape: mapCursorShape(override.shape)}
	}

	focused := e.document.ActiveElement()
	if !e.document.IsElementFocused(focused) {
		return cursorRecord{}
	}

	sel := e.document.Selection()
	if sel.RangeCount() != 1 {
		return cursorRecord{}
	}

	r := sel.GetRangeAt(0)
	if !r.IsCollapsed() {
		return cursorRecord{}
	}

	host := e.RenderObject(focused)
	start, _ := internaldom.LayoutRangeContainers(r)
	target := e.RenderObject(start)
	if host == nil || target == nil {
		return cursorRecord{}
	}

	for ancestor := target; ancestor != host; ancestor = ancestor.Parent() {
		if ancestor == nil {
			return cursorRecord{}
		}
	}

	box, offset := selectionLayoutOffset(target, r.StartOffset())
	if box == nil {
		return cursorRecord{}
	}

	x, y, ok := e.textHitTester.PositionForOffset(box.Fragment(), offset)
	if !ok {
		return cursorRecord{}
	}

	bounds, clip, found := e.layout.ScrolledBounds(box.LogicalNode())
	if !found {
		return cursorRecord{}
	}

	pos, clip := box.Fragment().ChildViewport(bounds.Origin, clip)
	pos.X += x
	pos.Y += y

	cell := geom.PointAs[int](pos)
	if !viewport.Contains(cell) || !clip.Contains(pos) {
		return cursorRecord{}
	}

	appearance := term.ComputedStyle(host).Cursor
	return cursorRecord{
		Visible: true,
		X:       cell.X,
		Y:       cell.Y,
		Shape:   mapCursorShape(appearance.Shape.UnwrapOr(style.CursorBlock)),
		Color:   appearance.Color.UnwrapOr(style.TerminalDefault),
	}
}

func selectionLayoutOffset(target render.Object, offset int) (render.Object, int) {
	node := target.LogicalNode()
	byteOffset := 0
	text, isText := node.(dom.TextNode)
	if isText {
		data := text.Data()
		byteOffset = len(data)
		for i := range data {
			if offset == 0 {
				byteOffset = i
				break
			}
			offset--
		}
	} else {
		for child := range target.Children() {
			if offset == 0 {
				break
			}
			byteOffset += selectionByteLength(child)
			offset--
		}
	}

	for isText || target.Fragment() == nil || term.ComputedStyle(target).Display == style.DisplayInline {
		parent := target.Parent()
		if parent == nil {
			return nil, 0
		}

		for sibling := range parent.Children() {
			if sibling == target {
				break
			}
			byteOffset += selectionByteLength(sibling)
		}

		target = parent
		isText = false
	}

	return target, byteOffset
}

func selectionByteLength(ro render.Object) int {
	node := ro.LogicalNode()
	if text, ok := node.(dom.TextNode); ok {
		return len(text.Data())
	}

	type lineBreak interface{ IsBr() bool }
	if br, ok := node.(lineBreak); ok && br.IsBr() {
		return 1
	}

	length := 0
	for child := range ro.Children() {
		length += selectionByteLength(child)
	}
	return length
}
