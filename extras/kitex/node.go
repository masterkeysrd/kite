package kitex

import (
	"fmt"
	"runtime"
	"strings"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/style"
)

var EnableDevMode bool

// Node is the public interface representing a Virtual DOM node in the kitex framework.
type Node interface {
	// Instantiate constructs the corresponding real DOM node using the provided document.
	Instantiate(doc dom.Document) []dom.Node

	// Update applies properties from the current VDOM node onto the existing real DOM node,
	// using the old VDOM node as reference to determine which properties changed.
	Update(els []dom.Node, old Node)

	// Children returns the lightweight children of this VDOM node.
	Children() []Node

	// Props returns the raw properties struct or value of this VDOM node.
	Props() any

	// TagName returns the tag name or identifier of this VDOM node type (e.g. "button", "#text").
	TagName() string

	// Key returns the unique key of this node, used for list reconciliation.
	Key() string

	// Release returns the node (and its children) to the object pool.
	// This should only be called by the framework when a virtual tree is discarded.
	Release()
}

// nodeInternal is an unexported interface for internal framework access to the real DOM node.
type nodeInternal interface {
	Node

	mountHost(hostParent) []HostNode
	updateHost([]HostNode, Node)
	realNodes() []HostNode
	setRefs([]HostNode)

	// complexity returns the approximate node-count of the subtree rooted at this
	// node (including itself). It is computed bottom-up at construction time in
	// O(N) and is used by ComponentNode to decide whether memoization is worth
	// the overhead of a reflection-based props comparison.
	complexity() int
	containsProvider() bool
	isProvider() bool
	hasDirectProvider() bool
}

// Ensure compile-time interface compliance.
var (
	_ Node         = (*textNode)(nil)
	_ nodeInternal = (*textNode)(nil)
	_ Node         = (*elementNode[struct{}])(nil)
	_ nodeInternal = (*elementNode[struct{}])(nil)
	_ nodeInternal = (*ComponentNode[struct{}])(nil)
)

// ElementProps holds common fields and typed event listeners present on all DOM element nodes.
type ElementProps struct {
	Key                      string
	ID                       string
	Class                    string
	Style                    style.Style
	Hidden                   bool
	Disabled                 bool
	CursorNavigable          bool
	Attributes               map[string]string
	OnKeyDown                func(*event.KeyEvent)
	OnKeyDownCapture         func(*event.KeyEvent)
	OnKeyUp                  func(*event.KeyEvent)
	OnKeyUpCapture           func(*event.KeyEvent)
	OnKeyPress               func(*event.KeyEvent)
	OnKeyPressCapture        func(*event.KeyEvent)
	OnMouseDown              func(*event.MouseEvent)
	OnMouseDownCapture       func(*event.MouseEvent)
	OnMouseUp                func(*event.MouseEvent)
	OnMouseUpCapture         func(*event.MouseEvent)
	OnMouseMove              func(*event.MouseEvent)
	OnMouseMoveCapture       func(*event.MouseEvent)
	OnClick                  func(*event.MouseEvent)
	OnClickCapture           func(*event.MouseEvent)
	OnDrag                   func(*event.MouseEvent)
	OnDragCapture            func(*event.MouseEvent)
	OnWheel                  func(*event.WheelEvent)
	OnWheelCapture           func(*event.WheelEvent)
	OnFocus                  func(*event.FocusEvent)
	OnFocusCapture           func(*event.FocusEvent)
	OnBlur                   func(*event.FocusEvent)
	OnBlurCapture            func(*event.FocusEvent)
	OnFocusIn                func(*event.FocusEvent)
	OnFocusInCapture         func(*event.FocusEvent)
	OnFocusOut               func(*event.FocusEvent)
	OnFocusOutCapture        func(*event.FocusEvent)
	OnChange                 func(*event.ChangeEvent)
	OnChangeCapture          func(*event.ChangeEvent)
	OnInput                  func(*event.InputEvent)
	OnInputCapture           func(*event.InputEvent)
	OnScroll                 func(*event.ScrollEvent)
	OnScrollCapture          func(*event.ScrollEvent)
	OnSelectionChange        func(*event.SelectionChangeEvent)
	OnSelectionChangeCapture func(*event.SelectionChangeEvent)
	OnPaste                  func(*event.ClipboardEvent)
	OnPasteCapture           func(*event.ClipboardEvent)
	OnCopy                   func(*event.ClipboardEvent)
	OnCopyCapture            func(*event.ClipboardEvent)
	OnCut                    func(*event.ClipboardEvent)
	OnCutCapture             func(*event.ClipboardEvent)
	OnMouseEnter             func(*event.MouseEvent)
	OnMouseLeave             func(*event.MouseEvent)
	OnMouseOver              func(*event.MouseEvent)
	OnMouseOverCapture       func(*event.MouseEvent)
	OnMouseOut               func(*event.MouseEvent)
	OnMouseOutCapture        func(*event.MouseEvent)
	Ref                      refSetter
}

