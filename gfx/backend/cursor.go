package backend

// Cursor is the mouse pointer shape a window shows.
type Cursor uint8

// Cursor shapes.
const (
	// CursorDefault is the default arrow.
	CursorDefault Cursor = iota
	// CursorPointer is the pointing hand.
	CursorPointer
	// CursorText is the text selection I-beam.
	CursorText
	// CursorNotAllowed marks an unavailable action.
	CursorNotAllowed
	// CursorGrab is the open hand of a draggable item.
	CursorGrab
	// CursorResizeEW is the horizontal resize pointer.
	CursorResizeEW
	// CursorResizeNS is the vertical resize pointer.
	CursorResizeNS
)
