package dom

import (
	"iter"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
)

// Kind identifies a node category. Values are independent of any loop.
type Kind int

const (
	// KindDocument identifies the root of a document.
	KindDocument Kind = iota
	// KindElement identifies an element with a tag name.
	KindElement
	// KindText identifies a text leaf.
	KindText
	// KindDocumentFragment identifies a detached group of nodes.
	KindDocumentFragment
)

// DocumentPosition describes another node relative to the receiver.
type DocumentPosition uint8

const (
	// PositionDisconnected means the nodes have different roots.
	PositionDisconnected DocumentPosition = 0x01
	// PositionPreceding means the other node comes first.
	PositionPreceding DocumentPosition = 0x02
	// PositionFollowing means the other node comes later.
	PositionFollowing DocumentPosition = 0x04
	// PositionContains means the other node is an ancestor.
	PositionContains DocumentPosition = 0x08
	// PositionContainedBy means the other node is a descendant.
	PositionContainedBy DocumentPosition = 0x10
	// PositionImplementationSpecific marks an implementation-defined order.
	PositionImplementationSpecific DocumentPosition = 0x20
)

// String returns the category name or "Unknown" on any goroutine.
func (k Kind) String() string {
	switch k {
	case KindDocument:
		return "Document"
	case KindElement:
		return "Element"
	case KindText:
		return "Text"
	case KindDocumentFragment:
		return "DocumentFragment"
	default:
		return "Unknown"
	}
}

// Host presents one document and receives its events on the host loop.
type Host interface {
	EventTarget

	// NewEventTarget creates a target without ancestors. Its listeners run
	// synchronously with this host's task context and microtask checkpoints.
	NewEventTarget() EventTarget
	// NewAbortController creates a controller and signal on this host's loop.
	NewAbortController() AbortController
	// AbortedSignal returns a signal already aborted with the first reason
	// or [AbortError] if omitted or nil. It does not fire an event.
	AbortedSignal(reason ...error) AbortSignal
	// TimeoutSignal aborts with [TimeoutError] in a host task after d on
	// the host clock. Closing the host cancels outstanding timeouts.
	TimeoutSignal(d time.Duration) AbortSignal
	// AnySignal follows the first already-aborted input in argument order
	// or the first future abort. Use signals on this loop. Nil inputs are
	// ignored; with no inputs the signal never aborts.
	AnySignal(signals ...AbortSignal) AbortSignal
	// NewCloseWatcher creates a watcher that receives this host's close
	// requests, such as Escape, on this host's loop. Watchers created
	// without a user activation share one group and close together.
	NewCloseWatcher(opts CloseWatcherOptions) CloseWatcher
	// NewMutationObserver creates an observer whose callback runs on this
	// host's loop at the next microtask checkpoint after a mutation.
	NewMutationObserver(callback MutationCallback) MutationObserver
	// NewResizeObserver creates an observer whose callback runs on this
	// host's loop after layout and before paint of a frame.
	NewResizeObserver(callback ResizeObserverCallback) ResizeObserver
	// NewIntersectionObserver creates an observer whose callback runs on this
	// host's loop after layout and before paint of a frame. It returns
	// [TypeError] for an invalid root and [RangeError] for a threshold
	// outside [0, 1].
	NewIntersectionObserver(
		callback IntersectionObserverCallback,
		options IntersectionObserverInit,
	) (IntersectionObserver, error)

	// Document returns the hosted tree during setup or on the host loop.
	Document() Document

	// ViewportSize returns the viewport dimensions on the host loop, or the
	// zero size without layout.
	ViewportSize() geom.Size

	// RequestAnimationFrame runs fn once on the document loop with the frame's
	// shared timestamp. Registration and cancellation are safe from any goroutine.
	RequestAnimationFrame(fn func(now time.Time)) (cancel func())

	// AriaNotify asks assistive technology to announce text on the host
	// loop. Hosts without an accessibility bridge drop it.
	AriaNotify(announcement string, opts AriaNotifyOptions)
}

