package kitex

import (
	"github.com/masterkeysrd/kite/core/dom"
)

// --- Rendering Utilities ------------------------------------------------------
//
// These helpers mirror the patterns commonly used in React/JSX to make building
// VDOM trees more ergonomic in Go. They are all pure functions with no hidden
// allocations beyond the returned slice or node.

// Map converts a slice of data into a Node (a Fragment containing the mapped nodes)
// using a mapping function. The mapping function receives each item and its
// zero-based index, allowing the caller to embed both data and position into
// the rendered node.
//
// Example — render a keyed list of items:
//
//	kitex.Box(kitex.BoxProps{},
//	    kitex.Map(items, func(item Item, i int) kitex.Node {
//	        return ItemCard(ItemCardProps{Key: item.ID, Title: item.Name})
//	    }),
//	)
func Map[D any](items []D, fn func(item D, i int) Node) Node {
	nodes := make([]Node, 0, len(items))
	for i, item := range items {
		if n := fn(item, i); n != nil {
			nodes = append(nodes, n)
		}
	}
	return Fragment(nodes...)
}

// Nodes merges one or more Nodes (which may be Fragments, individual nodes, or nil)
// into a single flat Fragment. Nil entries are filtered out, and nested Fragments
// are flattened into the returned Fragment.
//
// Example:
//
//	kitex.Box(kitex.BoxProps{},
//	    kitex.Nodes(
//	        kitex.Map(items, renderItem),
//	        footer,
//	    ),
//	)
func Nodes(nodes ...Node) Node {
	var flat []Node
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if frag, ok := n.(*fragmentNode); ok {
			for _, c := range frag.children {
				if c != nil {
					flat = append(flat, c)
				}
			}
		} else {
			flat = append(flat, n)
		}
	}
	return Fragment(flat...)
}

// If renders node returned by fn when cond is true, otherwise returns nil.
// Nil children are safely ignored by all kitex element factories and the
// reconciler, so this can be used inline without wrapping in a slice.
//
// Example:
//
//	kitex.Box(kitex.BoxProps{},
//	    kitex.If(isLoggedIn, func() kitex.Node { return UserMenu(UserMenuProps{}) }),
//	    kitex.Text("Welcome"),
//	)
func If(cond bool, fn func() Node) Node {
	if cond {
		return fn()
	}
	return Empty()
}

// emptyNode acts as a placeholder for conditionals to maintain positional VDOM integrity.
// React natively uses `null` for this, but Kitex's reconciler specifically drops `nil` nodes
// during tree flattening to reduce memory/slice overhead, and then uses `nil` internally
// within its state machine to track nodes that have been processed/moved.
// Using a tangible emptyNode preserves the structural array index of sibling components,
// preventing unkeyed siblings from being incorrectly matched against each other when
// conditional nodes mount or unmount.
type emptyNode struct{}

func (e emptyNode) Instantiate(doc dom.Document) []dom.Node {
	return domNodes(e.mountHost(standaloneParent(doc)))
}

func (e emptyNode) mountHost(parent hostParent) []HostNode { return nil }
func (e emptyNode) Update(els []dom.Node, old Node)        { e.updateHost(hostNodes(els), old) }

func (e emptyNode) updateHost(els []HostNode, old Node) {}
func (e emptyNode) Children() []Node                    { return nil }
func (e emptyNode) Props() any                          { return nil }
func (e emptyNode) TagName() string                     { return "#empty" }
func (e emptyNode) Key() string                         { return "" }
func (e emptyNode) Release()                            {}
func (e emptyNode) realNodes() []HostNode               { return nil }
func (e emptyNode) setRefs(refs []HostNode)             {}
func (e emptyNode) complexity() int                     { return 0 }
func (e emptyNode) containsProvider() bool              { return false }
func (e emptyNode) isProvider() bool                    { return false }
func (e emptyNode) hasDirectProvider() bool             { return false }

// Empty returns a placeholder node that renders nothing, used by conditionals like If.
func Empty() Node {
	return emptyNode{}
}

