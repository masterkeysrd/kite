package kitex

import (
	"fmt"
	"runtime"
	"strings"
)

// EnableDevMode enables source tracking and reconciliation warnings.
var EnableDevMode bool

// Node describes a reusable tree. Treat props and children as read-only.
type Node interface {
	// Children returns declared children, not mounted component output.
	Children() []Node
	// Props returns declared properties.
	Props() any
	// TagName identifies the kind of element or component.
	TagName() string
	// Key identifies a position among siblings.
	Key() string
}

type nodeInternal interface {
	Node
	// complexity estimates the declared subtree's cost on any goroutine.
	complexity() int
	// containsProvider reports declared provider descendants on any goroutine.
	containsProvider() bool
	// isProvider identifies provider descriptors on any goroutine.
	isProvider() bool
	// sameType compares candidate types on the host loop, independent of key.
	sameType(Node) bool
}

type hostElement interface {
	nodeInternal
	// create returns a detached node during render on the host loop.
	create(Host) HostNode
	// apply updates the host node during commit on the host loop.
	apply(HostNode, Node)
	// hostRef reads the declared ref on the host loop without assigning it.
	hostRef() RefSetter
}

type elementNode[P any] struct {
	source
	tagName     string
	props       P
	children    []Node
	createHost  func(Host, *P) HostNode
	applyHost   func(HostNode, *P, *P)
	key         string
	score       int
	hasProvider bool
}

var _ Node = (*elementNode[struct{}])(nil)
var _ hostElement = (*elementNode[struct{}])(nil)

// TagName identifies the descriptor kind.
func (n *elementNode[P]) TagName() string { return n.tagName }

// Props returns the declared value.
func (n *elementNode[P]) Props() any { return n.props }

// Children returns the declared children.
func (n *elementNode[P]) Children() []Node { return n.children }

// Key identifies the declared sibling slot.
func (n *elementNode[P]) Key() string { return n.key }

func (n *elementNode[P]) complexity() int { return n.score }

func (n *elementNode[P]) containsProvider() bool { return n.hasProvider }

func (n *elementNode[P]) isProvider() bool { return false }

func (n *elementNode[P]) sameType(old Node) bool {
	p, ok := old.(*elementNode[P])
	return ok && n.tagName == p.tagName
}

type refCarrier interface {
	// HostRef reads the destination for this element on the host loop.
	HostRef() RefSetter
}

func (n *elementNode[P]) hostRef() RefSetter {
	if carrier, ok := any(&n.props).(refCarrier); ok {
		return carrier.HostRef()
	}
	return nil
}

func (n *elementNode[P]) create(h Host) HostNode { return n.createHost(h, &n.props) }

func (n *elementNode[P]) apply(ref HostNode, old Node) {
	if n.applyHost == nil {
		return
	}
	var prev *P
	if p, ok := old.(*elementNode[P]); ok {
		prev = &p.props
	}
	n.applyHost(ref, prev, &n.props)
}

type textNode struct {
	source
	content string
}

var _ Node = (*textNode)(nil)
var _ nodeInternal = (*textNode)(nil)

func (t *textNode) complexity() int { return 1 }

// TagName identifies the descriptor kind.
func (t *textNode) TagName() string { return "#text" }

// Props returns the declared value.
func (t *textNode) Props() any { return t.content }

// Children returns the declared children.
func (t *textNode) Children() []Node { return nil }

// Key identifies the declared sibling slot.
func (t *textNode) Key() string { return "" }

func (t *textNode) containsProvider() bool { return false }

func (t *textNode) isProvider() bool { return false }

func (t *textNode) sameType(old Node) bool {
	_, ok := old.(*textNode)
	return ok
}

// Text describes a text leaf.
func Text(data string) Node { return trackSource(&textNode{content: data}, 1) }

// Textf describes a formatted text leaf.
func Textf(format string, args ...any) Node {
	return trackSource(&textNode{content: fmt.Sprintf(format, args...)}, 1)
}

type source struct {
	declFile, instFile string
	declLine, instLine int
}

func (s *source) getSource() (string, int, string, int) {
	return s.declFile, s.declLine, s.instFile, s.instLine
}

func (s *source) setSource(file string, line int, inst string, at int) {
	*s = source{file, inst, line, at}
}

type sourceTracker interface {
	// getSource reads immutable declaration and call sites on any goroutine.
	getSource() (string, int, string, int)
}

type sourceTrackable interface {
	// setSource records source sites on the constructing goroutine before sharing.
	setSource(string, int, string, int)
}

func trackSource(node Node, skip int) Node {
	if !EnableDevMode {
		return node
	}
	if s, ok := node.(sourceTrackable); ok {
		_, file, line, _ := runtime.Caller(skip)
		for i := skip + 1; ; i++ {
			_, inst, at, found := runtime.Caller(i)
			if !found || !strings.Contains(inst, "/kitex/") || strings.HasSuffix(inst, "_test.go") {
				s.setSource(file, line, inst, at)
				break
			}
		}
	}
	return node
}

// TrackHostSource records a host constructor's call site during construction.
func TrackHostSource(n Node) Node { return trackSource(n, 2) }

// SourceOf returns declaration and construction locations for n.
func SourceOf(n Node) (string, int, string, int) {
	if s, ok := n.(sourceTracker); ok {
		return s.getSource()
	}
	return "", 0, "", 0
}

type emptyNode struct{}

var _ Node = emptyNode{}

func (emptyNode) sameType(old Node) bool {
	_, ok := old.(emptyNode)
	return ok
}

// Children returns the declared children.
func (emptyNode) Children() []Node { return nil }

// Props returns the declared value.
func (emptyNode) Props() any { return nil }

// TagName identifies the descriptor kind.
func (emptyNode) TagName() string { return "#empty" }

// Key identifies the declared sibling slot.
func (emptyNode) Key() string { return "" }

func (emptyNode) complexity() int { return 0 }

func (emptyNode) containsProvider() bool { return false }

func (emptyNode) isProvider() bool { return false }

// Empty describes a placeholder with no host output.
func Empty() Node { return emptyNode{} }

// Fragment groups children without introducing a host element.
func Fragment(children ...Node) Node { return &fragmentNode{children: children} }

type fragmentNode struct{ children []Node }

var _ Node = (*fragmentNode)(nil)
var _ nodeInternal = (*fragmentNode)(nil)

func (f *fragmentNode) sameType(old Node) bool {
	_, ok := old.(*fragmentNode)
	return ok
}

// Children returns the declared children.
func (f *fragmentNode) Children() []Node { return f.children }

// Props returns the declared value.
func (f *fragmentNode) Props() any { return nil }

// TagName identifies the descriptor kind.
func (f *fragmentNode) TagName() string { return "#fragment" }

// Key identifies the declared sibling slot.
func (f *fragmentNode) Key() string { return "" }

func (f *fragmentNode) complexity() int {
	s, _, _ := buildElementInfo(f.children)
	return s
}

func (f *fragmentNode) containsProvider() bool {
	_, p, _ := buildElementInfo(f.children)
	return p
}

func (f *fragmentNode) isProvider() bool { return false }