// ParentNode provides public child operations on the document loop.
type ParentNode interface {
	// Children iterates direct element children in tree order.
	Children() iter.Seq[Element]
	// FirstElementChild returns the first element child or nil.
	FirstElementChild() Element
	// LastElementChild returns the last element child or nil.
	LastElementChild() Element
	// ChildElementCount counts direct element children.
	ChildElementCount() int
	// Prepend moves nodes before the first child, expanding fragments.
	Prepend(nodes ...Node)
	// Append moves nodes after the last child, expanding fragments.
	Append(nodes ...Node)
	// ReplaceChildren replaces all children with nodes in order.
	ReplaceChildren(nodes ...Node)
	// QuerySelector returns the first matching public descendant or nil.
	QuerySelector(selector string) Element
	// QuerySelectorAll snapshots matching public descendants in tree order.
	QuerySelectorAll(selector string) []Element
}

// NonDocumentTypeChildNode provides element navigation on the document loop.
type NonDocumentTypeChildNode interface {
	// NextElementSibling returns the next element sibling or nil.
	NextElementSibling() Element
	// PreviousElementSibling returns the previous element sibling or nil.
	PreviousElementSibling() Element
}

// ChildNode provides relative mutations shared by elements and text nodes.
// ReplaceWith has a separate return signature on each type.
type ChildNode interface {
	// Before inserts nodes immediately before this node if attached.
	Before(nodes ...Node)
	// After inserts nodes immediately after this node if attached.
	After(nodes ...Node)
	// Remove detaches this node from its parent, if any.
	Remove()
}

// DocumentFragment groups detached nodes under "#document-fragment".
// Inserting a fragment moves its children and leaves the fragment empty.
type DocumentFragment interface {
	Node
	ParentNode
	// GetElementByID returns the first public descendant with id or nil.
	GetElementByID(id string) Element
}

// Node is a document, fragment, element or text leaf on the document loop.
type Node interface {
	EventTarget

	// IsSameNode reports whether other has this node's identity.
	IsSameNode(other Node) bool
	// IsEqualNode compares kind, name, attributes, data and public children.
	IsEqualNode(other Node) bool
	// Normalize removes empty text and joins adjacent text in the public tree.
	Normalize()
	// GetRootNode returns the inclusive root without crossing a closed tree.
	GetRootNode() Node
	// CompareDocumentPosition describes other relative to this node.
	CompareDocumentPosition(other Node) DocumentPosition
	// CloneNode copies this node and, if deep, its public descendants.
	// Listeners, host state and private control trees are not copied.
	CloneNode(deep bool) Node

	// Kind returns the node category on the document loop.
	Kind() Kind

	// NodeName returns the tag, "#text", "#document" or "#document-fragment".
	NodeName() string

	// Parent returns the parent or nil on the document loop.
	Parent() Node

	// ParentElement returns the parent on the document loop, or nil if it
	// is absent or not an element.
	ParentElement() Element

	// NextSibling returns the following sibling or nil on the document loop.
	NextSibling() Node

	// PreviousSibling returns the preceding sibling or nil on the document loop.
	PreviousSibling() Node

	// OwnerDocument returns the owning document on its loop.
	OwnerDocument() Document

	// IsConnected reports reachability from the root on the document loop.
	IsConnected() bool

	// AppendChild appends and returns child on the document loop.
	AppendChild(child Node) Node

	// InsertBefore inserts and returns newChild on the document loop.
	// A nil ref appends it after the last child.
	InsertBefore(newChild, ref Node) Node

	// RemoveChild detaches and returns child on the document loop.
	RemoveChild(child Node) Node

	// ReplaceChild substitutes newChild for oldChild on the document loop
	// and returns oldChild.
	ReplaceChild(newChild, oldChild Node) Node

	// FirstChild returns the first child or nil on the document loop.
	FirstChild() Node

	// LastChild returns the last child or nil on the document loop.
	LastChild() Node

	// HasChildNodes reports whether there are children on the document loop.
	HasChildNodes() bool

	// Contains reports on the document loop whether descendant is this node
	// or one of its descendants.
	Contains(descendant Node) bool

	// ChildNodes iterates direct children in tree order on the document loop.
	ChildNodes() iter.Seq[Node]

	// TextContent returns the text of this subtree in order on the document loop.
	TextContent() string
}

