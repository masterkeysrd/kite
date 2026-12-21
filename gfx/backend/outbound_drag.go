package backend

import (
	"image"

	"github.com/masterkeysrd/kite/core/geom"
)

// DragEffect is a set of operations an outbound drag allows or the receiving
// application performed. The zero value is [DragEffectNone].
type DragEffect uint8

const (
	// DragEffectNone means no operation: the drag was canceled or rejected.
	DragEffectNone DragEffect = 0
	// DragEffectCopy copies the dragged data to the receiver.
	DragEffectCopy DragEffect = 1 << 0
	// DragEffectMove moves the dragged data to the receiver.
	DragEffectMove DragEffect = 1 << 1
	// DragEffectLink links the receiver to the dragged data.
	DragEffectLink DragEffect = 1 << 2
	// DragEffectAll allows copy, move and link.
	DragEffectAll = DragEffectCopy | DragEffectMove | DragEffectLink
)

// Has reports whether every operation in want is part of the set.
func (e DragEffect) Has(want DragEffect) bool { return e&want == want }

// OutboundDragItem is one piece of data an outbound drag offers.
type OutboundDragItem struct {
	// Type is the normalized data type, such as "text/plain" or "text/html".
	// It is ignored for a file.
	Type string
	// Data is the string payload of a text item.
	Data string
	// File is the file of an item with IsFile set. Native receivers read it
	// through Path; Name and Data serve backends that cannot offer a path.
	File DroppedFile
	// IsFile marks a file item instead of a text item.
	IsFile bool
}

// OutboundDrag describes an in-app drag handed to the OS.
type OutboundDrag struct {
	// Position is where the drag left the window, in logical window units.
	Position geom.Point
	// Items is the data every receiver may read.
	Items []OutboundDragItem
	// Allowed is the set of operations the source permits.
	Allowed DragEffect
	// Image is the optional preview bitmap, in device pixels. Nil lets the
	// platform pick its default.
	Image *image.RGBA
	// Hotspot is the pointer's offset inside the preview, in logical units.
	Hotspot geom.Point
	// Scale is the device pixels per logical unit of Image.
	Scale float32
}