type refCarrier interface {
	getRefSetter() refSetter
}

func (p ElementProps) getRefSetter() refSetter {
	return p.Ref
}

// StylableProps is satisfied by ElementProps and all generated element *Props structs.
type StylableProps[P any] interface {
	withStyle(style.Style) P
}

func (p ElementProps) withStyle(s style.Style) ElementProps {
	p.Style = s
	return p
}

// ContainerTag is a built-in VDOM element constructor that accepts props and variadic children.
// Call Tag(props, children...) for full props, or Tag.Style(s, children...) when only setting Style.
type ContainerTag[P StylableProps[P]] func(props P, children ...Node) Node

// Style constructs the element with only Style set on its zero-value props.
func (t ContainerTag[P]) Style(s style.Style, children ...Node) Node {
	if t == nil {
		return Empty()
	}
	var zero P
	return t(zero.withStyle(s), children...)
}

// LeafTag is a built-in leaf VDOM element constructor that accepts props and no children.
// Call Tag(props) for full props, or Tag.Style(s) when only setting Style.
type LeafTag[P StylableProps[P]] func(props P) Node

// Style constructs the leaf element with only Style set on its zero-value props.
func (t LeafTag[P]) Style(s style.Style) Node {
	if t == nil {
		return Empty()
	}
	var zero P
	return t(zero.withStyle(s))
}

// elementNode is the base implementation of Node for element VDOM nodes.
type elementNode[P any] struct {
	vdomParent Node
	tagName    string
	props      P
	children   []Node

	createHost  func(Host) HostNode
	applyHost   func(HostNode, *P, *P)
	instantiate func(doc dom.Document) dom.Node
	update      func(el dom.Node, old, new *P)

	key  string
	ref  HostNode
	refs []HostNode

	// score is the pre-computed node count of the subtree rooted at this element
	// (1 for self + sum of children's complexity). Set once at construction time.
	score int

	// hasProvider is true if any node in the subtree rooted at this element
	// is a context provider.
	hasProvider bool

	// hasDirectP is true if any direct child is a context provider.
	hasDirectP bool

	declFile string
	declLine int
	instFile string
	instLine int
}

func (n *elementNode[P]) setVDOMParent(parent Node) { n.vdomParent = parent }
func (n *elementNode[P]) getVDOMParent() Node       { return n.vdomParent }

func (n *elementNode[P]) TagName() string  { return n.tagName }
func (n *elementNode[P]) Props() any       { return n.props }
func (n *elementNode[P]) Children() []Node { return n.children }
func (n *elementNode[P]) Key() string      { return n.key }

func (n *elementNode[P]) realNodes() []HostNode {
	return n.refs
}

func (n *elementNode[P]) setRefs(els []HostNode) {
	n.refs = els
	if len(els) > 0 {
		n.ref = els[0]
	}
}

func (n *elementNode[P]) complexity() int         { return n.score }
func (n *elementNode[P]) containsProvider() bool  { return n.hasProvider }
func (n *elementNode[P]) isProvider() bool        { return false }
func (n *elementNode[P]) hasDirectProvider() bool { return n.hasDirectP }

func (n *elementNode[P]) Release() {}

func (n *elementNode[P]) getSource() (string, int, string, int) {
	return n.declFile, n.declLine, n.instFile, n.instLine
}

func (n *elementNode[P]) setSource(declFile string, declLine int, instFile string, instLine int) {
	n.declFile = declFile
	n.declLine = declLine
	n.instFile = instFile
	n.instLine = instLine
}

func (n *elementNode[P]) Instantiate(doc dom.Document) []dom.Node {
	return domNodes(n.mountHost(standaloneParent(doc)))
}

func (n *elementNode[P]) mountHost(parent hostParent) []HostNode {
	if n.createHost != nil {
		n.ref = n.createHost(parent.root.host)
	} else {
		n.ref = n.instantiate(parent.document())
	}
	n.refs = []HostNode{n.ref}
	n.apply(nil)

	parentEl := hostParent{parent.root, n.ref}
	if n.hasDirectP {
		for _, child := range n.children {
			bindChild(child, parentEl, n)
		}

		flatChildren := flattenNodes(n.children, nil, nil)
		for _, childFlat := range flatChildren {
			childReals := instantiateFlat(parentEl, childFlat)
			for _, childReal := range childReals {
				if childReal != nil {
					parent.root.host.AppendChild(n.ref, childReal)
				}
			}
		}
	} else {
		for _, child := range n.children {
			if child != nil {
				bindChild(child, parentEl, n)
				childReals := parentEl.mount(child)
				for _, childReal := range childReals {
					if childReal != nil {
						parent.root.host.AppendChild(n.ref, childReal)
					}
				}
			}
		}
	}

	if carrier, ok := any(&n.props).(refCarrier); ok {
		if setter := carrier.getRefSetter(); setter != nil {
			if el, ok := n.ref.(dom.Node); ok {
				setter.set(el)
			}
		}
	}
	return n.refs
}