// CaretOwner manages the visible text cursor on the document loop.
type CaretOwner interface {
	// ProvidesCursor reports whether the element supplies a cursor on the document loop.
	ProvidesCursor() bool
	// ScrollCursorIntoView reveals the cursor on the document loop.
	ScrollCursorIntoView()
}

// Element is a tagged node with attributes, geometry and focus on the document loop.
type Element interface {
	Node
	ParentNode
	ChildNode
	NonDocumentTypeChildNode

	// TagName returns the element's tag on the document loop.
	TagName() string

	// ID returns the identifier on the document loop.
	ID() string

	// SetID changes the identifier on the document loop.
	SetID(id string)

	// Class returns the classification on the document loop.
	Class() string

	// SetClass changes the classification on the document loop.
	SetClass(class string)

	// Attribute returns the value and presence of name on the document loop.
	Attribute(name string) (string, bool)

	// SetAttribute writes a named value on the document loop.
	SetAttribute(name, value string)

	// RemoveAttribute removes a named value on the document loop.
	RemoveAttribute(name string)

	// HasAttribute reports whether name is present on the document loop.
	HasAttribute(name string) bool

	// Inert reports the boolean inert attribute on the document loop. The
	// element and its subtree ignore hit testing, focus, selection and
	// accessibility while it is set.
	Inert() bool

	// SetInert adds or removes the inert attribute on the document loop.
	SetInert(inert bool)

	// Popover reflects the popover attribute on the document loop. An absent
	// attribute is [PopoverNone]; "" and "auto" (ignoring ASCII case) are
	// [PopoverAuto]; "manual" and any other value are [PopoverManual].
	Popover() PopoverMode

	// SetPopover sets the popover attribute to "auto" or "manual", or
	// removes it for [PopoverNone], on the document loop. Changing the mode
	// of a showing popover hides it first.
	SetPopover(mode PopoverMode)

	// ShowPopover shows the popover in the top layer on the document loop.
	// It returns NotSupportedError for an element that is not a popover and
	// InvalidStateError for a disconnected one. A showing popover stays as
	// it is, and a listener that cancels beforetoggle keeps it hidden.
	ShowPopover(opts PopoverOptions) error

	// HidePopover hides a showing popover on the document loop. It returns
	// NotSupportedError for an element that is not a popover and does
	// nothing when the popover is already hidden.
	HidePopover() error

	// TogglePopover shows or hides the popover on the document loop and
	// reports whether it is showing afterwards. Errors are those of
	// ShowPopover and HidePopover.
	TogglePopover(opts TogglePopoverOptions) (bool, error)

	// HasAttributes reports whether any attribute is present.
	HasAttributes() bool
	// GetAttributeNames snapshots the attribute names in insertion order.
	GetAttributeNames() []string
	// ToggleAttribute toggles presence or forces it to the supplied value.
	// It returns the resulting presence without changing a retained value.
	ToggleAttribute(name string, force ...bool) bool

	// EachAttribute visits attributes on the document loop until fn returns false.
	EachAttribute(fn func(name, value string) bool)

	// Matches reports whether this public element matches selector.
	Matches(selector string) bool
	// Closest finds the nearest matching inclusive element ancestor or nil.
	Closest(selector string) Element

	// ReplaceWith substitutes nodes in order on the document loop and returns
	// the replaced element. With no parent it does nothing.
	ReplaceWith(nodes ...Node) Element

	// Scroll returns the offset in cells or pixels on the document loop.
	Scroll() (x, y float32)

	// ScrollTo sets the offset on the document loop. A host queues a scroll
	// notification when the offset changes.
	ScrollTo(x, y float32)

	// ScrollBy shifts the offset by the given delta on the document loop.
	ScrollBy(dx, dy float32)

	// AriaNotify forwards an announcement to the owner document's host on
	// the document loop. An unhosted element drops it.
	AriaNotify(announcement string, opts AriaNotifyOptions)

	// GetBoundingClientRect returns the union of the element's border boxes in
	// viewport coordinates, after scrolling and transforms, on the document
	// loop. It reports whether the element is rendered.
	GetBoundingClientRect() (geom.Rect, bool)
	// GetClientRects returns one viewport rectangle per rendered fragment on
	// the document loop, for example one per line of an inline element. An
	// unrendered element returns nil.
	GetClientRects() []geom.Rect
	// ClientTop returns the top border width on the document loop.
	ClientTop() float32
	// ClientLeft returns the left border width on the document loop.
	ClientLeft() float32
	// ClientWidth returns the padding box width without reserved scrollbars
	// on the document loop, or 0 when unrendered.
	ClientWidth() float32
	// ClientHeight returns the padding box height without reserved
	// scrollbars on the document loop, or 0 when unrendered.
	ClientHeight() float32
	// ScrollWidth returns the width of the scrollable content on the
	// document loop, or 0 when unrendered.
	ScrollWidth() float32
	// ScrollHeight returns the height of the scrollable content on the
	// document loop, or 0 when unrendered.
	ScrollHeight() float32
	// ScrollIntoView scrolls every scrollable ancestor so the element aligns
	// with opts on the document loop.
	ScrollIntoView(opts ScrollIntoViewOptions)

	// TabIndex returns the keyboard navigation index on the document loop.
	TabIndex() int
	// SetTabIndex updates the keyboard navigation index on the document loop.
	SetTabIndex(index int)
	// Draggable reports whether the "draggable" attribute is "true", ignoring
	// ASCII case, on the document loop.
	Draggable() bool
	// SetDraggable sets the "draggable" attribute to "true" or "false" on the
	// document loop.
	SetDraggable(draggable bool)
	// Focus requests focus on the document loop.
	Focus()
	// Blur releases focus on the document loop.
	Blur()
	// IsFocusable reports whether focus is allowed on the document loop.
	IsFocusable() bool

	// SetPointerCapture routes the events of an active pointer to this
	// element until release, on the document loop. It returns
	// InvalidStateError for a disconnected element and NotFoundError for a
	// pointer that is not active.
	SetPointerCapture(pointerID int32) error
	// ReleasePointerCapture ends this element's capture of the pointer on the
	// document loop. It returns NotFoundError for a pointer that is not
	// active and does nothing when the element holds no capture.
	ReleasePointerCapture(pointerID int32) error
	// HasPointerCapture reports whether this element holds, or is about to
	// hold, the capture of the pointer on the document loop.
	HasPointerCapture(pointerID int32) bool
}

