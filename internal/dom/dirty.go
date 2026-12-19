package dom

import (
	"github.com/masterkeysrd/kite/core/dom"
)

// DirtyNode defines the internal interface for tracking structural and
// style-propagation dirty state on any logical node.
type DirtyNode interface {
	dom.Node

	MarkNeedsSync()
	NeedsSync() bool
	ChildNeedsSync() bool
	ClearSyncFlags()

	MarkNeedsScrollSync()
	NeedsScrollSync() bool

	HasDirtyStyleChild() bool
	MarkStyleChildDirty()
	ClearStyleFlags()
}

// DirtyElement defines the internal interface for tracking element-specific
// style properties and flags.
type DirtyElement interface {
	DirtyNode
	dom.Element

	MarkStyleDirty()
	IsDirtyStyle() bool
	ClearDirtyStyle()

	SetConditionalStyle(bool)
	IsHovered() bool
	SetHovered(bool)
	IsActive() bool
	SetActive(bool)
}

// AsDirty returns the internal DirtyNode interface for the given node.
func AsDirty(n dom.Node) DirtyNode {
	if b := asBase(n); b != nil {
		return b
	}

	return nil
}

// AsDirtyElement returns the internal DirtyElement interface for the given element.
func AsDirtyElement(n dom.Node) DirtyElement {
	if n == nil {
		return nil
	}
	if r, ok := n.(*Replaced); ok {
		return AsDirtyElement(r.ElementStorage)
	}
	if el, ok := n.(*Element); ok {
		return el
	}
	if el, ok := n.(ElementStorage); ok {
		return AsDirtyElement(el.inner())
	}

	return nil
}
