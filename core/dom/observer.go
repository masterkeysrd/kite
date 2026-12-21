package dom

import (
	"time"

	"github.com/masterkeysrd/kite/core/geom"
)

// MutationType identifies the category of a MutationRecord.
type MutationType string

const (
	// MutationChildList reports nodes added to or removed from a parent.
	MutationChildList MutationType = "childList"
	// MutationAttributes reports an attribute added, changed or removed.
	MutationAttributes MutationType = "attributes"
	// MutationCharacterData reports a change to a text node's data.
	MutationCharacterData MutationType = "characterData"
)

// MutationObserverInit configures which DOM mutations an observer records.
// The zero value is invalid unless at least one of ChildList, Attributes or
// CharacterData is enabled, or implied by AttributeOldValue, AttributeFilter
// or CharacterDataOldValue.
type MutationObserverInit struct {
	// ChildList records insertions and removals of direct children.
	ChildList bool
	// Attributes records attribute changes. AttributeOldValue and a
	// non-empty AttributeFilter imply it.
	Attributes bool
	// CharacterData records text data changes. CharacterDataOldValue
	// implies it.
	CharacterData bool
	// Subtree extends observation to every descendant of the target.
	Subtree bool
	// AttributeOldValue records the previous attribute value.
	AttributeOldValue bool
	// CharacterDataOldValue records the previous text data.
	CharacterDataOldValue bool
	// AttributeFilter limits attribute records to these local names.
	AttributeFilter []string
}

// MutationRecord describes one atomic DOM mutation.
type MutationRecord struct {
	// Type is the category of the mutation.
	Type MutationType
	// Target is the node the mutation applied to: the parent for a childList
	// record, the element for attributes, the text node for characterData.
	Target Node
	// AddedNodes lists the nodes inserted by a childList record.
	AddedNodes []Node
	// RemovedNodes lists the nodes removed by a childList record.
	RemovedNodes []Node
	// PreviousSibling is the sibling before the changed nodes, or nil.
	PreviousSibling Node
	// NextSibling is the sibling after the changed nodes, or nil.
	NextSibling Node
	// AttributeName is the name of the changed attribute.
	AttributeName string
	// OldValue is the previous attribute value or text data. It is set only
	// when the observer asked for it and HasOldValue is true.
	OldValue string
	// HasOldValue distinguishes a previous empty value from none, such as an
	// attribute that was just added. It is false unless the observer asked
	// for old values.
	HasOldValue bool
}

// MutationCallback receives queued mutation records on a microtask checkpoint.
type MutationCallback func(records []MutationRecord, observer MutationObserver)

// MutationObserver watches logical DOM tree mutations on its host's loop.
// Create one with [Host.NewMutationObserver]. Use it on the host loop.
type MutationObserver interface {
	// Observe registers or updates observation of target. It returns
	// [TypeError] for a nil, foreign or closed-subtree target, or when no
	// mutation kind is enabled. Observing the same target again replaces the
	// earlier options.
	Observe(target Node, options MutationObserverInit) error
	// Disconnect stops receiving notifications and clears pending records.
	Disconnect()
	// TakeRecords returns and clears all queued records without waiting for a
	// microtask checkpoint.
	TakeRecords() []MutationRecord
}

// ResizeObserverBox selects which box model a ResizeObserver compares between
// frames. The zero value is the content box.
type ResizeObserverBox uint8

const (
	// ResizeObserverContentBox observes the content box (default).
	ResizeObserverContentBox ResizeObserverBox = iota
	// ResizeObserverBorderBox observes the border box.
	ResizeObserverBorderBox
	// ResizeObserverDevicePixelContentBox observes the content box in device
	// pixels.
	ResizeObserverDevicePixelContentBox
)

// ResizeObserverOptions configures the observation of one target.
type ResizeObserverOptions struct {
	// Box selects the box whose size changes trigger notifications.
	Box ResizeObserverBox
}