// TextNode is a leaf containing character data on the document loop.
type TextNode interface {
	Node
	ChildNode
	NonDocumentTypeChildNode

	// ReplaceWith substitutes nodes for this leaf if it has a parent.
	ReplaceWith(nodes ...Node)

	// Data returns the current text on the document loop.
	Data() string

	// SetData replaces the text on the document loop.
	SetData(data string)
	// SplitText moves the suffix at a rune offset to a new text node,
	// inserting it after this node if attached. Invalid offsets return
	// IndexSizeError without changing either the data or live ranges.
	SplitText(offset int) (TextNode, error)
}

// Lifecycle receives synchronous notifications on the document loop before
// the tree mutation returns. Callbacks may change the node and its descendants,
// but must not mutate ancestors.
type Lifecycle interface {
	// OnConnected runs on the document loop after connection, before children.
	OnConnected()

	// OnDisconnected runs on the document loop after children disconnect,
	// while this node is still connected.
	OnDisconnected()
}

// Checkable exposes a checked state independent of value on the document loop.
type Checkable interface {
	Node
	// Checked reports the current selection on the document loop.
	Checked() bool
}

// DisabledState exposes a node's disabled state on the document loop.
type DisabledState interface {
	// IsDisabled reports the current disabled state on the document loop.
	IsDisabled() bool
}

// Disableable supports changing a node's disabled state on the document loop.
type Disableable interface {
	DisabledState
	// SetDisabled updates the disabled state on the document loop.
	SetDisabled(bool)
}

// FocusScope confines navigation to a subtree on the document loop.
type FocusScope struct {
	// Root bounds the scope and must not be nil.
	Root Node

	// Autofocus is the optional initial focus target.
	Autofocus Element

	// PreviousFocus is captured by PushScope for restoration by PopScope.
	PreviousFocus Element
}

