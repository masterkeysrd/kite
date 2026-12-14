package dom

import "github.com/masterkeysrd/kite/core/dom"

// Replaced wraps a logical leaf with port-owned content instead of children.
type Replaced struct {
	dom.Element
	// Content holds the port's retained data, not a render object.
	Content    any
	invalidate func()
}

var _ dom.Element = (*Replaced)(nil)
var _ dom.Wrapper = (*Replaced)(nil)

// Unwrap returns the underlying logical element.
func (r *Replaced) Unwrap() dom.Node { return r.Element }

// Bind attaches the loop's paint invalidator, or detaches it with nil.
func (r *Replaced) Bind(invalidate func()) { r.invalidate = invalidate }

// Invalidate requests paint for changed content on the document loop.
func (r *Replaced) Invalidate() {
	if r.invalidate != nil {
		r.invalidate()
	}
}
