package runtime

import (
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term/element"
)

// NewDocument creates a terminal document before any host is bound.
func NewDocument() *internaldom.Document {
	return internaldom.NewDocumentWithBody(element.NewBody())
}