// Focusable supports focus requests on the document loop.
type Focusable interface {
	// IsFocusable reports whether focus is allowed on the document loop.
	IsFocusable() bool
	// Focus requests focus on the document loop.
	Focus()
	// Blur releases focus on the document loop.
	Blur()
}

// Document owns a tree and creates nodes during setup or on its owning loop.
type Document interface {
	Node
	ParentNode

	// CreateDocumentFragment makes an empty detached group on the loop.
	CreateDocumentFragment() DocumentFragment
	// DocumentElement returns the first direct element child or nil.
	DocumentElement() Element
	// AdoptNode detaches node and transfers ownership without copying it.
	// Documents and private nodes are unsupported and return nil.
	AdoptNode(node Node) Node
	// ImportNode makes a detached copy owned by this document. Documents
	// and private nodes return nil instead of raising NotSupportedError.
	ImportNode(node Node, deep bool) Node
	// HasFocus reports host focus, or false for an inactive or unhosted tree.
	HasFocus() bool

	// CreateElement makes a detached plain element on the document loop.
	CreateElement(tag string) Element

	// CreateTextNode makes a detached text leaf on the document loop.
	CreateTextNode(data string) TextNode

	// GetElementByID returns the connected public element with id or nil on
	// the document loop.
	GetElementByID(id string) Element

	// Body returns the document's body on its loop or during setup.
	Body() Element

	// ActiveElement returns the visible focused element on the document loop.
	// With no focus it returns Body(), or nil if there is no body.
	ActiveElement() Element
	// IsElementActive is the counterpart of el === document.activeElement.
	// On the document loop it matches a non-nil el including the body fallback.
	IsElementActive(el Element) bool
	// IsElementFocused is the counterpart of el.matches(':focus'). On the
	// document loop it reports actual focus, never nil or the body fallback.
	// Among focusable elements it differs from IsElementActive only when
	// the body itself is focusable, for example a mounted input.
	IsElementFocused(el Element) bool

	// FocusNext asks the host to advance focus on the document loop, wrapping
	// to the first candidate. It reports whether a candidate was found.
	FocusNext() bool
	// FocusPrev asks the host to move focus backward on the document loop,
	// wrapping to the last candidate. It reports whether a candidate was found.
	FocusPrev() bool
	// NavigateFocus asks the host to move focus in dir on the document loop
	// and reports whether focus moved.
	NavigateFocus(dir Direction) bool
	// PushScope asks the host to save focus and restrict navigation to scope
	// on the document loop.
	PushScope(scope *FocusScope)
	// PopScope asks the host to leave the current scope and restore the saved
	// focus if possible on the document loop.
	PopScope()
	// ActiveScope asks the host for its current focus scope on the document
	// loop. It returns nil without a host.
	ActiveScope() *FocusScope

	// Selection returns the current text selection or caret on the document loop.
	Selection() Selection

	// CreateRange makes a live range collapsed at (document, 0).
	CreateRange() Range

	// Host returns the permanent host or nil for an unhosted tree on the document loop.
	Host() Host

	// AriaNotify forwards an announcement to the host on the document loop.
	// An unhosted tree drops it.
	AriaNotify(announcement string, opts AriaNotifyOptions)

	// ElementFromPoint returns the topmost public element at the viewport
	// point on the document loop, or nil outside the viewport or over nothing.
	ElementFromPoint(x, y float32) Element
	// ElementsFromPoint returns every public element at the viewport point on
	// the document loop, topmost first, without duplicates.
	ElementsFromPoint(x, y float32) []Element
	// CaretPositionFromPoint resolves the caret at the viewport point on the
	// document loop. It reports false outside the viewport or without layout.
	CaretPositionFromPoint(x, y float32) (CaretPosition, bool)
}

// Direction identifies a navigation direction independently of any loop.
type Direction uint8

const (
	// DirectionUp navigates toward the top of the screen.
	DirectionUp Direction = iota
	// DirectionDown navigates toward the bottom of the screen.
	DirectionDown
	// DirectionLeft navigates toward the left side of the screen.
	DirectionLeft
	// DirectionRight navigates toward the right side of the screen.
	DirectionRight
)

