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
