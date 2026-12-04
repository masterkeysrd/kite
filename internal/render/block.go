package render

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/layout"
)

// Block represents a standard block-level formatting object.
type Block struct {
	BaseRender
}

var _ Object = (*Block)(nil)

// NewBlock creates a new Block render object.
func NewBlock(logicalNode dom.Node, target event.EventTarget) *Block {
	b := &Block{}
	b.Init(b, logicalNode, target)
	// Default block style
	b.layoutStyle.Display = layout.DisplayBlock
	return b
}