// SpatialCaret coordinates text cursor movement and focus on the document loop.
type SpatialCaret interface {
	// MoveCaret moves the cursor on the document loop and reports whether
	// it reached a boundary where focus can leave the element.
	MoveCaret(dir Direction) (boundaryReached bool)

	// ResetCaret positions the cursor on focus entry on the document loop.
	ResetCaret(dir Direction)
}

// BoundaryComparison selects which endpoints CompareBoundaryPoints compares.
type BoundaryComparison uint8

const (
	// StartToStart compares this start to the source start.
	StartToStart BoundaryComparison = iota
	// StartToEnd compares this end to the source start.
	StartToEnd
	// EndToEnd compares this end to the source end.
	EndToEnd
	// EndToStart compares this start to the source end.
	EndToStart
)

// SelectionDirection describes the focus relative to the anchor.
type SelectionDirection uint8

const (
	// SelectionDirectionNone describes an empty or collapsed selection.
	SelectionDirectionNone SelectionDirection = iota
	// SelectionDirectionForward places the anchor at the start.
	SelectionDirectionForward
	// SelectionDirectionBackward places the anchor at the end.
	SelectionDirectionBackward
)

// String returns the Selection API direction name.
func (d SelectionDirection) String() string {
	switch d {
	case SelectionDirectionForward:
		return "forward"
	case SelectionDirectionBackward:
		return "backward"
	default:
		return "none"
	}
}

// Range identifies a live, ordered interval on the document loop.
// Offsets count runes in text and public children elsewhere. Invalid points
// return InvalidNodeTypeError, WrongDocumentError or IndexSizeError.
type Range interface {
	NodeRange

	// CommonAncestorContainer returns the lowest shared inclusive ancestor.
	CommonAncestorContainer() Node
	// SetStart moves the start, collapsing crossed or disconnected endpoints.
	SetStart(node Node, offset int) error
	// SetEnd moves the end, collapsing crossed or disconnected endpoints.
	SetEnd(node Node, offset int) error
	// SetStartBefore moves the start immediately before node in its parent.
	SetStartBefore(node Node) error
	// SetStartAfter moves the start immediately after node in its parent.
	SetStartAfter(node Node) error
	// SetEndBefore moves the end immediately before node in its parent.
	SetEndBefore(node Node) error
	// SetEndAfter moves the end immediately after node in its parent.
	SetEndAfter(node Node) error
	// SelectNode surrounds node in its parent.
	SelectNode(node Node) error
	// SelectNodeContents spans all children or character data of node.
	SelectNodeContents(node Node) error
	// CompareBoundaryPoints returns -1, 0 or 1 for earlier, equal or later
	// endpoints, or WrongDocumentError for disconnected roots.
	CompareBoundaryPoints(how BoundaryComparison, source Range) (int, error)
	// IntersectsNode reports whether the interval overlaps node.
	IntersectsNode(node Node) bool
	// CloneRange returns an independently live copy of both boundaries.
	CloneRange() Range
	// Detach does nothing. Under DOM §5.2 the range remains live.
	Detach()
	// ComparePoint returns -1 before, 0 within or 1 after this interval.
	// Private or disconnected points return WrongDocumentError.
	ComparePoint(node Node, offset int) (int, error)
	// IsPointInRange includes both endpoints. Private and disconnected
	// points are outside; invalid offsets in this tree return IndexSizeError.
	IsPointInRange(node Node, offset int) (bool, error)
	// InsertNode inserts at the start, splitting text if needed. A collapsed
	// range expands to include the inserted nodes.
	InsertNode(node Node) error
	// SurroundContents wraps the interval and selects the wrapper. Partially
	// selected non-text nodes cause InvalidStateError.
	SurroundContents(newParent Node) error
	// DeleteContents removes selected content and collapses the range.
	DeleteContents() error
	// ExtractContents moves selected content into a detached fragment,
	// copying partially selected ancestors and collapsing the range.
	ExtractContents() (DocumentFragment, error)
	// CloneContents copies selected public content into a detached fragment.
	CloneContents() (DocumentFragment, error)
	// Collapse moves both boundaries to the start if toStart is true, or to
	// the end otherwise, on the document loop.
	Collapse(toStart bool)

	// GetBoundingClientRect returns the union of GetClientRects in viewport
	// coordinates on the document loop. A collapsed range in rendered content
	// returns a zero-width caret rectangle. It reports false when unrendered.
	GetBoundingClientRect() (geom.Rect, bool)
	// GetClientRects returns one viewport rectangle per selected text line and
	// per fully selected leaf element on the document loop. A collapsed or
	// unrendered range returns nil.
	GetClientRects() []geom.Rect

	// String returns the text in the range on the document loop.
	String() string
}