// IfElse renders thenNode when cond is true, elseNode otherwise.
// Both branches are evaluated eagerly (Go has no lazy evaluation), so avoid
// using IfElse when the branches have expensive side-effects; use a regular
// if-statement instead in those cases.
//
// Example:
//
//	kitex.IfElse(isAdmin,
//	    AdminPanel(AdminPanelProps{}),
//	    kitex.Text("Access denied"),
//	)
func IfElse(cond bool, thenNode, elseNode Node) Node {
	if cond {
		return thenNode
	}
	return elseNode
}

// IfElseFn lazily evaluates thenFn when cond is true or elseFn when cond is false.
// Only the chosen closure is invoked. If the chosen closure is nil or returns nil,
// Empty() is returned to preserve positional VDOM alignment.
func IfElseFn(cond bool, thenFn, elseFn func() Node) Node {
	var fn func() Node
	if cond {
		fn = thenFn
	} else {
		fn = elseFn
	}
	if fn == nil {
		return Empty()
	}
	if n := fn(); n != nil {
		return n
	}
	return Empty()
}

// Fragment returns its children grouped together without introducing any
// wrapper element into the DOM.
//
// Fragment is useful when a component needs to return multiple sibling
// nodes but cannot or should not wrap them in a Box, or when conditionally
// rendering a group of nodes.
//
// Example:
//
//	var MyComp = kitex.FC("MyComp", func(_ kitex.NoProps) kitex.Node {
//	    return kitex.Fragment(
//	        kitex.Box.Style(boldStyle, kitex.Text("Title")),
//	        kitex.Box.Style(mutedStyle, kitex.Text("Subtitle")),
//	    )
//	})
func Fragment(children ...Node) Node {
	return &fragmentNode{children: children}
}

type fragmentNode struct {
	children   []Node
	refs       []HostNode
	domParent  hostParent
	vdomParent Node
}

func (f *fragmentNode) setDOMParent(parent hostParent) {
	f.domParent = parent
}

func (f *fragmentNode) setVDOMParent(parent Node) {
	f.vdomParent = parent
}

func (f *fragmentNode) getVDOMParent() Node {
	return f.vdomParent
}

var _ Node = (*fragmentNode)(nil)
var _ nodeInternal = (*fragmentNode)(nil)
var _ passthroughNode = (*fragmentNode)(nil)

func (f *fragmentNode) Instantiate(doc dom.Document) []dom.Node {
	return domNodes(f.mountHost(standaloneParent(doc)))
}

func (f *fragmentNode) mountHost(parent hostParent) []HostNode {
	f.domParent = parent
	var reals []HostNode
	for _, child := range f.children {
		if child != nil {
			bindChild(child, f.domParent, f)
			reals = append(reals, parent.mount(child)...)
		}
	}
	f.refs = reals
	return reals
}

func (f *fragmentNode) Update(els []dom.Node, old Node) { f.updateHost(hostNodes(els), old) }

func (f *fragmentNode) updateHost(els []HostNode, old Node) {
	f.refs = els
	if oldFrag, ok := old.(*fragmentNode); ok {
		f.domParent = oldFrag.domParent
		if f.vdomParent == nil {
			f.vdomParent = oldFrag.vdomParent
		}
	}
	for _, child := range f.children {
		bindChild(child, f.domParent, f)
	}
}

func (f *fragmentNode) setRefs(els []HostNode) {
	f.refs = els
}

func (f *fragmentNode) Children() []Node { return f.children }
func (f *fragmentNode) Props() any       { return nil }
func (f *fragmentNode) TagName() string  { return "#fragment" }
func (f *fragmentNode) Key() string      { return "" }
func (f *fragmentNode) Release() {
	f.refs = nil
	f.vdomParent = nil
}

func (f *fragmentNode) realNodes() []HostNode {
	return f.refs
}

func (f *fragmentNode) complexity() int {
	score := 1
	for _, child := range f.children {
		if child != nil {
			if ni, ok := child.(nodeInternal); ok {
				score += ni.complexity()
			}
		}
	}
	return score
}

func (f *fragmentNode) containsProvider() bool {
	for _, child := range f.children {
		if child != nil {
			if ni, ok := child.(nodeInternal); ok && ni.containsProvider() {
				return true
			}
		}
	}
	return false
}

func (f *fragmentNode) isProvider() bool        { return false }
func (f *fragmentNode) hasDirectProvider() bool { return false }
