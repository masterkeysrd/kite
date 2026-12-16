package kitex

import "sync"

// instanceKind fixes the render path for an occurrence until replacement.
type instanceKind uint8

const (
	fragmentKind instanceKind = iota
	emptyKind
	textKind
	elementKind
	componentKind
	providerKind
	boundaryKind
)

// effectFlags separate host changes from traversal marks. A dirty descendant
// keeps its ancestors visited even when their own descriptors are unchanged.
type effectFlags uint8

const (
	placement effectFlags = 1 << iota
	update
	deletion
	refChange
	visited
	removed
	childPlacement
)

// instance is one mounted occurrence. A descriptor may appear in many slots;
// only the occurrence owns host identity, children and pending work.
type instance struct {
	kind      instanceKind
	flags     effectFlags
	committed Node
	deletions []*instance
	next      *instance
	parent    *instance
	host      hostParent
	node      Node
	ref       HostNode
	children  []*instance
	single    [1]*instance
	scratch   []*instance
	keyed     map[string]int
	slot      int
	component *componentState
	entry     any
	boundary  *boundaryState
}

var instances = sync.Pool{New: func() any { return new(instance) }}

// newInstance takes clean structural storage, never a previous callback target.
func newInstance(parent *instance, p hostParent, n Node) *instance {
	i := instances.Get().(*instance)
	i.parent, i.host = parent, p
	switch n.(type) {
	case *textNode:
		i.kind = textKind
	case hostElement:
		i.kind = elementKind
	case componentDefinition:
		i.kind = componentKind
	case providerDescriptor:
		i.kind = providerKind
	case *ErrorBoundaryNode:
		i.kind = boundaryKind
	case emptyNode:
		i.kind = emptyKind
	default:
		i.kind = fragmentKind
	}
	i.children = i.single[:0]
	return i
}

// first skips transparent instances to find the component's host output.
func (i *instance) first() HostNode {
	if i == nil {
		return nil
	}
	if i.ref != nil {
		return i.ref
	}
	for _, child := range i.children {
		if n := child.first(); n != nil {
			return n
		}
	}
	return nil
}

// anchor finds an attached sibling beyond a transparent branch. Stop at the
// host parent: siblings outside that container are not valid insertion points.
func (i *instance) anchor() HostNode {
	for p := i.parent; p != nil; i, p = p, p.parent {
		for _, s := range p.children[i.slot+1:] {
			if n := s.first(); i.host.contains(n) {
				return n
			}
		}
		if p.ref != nil {
			break
		}
	}
	return nil
}
