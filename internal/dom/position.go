package dom

import (
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/dom"
)

var creationOrder atomic.Uint64

// IsSameNode compares the bound identities rather than the storage wrappers.
func (b *BaseNode) IsSameNode(other dom.Node) bool {
	b.assertInTask()

	return b == asBase(other)
}

// GetRootNode follows real parents and never the outer control link.
func (b *BaseNode) GetRootNode() dom.Node {
	b.assertInTask()
	root, _ := b.rootAndDepth()

	return root.self
}

func (b *BaseNode) rootAndDepth() (*BaseNode, int) {
	depth := 0
	for b.parent != nil {
		b = asBase(b.parent)
		depth++
	}

	return b, depth
}

// CompareDocumentPosition orders public nodes by their first divergent siblings.
func (b *BaseNode) CompareDocumentPosition(other dom.Node) dom.DocumentPosition {
	b.assertInTask()
	a := b
	c := treeNode(other)
	c.assertInTask()
	if a == c {
		return 0
	}

	root, depth := a.rootAndDepth()
	otherRoot, otherDepth := c.rootAndDepth()
	if root != otherRoot {
		order := dom.PositionFollowing
		if otherRoot.serial < root.serial {
			order = dom.PositionPreceding
		}

		return dom.PositionDisconnected | dom.PositionImplementationSpecific | order
	}

	for i := depth; i > otherDepth; i-- {
		a = asBase(a.parent)
	}
	for i := otherDepth; i > depth; i-- {
		c = asBase(c.parent)
	}
	if a == c {
		if a == b {
			return dom.PositionContainedBy | dom.PositionFollowing
		}

		return dom.PositionContains | dom.PositionPreceding
	}

	for a.parent != c.parent {
		a, c = asBase(a.parent), asBase(c.parent)
	}
	for prev := asBase(a.prev); prev != nil; prev = asBase(prev.prev) {
		if prev == c {
			return dom.PositionPreceding
		}
	}

	return dom.PositionFollowing
}