// SelectionType is the case-sensitive Selection API type value.
type SelectionType string

const (
	// SelectionTypeNone means no range is associated.
	SelectionTypeNone SelectionType = "None"
	// SelectionTypeCaret means the active range is collapsed.
	SelectionTypeCaret SelectionType = "Caret"
	// SelectionTypeRange means the active range spans distinct points.
	SelectionTypeRange SelectionType = "Range"
)

// Selection associates at most one live range with the document on its loop.
type Selection interface {
	// Type distinguishes no selection, a caret and a nonempty interval.
	Type() SelectionType
	// SetPosition is an alias for Collapse, including clearing on nil.
	SetPosition(node Node, offset int) error
	// GetComposedRanges snapshots the active range, if any, with private
	// control boundaries rescaled to the public host's position.
	GetComposedRanges() []StaticRange
	// AnchorNode returns the fixed endpoint's container or nil when empty.
	AnchorNode() Node
	// AnchorOffset returns the fixed endpoint's offset or zero when empty.
	AnchorOffset() int
	// FocusNode returns the moving endpoint's container or nil when empty.
	FocusNode() Node
	// FocusOffset returns the moving endpoint's offset or zero when empty.
	FocusOffset() int
	// Direction reports the selection's orientation in tree order.
	Direction() SelectionDirection
	// IsCollapsed reports whether the selection is empty or a caret.
	IsCollapsed() bool
	// RangeCount returns zero or one.
	RangeCount() int
	// GetRangeAt returns the active range at index zero, otherwise nil.
	GetRangeAt(index int) Range
	// AddRange associates r by reference if the selection is empty.
	AddRange(r Range)
	// RemoveRange clears the selection or returns NotFoundError if r is inactive.
	RemoveRange(r Range) error
	// RemoveAllRanges clears the selection.
	RemoveAllRanges()
	// Empty is equivalent to RemoveAllRanges.
	Empty()
	// Collapse places a caret or clears the selection if node is nil.
	Collapse(node Node, offset int) error
	// CollapseToStart places a caret at the earlier boundary.
	CollapseToStart() error
	// CollapseToEnd places a caret at the later boundary.
	CollapseToEnd() error
	// Extend moves the focus without moving the anchor.
	Extend(node Node, offset int) error
	// SetBaseAndExtent sets both endpoints in the supplied direction.
	SetBaseAndExtent(anchorNode Node, anchorOffset int, focusNode Node, focusOffset int) error
	// SelectAllChildren selects the contents of node.
	SelectAllChildren(node Node) error
	// ContainsNode tests full containment or, if requested, any overlap.
	ContainsNode(node Node, allowPartialContainment bool) bool
	// DeleteFromDocument removes selected content and leaves a caret.
	DeleteFromDocument() error
	// String returns the selected text in document order.
	String() string
}

// FormControl supplies a submission name and value on the document loop.
type FormControl interface {
	Node
	// Name returns the submission key on the document loop.
	Name() string
	// Value returns the current field value on the document loop.
	Value() any
}

// FormElement groups controls for submission on the document loop.
type FormElement interface {
	Element
	// Submit requests submission on the document loop. Unless the form has
	// the "novalidate" attribute, an invalid control cancels it.
	Submit()
	// CheckValidity checks every descendant [Validatable] control in tree
	// order, firing "invalid" on each failing one, and reports whether all
	// are valid.
	CheckValidity() bool
	// ReportValidity behaves like CheckValidity, marks the controls as
	// user-interacted and focuses the first invalid control unless its
	// "invalid" event was prevented.
	ReportValidity() bool
	// Values collects the current named values on the document loop.
	Values() map[string]any
	// SetValues updates named controls on the document loop.
	SetValues(map[string]any)
	// Reset restores the initial values on the document loop.
	Reset()
}
