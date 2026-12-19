package render

import (
	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// Replaced lays out a box whose content is supplied by the port.
type Replaced struct {
	Box
	// Source supplies the retained content for paint and hit coordinates.
	Source *internaldom.Replaced
}

var _ Object = (*Replaced)(nil)

// NewReplaced binds content changes to paint without dirtying layout.
func NewReplaced(n dom.Node, source *internaldom.Replaced, wake func()) *Replaced {
	r := &Replaced{Source: source}
	r.Init(r, n, internaldom.Outer(n))
	source.Bind(func() {
		if !r.IsDirtyPaint() {
			r.MarkDirty(DirtyPaint)
			if wake != nil {
				wake()
			}
		}
	})
	return r
}