func (n *elementNode[P]) Update(els []dom.Node, old Node) {
	n.updateHost(hostNodes(els), old)
}

func (n *elementNode[P]) updateHost(els []HostNode, old Node) {
	n.refs = els
	if len(els) > 0 {
		n.ref = els[0]
	}
	if n.ref == nil {
		return
	}

	var oldProps *P
	if old != nil {
		if oldEl, ok := old.(*elementNode[P]); ok {
			oldProps = &oldEl.props
		}
	}
	n.apply(oldProps)

	if carrier, ok := any(&n.props).(refCarrier); ok {
		if setter := carrier.getRefSetter(); setter != nil {
			if el, ok := n.ref.(dom.Node); ok {
				setter.set(el)
			}
		}
	}
}

// textNode is the implementation of Node for VDOM text leaf nodes.
type textNode struct {
	content string
	ref     HostNode
	refs    []HostNode

	declFile string
	declLine int
	instFile string
	instLine int
}

// complexity for a text leaf is always 1.
func (t *textNode) complexity() int { return 1 }

func (t *textNode) TagName() string  { return "#text" }
func (t *textNode) Props() any       { return t.content }
func (t *textNode) Children() []Node { return nil }
func (t *textNode) Key() string      { return "" }

func (t *textNode) realNodes() []HostNode {
	return t.refs
}

func (t *textNode) setRefs(els []HostNode) {
	t.refs = els
	if len(els) > 0 {
		t.ref = els[0]
	}
}

func (t *textNode) containsProvider() bool  { return false }
func (t *textNode) isProvider() bool        { return false }
func (t *textNode) hasDirectProvider() bool { return false }

func (t *textNode) Release() {}

func (t *textNode) getSource() (string, int, string, int) {
	return t.declFile, t.declLine, t.instFile, t.instLine
}

func (t *textNode) setSource(declFile string, declLine int, instFile string, instLine int) {
	t.declFile = declFile
	t.declLine = declLine
	t.instFile = instFile
	t.instLine = instLine
}

func (t *textNode) Instantiate(doc dom.Document) []dom.Node {
	return domNodes(t.mountHost(standaloneParent(doc)))
}

func (t *textNode) mountHost(parent hostParent) []HostNode {
	t.ref = element.NewText(parent.document(), t.content)
	t.refs = []HostNode{t.ref}
	return t.refs
}

func (t *textNode) Update(els []dom.Node, old Node) {
	t.updateHost(hostNodes(els), old)
}

func (t *textNode) updateHost(els []HostNode, old Node) {
	t.refs = els
	if len(els) > 0 {
		t.ref = els[0]
	}

	txt, ok := t.ref.(*element.TextElement)
	if !ok {
		return
	}

	var oldContent string
	if old != nil {
		if oldTxt, ok := old.(*textNode); ok {
			oldContent = oldTxt.content
		}
	}

	if oldContent != t.content {
		txt.SetData(t.content)
	}
}

var (
	textNodePool = sync.Pool{
		New: func() any { return &textNode{} },
	}

	elementNodePool = sync.Pool{
		New: func() any { return &elementNode[ElementProps]{} },
	}
)

// Text creates a VDOM representation of a text node.
func Text(data string) Node {
	t := textNodePool.Get().(*textNode)
	t.content = data
	return trackSource(t, 1)
}

// Textf creates a VDOM representation of a formatted text node.
func Textf(format string, args ...any) Node {
	t := textNodePool.Get().(*textNode)
	t.content = fmt.Sprintf(format, args...)
	return trackSource(t, 1)
}

type sourceTracker interface {
	getSource() (string, int, string, int)
}

type sourceTrackable interface {
	setSource(declFile string, declLine int, instFile string, instLine int)
}

func trackSource(node Node, skip int) Node {
	if EnableDevMode {
		if st, ok := node.(sourceTrackable); ok {
			var declFile string
			var declLine int
			if _, file, line, ok := runtime.Caller(skip); ok {
				declFile = file
				declLine = line
			}
			var instFile string
			var instLine int
			for i := skip + 1; ; i++ {
				_, file, line, ok := runtime.Caller(i)
				if !ok {
					break
				}
				if !strings.Contains(file, "extras/kitex") || strings.HasSuffix(file, "_test.go") {
					instFile = file
					instLine = line
					break
				}
			}
			st.setSource(declFile, declLine, instFile, instLine)
		}
	}
	return node
}

// ReleaseTree recursively releases a virtual DOM tree back to its object pools.
func ReleaseTree(n Node) {
	if n == nil {
		return
	}
	for _, child := range n.Children() {
		ReleaseTree(child)
	}
	n.Release()
}

func (n *elementNode[P]) apply(old *P) {
	if n.createHost != nil {
		if n.applyHost != nil {
			n.applyHost(n.ref, old, &n.props)
		}
		return
	}

	n.update(n.ref.(dom.Node), old, &n.props)
}