// ResizeObserverSize holds the inline and block dimensions of an observed box.
type ResizeObserverSize struct {
	// InlineSize is the box extent along the inline axis.
	InlineSize float32
	// BlockSize is the box extent along the block axis.
	BlockSize float32
}

// ResizeObserverEntry reports the sizes of one target after layout.
type ResizeObserverEntry struct {
	// Target is the element whose size changed.
	Target Element
	// ContentRect is the content box relative to the target's padding box.
	ContentRect geom.Rect
	// BorderBoxSize holds the border box size in logical units.
	BorderBoxSize []ResizeObserverSize
	// ContentBoxSize holds the content box size in logical units.
	ContentBoxSize []ResizeObserverSize
	// DevicePixelContentBoxSize holds the content box size in device pixels.
	DevicePixelContentBoxSize []ResizeObserverSize
}

// ResizeObserverCallback receives the active entries after layout and before
// paint, in the document's task scope.
type ResizeObserverCallback func(entries []ResizeObserverEntry, observer ResizeObserver)

// ResizeObserver reports element box size changes on its host's frame loop.
// Create one with [Host.NewResizeObserver]. Use it on the host loop.
type ResizeObserver interface {
	// Observe starts observing target with options. Observing a target again
	// replaces its options and delivers its size on the next frame.
	Observe(target Element, options ResizeObserverOptions)
	// Unobserve stops observing target.
	Unobserve(target Element)
	// Disconnect stops observing every target.
	Disconnect()
}

// IntersectionObserverInit configures an [IntersectionObserver]. The zero
// value observes intersection with the document viewport, with zero margins
// and the single threshold 0.
type IntersectionObserverInit struct {
	// Root is the Element or Document whose bounds targets are measured
	// against. Nil selects the host document viewport.
	Root Node
	// RootMargin grows (positive) or shrinks (negative) the root bounds on
	// each edge, in logical units, before intersections are computed.
	RootMargin geom.Edges
	// Thresholds lists the intersection ratios in [0, 1] that trigger an
	// entry. Empty means [0].
	Thresholds []float32
}

// IntersectionObserverEntry is one target's intersection snapshot.
type IntersectionObserverEntry struct {
	// Time is the host-clock duration since the host started.
	Time time.Duration
	// RootBounds is the root rectangle in viewport coordinates, after the
	// root margin. It is meaningful only when HasRootBounds is true.
	RootBounds geom.Rect
	// HasRootBounds is true when the root bounds are available.
	HasRootBounds bool
	// BoundingClientRect is the target border box in viewport coordinates.
	BoundingClientRect geom.Rect
	// IntersectionRect is the visible part of the target. It is the zero
	// rectangle when the target does not intersect the root.
	IntersectionRect geom.Rect
	// IsIntersecting reports whether the target intersects or touches the
	// root bounds.
	IsIntersecting bool
	// IntersectionRatio is the visible fraction of the target in [0, 1].
	IntersectionRatio float32
	// Target is the observed element.
	Target Element
}

// IntersectionObserverCallback receives queued entries after layout and
// before paint of a frame, in the document's task scope.
type IntersectionObserverCallback func(
	entries []IntersectionObserverEntry,
	observer IntersectionObserver,
)

// IntersectionObserver reports how much of each target is visible within a
// root on its host's frame loop. Create one with
// [Host.NewIntersectionObserver]. Use it on the host loop.
type IntersectionObserver interface {
	// Root returns the configured root, or nil for the document viewport.
	Root() Node
	// RootMargin returns the configured root margin.
	RootMargin() geom.Edges
	// Thresholds returns a copy of the sorted thresholds.
	Thresholds() []float32
	// Observe starts observing target and delivers its first entry on the
	// next frame. It ignores nil, foreign and closed-subtree elements.
	Observe(target Element)
	// Unobserve stops observing target.
	Unobserve(target Element)
	// Disconnect stops observing every target and clears pending entries.
	Disconnect()
	// TakeRecords returns and clears the queued entries without waiting for
	// a frame.
	TakeRecords() []IntersectionObserverEntry
}
