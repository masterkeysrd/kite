package engine

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

var _ internaldom.Changes = (*Loop[any])(nil)

// Scrolled schedules the host notification after resize steps.
func (l *Loop[R]) Scrolled(node dom.Node, offset, delta geom.Point) {
	ev := event.NewScrollEvent(offset.X, offset.Y, delta.X, delta.Y)
	l.QueueScroll(func() { internaldom.DispatchEvent(node, ev) })
}

// SelectionChanged delivers the notification in the mutation's task.
func (l *Loop[R]) SelectionChanged(doc dom.Document) {
	doc.DispatchEvent(event.NewSelectionChange(0, 0))
}
