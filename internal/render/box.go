package render

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/layout"
)

type Box struct {
	BaseRender
}

var _ Object = (*Box)(nil)

func NewBox(logicalNode dom.Node, target event.EventTarget) *Box {
	f := &Box{}
	f.Init(f, logicalNode, target)
	f.layoutStyle.Display = layout.DisplayBlock
	return f
}
