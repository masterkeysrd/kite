package dom

import "github.com/masterkeysrd/kite/core/dom"

// Replaced wraps a logical leaf with port-owned content instead of children.
type Replaced struct {
	ElementStorage
	// Content holds the port's retained data, not a render object.
	Content    any
	invalidate func()
}

var _ dom.Element = (*Replaced)(nil)
var _ ElementStorage = (*Replaced)(nil)

func (r *Replaced) inner() dom.Node { return r }

// ReplacedContent returns the retained source of a replaced element, if present.
func ReplacedContent(n dom.Node) *Replaced {
	if el, ok := n.(ElementStorage); ok {
		source, _ := el.inner().(*Replaced)

		return source
	}

	return nil
}

// Bind attaches the loop's paint invalidator, or detaches it with nil.
func (r *Replaced) Bind(invalidate func()) { r.invalidate = invalidate }

// Invalidate requests paint for changed content on the document loop.
func (r *Replaced) Invalidate() {
	if r.invalidate != nil {
		r.invalidate()
	}
}
