package dom

// AbstractRange exposes offsets and collapse state without requiring nodes.
type AbstractRange interface {
	// StartOffset returns the offset of the start boundary.
	StartOffset() int
	// EndOffset returns the offset of the end boundary.
	EndOffset() int
	// IsCollapsed reports whether both boundaries coincide.
	IsCollapsed() bool
}

// NodeRange exposes the boundaries of a live or static range on the document
// loop. Offsets count runes in text and public children in other nodes.
type NodeRange interface {
	AbstractRange

	// StartContainer returns the node containing the start boundary.
	StartContainer() Node
	// EndContainer returns the node containing the end boundary.
	EndContainer() Node
}

// StaticRange describes fixed boundaries that do not track DOM edits.
// The referenced nodes themselves remain mutable.
type StaticRange interface {
	NodeRange
}

// StaticRangeInit specifies the two boundaries of a static range.
type StaticRangeInit struct {
	// StartContainer is the node containing the start boundary.
	StartContainer Node
	// StartOffset is the non-negative offset within StartContainer.
	StartOffset int
	// EndContainer is the node containing the end boundary.
	EndContainer Node
	// EndOffset is the non-negative offset within EndContainer.
	EndOffset int
}

type staticRange struct {
	bounds StaticRangeInit
}

var (
	_ AbstractRange = (*staticRange)(nil)
	_ NodeRange     = (*staticRange)(nil)
	_ StaticRange   = (*staticRange)(nil)
)

// NewStaticRange copies the boundaries in init without checking their order
// or the current container lengths. It returns TypeError for a nil container
// or IndexSizeError for a negative offset.
func NewStaticRange(init StaticRangeInit) (StaticRange, error) {
	if init.StartContainer == nil || init.EndContainer == nil {
		return nil, TypeError
	}
	if init.StartOffset < 0 || init.EndOffset < 0 {
		return nil, IndexSizeError
	}

	return &staticRange{bounds: init}, nil
}

func (r *staticRange) StartContainer() Node { return r.bounds.StartContainer }
func (r *staticRange) StartOffset() int     { return r.bounds.StartOffset }
func (r *staticRange) EndContainer() Node   { return r.bounds.EndContainer }
func (r *staticRange) EndOffset() int       { return r.bounds.EndOffset }

func (r *staticRange) IsCollapsed() bool {
	return r.bounds.StartOffset == r.bounds.EndOffset &&
		r.bounds.StartContainer.IsSameNode(r.bounds.EndContainer)
}
