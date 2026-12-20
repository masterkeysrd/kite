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

// AnchoredOverlay describes placement relative to a node on the document loop.
type AnchoredOverlay interface {
	Node
	// Anchor returns the reference node, or nil, on the document loop.
	Anchor() Node
	// Placement returns the preferred position on the document loop.
	Placement() geom.Placement
	// Flip reports whether placement may change sides on the document loop.
	Flip() bool
	// ZIndex returns the stacking order on the document loop.
	ZIndex() int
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

	// Document returns the hosted tree during setup or on the host loop.
	Document() Document

	// Layout returns geometry queries on the host loop, or nil without a provider.
	Layout() Layout

	// RequestAnimationFrame runs fn once on the document loop with the frame's
	// shared timestamp. Registration and cancellation are safe from any goroutine.
	RequestAnimationFrame(fn func(now time.Time)) (cancel func())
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

	// GetBoundingClientRect returns the scrolled border box on the document
	// loop and reports whether geometry is available.
	GetBoundingClientRect() (geom.Rect, bool)

	// TabIndex returns the keyboard navigation index on the document loop.
	TabIndex() int
	// SetTabIndex updates the keyboard navigation index on the document loop.
	SetTabIndex(index int)
	// Focus requests focus on the document loop.
	Focus()
	// Blur releases focus on the document loop.
	Blur()
	// IsFocusable reports whether focus is allowed on the document loop.
	IsFocusable() bool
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

	// ShowOverlay adds el to the top layer or changes its stacking order on
	// the document loop.
	ShowOverlay(el Element, zIndex int)

	// HideOverlay removes el from the top layer on the document loop.
	HideOverlay(el Element)

	// Overlays iterates the top layer by increasing z-index, then insertion
	// order, on the document loop.
	Overlays() iter.Seq[Element]

	// Selection returns the current text selection or caret on the document loop.
	Selection() Selection

	// CreateRange makes a new range on the document loop.
	CreateRange() Range

	// Host returns the permanent host or nil for an unhosted tree on the document loop.
	Host() Host
}

// Layout provides geometry queries on the document loop. Measurements use
// terminal cells or GFX pixels. Queries may refresh pending layout.
type Layout interface {
	// ContentRect returns the scrolled content box without reserved scrollbars
	// on the document loop.
	ContentRect(n Node) (geom.Rect, bool)

	// BoundingClientRect returns the scrolled border box on the document loop.
	BoundingClientRect(n Node) (geom.Rect, bool)

	// Size returns the node's logical dimensions on the document loop.
	Size(n Node) (geom.Size, bool)

	// ScrollbarSize returns the space reserved for scrollbars on the document loop.
	ScrollbarSize(n Node) geom.Size

	// MaxScroll returns the maximum horizontal and vertical offsets on the document loop.
	MaxScroll(n Node) (x, y float32)

	// ViewportSize returns the viewport dimensions on the document loop.
	ViewportSize() geom.Size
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

// Range identifies an interval in a document on its owning loop.
type Range interface {
	// StartContainer returns the starting node on the document loop.
	StartContainer() Node
	// StartOffset returns the starting offset on the document loop, in runes
	// for text or child positions for other nodes.
	StartOffset() int
	// EndContainer returns the ending node on the document loop.
	EndContainer() Node
	// EndOffset returns the ending offset on the document loop.
	EndOffset() int

	// SetStart moves the start boundary on the document loop.
	SetStart(node Node, offset int)
	// SetEnd moves the end boundary on the document loop.
	SetEnd(node Node, offset int)
	// Collapse moves both boundaries to the start if toStart is true, or to
	// the end otherwise, on the document loop.
	Collapse(toStart bool)
	// IsCollapsed reports whether the boundaries coincide on the document loop.
	IsCollapsed() bool

	// String returns the text in the range on the document loop.
	String() string
}

// Selection holds the selected ranges or caret on the document loop.
type Selection interface {
	// RangeCount returns the number of ranges on the document loop.
	RangeCount() int
	// GetRangeAt returns the indexed range on the document loop.
	GetRangeAt(index int) Range
	// AddRange adds a range on the document loop.
	AddRange(r Range)
	// RemoveAllRanges clears the selection on the document loop.
	RemoveAllRanges()
	// String returns the combined selected text on the document loop.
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
	// Submit requests submission on the document loop.
	Submit()
	// Values collects the current named values on the document loop.
	Values() map[string]any
	// SetValues updates named controls on the document loop.
	SetValues(map[string]any)
	// Reset restores the initial values on the document loop.
	Reset()
}
