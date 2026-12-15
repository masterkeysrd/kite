package kitex

// Map returns a fragment of the non-nil mapped nodes in input order.
func Map[D any](items []D, fn func(item D, i int) Node) Node {
	nodes := make([]Node, 0, len(items))
	for i, item := range items {
		if n := fn(item, i); n != nil {
			nodes = append(nodes, n)
		}
	}
	return Fragment(nodes...)
}

// Nodes merges nodes and fragment children, skipping nil entries.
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

// If returns fn's result when cond is true and a placeholder otherwise.
func If(cond bool, fn func() Node) Node {
	if cond {
		return fn()
	}
	return Empty()
}

type emptyNode struct{}

var _ Node = emptyNode{}

func (emptyNode) sameType(old Node) bool { _, ok := old.(emptyNode); return ok }
func (emptyNode) Children() []Node       { return nil }
func (emptyNode) Props() any             { return nil }
func (emptyNode) TagName() string        { return "#empty" }
func (emptyNode) Key() string            { return "" }
func (emptyNode) complexity() int        { return 0 }
func (emptyNode) containsProvider() bool { return false }
func (emptyNode) isProvider() bool       { return false }

// Empty describes a placeholder with no host output.
func Empty() Node { return emptyNode{} }

// IfElse selects one of two nodes.
func IfElse(cond bool, thenNode, elseNode Node) Node {
	if cond {
		return thenNode
	}
	return elseNode
}

// IfElseFn evaluates the selected branch, substituting Empty for nil.
func IfElseFn(cond bool, thenFn, elseFn func() Node) Node {
	fn := thenFn
	if !cond {
		fn = elseFn
	}
	if fn != nil {
		if n := fn(); n != nil {
			return n
		}
	}
	return Empty()
}

// Fragment groups children without introducing a host element.
func Fragment(children ...Node) Node { return &fragmentNode{children: children} }

type fragmentNode struct{ children []Node }

var _ Node = (*fragmentNode)(nil)
var _ nodeInternal = (*fragmentNode)(nil)

func (f *fragmentNode) sameType(old Node) bool { _, ok := old.(*fragmentNode); return ok }
func (f *fragmentNode) Children() []Node       { return f.children }
func (f *fragmentNode) Props() any             { return nil }
func (f *fragmentNode) TagName() string        { return "#fragment" }
func (f *fragmentNode) Key() string            { return "" }
func (f *fragmentNode) complexity() int        { s, _, _ := buildElementInfo(f.children); return s }
func (f *fragmentNode) containsProvider() bool { _, p, _ := buildElementInfo(f.children); return p }
func (f *fragmentNode) isProvider() bool       { return false }
